package trace

import "errors"

// LoadExample fills an empty register with a small, fictional snack unit: four
// supplier lots, a masala mix made from two of them, three finished batches
// and three dispatches. It is the worked example in the README and on the
// explainer page. Every name in it is made up.
func (r *Register) LoadExample() error {
	if !r.Empty() {
		return errors.New("the example only loads into an empty register, so it can never mix with real records")
	}
	lots := []Lot{
		{Code: "L-CHILLI-0412", Material: "Red chilli powder", Supplier: "Kaveri Spice Traders (example)", SupplierLot: "RC-2611-07", ReceivedOn: "2026-11-03", Qty: 50, Unit: "kg"},
		{Code: "L-SALT-0415", Material: "Iodised salt", Supplier: "Coastal Salt Co. (example)", SupplierLot: "S-88213", ReceivedOn: "2026-11-03", Qty: 100, Unit: "kg"},
		{Code: "L-BESAN-0418", Material: "Gram flour (besan)", Supplier: "Deccan Mills (example)", SupplierLot: "GF/26/1102", ReceivedOn: "2026-11-04", Qty: 500, Unit: "kg"},
		{Code: "L-OIL-0420", Material: "Groundnut oil", Supplier: "Tungabhadra Oils (example)", SupplierLot: "GO-4471", ReceivedOn: "2026-11-04", Qty: 200, Unit: "L"},
	}
	batches := []Batch{
		{Code: "MM-1105", Product: "Masala mix (intermediate)", MadeOn: "2026-11-05", Qty: 40, Unit: "kg",
			Inputs: []Input{{Code: "L-CHILLI-0412", Qty: 30}, {Code: "L-SALT-0415", Qty: 10}}},
		{Code: "NM-1106", Product: "Khara boondi 200 g pack", MadeOn: "2026-11-06", BestBefore: "2027-02-06", Qty: 1200, Unit: "packs",
			Inputs: []Input{{Code: "L-BESAN-0418", Qty: 200}, {Code: "L-OIL-0420", Qty: 60}, {Code: "MM-1105", Qty: 25}}},
		{Code: "NM-1108", Product: "Khara boondi 200 g pack", MadeOn: "2026-11-08", BestBefore: "2027-02-08", Qty: 900, Unit: "packs",
			Inputs: []Input{{Code: "L-BESAN-0418", Qty: 150}, {Code: "L-OIL-0420", Qty: 45}, {Code: "MM-1105", Qty: 12}}},
		{Code: "BJ-1110", Product: "Chilli bhujia 150 g pack", MadeOn: "2026-11-10", BestBefore: "2027-02-10", Qty: 600, Unit: "packs",
			Inputs: []Input{{Code: "L-BESAN-0418", Qty: 90}, {Code: "L-OIL-0420", Qty: 30}, {Code: "L-CHILLI-0412", Qty: 15}}},
	}
	dispatches := []Dispatch{
		{Code: "DC-2201", Customer: "Lakshmi Stores (example)", Contact: "+91 98450 00001", Date: "2026-11-07",
			Lines: []Line{{Batch: "NM-1106", Qty: 500}}},
		{Code: "DC-2202", Customer: "Hotel Annapoorna (example)", Contact: "+91 98450 00002", Date: "2026-11-09",
			Lines: []Line{{Batch: "NM-1106", Qty: 400}, {Batch: "NM-1108", Qty: 300}}},
		{Code: "DC-2203", Customer: "Sharma Distributors (example)", Contact: "+91 98450 00003", Date: "2026-11-11",
			Lines: []Line{{Batch: "NM-1108", Qty: 500}, {Batch: "BJ-1110", Qty: 400}}},
	}
	for _, l := range lots {
		if _, err := r.PutLot(l); err != nil {
			return err
		}
	}
	for _, b := range batches {
		if _, err := r.PutBatch(b); err != nil {
			return err
		}
	}
	for _, d := range dispatches {
		if _, err := r.PutDispatch(d); err != nil {
			return err
		}
	}
	return nil
}
