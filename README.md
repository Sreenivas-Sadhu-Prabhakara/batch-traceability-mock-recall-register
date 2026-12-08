# Batch Traceability &amp; Mock-Recall Register

A free, single-binary tool that keeps the one-step-back, one-step-forward record a food business needs to recall a batch: the **supplier lots** that came in, the **production batches** they went into, and the **dispatches** those batches went out on. From any code it traces **up** to every supplier lot and **down** to every customer in one click, and it runs a **timed mock-recall drill** that ends in a report an auditor can read.

It is part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source tools for micro and small businesses in India and the Philippines. It runs on your own machine, serves its interface from the binary itself, and stores everything in one local JSON file.

Explainer: <https://sreenivas-sadhu-prabhakara.github.io/batch-traceability-mock-recall-register/>

## What it does

When a supplier rings to say a lot of chilli powder failed an aflatoxin test, two questions decide whether the recall works: *which of our batches did that lot go into*, and *which customers got those batches*. Most small units keep the answer across a receiving book, a production sheet and a pile of delivery challans, and find out during the recall that the links are missing.

Record three things as they happen and the tool does the rest:

- **Supplier lots in** — your lot code, material, supplier, the supplier's own lot number, date received, quantity and unit.
- **Production batches** — batch code, product, date made, quantity made, and every input: a quantity of a supplier lot, or of another batch (a premix, a base, a dough), so multi-stage production traces through.
- **Dispatches out** — invoice, delivery challan or delivery receipt number, customer, contact, date, and the quantity of each batch on it.

Then:

- **Trace any code.** A lot, a batch or a dispatch. Up to every supplier lot behind it, at any depth; down to every batch it went into and every customer who received any of it, with quantities and contacts. Printable.
- **Mass balance.** For every lot and batch: received or made, used in other batches, dispatched, and what should still be on hand. More going out than came in is flagged — a recall would trip over it.
- **Integrity checks.** Codes are unique across the whole register so "trace this code" always means one thing. A batch cannot reference an input that is not on the register, and can never end up — directly or through other batches — as one of its own inputs. A record still used downstream cannot be deleted. A batch made before its inputs arrived, or dispatched before it was made, is warned about.
- **Mock-recall drill.** Pick the lot or batch you are pretending is contaminated and start the clock. The recall scope — every lot and batch downstream and every customer who received any of it, plus what should still be in your own store — is traced and **frozen** at that moment, so later edits cannot change what the drill was measured against. Enter each quantity as you confirm it (held by the customer, returned, or counted in store); every entry is time-stamped and logged. Close the drill and the report is final: elapsed time against your target, and the share of each lot and batch accounted for against your target percentage, pass or fail.
- **Drill due date.** The next drill falls due at the last closed drill plus your interval.

### Worked example

**Data &amp; settings → Load the worked example** loads a small fictional snack unit (every name is made up): four supplier lots, a masala premix made from two of them, three finished batches and three dispatches. Trace the chilli lot `L-CHILLI-0412`:

```
L-CHILLI-0412  Red chilli powder, 50 kg  (Kaveri Spice Traders, supplier lot RC-2611-07)
├─ 30 kg → MM-1105  Masala mix (intermediate)
│          ├─ 25 kg → NM-1106  Khara boondi 200 g  → DC-2201 Lakshmi Stores       500 packs
│          │                                       → DC-2202 Hotel Annapoorna     400 packs
│          └─ 12 kg → NM-1108  Khara boondi 200 g  → DC-2202 Hotel Annapoorna     300 packs
│                                                  → DC-2203 Sharma Distributors  500 packs
└─ 15 kg → BJ-1110  Chilli bhujia 150 g            → DC-2203 Sharma Distributors  400 packs
```

One lot, four batches (one of them only reached through the premix), three customers and five dispatch lines. A drill on that lot also expects 5 kg of chilli, 3 kg of premix, and 300 + 100 + 200 packs to be found in your own store.

## Who it's for

Packaged-food, dairy, spice, snack, bakery and catering units in **India** and the **Philippines** — the businesses without a quality department, where the person who signs the delivery challan also runs the line.

## The named rules it implements

| Rule | Instrument | What the tool does with it |
| --- | --- | --- |
| Food business operators must be able to recall unsafe food and inform the authority | Food Safety and Standards Act, 2006 (India), s. 28 — food recall procedures | Traces any code down to every customer, with contacts, so a recall list exists in one click |
| A written recall plan and the distribution records needed to carry it out | Food Safety and Standards (Food Recall Procedure) Regulations, 2017 (India) | The dispatch records, and a timed drill that rehearses the plan and leaves a report; the drill interval is yours to set — check current rules |
| Traceability and recall as part of the hygiene requirements for licensed food businesses | Food Safety and Standards (Licensing and Registration of Food Businesses) Regulations, 2011, Schedule 4 | The receiving, production and dispatch records themselves |
| Traceability and recall responsibilities of food business operators | Food Safety Act of 2013 (Republic Act No. 10611, Philippines) | Up and down traces across lots, batches and dispatches |
| Recall and distribution records under good manufacturing practice | Philippine FDA current Good Manufacturing Practice for food — check the current administrative order | Same records and drill |
| Product tracing as a tool in food inspection and certification | Codex Alimentarius, *Principles for Traceability / Product Tracing* (CAC/GL 60-2006) | The one-step-back, one-step-forward model |
| Product recall procedures and traceability | Codex Alimentarius, *General Principles of Food Hygiene* (CXC 1-1969) | Same |

**No time limit for a drill is fixed by law in this tool.** The 240-minute target, the 100% accounted-for target and the 365-day interval are this tool's own starting points, labelled so in the interface and editable under **Data &amp; settings**. Use your own recall plan's figures or your certification scheme's.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o batch-traceability-mock-recall-register .
./batch-traceability-mock-recall-register

# or run it straight from the source directory
go run .

# choose a different port or data file
./batch-traceability-mock-recall-register -addr 127.0.0.1:8137 -data ~/trace.json
```

Then open <http://127.0.0.1:8080/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./batch-traceability-mock-recall-register-data.json` | Path to the local data file. |

Run the tests with `go test ./...`.

## Where your data is stored

In the single JSON file named by `-data`: lots, batches, dispatches, drills and settings. The path is printed at start-up and shown in the interface. It is written with owner-only permissions and atomically — to a temporary file, then renamed into place — so an interrupted write cannot corrupt what you had. Back it up by copying that file.

The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no third-party script or font.

Quantities are whole numbers in the unit you record (kg, L, packs, crates). If you need finer resolution, record in a smaller unit (g instead of kg).

## Scope and accuracy

This is a record-keeping and drill aid, not legal advice. It **knows only what you record**: a lot not written down at receiving, or a dispatch not entered, is a gap no trace can cross. It does not:

- notify any authority, customer or supplier, or file anything on your behalf;
- connect to FoSCoS, the Philippine FDA or any other government system;
- convert between units — an input is counted in the unit its lot or batch was recorded in;
- track partial returns through re-work, or stock moving between your own locations;
- decide whether a real incident needs a recall, or what class it is.

In a real recall, follow your written recall plan and the instructions of the Food Safety and Standards Authority of India or the Philippine FDA. Confirm drill frequency and any time targets against the current rules and your certification scheme.

MIT licensed.
