package trace

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func TestDrillOnAFinishedBatchPasses(t *testing.T) {
	r := example(t)
	d, err := r.StartDrill("nm-1108", "Customer complaint: foreign matter", t0)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Items) != 1 {
		t.Fatalf("scope = %d items, want 1", len(d.Items))
	}
	rows := d.Items[0].Rows
	if len(rows) != 3 || rows[0].Dispatch != "DC-2202" || rows[0].Expected != 300 ||
		rows[1].Expected != 500 || rows[2].Dispatch != "" || rows[2].Expected != 100 {
		t.Fatalf("rows = %+v", rows)
	}
	if len(d.Suppliers) != 4 {
		t.Fatalf("upstream suppliers frozen: %d", len(d.Suppliers))
	}

	mustAccount(t, r, d.ID, "NM-1108", "DC-2202", 300, t0.Add(20*time.Minute))
	mustAccount(t, r, d.ID, "NM-1108", "DC-2203", 500, t0.Add(55*time.Minute))
	rep := r.Drills[0].Report(t0.Add(time.Hour))
	if rep.Closed || rep.Passed || !strings.HasPrefix(rep.Verdict, "Running") {
		t.Fatalf("an open drill never passes: %+v", rep)
	}
	if rep.Items[0].PercentBP != 8888 || rep.Items[0].Percent != "88.88%" || rep.Items[0].OpenRows != 1 {
		t.Fatalf("800 of 900 = 88.88%%, got %+v", rep.Items[0])
	}
	mustAccount(t, r, d.ID, "NM-1108", "", 100, t0.Add(70*time.Minute))
	closed, err := r.CloseDrill(d.ID, "all stock quarantined", t0.Add(90*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	rep = closed.Report(t0.Add(48 * time.Hour)) // a closed drill ignores the clock
	if !rep.Passed || rep.Elapsed != "1h 30m 00s" || rep.Items[0].Percent != "100.00%" ||
		rep.Customers != 2 || rep.CustomersContacted != 2 {
		t.Fatalf("got %+v", rep)
	}
	if got := len(closed.Log); got != 6 { // start, scenario, three accounts, close
		t.Fatalf("log has %d entries: %+v", got, closed.Log)
	}
}

func TestDrillOnASupplierLotCountsWhatWentIntoOtherBatches(t *testing.T) {
	r := example(t)
	d, err := r.StartDrill("L-CHILLI-0412", "", t0)
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{}
	for _, it := range d.Items {
		codes = append(codes, it.Code)
	}
	if strings.Join(codes, ",") != "L-CHILLI-0412,MM-1105,NM-1106,NM-1108,BJ-1110" {
		t.Fatalf("scope = %v", codes)
	}
	// Account for nothing: the chilli lot is still 90% "found", because 45
	// of its 50 kg went into batches that are traced in their own right.
	rep := d.Report(t0)
	if rep.Items[0].PercentBP != 9000 || rep.Items[0].Missing != 5 {
		t.Fatalf("chilli = %+v", rep.Items[0])
	}
	if rep.Customers != 3 || rep.CustomersContacted != 0 {
		t.Fatalf("customers %d/%d", rep.CustomersContacted, rep.Customers)
	}
}

func TestDrillFailsOnTimeOrQuantity(t *testing.T) {
	r := example(t)
	r.Settings.TargetMinutes = 60
	d, _ := r.StartDrill("BJ-1110", "", t0)
	mustAccount(t, r, d.ID, "BJ-1110", "DC-2203", 400, t0.Add(10*time.Minute))
	mustAccount(t, r, d.ID, "BJ-1110", "", 199, t0.Add(20*time.Minute)) // one pack short
	closed, _ := r.CloseDrill(d.ID, "", t0.Add(30*time.Minute))
	if rep := closed.Report(t0); rep.Passed || rep.Verdict != "Failed — product unaccounted for" || rep.Items[0].Missing != 1 {
		t.Fatalf("got %+v", rep)
	}

	r.Settings.TargetPercent = 99
	d, _ = r.StartDrill("BJ-1110", "", t0)
	if d.TargetPercent != 99 {
		t.Fatal("a drill takes its targets from the settings when it starts")
	}
	mustAccount(t, r, d.ID, "BJ-1110", "DC-2203", 400, t0.Add(10*time.Minute))
	mustAccount(t, r, d.ID, "BJ-1110", "", 199, t0.Add(20*time.Minute))
	closed, _ = r.CloseDrill(d.ID, "", t0.Add(61*time.Minute))
	if rep := closed.Report(t0); rep.Passed || rep.Verdict != "Failed — over the time target" || rep.WithinTime {
		t.Fatalf("got %+v", rep)
	}
}

func TestDrillFlagsOverCounting(t *testing.T) {
	r := example(t)
	d, _ := r.StartDrill("BJ-1110", "", t0)
	mustAccount(t, r, d.ID, "BJ-1110", "", 999, t0)
	rep := r.Drills[0].Report(t0)
	if !rep.Items[0].OverCount || rep.Items[0].Missing != 0 {
		t.Fatalf("got %+v", rep.Items[0])
	}
}

func TestDrillRules(t *testing.T) {
	r := example(t)
	if _, err := r.StartDrill("DC-2201", "", t0); err == nil {
		t.Error("a drill cannot start from a dispatch")
	}
	if _, err := r.StartDrill("GHOST", "", t0); err == nil {
		t.Error("a drill cannot start from an unknown code")
	}
	d, err := r.StartDrill("NM-1106", "", t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.StartDrill("NM-1108", "", t0); err == nil {
		t.Error("only one drill runs at a time")
	}
	if _, err := r.Account(d.ID, "NM-1106", "DC-2203", 1, "", t0); err == nil {
		t.Error("NM-1106 never went out on DC-2203")
	}
	if _, err := r.Account(d.ID, "NM-1108", "", 1, "", t0); err == nil {
		t.Error("NM-1108 is not in this scope")
	}
	if _, err := r.Account(d.ID, "NM-1106", "", -1, "", t0); err == nil {
		t.Error("negative quantities are refused")
	}
	if _, err := r.Account(99, "NM-1106", "", 1, "", t0); err == nil {
		t.Error("unknown drill")
	}
	// Re-entering a row replaces the figure rather than adding to it.
	mustAccount(t, r, d.ID, "NM-1106", "", 100, t0)
	mustAccount(t, r, d.ID, "NM-1106", "", 300, t0)
	if got := r.Drills[0].Items[0].Rows[2].Accounted; got != 300 {
		t.Errorf("accounted = %d, want 300", got)
	}
	if _, err := r.CloseDrill(d.ID, "", t0.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if r.Drills[0].ClosedAt.Before(r.Drills[0].StartedAt) {
		t.Error("a drill cannot close before it started")
	}
	if _, err := r.CloseDrill(d.ID, "", t0); err == nil {
		t.Error("closing twice should fail")
	}
	if _, err := r.Account(d.ID, "NM-1106", "", 1, "", t0); err == nil {
		t.Error("a closed drill cannot change")
	}
	// The register is free to change; the closed drill's frozen scope is not.
	if err := r.Remove("DC-2201"); err != nil {
		t.Fatal(err)
	}
	if len(r.Drills[0].Items[0].Rows) != 3 {
		t.Error("the drill's scope must not follow later edits")
	}
}

func TestNextDrill(t *testing.T) {
	r := example(t)
	if due := r.NextDrill(t0); !due.Overdue || due.LastClosed != "" {
		t.Fatalf("never drilled = due now, got %+v", due)
	}
	d, _ := r.StartDrill("NM-1106", "", t0)
	if _, err := r.CloseDrill(d.ID, "", t0); err != nil {
		t.Fatal(err)
	}
	r.Settings.DrillEveryDays = 180
	due := r.NextDrill(t0.AddDate(0, 0, 10))
	if due.LastClosed != "2026-12-01" || due.DueOn != "2027-05-30" || due.Overdue {
		t.Fatalf("got %+v", due)
	}
	if !r.NextDrill(t0.AddDate(0, 0, 180)).Overdue {
		t.Fatal("due on the day itself")
	}
}

func mustAccount(t *testing.T, r *Register, id int, item, dispatch string, qty int64, at time.Time) {
	t.Helper()
	if _, err := r.Account(id, item, dispatch, qty, "", at); err != nil {
		t.Fatalf("account %s/%s: %v", item, dispatch, err)
	}
}
