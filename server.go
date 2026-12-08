package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/batch-traceability-mock-recall-register/internal/trace"
)

// maxBodyBytes caps every request body. The interface never sends anything
// near this.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address; there is no other origin and no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	now   func() time.Time
	mux   *http.ServeMux
}

// NewServer builds the router. now is the clock drills are timed against.
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, now: now, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/trace", s.handleTrace)

	s.mux.HandleFunc("PUT /api/lot", put(s, func(r *trace.Register, in trace.Lot) (any, error) { return r.PutLot(in) }))
	s.mux.HandleFunc("PUT /api/batch", put(s, func(r *trace.Register, in trace.Batch) (any, error) { return r.PutBatch(in) }))
	s.mux.HandleFunc("PUT /api/dispatch", put(s, func(r *trace.Register, in trace.Dispatch) (any, error) { return r.PutDispatch(in) }))
	s.mux.HandleFunc("DELETE /api/record", s.handleDelete)
	s.mux.HandleFunc("PUT /api/settings", put(s, func(r *trace.Register, in trace.Settings) (any, error) {
		in.Business = strings.TrimSpace(in.Business)
		if err := in.Validate(); err != nil {
			return nil, err
		}
		r.Settings = in
		return in, nil
	}))
	s.mux.HandleFunc("POST /api/example", s.handleExample)

	s.mux.HandleFunc("POST /api/drill", put(s, func(r *trace.Register, in startRequest) (any, error) {
		return r.StartDrill(in.Target, in.Scenario, s.now())
	}))
	s.mux.HandleFunc("POST /api/drill/account", put(s, func(r *trace.Register, in accountRequest) (any, error) {
		return r.Account(in.ID, in.Item, in.Dispatch, in.Qty, in.Note, s.now())
	}))
	s.mux.HandleFunc("POST /api/drill/close", put(s, func(r *trace.Register, in closeRequest) (any, error) {
		return r.CloseDrill(in.ID, in.Note, s.now())
	}))
}

type startRequest struct {
	Target   string `json:"target"`
	Scenario string `json:"scenario"`
}

type accountRequest struct {
	ID       int    `json:"id"`
	Item     string `json:"item"`
	Dispatch string `json:"dispatch"`
	Qty      int64  `json:"qty"`
	Note     string `json:"note"`
}

type closeRequest struct {
	ID   int    `json:"id"`
	Note string `json:"note"`
}

// put decodes a JSON body into In, runs fn under the write lock, and saves.
// The domain validates before it changes anything, so a refused request leaves
// the register as it was.
func put[In any](s *Server, fn func(*trace.Register, In) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in In
		if err := decodeBody(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		var out any
		if err := s.store.Write(func(reg *trace.Register) error {
			var err error
			out, err = fn(reg, in)
			return err
		}); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}

type drillView struct {
	trace.Drill
	Report trace.Report `json:"report"`
}

type stateResponse struct {
	Today      string           `json:"today"`
	DataFile   string           `json:"dataFile"`
	Settings   trace.Settings   `json:"settings"`
	Lots       []trace.Lot      `json:"lots"`
	Batches    []trace.Batch    `json:"batches"`
	Dispatches []trace.Dispatch `json:"dispatches"`
	Balances   []trace.Balance  `json:"balances"`
	Drills     []drillView      `json:"drills"`
	NextDrill  trace.DrillDue   `json:"nextDrill"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	out := stateResponse{Today: now.Format(time.DateOnly), DataFile: s.store.Path(), Drills: []drillView{}}
	s.store.Read(func(reg *trace.Register) {
		out.Settings = reg.Settings
		out.Lots = append([]trace.Lot{}, reg.Lots...)
		out.Batches = append([]trace.Batch{}, reg.Batches...)
		out.Dispatches = append([]trace.Dispatch{}, reg.Dispatches...)
		out.Balances = reg.Balances()
		// Newest drill first: the one being run, or the last one reported.
		for i := len(reg.Drills) - 1; i >= 0; i-- {
			out.Drills = append(out.Drills, drillView{Drill: reg.Drills[i], Report: reg.Drills[i].Report(now)})
		}
		out.NextDrill = reg.NextDrill(now)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTrace(w http.ResponseWriter, r *http.Request) {
	var res trace.Result
	var err error
	s.store.Read(func(reg *trace.Register) { res, err = reg.Trace(r.URL.Query().Get("code")) })
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if err := s.store.Write(func(reg *trace.Register) error { return reg.Remove(code) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": trace.Canon(code)})
}

func (s *Server) handleExample(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Write(func(reg *trace.Register) error { return reg.LoadExample() }); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"loaded": "example"})
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
