package trace

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Drill is one timed mock recall. When it starts, the recall scope — every
// lot and batch downstream of the target and every customer who received any
// of it — is traced and frozen, so later edits to the register cannot change
// what the drill was measured against. Each quantity accounted for is stamped
// with the time it was entered, and every action goes into the log.
type Drill struct {
	ID            int            `json:"id"`
	Target        string         `json:"target"`
	Scenario      string         `json:"scenario"`
	StartedAt     time.Time      `json:"startedAt"`
	ClosedAt      *time.Time     `json:"closedAt,omitempty"`
	TargetMinutes int            `json:"targetMinutes"`
	TargetPercent int            `json:"targetPercent"`
	Suppliers     []SupplierLine `json:"suppliers"`
	Items         []ScopeItem    `json:"items"`
	Log           []LogEntry     `json:"log"`
}

// ScopeItem is one lot or batch inside the recall scope. Of its Total, UsedIn
// went into other batches that are themselves in the scope and traced there;
// the rest has to be found at a customer or in the business's own stock.
type ScopeItem struct {
	Code   string `json:"code"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Unit   string `json:"unit"`
	Total  int64  `json:"total"`
	UsedIn int64  `json:"usedIn"`
	Rows   []Row  `json:"rows"`
}

// Row is one place a scope item should be found. Dispatch is empty for the
// business's own stock.
type Row struct {
	Dispatch    string     `json:"dispatch"`
	Customer    string     `json:"customer"`
	Contact     string     `json:"contact"`
	Date        string     `json:"date"`
	Expected    int64      `json:"expected"`
	Accounted   int64      `json:"accounted"`
	AccountedAt *time.Time `json:"accountedAt,omitempty"`
	Note        string     `json:"note,omitempty"`
}

// LogEntry is one line of the drill's audit trail.
type LogEntry struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// OpenDrill is the drill still running, if there is one.
func (r *Register) OpenDrill() (*Drill, bool) {
	for i := range r.Drills {
		if r.Drills[i].ClosedAt == nil {
			return &r.Drills[i], true
		}
	}
	return nil, false
}

func (r *Register) drill(id int) (*Drill, error) {
	for i := range r.Drills {
		if r.Drills[i].ID == id {
			return &r.Drills[i], nil
		}
	}
	return nil, fmt.Errorf("there is no drill %d", id)
}

// StartDrill opens a mock recall on a supplier lot or a production batch. Only
// one drill runs at a time, so the clock on it means something.
func (r *Register) StartDrill(target, scenario string, now time.Time) (Drill, error) {
	target = Canon(target)
	switch r.KindOf(target) {
	case KindLot, KindBatch:
	case KindDispatch:
		return Drill{}, errors.New("start a drill from the lot or batch under suspicion, not from a dispatch")
	default:
		return Drill{}, fmt.Errorf("%s is not on the register", target)
	}
	if open, ok := r.OpenDrill(); ok {
		return Drill{}, fmt.Errorf("drill %d on %s is still running — close it first", open.ID, open.Target)
	}
	res, err := r.Trace(target)
	if err != nil {
		return Drill{}, err
	}
	now = now.UTC().Truncate(time.Second)
	d := Drill{
		ID: r.nextDrillID(), Target: target, Scenario: strings.TrimSpace(scenario), StartedAt: now,
		TargetMinutes: r.Settings.TargetMinutes, TargetPercent: r.Settings.TargetPercent,
		Suppliers: res.Suppliers, Items: []ScopeItem{}, Log: []LogEntry{},
	}
	usedIn, _ := r.usage()
	scope := res.Batches
	if r.KindOf(target) == KindLot {
		scope = append([]string{target}, scope...)
	}
	for _, code := range scope {
		item := ScopeItem{Code: code, Kind: r.KindOf(code), Unit: r.unitOf(code), UsedIn: usedIn[code], Rows: []Row{}}
		if l, ok := r.Lot(code); ok {
			item.Label, item.Total = l.Material, l.Qty
		} else if b, ok := r.Batch(code); ok {
			item.Label, item.Total = b.Product, b.Qty
		}
		var out int64
		for _, c := range res.Customers {
			if c.Batch == code {
				item.Rows = append(item.Rows, Row{Dispatch: c.Dispatch, Customer: c.Customer, Contact: c.Contact, Date: c.Date, Expected: c.Qty})
				out += c.Qty
			}
		}
		stock := item.Total - item.UsedIn - out
		if stock < 0 {
			stock = 0 // the balance already warns; a drill cannot expect a negative amount on the shelf
		}
		item.Rows = append(item.Rows, Row{Customer: "Own stock / store", Expected: stock})
		d.Items = append(d.Items, item)
	}
	d.Log = append(d.Log, LogEntry{At: now, Text: fmt.Sprintf("Drill started on %s %s; scope %d lot/batch record(s), %d customer line(s), %d supplier lot(s) upstream",
		r.KindOf(target), target, len(d.Items), len(res.Customers), len(res.Suppliers))})
	if d.Scenario != "" {
		d.Log = append(d.Log, LogEntry{At: now, Text: "Scenario: " + d.Scenario})
	}
	r.Drills = append(r.Drills, d)
	return d, nil
}

func (r *Register) nextDrillID() int {
	max := 0
	for _, d := range r.Drills {
		if d.ID > max {
			max = d.ID
		}
	}
	return max + 1
}

// Account records how much of a scope item has been found at one row —
// confirmed held by the customer, returned, or counted in the store. It sets
// the figure rather than adding to it, so a correction is simply re-entered.
func (r *Register) Account(id int, item, dispatch string, qty int64, note string, now time.Time) (Drill, error) {
	d, err := r.drill(id)
	if err != nil {
		return Drill{}, err
	}
	if d.ClosedAt != nil {
		return Drill{}, fmt.Errorf("drill %d is closed — its report is final", id)
	}
	if qty < 0 {
		return Drill{}, errors.New("a quantity accounted for cannot be negative")
	}
	item, dispatch = Canon(item), Canon(dispatch)
	now = now.UTC().Truncate(time.Second)
	for i := range d.Items {
		if d.Items[i].Code != item {
			continue
		}
		for j := range d.Items[i].Rows {
			row := &d.Items[i].Rows[j]
			if row.Dispatch != dispatch {
				continue
			}
			row.Accounted, row.AccountedAt, row.Note = qty, &now, strings.TrimSpace(note)
			where := "own stock"
			if dispatch != "" {
				where = row.Customer + " (" + dispatch + ")"
			}
			text := fmt.Sprintf("%s: %d of %d %s accounted for at %s", item, qty, row.Expected, d.Items[i].Unit, where)
			if row.Note != "" {
				text += " — " + row.Note
			}
			d.Log = append(d.Log, LogEntry{At: now, Text: text})
			return *d, nil
		}
		return Drill{}, fmt.Errorf("%s did not go out on %s", item, dispatch)
	}
	return Drill{}, fmt.Errorf("%s is not in the scope of drill %d", item, id)
}

// CloseDrill stops the clock. After this the drill cannot change.
func (r *Register) CloseDrill(id int, note string, now time.Time) (Drill, error) {
	d, err := r.drill(id)
	if err != nil {
		return Drill{}, err
	}
	if d.ClosedAt != nil {
		return Drill{}, fmt.Errorf("drill %d is already closed", id)
	}
	now = now.UTC().Truncate(time.Second)
	if now.Before(d.StartedAt) {
		now = d.StartedAt
	}
	d.ClosedAt = &now
	text := "Drill closed"
	if note = strings.TrimSpace(note); note != "" {
		text += " — " + note
	}
	d.Log = append(d.Log, LogEntry{At: now, Text: text})
	return *d, nil
}

// ItemResult is one scope item's mass balance at the end of a drill.
type ItemResult struct {
	Code      string `json:"code"`
	Label     string `json:"label"`
	Unit      string `json:"unit"`
	Total     int64  `json:"total"`
	UsedIn    int64  `json:"usedIn"`
	Accounted int64  `json:"accounted"`
	Missing   int64  `json:"missing"`
	PercentBP int64  `json:"percentBp"` // basis points, 10000 = 100 %
	Percent   string `json:"percent"`
	MeetsMark bool   `json:"meetsMark"`
	OverCount bool   `json:"overCount"`
	OpenRows  int    `json:"openRows"`
}

// Report is what a drill proves: how long it took and how much of the scope
// was found.
type Report struct {
	ID                 int          `json:"id"`
	Target             string       `json:"target"`
	Closed             bool         `json:"closed"`
	ElapsedSeconds     int64        `json:"elapsedSeconds"`
	Elapsed            string       `json:"elapsed"`
	TargetMinutes      int          `json:"targetMinutes"`
	TargetPercent      int          `json:"targetPercent"`
	WithinTime         bool         `json:"withinTime"`
	Items              []ItemResult `json:"items"`
	Customers          int          `json:"customers"`
	CustomersContacted int          `json:"customersContacted"`
	Passed             bool         `json:"passed"`
	Verdict            string       `json:"verdict"`
}

// Report works out a drill's result. A running drill is measured against now;
// a closed one against the moment it was closed.
func (d Drill) Report(now time.Time) Report {
	end := now.UTC()
	if d.ClosedAt != nil {
		end = *d.ClosedAt
	}
	elapsed := end.Sub(d.StartedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	rep := Report{
		ID: d.ID, Target: d.Target, Closed: d.ClosedAt != nil,
		ElapsedSeconds: int64(elapsed / time.Second), Elapsed: formatDuration(elapsed),
		TargetMinutes: d.TargetMinutes, TargetPercent: d.TargetPercent,
		WithinTime: elapsed <= time.Duration(d.TargetMinutes)*time.Minute,
		Items:      []ItemResult{},
	}
	customers, contacted := map[string]bool{}, map[string]bool{}
	allMeet := true
	for _, it := range d.Items {
		res := ItemResult{Code: it.Code, Label: it.Label, Unit: it.Unit, Total: it.Total, UsedIn: it.UsedIn}
		for _, row := range it.Rows {
			res.Accounted += row.Accounted
			if row.AccountedAt == nil {
				res.OpenRows++
			}
			if row.Dispatch != "" {
				customers[row.Customer] = true
				if row.AccountedAt != nil {
					contacted[row.Customer] = true
				}
			}
		}
		found := res.UsedIn + res.Accounted
		res.Missing = it.Total - found
		if res.Missing < 0 {
			res.Missing, res.OverCount = 0, true
		}
		res.PercentBP = percentBP(found, it.Total)
		res.Percent = formatBP(res.PercentBP)
		res.MeetsMark = res.PercentBP >= int64(d.TargetPercent)*100
		allMeet = allMeet && res.MeetsMark
		rep.Items = append(rep.Items, res)
	}
	rep.Customers, rep.CustomersContacted = len(customers), countTrue(customers, contacted)
	rep.Passed = rep.Closed && rep.WithinTime && allMeet
	switch {
	case !rep.Closed:
		rep.Verdict = "Running — the clock is still on"
	case rep.Passed:
		rep.Verdict = fmt.Sprintf("Passed — every lot and batch at least %d%% accounted for within %d minutes", d.TargetPercent, d.TargetMinutes)
	case !allMeet && !rep.WithinTime:
		rep.Verdict = "Failed — product unaccounted for, and over the time target"
	case !allMeet:
		rep.Verdict = "Failed — product unaccounted for"
	default:
		rep.Verdict = "Failed — over the time target"
	}
	return rep
}

// percentBP is found/total in basis points, rounded down, in integers only.
func percentBP(found, total int64) int64 {
	if total <= 0 {
		return 0
	}
	return found * 10000 / total
}

func formatBP(bp int64) string { return fmt.Sprintf("%d.%02d%%", bp/100, bp%100) }

func formatDuration(d time.Duration) string {
	s := int64(d / time.Second)
	return fmt.Sprintf("%dh %02dm %02ds", s/3600, s/60%60, s%60)
}

func countTrue(all, hit map[string]bool) int {
	n := 0
	for k := range all {
		if hit[k] {
			n++
		}
	}
	return n
}

// DrillDue says when the next drill falls due: the last closed drill plus the
// interval in Settings. With no drill ever closed, one is due now.
type DrillDue struct {
	LastClosed string `json:"lastClosed"`
	DueOn      string `json:"dueOn"`
	Overdue    bool   `json:"overdue"`
}

// NextDrill works out the drill-due date as of today.
func (r *Register) NextDrill(today time.Time) DrillDue {
	var last time.Time
	for _, d := range r.Drills {
		if d.ClosedAt != nil && d.ClosedAt.After(last) {
			last = *d.ClosedAt
		}
	}
	day := today.UTC().Format(time.DateOnly)
	if last.IsZero() {
		return DrillDue{DueOn: day, Overdue: true}
	}
	due := last.AddDate(0, 0, r.Settings.DrillEveryDays).Format(time.DateOnly)
	return DrillDue{LastClosed: last.Format(time.DateOnly), DueOn: due, Overdue: due <= day}
}
