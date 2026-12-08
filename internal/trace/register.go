// Package trace is the one-up-one-down traceability register: supplier lots
// received, production batches made from them (and from other batches), and
// dispatches of batches to customers. From any code it traces up to the
// supplier lots and down to the customers, and it runs a timed mock-recall
// drill over the downstream scope.
//
// Everything here is pure: no file, no clock, no network. The caller passes
// the time in, so a drill's timings are testable to the second.
package trace

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Indicative defaults. None of these is a figure fixed by law; they are this
// tool's starting points and every one is editable in Settings.
const (
	// DefaultTargetMinutes is the time a drill should take to account for the
	// whole recall scope. Your own target, or your certification scheme's —
	// check current rules.
	DefaultTargetMinutes = 240
	// DefaultTargetPercent is the share of each affected lot or batch that must
	// be accounted for for a drill to pass.
	DefaultTargetPercent = 100
	// DefaultDrillEveryDays is how often a drill should be run.
	DefaultDrillEveryDays = 365
)

// Settings are the owner's own figures.
type Settings struct {
	Business       string `json:"business"`
	TargetMinutes  int    `json:"targetMinutes"`
	TargetPercent  int    `json:"targetPercent"`
	DrillEveryDays int    `json:"drillEveryDays"`
}

// Validate refuses figures that would make a drill meaningless.
func (s Settings) Validate() error {
	if len(s.Business) > 200 {
		return errors.New("the business name must be 200 characters or fewer")
	}
	if s.TargetMinutes < 1 || s.TargetMinutes > 7*24*60 {
		return errors.New("the drill time target must be between 1 minute and 7 days")
	}
	if s.TargetPercent < 1 || s.TargetPercent > 100 {
		return errors.New("the accounted-for target must be between 1 and 100 per cent")
	}
	if s.DrillEveryDays < 1 || s.DrillEveryDays > 3660 {
		return errors.New("the drill interval must be between 1 and 3660 days")
	}
	return nil
}

// Lot is one consignment of a raw material or packaging received from a
// supplier: the one step back.
type Lot struct {
	Code        string `json:"code"`
	Material    string `json:"material"`
	Supplier    string `json:"supplier"`
	SupplierLot string `json:"supplierLot"`
	ReceivedOn  string `json:"receivedOn"`
	UseBy       string `json:"useBy,omitempty"`
	Qty         int64  `json:"qty"`
	Unit        string `json:"unit"`
	Note        string `json:"note,omitempty"`
}

// Input is a quantity of a lot or of another batch used in a batch, in the
// unit that lot or batch was recorded in.
type Input struct {
	Code string `json:"code"`
	Qty  int64  `json:"qty"`
}

// Batch is one production run.
type Batch struct {
	Code       string  `json:"code"`
	Product    string  `json:"product"`
	MadeOn     string  `json:"madeOn"`
	BestBefore string  `json:"bestBefore,omitempty"`
	Qty        int64   `json:"qty"`
	Unit       string  `json:"unit"`
	Inputs     []Input `json:"inputs"`
	Note       string  `json:"note,omitempty"`
}

// Line is a quantity of one batch on a dispatch, in the batch's unit.
type Line struct {
	Batch string `json:"batch"`
	Qty   int64  `json:"qty"`
}

// Dispatch is one consignment out to a customer: the one step forward.
type Dispatch struct {
	Code     string `json:"code"`
	Customer string `json:"customer"`
	Contact  string `json:"contact"`
	Date     string `json:"date"`
	Lines    []Line `json:"lines"`
	Note     string `json:"note,omitempty"`
}

// Register is everything the tool stores.
type Register struct {
	Settings   Settings   `json:"settings"`
	Lots       []Lot      `json:"lots"`
	Batches    []Batch    `json:"batches"`
	Dispatches []Dispatch `json:"dispatches"`
	Drills     []Drill    `json:"drills"`
}

// New is an empty register with the default settings.
func New() *Register {
	r := &Register{}
	r.Normalise()
	return r
}

