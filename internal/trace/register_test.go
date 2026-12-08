package trace

import (
	"strings"
	"testing"
)

func TestPutLotValidates(t *testing.T) {
	good := Lot{Code: "l1", Material: "Milk", Supplier: "Dairy", ReceivedOn: "2026-11-01", Qty: 10, Unit: "L"}
	cases := map[string]func(*Lot){
		"no code":     func(l *Lot) { l.Code = " " },
		"no material": func(l *Lot) { l.Material = "" },
		"no supplier": func(l *Lot) { l.Supplier = "" },
		"zero qty":    func(l *Lot) { l.Qty = 0 },
		"no unit":     func(l *Lot) { l.Unit = "" },
		"bad date":    func(l *Lot) { l.ReceivedOn = "01/11/2026" },
		"bad use-by":  func(l *Lot) { l.UseBy = "soon" },
		"long code":   func(l *Lot) { l.Code = strings.Repeat("x", 65) },
	}
	for name, mutate := range cases {
		lot := good
		mutate(&lot)
		if _, err := New().PutLot(lot); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	r := New()
	saved, err := r.PutLot(good)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Code != "L1" {
		t.Fatalf("codes are stored upper-case, got %q", saved.Code)
	}
}

func TestCodesAreUniqueAcrossKinds(t *testing.T) {
	r := example(t)
	_, err := r.PutLot(Lot{Code: "nm-1106", Material: "x", Supplier: "y", ReceivedOn: "2026-11-01", Qty: 1, Unit: "kg"})
	if err == nil || !strings.Contains(err.Error(), "already used by a batch") {
		t.Fatalf("got %v", err)
	}
}

func TestEditingALotReplacesIt(t *testing.T) {
	r := example(t)
	l, _ := r.Lot("L-OIL-0420")
	l.Qty = 250
	if _, err := r.PutLot(l); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Lot("L-OIL-0420"); got.Qty != 250 || len(r.Lots) != 4 {
		t.Fatalf("edit did not replace: %+v, %d lots", got, len(r.Lots))
	}
}

func TestUnitCannotChangeOnceUsed(t *testing.T) {
	r := example(t)
	l, _ := r.Lot("L-OIL-0420")
	l.Unit = "kg"
	if _, err := r.PutLot(l); err == nil {
		t.Fatal("changing the unit of a used lot should be refused")
	}
	b, _ := r.Batch("NM-1106")
	b.Unit = "cases"
	if _, err := r.PutBatch(b); err == nil {
		t.Fatal("changing the unit of a dispatched batch should be refused")
	}
}

func TestPutBatchChecksInputs(t *testing.T) {
	r := example(t)
	base := Batch{Code: "NEW", Product: "P", MadeOn: "2026-11-12", Qty: 10, Unit: "kg"}
	cases := map[string][]Input{
		"no inputs":      {},
		"unknown input":  {{Code: "GHOST", Qty: 1}},
		"dispatch input": {{Code: "DC-2201", Qty: 1}},
		"self input":     {{Code: "NEW", Qty: 1}},
		"duplicate":      {{Code: "L-OIL-0420", Qty: 1}, {Code: "l-oil-0420", Qty: 2}},
		"zero qty":       {{Code: "L-OIL-0420", Qty: 0}},
	}
	for name, inputs := range cases {
		b := base
		b.Inputs = inputs
		if _, err := r.PutBatch(b); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	b := base
	b.Inputs = []Input{{Code: "", Qty: 0}, {Code: "mm-1105", Qty: 3}}
	saved, err := r.PutBatch(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Inputs) != 1 || saved.Inputs[0].Code != "MM-1105" {
		t.Fatalf("blank rows dropped and codes canonical: %+v", saved.Inputs)
	}
}

func TestPutBatchRefusesACycle(t *testing.T) {
	r := example(t)
	// NM-1106 is made from MM-1105; MM-1105 must not now be made from NM-1106.
	mm, _ := r.Batch("MM-1105")
	mm.Inputs = append(mm.Inputs, Input{Code: "NM-1106", Qty: 1})
	if _, err := r.PutBatch(mm); err == nil || !strings.Contains(err.Error(), "cannot also go into it") {
		t.Fatalf("got %v", err)
	}
}

func TestPutDispatchChecksLines(t *testing.T) {
	r := example(t)
	base := Dispatch{Code: "DC-X", Customer: "C", Date: "2026-11-12"}
	cases := map[string]func(*Dispatch){
		"no customer": func(d *Dispatch) { d.Customer = ""; d.Lines = []Line{{Batch: "NM-1106", Qty: 1}} },
		"bad date":    func(d *Dispatch) { d.Date = "x"; d.Lines = []Line{{Batch: "NM-1106", Qty: 1}} },
		"no lines":    func(d *Dispatch) {},
		"a lot":       func(d *Dispatch) { d.Lines = []Line{{Batch: "L-OIL-0420", Qty: 1}} },
		"duplicate":   func(d *Dispatch) { d.Lines = []Line{{Batch: "NM-1106", Qty: 1}, {Batch: "NM-1106", Qty: 1}} },
		"negative":    func(d *Dispatch) { d.Lines = []Line{{Batch: "NM-1106", Qty: -1}} },
	}
	for name, mutate := range cases {
		d := base
		mutate(&d)
		if _, err := r.PutDispatch(d); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestRemoveRefusesToCutTheChain(t *testing.T) {
	r := example(t)
	if err := r.Remove("MM-1105"); err == nil || !strings.Contains(err.Error(), "batch NM-1106 uses it") {
		t.Fatalf("got %v", err)
	}
	if err := r.Remove("NM-1108"); err == nil {
		t.Fatal("a dispatched batch should not be removable")
	}
	// Remove from the bottom up and everything goes.
	for _, code := range []string{"DC-2203", "DC-2202", "DC-2201", "BJ-1110", "NM-1108", "NM-1106", "MM-1105", "L-CHILLI-0412"} {
		if err := r.Remove(code); err != nil {
			t.Fatalf("remove %s: %v", code, err)
		}
	}
	if err := r.Remove("MM-1105"); err == nil {
		t.Fatal("removing twice should fail")
	}
}

func TestSettingsValidate(t *testing.T) {
	if err := New().Settings.Validate(); err != nil {
		t.Fatalf("defaults should be valid: %v", err)
	}
	for _, s := range []Settings{{TargetMinutes: 0, TargetPercent: 100, DrillEveryDays: 365},
		{TargetMinutes: 60, TargetPercent: 101, DrillEveryDays: 365},
		{TargetMinutes: 60, TargetPercent: 100, DrillEveryDays: 0}} {
		if s.Validate() == nil {
			t.Errorf("%+v should be refused", s)
		}
	}
}

func TestNormaliseFillsDefaults(t *testing.T) {
	r := &Register{Batches: []Batch{{Code: "B"}}}
	r.Normalise()
	if r.Settings.TargetMinutes != DefaultTargetMinutes || r.Lots == nil || r.Batches[0].Inputs == nil || r.Drills == nil {
		t.Fatalf("got %+v", r)
	}
}
