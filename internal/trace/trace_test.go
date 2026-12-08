package trace

import (
	"reflect"
	"strings"
	"testing"
)

func example(t *testing.T) *Register {
	t.Helper()
	r := New()
	if err := r.LoadExample(); err != nil {
		t.Fatalf("LoadExample: %v", err)
	}
	return r
}

func TestExampleOnlyLoadsIntoAnEmptyRegister(t *testing.T) {
	r := example(t)
	if err := r.LoadExample(); err == nil {
		t.Fatal("loading the example twice should be refused")
	}
}

func TestTraceDownFromASupplierLotReachesEveryCustomer(t *testing.T) {
	r := example(t)
	res, err := r.Trace(" l-chilli-0412 ")
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != "L-CHILLI-0412" || res.Kind != KindLot {
		t.Fatalf("got %s %s", res.Kind, res.Code)
	}
	// Directly into the bhujia, and through the masala mix into both boondi batches.
	if want := []string{"MM-1105", "NM-1106", "NM-1108", "BJ-1110"}; !reflect.DeepEqual(res.Batches, want) {
		t.Fatalf("batches = %v, want %v", res.Batches, want)
	}
	var got []string
	for _, c := range res.Customers {
		got = append(got, c.Dispatch+"/"+c.Batch)
	}
	want := []string{"DC-2201/NM-1106", "DC-2202/NM-1106", "DC-2202/NM-1108", "DC-2203/NM-1108", "DC-2203/BJ-1110"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("customers = %v, want %v", got, want)
	}
	if len(res.Suppliers) != 1 || res.Suppliers[0].SupplierLot != "RC-2611-07" {
		t.Fatalf("a lot traces up only to itself; got %+v", res.Suppliers)
	}
}

func TestTraceDownStopsAtBatchesTheLotNeverReached(t *testing.T) {
	r := example(t)
	res, _ := r.Trace("L-SALT-0415")
	if want := []string{"MM-1105", "NM-1106", "NM-1108"}; !reflect.DeepEqual(res.Batches, want) {
		t.Fatalf("salt reached %v, want %v (the bhujia has no masala mix)", res.Batches, want)
	}
}

func TestTraceUpFromAFinishedBatchReachesEverySupplierLot(t *testing.T) {
	r := example(t)
	res, err := r.Trace("NM-1108")
	if err != nil {
		t.Fatal(err)
	}
	var lots []string
	for _, s := range res.Suppliers {
		lots = append(lots, s.Lot)
	}
	if want := []string{"L-CHILLI-0412", "L-SALT-0415", "L-BESAN-0418", "L-OIL-0420"}; !reflect.DeepEqual(lots, want) {
		t.Fatalf("suppliers = %v, want %v", lots, want)
	}
	// The tree keeps the quantity on each edge, in the source's own unit.
	var mm Node
	for _, c := range res.Up.Children {
		if c.Code == "MM-1105" {
			mm = c
		}
	}
	if mm.Qty != 12 || mm.Unit != "kg" || len(mm.Children) != 2 {
		t.Fatalf("masala mix edge = %+v", mm)
	}
	if len(res.Customers) != 2 {
		t.Fatalf("NM-1108 went to two customers, got %d", len(res.Customers))
	}
}

func TestTraceFromADispatch(t *testing.T) {
	r := example(t)
	res, err := r.Trace("DC-2201")
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != KindDispatch || len(res.Customers) != 1 || res.Customers[0].Customer != "Lakshmi Stores (example)" {
		t.Fatalf("got %+v", res.Customers)
	}
	if len(res.Suppliers) != 4 {
		t.Fatalf("a dispatch of NM-1106 traces up to four supplier lots, got %d", len(res.Suppliers))
	}
	if len(res.Batches) != 0 {
		t.Fatalf("nothing is downstream of a dispatch, got %v", res.Batches)
	}
}

func TestTraceUnknownCode(t *testing.T) {
	if _, err := example(t).Trace("NOPE"); err == nil {
		t.Fatal("tracing an unknown code should fail")
	}
}

func TestTraceSurvivesACycleInAHandEditedFile(t *testing.T) {
	r := example(t)
	// The register refuses this; a hand-edited file might not.
	r.Batches[0].Inputs = append(r.Batches[0].Inputs, Input{Code: "NM-1106", Qty: 1})
	res, err := r.Trace("MM-1105")
	if err != nil {
		t.Fatal(err)
	}
	if !hasCycle(res.Up) || !hasCycle(res.Down) {
		t.Fatal("expected the cycle to be marked in both trees, not to recurse forever")
	}
}

func hasCycle(n Node) bool {
	if n.Cycle {
		return true
	}
	for _, c := range n.Children {
		if hasCycle(c) {
			return true
		}
	}
	return false
}

func TestBalances(t *testing.T) {
	r := example(t)
	got := map[string]Balance{}
	for _, b := range r.Balances() {
		got[b.Code] = b
	}
	cases := map[string][3]int64{ // used in, dispatched, on hand
		"L-CHILLI-0412": {45, 0, 5},
		"L-BESAN-0418":  {440, 0, 60},
		"L-OIL-0420":    {135, 0, 65},
		"MM-1105":       {37, 0, 3},
		"NM-1106":       {0, 900, 300},
		"NM-1108":       {0, 800, 100},
		"BJ-1110":       {0, 400, 200},
	}
	for code, want := range cases {
		b := got[code]
		if [3]int64{b.UsedIn, b.Dispatched, b.OnHand} != want {
			t.Errorf("%s = used %d, dispatched %d, on hand %d; want %v", code, b.UsedIn, b.Dispatched, b.OnHand, want)
		}
		if len(b.Warnings) != 0 {
			t.Errorf("%s: unexpected warnings %v", code, b.Warnings)
		}
	}
}

func TestBalanceWarnsWhenMoreGoesOutThanCameIn(t *testing.T) {
	r := example(t)
	if _, err := r.PutDispatch(Dispatch{Code: "DC-9", Customer: "X", Date: "2026-11-12", Lines: []Line{{Batch: "NM-1108", Qty: 150}}}); err != nil {
		t.Fatal(err)
	}
	for _, b := range r.Balances() {
		if b.Code == "NM-1108" {
			if b.OnHand != -50 || len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0], "50 packs more") {
				t.Fatalf("got %+v", b)
			}
			return
		}
	}
	t.Fatal("NM-1108 missing")
}

func TestBalanceWarnsAboutImpossibleDates(t *testing.T) {
	r := example(t)
	if _, err := r.PutDispatch(Dispatch{Code: "DC-EARLY", Customer: "X", Date: "2026-11-01", Lines: []Line{{Batch: "BJ-1110", Qty: 1}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutBatch(Batch{Code: "B-OLD", Product: "P", MadeOn: "2026-11-01", Qty: 1, Unit: "kg",
		Inputs: []Input{{Code: "L-OIL-0420", Qty: 1}}}); err != nil {
		t.Fatal(err)
	}
	warned := map[string]string{}
	for _, b := range r.Balances() {
		warned[b.Code] = strings.Join(b.Warnings, "; ")
	}
	if !strings.Contains(warned["BJ-1110"], "before it was made") {
		t.Errorf("BJ-1110 warnings: %q", warned["BJ-1110"])
	}
	if !strings.Contains(warned["B-OLD"], "before input L-OIL-0420") {
		t.Errorf("B-OLD warnings: %q", warned["B-OLD"])
	}
}