// Normalise fills defaults and empty slices so a hand-edited or older data file
// still loads into something the rest of the package can trust.
func (r *Register) Normalise() {
	if r.Settings.TargetMinutes == 0 {
		r.Settings.TargetMinutes = DefaultTargetMinutes
	}
	if r.Settings.TargetPercent == 0 {
		r.Settings.TargetPercent = DefaultTargetPercent
	}
	if r.Settings.DrillEveryDays == 0 {
		r.Settings.DrillEveryDays = DefaultDrillEveryDays
	}
	if r.Lots == nil {
		r.Lots = []Lot{}
	}
	if r.Batches == nil {
		r.Batches = []Batch{}
	}
	if r.Dispatches == nil {
		r.Dispatches = []Dispatch{}
	}
	if r.Drills == nil {
		r.Drills = []Drill{}
	}
	for i := range r.Batches {
		if r.Batches[i].Inputs == nil {
			r.Batches[i].Inputs = []Input{}
		}
	}
	for i := range r.Dispatches {
		if r.Dispatches[i].Lines == nil {
			r.Dispatches[i].Lines = []Line{}
		}
	}
}

// Empty reports whether nothing has been recorded yet.
func (r *Register) Empty() bool {
	return len(r.Lots) == 0 && len(r.Batches) == 0 && len(r.Dispatches) == 0 && len(r.Drills) == 0
}

