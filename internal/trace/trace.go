package trace

import (
	"fmt"
	"sort"
)

// Balance is the mass balance of one lot or batch: what came in or was made,
// where it went, and what should still be on hand.
type Balance struct {
	Code       string   `json:"code"`
	Kind       string   `json:"kind"`
	Label      string   `json:"label"`
	Party      string   `json:"party"` // supplier, for a lot
	Date       string   `json:"date"`
	Unit       string   `json:"unit"`
	Total      int64    `json:"total"`
	UsedIn     int64    `json:"usedIn"`
	Dispatched int64    `json:"dispatched"`
	OnHand     int64    `json:"onHand"`
	Warnings   []string `json:"warnings"`
}

// usage totals every quantity taken out of each lot or batch.
func (r *Register) usage() (usedIn, dispatched map[string]int64) {
	usedIn, dispatched = map[string]int64{}, map[string]int64{}
	for _, b := range r.Batches {
		for _, in := range b.Inputs {
			usedIn[in.Code] += in.Qty
		}
	}
	for _, d := range r.Dispatches {
		for _, l := range d.Lines {
			dispatched[l.Batch] += l.Qty
		}
	}
	return usedIn, dispatched
}

// Balances lists the mass balance of every lot and batch, lots first, each in
// the order they were recorded. A negative on-hand figure means more has been
// recorded going out than coming in, which a recall would trip over, so it is
// flagged.
func (r *Register) Balances() []Balance {
	usedIn, dispatched := r.usage()
	out := make([]Balance, 0, len(r.Lots)+len(r.Batches))
	for _, l := range r.Lots {
		out = append(out, r.balance(Balance{Code: l.Code, Kind: KindLot, Label: l.Material, Party: l.Supplier,
			Date: l.ReceivedOn, Unit: l.Unit, Total: l.Qty}, usedIn, dispatched))
	}
	for _, b := range r.Batches {
		bal := r.balance(Balance{Code: b.Code, Kind: KindBatch, Label: b.Product, Date: b.MadeOn,
			Unit: b.Unit, Total: b.Qty}, usedIn, dispatched)
		bal.Warnings = append(bal.Warnings, r.dateWarnings(b)...)
		out = append(out, bal)
	}
	return out
}

func (r *Register) balance(b Balance, usedIn, dispatched map[string]int64) Balance {
	b.UsedIn, b.Dispatched = usedIn[b.Code], dispatched[b.Code]
	b.OnHand = b.Total - b.UsedIn - b.Dispatched
	b.Warnings = []string{}
	if b.OnHand < 0 {
		b.Warnings = append(b.Warnings, fmt.Sprintf("%d %s more recorded going out than %s — check the quantities",
			-b.OnHand, b.Unit, map[string]string{KindLot: "received", KindBatch: "made"}[b.Kind]))
	}
	return b
}

// dateWarnings flags a batch made before one of its inputs arrived or was
// made, or dispatched before it was made: usually a typo, sometimes a sign the
// wrong lot was written down.
func (r *Register) dateWarnings(b Batch) []string {
	var out []string
	for _, in := range b.Inputs {
		when := ""
		if l, ok := r.Lot(in.Code); ok {
			when = l.ReceivedOn
		} else if src, ok := r.Batch(in.Code); ok {
			when = src.MadeOn
		}
		if when != "" && b.MadeOn < when { // YYYY-MM-DD sorts as text
			out = append(out, fmt.Sprintf("made on %s, before input %s was available on %s", b.MadeOn, in.Code, when))
		}
	}
	for _, d := range r.Dispatches {
		for _, l := range d.Lines {
			if l.Batch == b.Code && d.Date < b.MadeOn {
				out = append(out, fmt.Sprintf("dispatched on %s (%s), before it was made", d.Date, d.Code))
			}
		}
	}
	return out
}

