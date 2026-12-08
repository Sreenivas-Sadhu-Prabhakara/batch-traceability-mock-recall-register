package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/batch-traceability-mock-recall-register/internal/trace"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestServer(t *testing.T) (*Server, *clock, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	c := &clock{t: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui, c.now), c, path
}

func do(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, target, reader))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestServesTheInterfaceWithSafeHeaders(t *testing.T) {
	srv, _, _ := newTestServer(t)
	rec := do(t, srv, http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("GET / = %d %v", rec.Code, rec.Header())
	}
}

func TestEmptyStateHasArraysNotNulls(t *testing.T) {
	srv, _, _ := newTestServer(t)
	rec := do(t, srv, http.MethodGet, "/api/state", nil)
	body := rec.Body.String()
	for _, key := range []string{`"lots":[]`, `"batches":[]`, `"dispatches":[]`, `"balances":[]`, `"drills":[]`, `"targetMinutes":240`} {
		if !strings.Contains(body, key) {
			t.Errorf("state missing %s: %s", key, body)
		}
	}
}

func TestRecordTraceAndDrillEndToEnd(t *testing.T) {
	srv, c, path := newTestServer(t)

	steps := []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/lot", map[string]any{"code": "m-77", "material": "Raw milk", "supplier": "Village society", "supplierLot": "VS-1", "receivedOn": "2026-11-30", "qty": 1000, "unit": "L"}},
		{http.MethodPut, "/api/lot", map[string]any{"code": "c-12", "material": "Culture", "supplier": "Lab", "receivedOn": "2026-11-20", "qty": 10, "unit": "g"}},
		{http.MethodPut, "/api/batch", map[string]any{"code": "CURD-1", "product": "Curd 400 g", "madeOn": "2026-11-30", "qty": 2000, "unit": "cups",
			"inputs": []map[string]any{{"code": "M-77", "qty": 900}, {"code": "C-12", "qty": 2}}}},
		{http.MethodPut, "/api/dispatch", map[string]any{"code": "INV-9", "customer": "Corner shop", "contact": "0917 000 0000", "date": "2026-12-01",
			"lines": []map[string]any{{"batch": "CURD-1", "qty": 1500}}}},
	}
	for _, s := range steps {
		if rec := do(t, srv, s.method, s.path, s.body); rec.Code != http.StatusOK {
			t.Fatalf("%s %s = %d %s", s.method, s.path, rec.Code, rec.Body.String())
		}
	}

	rec := do(t, srv, http.MethodGet, "/api/trace?code=m-77", nil)
	res := decode[struct {
		Batches   []string `json:"batches"`
		Customers []struct {
			Customer string `json:"customer"`
			Qty      int64  `json:"qty"`
		} `json:"customers"`
	}](t, rec)
	if len(res.Batches) != 1 || len(res.Customers) != 1 || res.Customers[0].Qty != 1500 {
		t.Fatalf("trace = %s", rec.Body.String())
	}

	rec = do(t, srv, http.MethodPost, "/api/drill", map[string]any{"target": "CURD-1", "scenario": "lab flagged culture"})
	if rec.Code != http.StatusOK {
		t.Fatalf("start drill = %d %s", rec.Code, rec.Body.String())
	}
	c.t = c.t.Add(25 * time.Minute)
	for _, a := range []map[string]any{{"id": 1, "item": "CURD-1", "dispatch": "INV-9", "qty": 1500}, {"id": 1, "item": "CURD-1", "dispatch": "", "qty": 500}} {
		if rec := do(t, srv, http.MethodPost, "/api/drill/account", a); rec.Code != http.StatusOK {
			t.Fatalf("account = %d %s", rec.Code, rec.Body.String())
		}
	}
	c.t = c.t.Add(5 * time.Minute)
	if rec := do(t, srv, http.MethodPost, "/api/drill/close", map[string]any{"id": 1}); rec.Code != http.StatusOK {
		t.Fatalf("close = %d %s", rec.Code, rec.Body.String())
	}

	state := decode[struct {
		Drills []struct {
			Report struct {
				Passed  bool   `json:"passed"`
				Elapsed string `json:"elapsed"`
			} `json:"report"`
		} `json:"drills"`
		NextDrill struct {
			DueOn string `json:"dueOn"`
		} `json:"nextDrill"`
	}](t, do(t, srv, http.MethodGet, "/api/state", nil))
	if len(state.Drills) != 1 || !state.Drills[0].Report.Passed || state.Drills[0].Report.Elapsed != "0h 30m 00s" {
		t.Fatalf("state drills = %+v", state.Drills)
	}
	if state.NextDrill.DueOn != "2027-12-01" {
		t.Fatalf("next drill = %+v", state.NextDrill)
	}

	// Everything survived to disk, owner-only.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode = %v", info.Mode().Perm())
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *trace.Register) {
		if len(r.Lots) != 2 || len(r.Drills) != 1 || r.Drills[0].ClosedAt == nil {
			t.Fatalf("reloaded = %+v", r)
		}
	})
}

func TestRefusalsAreBadRequestsAndChangeNothing(t *testing.T) {
	srv, _, path := newTestServer(t)
	cases := []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/lot", map[string]any{"code": "x"}},
		{http.MethodPut, "/api/lot", map[string]any{"code": "x", "surprise": 1}},
		{http.MethodPut, "/api/batch", map[string]any{"code": "b", "product": "p", "madeOn": "2026-01-01", "qty": 1, "unit": "kg", "inputs": []map[string]any{{"code": "ghost", "qty": 1}}}},
		{http.MethodPost, "/api/drill", map[string]any{"target": "ghost"}},
		{http.MethodPut, "/api/settings", map[string]any{"targetMinutes": 0, "targetPercent": 100, "drillEveryDays": 365}},
		{http.MethodDelete, "/api/record?code=ghost", nil},
	}
	for _, c := range cases {
		rec := do(t, srv, c.method, c.path, c.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("%s %s = %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("nothing was accepted, so no data file should have been written")
	}
	if rec := do(t, srv, http.MethodGet, "/api/trace?code=ghost", nil); rec.Code != http.StatusNotFound {
		t.Errorf("trace unknown = %d", rec.Code)
	}
}

func TestExampleLoadsOnce(t *testing.T) {
	srv, _, _ := newTestServer(t)
	if rec := do(t, srv, http.MethodPost, "/api/example", nil); rec.Code != http.StatusOK {
		t.Fatalf("first load = %d", rec.Code)
	}
	if rec := do(t, srv, http.MethodPost, "/api/example", nil); rec.Code != http.StatusConflict {
		t.Fatalf("second load = %d", rec.Code)
	}
	if rec := do(t, srv, http.MethodPut, "/api/settings", map[string]any{"business": "  Shop  ", "targetMinutes": 120, "targetPercent": 100, "drillEveryDays": 180}); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"business":"Shop"`) {
		t.Fatalf("settings = %d %s", rec.Code, rec.Body.String())
	}
}