// Canon is how codes are compared: trimmed and upper-cased, so "dm-0412" and
// "DM-0412 " are the same label.
func Canon(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

// Kind of record a code names.
const (
	KindLot      = "lot"
	KindBatch    = "batch"
	KindDispatch = "dispatch"
)

// KindOf says which kind of record a code names, or "" if none.
func (r *Register) KindOf(code string) string {
	code = Canon(code)
	if r.lotIndex(code) >= 0 {
		return KindLot
	}
	if r.batchIndex(code) >= 0 {
		return KindBatch
	}
	if r.dispatchIndex(code) >= 0 {
		return KindDispatch
	}
	return ""
}

func (r *Register) lotIndex(code string) int {
	for i := range r.Lots {
		if r.Lots[i].Code == code {
			return i
		}
	}
	return -1
}

func (r *Register) batchIndex(code string) int {
	for i := range r.Batches {
		if r.Batches[i].Code == code {
			return i
		}
	}
	return -1
}

func (r *Register) dispatchIndex(code string) int {
	for i := range r.Dispatches {
		if r.Dispatches[i].Code == code {
			return i
		}
	}
	return -1
}

// Lot returns the lot with that code.
func (r *Register) Lot(code string) (Lot, bool) {
	if i := r.lotIndex(Canon(code)); i >= 0 {
		return r.Lots[i], true
	}
	return Lot{}, false
}

// Batch returns the batch with that code.
func (r *Register) Batch(code string) (Batch, bool) {
	if i := r.batchIndex(Canon(code)); i >= 0 {
		return r.Batches[i], true
	}
	return Batch{}, false
}

// Dispatch returns the dispatch with that code.
func (r *Register) Dispatch(code string) (Dispatch, bool) {
	if i := r.dispatchIndex(Canon(code)); i >= 0 {
		return r.Dispatches[i], true
	}
	return Dispatch{}, false
}

// unitOf is the unit a lot or batch is counted in.
func (r *Register) unitOf(code string) string {
	if l, ok := r.Lot(code); ok {
		return l.Unit
	}
	if b, ok := r.Batch(code); ok {
		return b.Unit
	}
	return ""
}

// referenced reports whether anything downstream points at code.
func (r *Register) referenced(code string) (string, bool) {
	for _, b := range r.Batches {
		for _, in := range b.Inputs {
			if in.Code == code {
				return "batch " + b.Code, true
			}
		}
	}
	for _, d := range r.Dispatches {
		for _, l := range d.Lines {
			if l.Batch == code {
				return "dispatch " + d.Code, true
			}
		}
	}
	return "", false
}

// ParseDate checks a YYYY-MM-DD date. An empty string is allowed only where
// the caller says so.
func ParseDate(raw string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	return t, nil
}

func clean(s string) string { return strings.TrimSpace(s) }

// codeFree checks that a new or edited record's code is not already used by a
// record of another kind: codes are unique across the whole register so that
// "trace this code" always means one thing.
func (r *Register) codeFree(code, kind string) error {
	if code == "" {
		return errors.New("a code is required")
	}
	if len(code) > 64 {
		return errors.New("a code must be 64 characters or fewer")
	}
	if existing := r.KindOf(code); existing != "" && existing != kind {
		return fmt.Errorf("%s is already used by a %s", code, existing)
	}
	return nil
}

// unitLocked refuses to change the unit of something already used downstream,
// because every downstream quantity is counted in that unit.
func (r *Register) unitLocked(code, oldUnit, newUnit string) error {
	if oldUnit == "" || oldUnit == newUnit {
		return nil
	}
	if by, ok := r.referenced(code); ok {
		return fmt.Errorf("%s is already used by %s, so its unit cannot change from %s to %s", code, by, oldUnit, newUnit)
	}
	return nil
}

// PutLot adds a lot or replaces the one with the same code.
func (r *Register) PutLot(in Lot) (Lot, error) {
	in.Code = Canon(in.Code)
	in.Material, in.Supplier, in.SupplierLot = clean(in.Material), clean(in.Supplier), clean(in.SupplierLot)
	in.Unit, in.Note, in.ReceivedOn, in.UseBy = clean(in.Unit), clean(in.Note), clean(in.ReceivedOn), clean(in.UseBy)
	if err := r.codeFree(in.Code, KindLot); err != nil {
		return Lot{}, err
	}
	switch {
	case in.Material == "":
		return Lot{}, errors.New("say what material the lot is")
	case in.Supplier == "":
		return Lot{}, errors.New("a lot needs its supplier — that is the step back")
	case in.Qty <= 0:
		return Lot{}, errors.New("the quantity received must be a whole number above zero")
	case in.Unit == "":
		return Lot{}, errors.New("say what unit the quantity is in (kg, g, L, pcs …)")
	}
	if _, err := ParseDate(in.ReceivedOn); err != nil {
		return Lot{}, fmt.Errorf("received on: %w", err)
	}
	if in.UseBy != "" {
		if _, err := ParseDate(in.UseBy); err != nil {
			return Lot{}, fmt.Errorf("use by: %w", err)
		}
	}
	if i := r.lotIndex(in.Code); i >= 0 {
		if err := r.unitLocked(in.Code, r.Lots[i].Unit, in.Unit); err != nil {
			return Lot{}, err
		}
		r.Lots[i] = in
		return in, nil
	}
	r.Lots = append(r.Lots, in)
	return in, nil
}

// PutBatch adds a batch or replaces the one with the same code. Every input
// must already be on the register, and a batch can never end up — directly or
// through other batches — as one of its own inputs.
func (r *Register) PutBatch(in Batch) (Batch, error) {
	in.Code = Canon(in.Code)
	in.Product, in.Unit, in.Note = clean(in.Product), clean(in.Unit), clean(in.Note)
	in.MadeOn, in.BestBefore = clean(in.MadeOn), clean(in.BestBefore)
	if err := r.codeFree(in.Code, KindBatch); err != nil {
		return Batch{}, err
	}
	switch {
	case in.Product == "":
		return Batch{}, errors.New("say what product the batch is")
	case in.Qty <= 0:
		return Batch{}, errors.New("the quantity made must be a whole number above zero")
	case in.Unit == "":
		return Batch{}, errors.New("say what unit the quantity is in (kg, packs, cases …)")
	}
	if _, err := ParseDate(in.MadeOn); err != nil {
		return Batch{}, fmt.Errorf("made on: %w", err)
	}
	if in.BestBefore != "" {
		if _, err := ParseDate(in.BestBefore); err != nil {
			return Batch{}, fmt.Errorf("best before: %w", err)
		}
	}
	seen := map[string]bool{}
	inputs := make([]Input, 0, len(in.Inputs))
	for _, input := range in.Inputs {
		input.Code = Canon(input.Code)
		if input.Code == "" && input.Qty == 0 {
			continue // an empty row left in the form
		}
		switch kind := r.KindOf(input.Code); {
		case input.Code == in.Code:
			return Batch{}, errors.New("a batch cannot be one of its own inputs")
		case kind == "":
			return Batch{}, fmt.Errorf("input %s is not on the register — record the lot or batch first", input.Code)
		case kind == KindDispatch:
			return Batch{}, fmt.Errorf("%s is a dispatch, not a lot or batch", input.Code)
		case seen[input.Code]:
			return Batch{}, fmt.Errorf("%s is listed twice — put the total on one line", input.Code)
		case input.Qty <= 0:
			return Batch{}, fmt.Errorf("the quantity of %s used must be above zero", input.Code)
		}
		if r.KindOf(input.Code) == KindBatch && r.reachesUp(input.Code, in.Code) {
			return Batch{}, fmt.Errorf("%s was itself made from %s, so it cannot also go into it", input.Code, in.Code)
		}
		seen[input.Code] = true
		inputs = append(inputs, input)
	}
	if len(inputs) == 0 {
		return Batch{}, errors.New("a batch needs at least one input — without it there is no step back")
	}
	in.Inputs = inputs
	if i := r.batchIndex(in.Code); i >= 0 {
		if err := r.unitLocked(in.Code, r.Batches[i].Unit, in.Unit); err != nil {
			return Batch{}, err
		}
		r.Batches[i] = in
		return in, nil
	}
	r.Batches = append(r.Batches, in)
	return in, nil
}

// reachesUp reports whether target is among the inputs of from, at any depth.
func (r *Register) reachesUp(from, target string) bool {
	seen := map[string]bool{}
	stack := []string{from}
	for len(stack) > 0 {
		code := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if code == target {
			return true
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		if b, ok := r.Batch(code); ok {
			for _, in := range b.Inputs {
				stack = append(stack, in.Code)
			}
		}
	}
	return false
}

// PutDispatch adds a dispatch or replaces the one with the same code.
func (r *Register) PutDispatch(in Dispatch) (Dispatch, error) {
	in.Code = Canon(in.Code)
	in.Customer, in.Contact, in.Note, in.Date = clean(in.Customer), clean(in.Contact), clean(in.Note), clean(in.Date)
	if err := r.codeFree(in.Code, KindDispatch); err != nil {
		return Dispatch{}, err
	}
	if in.Customer == "" {
		return Dispatch{}, errors.New("a dispatch needs its customer — that is the step forward")
	}
	if _, err := ParseDate(in.Date); err != nil {
		return Dispatch{}, fmt.Errorf("dispatched on: %w", err)
	}
	seen := map[string]bool{}
	lines := make([]Line, 0, len(in.Lines))
	for _, line := range in.Lines {
		line.Batch = Canon(line.Batch)
		if line.Batch == "" && line.Qty == 0 {
			continue
		}
		switch {
		case r.KindOf(line.Batch) != KindBatch:
			return Dispatch{}, fmt.Errorf("%s is not a production batch on the register", line.Batch)
		case seen[line.Batch]:
			return Dispatch{}, fmt.Errorf("%s is listed twice — put the total on one line", line.Batch)
		case line.Qty <= 0:
			return Dispatch{}, fmt.Errorf("the quantity of %s dispatched must be above zero", line.Batch)
		}
		seen[line.Batch] = true
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return Dispatch{}, errors.New("a dispatch needs at least one batch on it")
	}
	in.Lines = lines
	if i := r.dispatchIndex(in.Code); i >= 0 {
		r.Dispatches[i] = in
		return in, nil
	}
	r.Dispatches = append(r.Dispatches, in)
	return in, nil
}

// Remove deletes a lot, batch or dispatch. Anything still used downstream is
// refused: deleting it would cut the chain a recall depends on.
func (r *Register) Remove(code string) error {
	code = Canon(code)
	if by, ok := r.referenced(code); ok {
		return fmt.Errorf("%s cannot be removed: %s uses it", code, by)
	}
	if i := r.lotIndex(code); i >= 0 {
		r.Lots = append(r.Lots[:i], r.Lots[i+1:]...)
		return nil
	}
	if i := r.batchIndex(code); i >= 0 {
		r.Batches = append(r.Batches[:i], r.Batches[i+1:]...)
		return nil
	}
	if i := r.dispatchIndex(code); i >= 0 {
		r.Dispatches = append(r.Dispatches[:i], r.Dispatches[i+1:]...)
		return nil
	}
	return fmt.Errorf("%s is not on the register", code)
}