// Node is one step in a trace tree. Qty is the quantity that moved along the
// edge from the parent to this node, in Unit.
type Node struct {
	Code     string `json:"code"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Party    string `json:"party,omitempty"` // supplier for a lot, customer for a dispatch
	Ref      string `json:"ref,omitempty"`   // supplier's own lot number, or customer contact
	Date     string `json:"date"`
	Qty      int64  `json:"qty"`
	Unit     string `json:"unit"`
	Cycle    bool   `json:"cycle,omitempty"`
	Children []Node `json:"children"`
}

func (r *Register) node(code string) Node {
	n := Node{Code: code, Children: []Node{}}
	if l, ok := r.Lot(code); ok {
		n.Kind, n.Label, n.Party, n.Ref, n.Date, n.Unit, n.Qty = KindLot, l.Material, l.Supplier, l.SupplierLot, l.ReceivedOn, l.Unit, l.Qty
	} else if b, ok := r.Batch(code); ok {
		n.Kind, n.Label, n.Date, n.Unit, n.Qty = KindBatch, b.Product, b.MadeOn, b.Unit, b.Qty
	} else if d, ok := r.Dispatch(code); ok {
		n.Kind, n.Label, n.Party, n.Ref, n.Date = KindDispatch, "Dispatch to "+d.Customer, d.Customer, d.Contact, d.Date
	}
	return n
}

// up builds the tree of everything that went into code. onPath guards against
// a cycle in a hand-edited data file; the register itself never allows one.
func (r *Register) up(code string, onPath map[string]bool) Node {
	n := r.node(code)
	if onPath[code] {
		n.Cycle = true
		return n
	}
	onPath[code] = true
	defer delete(onPath, code)
	if b, ok := r.Batch(code); ok {
		for _, in := range b.Inputs {
			child := r.up(in.Code, onPath)
			child.Qty, child.Unit = in.Qty, r.unitOf(in.Code)
			n.Children = append(n.Children, child)
		}
	}
	if d, ok := r.Dispatch(code); ok {
		for _, l := range d.Lines {
			child := r.up(l.Batch, onPath)
			child.Qty, child.Unit = l.Qty, r.unitOf(l.Batch)
			n.Children = append(n.Children, child)
		}
	}
	return n
}

// down builds the tree of everywhere code went.
func (r *Register) down(code string, onPath map[string]bool) Node {
	n := r.node(code)
	if onPath[code] {
		n.Cycle = true
		return n
	}
	onPath[code] = true
	defer delete(onPath, code)
	for _, b := range r.Batches {
		for _, in := range b.Inputs {
			if in.Code == code {
				child := r.down(b.Code, onPath)
				child.Qty, child.Unit = in.Qty, n.Unit
				n.Children = append(n.Children, child)
			}
		}
	}
	for _, d := range r.Dispatches {
		for _, l := range d.Lines {
			if l.Batch == code {
				child := r.node(d.Code)
				child.Qty, child.Unit = l.Qty, n.Unit
				n.Children = append(n.Children, child)
			}
		}
	}
	return n
}

// SupplierLine is one supplier lot found by tracing up.
type SupplierLine struct {
	Lot         string `json:"lot"`
	Material    string `json:"material"`
	Supplier    string `json:"supplier"`
	SupplierLot string `json:"supplierLot"`
	ReceivedOn  string `json:"receivedOn"`
}

// CustomerLine is one dispatch line found by tracing down.
type CustomerLine struct {
	Dispatch string `json:"dispatch"`
	Customer string `json:"customer"`
	Contact  string `json:"contact"`
	Date     string `json:"date"`
	Batch    string `json:"batch"`
	Product  string `json:"product"`
	Qty      int64  `json:"qty"`
	Unit     string `json:"unit"`
}

// Result is a full trace of one code, both ways.
type Result struct {
	Code      string         `json:"code"`
	Kind      string         `json:"kind"`
	Up        Node           `json:"up"`
	Down      Node           `json:"down"`
	Suppliers []SupplierLine `json:"suppliers"`
	Batches   []string       `json:"batches"`   // every batch downstream, the code itself included if it is one
	Customers []CustomerLine `json:"customers"` // every dispatch line of those batches
}

// Trace follows a lot, batch or dispatch code one step back and one step
// forward, repeatedly, until it runs out: up to every supplier lot, down to
// every customer.
func (r *Register) Trace(code string) (Result, error) {
	code = Canon(code)
	kind := r.KindOf(code)
	if kind == "" {
		return Result{}, fmt.Errorf("%s is not on the register", code)
	}
	res := Result{Code: code, Kind: kind, Suppliers: []SupplierLine{}, Batches: []string{}, Customers: []CustomerLine{}}
	res.Up = r.up(code, map[string]bool{})
	res.Down = r.down(code, map[string]bool{})

	for _, lotCode := range r.upstreamLots(code) {
		l, _ := r.Lot(lotCode)
		res.Suppliers = append(res.Suppliers, SupplierLine{Lot: l.Code, Material: l.Material, Supplier: l.Supplier,
			SupplierLot: l.SupplierLot, ReceivedOn: l.ReceivedOn})
	}

	if kind == KindDispatch {
		// A dispatch is the end of the chain going down; the customer
		// affected is the one on it.
		d, _ := r.Dispatch(code)
		for _, l := range d.Lines {
			res.Customers = append(res.Customers, r.customerLine(d, l))
		}
		return res, nil
	}
	res.Batches = r.downstreamBatches(code)
	for _, batch := range res.Batches {
		for _, d := range r.Dispatches {
			for _, l := range d.Lines {
				if l.Batch == batch {
					res.Customers = append(res.Customers, r.customerLine(d, l))
				}
			}
		}
	}
	sort.SliceStable(res.Customers, func(i, j int) bool {
		if res.Customers[i].Date != res.Customers[j].Date {
			return res.Customers[i].Date < res.Customers[j].Date
		}
		return res.Customers[i].Dispatch < res.Customers[j].Dispatch
	})
	return res, nil
}

func (r *Register) customerLine(d Dispatch, l Line) CustomerLine {
	b, _ := r.Batch(l.Batch)
	return CustomerLine{Dispatch: d.Code, Customer: d.Customer, Contact: d.Contact, Date: d.Date,
		Batch: l.Batch, Product: b.Product, Qty: l.Qty, Unit: b.Unit}
}

// upstreamLots is every supplier lot that went into code at any depth, in the
// order the register holds them.
func (r *Register) upstreamLots(code string) []string {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(c string) {
		if seen[c] {
			return
		}
		seen[c] = true
		if b, ok := r.Batch(c); ok {
			for _, in := range b.Inputs {
				walk(in.Code)
			}
		}
		if d, ok := r.Dispatch(c); ok {
			for _, l := range d.Lines {
				walk(l.Batch)
			}
		}
	}
	walk(code)
	out := []string{}
	for _, l := range r.Lots {
		if seen[l.Code] {
			out = append(out, l.Code)
		}
	}
	return out
}

// downstreamBatches is every batch that code went into at any depth, plus code
// itself if it is a batch, in the order the register holds them.
func (r *Register) downstreamBatches(code string) []string {
	seen := map[string]bool{code: true}
	queue := []string{code}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, b := range r.Batches {
			if seen[b.Code] {
				continue
			}
			for _, in := range b.Inputs {
				if in.Code == c {
					seen[b.Code] = true
					queue = append(queue, b.Code)
					break
				}
			}
		}
	}
	out := []string{}
	for _, b := range r.Batches {
		if seen[b.Code] {
			out = append(out, b.Code)
		}
	}
	return out
}
