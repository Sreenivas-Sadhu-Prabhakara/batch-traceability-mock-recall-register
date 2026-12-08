/* Batch Traceability & Mock-Recall Register — the local interface.
 *
 * Every rule lives in the Go package behind /api: tracing, the mass balance,
 * the drill scope and its pass/fail. This file draws the answers and works
 * nothing out for itself, so there is no second copy to drift.
 *
 * Everything is built with createElement and textContent, never innerHTML: a
 * customer name or a note is whatever was typed, and it goes into the page as
 * text, never as markup. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function append(parent) {
    for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]);
    return parent;
  }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function button(text, className, onClick) {
    var b = el("button", className || "", text);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }

  function row(cells, className) {
    var tr = el("tr", className);
    cells.forEach(function (c) {
      var td = el("td", c && c.cls);
      if (c && c.node) td.appendChild(c.node);
      else if (c && c.nodes) c.nodes.forEach(function (n) { if (n) td.appendChild(n); });
      else td.textContent = c && c.text !== undefined ? String(c.text) : (c === null || c === undefined ? "" : String(c));
      tr.appendChild(td);
    });
    return tr;
  }

  function head(table, labels) {
    var thead = el("thead"), tr = el("tr");
    labels.forEach(function (l) {
      var th = el("th", l.cls, l.text !== undefined ? l.text : l);
      tr.appendChild(th);
    });
    thead.appendChild(tr);
    table.appendChild(thead);
  }

  function num(n, unit) { return String(n) + (unit ? " " + unit : ""); }
  function time(iso) {
    if (!iso) return "";
    var d = new Date(iso);
    return d.toLocaleString(undefined, { year: "numeric", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit" });
  }
  function clockText(seconds) {
    var s = Math.max(0, Math.floor(seconds));
    var h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, r = s % 60;
    return h + ":" + (m < 10 ? "0" : "") + m + ":" + (r < 10 ? "0" : "") + r;
  }

  /* ---------- state ---------- */

  var state = null;
  var balances = {};
  var ticker = null;

  function load() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      balances = {};
      s.balances.forEach(function (b) { balances[b.code] = b; });
      render();
    }).catch(fail);
  }

  function render() {
    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;
    byId("example-box").hidden = !(state.lots.length === 0 && state.batches.length === 0 && state.dispatches.length === 0 && state.drills.length === 0);
    renderDatalists();
    renderDash();
    renderLots();
    renderBatches();
    renderDispatches();
    renderDrill();
    renderSettings();
  }

  function fillList(id, items) {
    var list = byId(id);
    clear(list);
    items.forEach(function (it) {
      var o = el("option");
      o.value = it.code;
      o.textContent = it.label;
      list.appendChild(o);
    });
  }

  function renderDatalists() {
    var lots = state.lots.map(function (l) { return { code: l.code, label: "Lot · " + l.material + " · " + l.supplier }; });
    var batches = state.batches.map(function (b) { return { code: b.code, label: "Batch · " + b.product + " · " + b.madeOn }; });
    var dispatches = state.dispatches.map(function (d) { return { code: d.code, label: "Dispatch · " + d.customer + " · " + d.date }; });
    fillList("codes-all", lots.concat(batches, dispatches));
    fillList("codes-inputs", lots.concat(batches));
    fillList("codes-batches", batches);
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); flash(""); }); });

  /* ---------- dashboard under the trace box ---------- */

  function count(n, label, cls) {
    var c = el("div", "c" + (cls ? " " + cls : ""));
    append(c, el("div", "n", n), el("div", "l", label));
    return c;
  }

  function renderDash() {
    var box = byId("dash");
    clear(box);
    var warnings = state.balances.filter(function (b) { return b.warnings.length > 0; });
    var counts = el("div", "counts");
    append(counts,
      count(state.lots.length, "supplier lots"),
      count(state.batches.length, "production batches"),
      count(state.dispatches.length, "dispatches"),
      count(warnings.length, "records to check", warnings.length ? "bad" : "good"));
    box.appendChild(counts);
    if (state.lots.length === 0) {
      box.appendChild(el("p", "empty", "Nothing recorded yet. Start with the lots you receive, or load the worked example under Data & settings."));
    }
    if (warnings.length) {
      var h = el("h3", "sub", "Mass balance and date checks");
      var ul = el("ul");
      warnings.forEach(function (b) {
        b.warnings.forEach(function (w) { ul.appendChild(el("li", "", b.code + ": " + w)); });
      });
      append(box, h, ul);
    }
  }

  /* ---------- trace ---------- */

  byId("trace-form").addEventListener("submit", function (e) {
    e.preventDefault();
    runTrace(byId("trace-code").value);
  });

  function runTrace(code) {
    byId("trace-code").value = code;
    show("trace");
    return api("GET", "/api/trace?code=" + encodeURIComponent(code)).then(function (res) {
      flash("");
      renderTrace(res);
    }).catch(function (err) { clear(byId("trace-out")); fail(err); });
  }

  function treeNode(n, isRoot) {
    var li = el("li");
    append(li, el("span", "k " + n.kind, n.kind), el("span", "code", n.code), document.createTextNode(" " + n.label));
    if (n.party && n.kind === "lot") li.appendChild(el("span", "qty", " · " + n.party + (n.ref ? " lot " + n.ref : "")));
    if (n.kind === "dispatch" && n.ref) li.appendChild(el("span", "qty", " · " + n.ref));
    if (n.date) li.appendChild(el("span", "qty", " · " + n.date));
    if (!isRoot && n.qty) li.appendChild(el("span", "qty", " · " + num(n.qty, n.unit)));
    if (n.cycle) li.appendChild(el("span", "cyc", " · loop in the data file — check this record"));
    if (n.children && n.children.length) {
      var ul = el("ul");
      n.children.forEach(function (c) { ul.appendChild(treeNode(c, false)); });
      li.appendChild(ul);
    }
    return li;
  }

  function tree(title, root) {
    var box = el("div", "tree");
    box.appendChild(el("h4", "", title));
    var ul = el("ul");
    ul.appendChild(treeNode(root, true));
    box.appendChild(ul);
    return box;
  }

  function renderTrace(res) {
    var out = byId("trace-out");
    clear(out);
    var customers = {};
    res.customers.forEach(function (c) { customers[c.customer] = true; });
    var counts = el("div", "counts");
    append(counts,
      count(res.suppliers.length, "supplier lots up"),
      count(res.batches.length, "batches down"),
      count(Object.keys(customers).length, "customers down", Object.keys(customers).length ? "bad" : ""));
    out.appendChild(counts);

    out.appendChild(el("h3", "sub", "One step back — supplier lots"));
    if (res.suppliers.length === 0) out.appendChild(el("p", "empty", "No supplier lot found upstream."));
    else {
      var t = el("table", "breakdown board");
      head(t, ["Lot", "Material", "Supplier", "Supplier's lot no.", "Received"]);
      var tb = el("tbody");
      res.suppliers.forEach(function (s) {
        tb.appendChild(row([{ text: s.lot, cls: "mono" }, s.material, s.supplier, { text: s.supplierLot, cls: "mono" }, s.receivedOn]));
      });
      t.appendChild(tb);
      out.appendChild(append(el("div", "tablewrap"), t));
    }

    out.appendChild(el("h3", "sub", "One step forward — who received it"));
    if (res.customers.length === 0) out.appendChild(el("p", "empty", "Nothing downstream has been dispatched — all of it should still be on your premises."));
    else {
      var t2 = el("table", "breakdown board");
      head(t2, ["Dispatch", "Date", "Customer", "Contact", "Batch", { text: "Quantity", cls: "num" }]);
      var tb2 = el("tbody");
      res.customers.forEach(function (c) {
        tb2.appendChild(row([{ text: c.dispatch, cls: "mono" }, c.date, c.customer, c.contact,
          { nodes: [el("span", "mono", c.batch), el("span", "sub2", c.product)] }, { text: num(c.qty, c.unit), cls: "num" }]));
      });
      t2.appendChild(tb2);
      out.appendChild(append(el("div", "tablewrap"), t2));
    }

    out.appendChild(el("h3", "sub", "The full chain"));
    out.appendChild(append(el("div", "trees"), tree("Up — what went into " + res.code, res.up), tree("Down — where " + res.code + " went", res.down)));

    var btns = el("div", "btnrow");
    if (res.kind !== "dispatch") {
      btns.appendChild(button("Start a mock recall on " + res.code, "btn primary", function () {
        byId("drill-target").value = res.code;
        show("drill");
        byId("drill-scenario").focus();
      }));
    }
    btns.appendChild(button("Print this trace", "btn ghost", function () { window.print(); }));
    out.appendChild(btns);
  }

  /* ---------- line editors ---------- */

  function lineRow(container, listId, code, qty) {
    var r = el("div", "linerow");
    var c = el("input");
    c.type = "text"; c.setAttribute("list", listId); c.placeholder = "code"; c.value = code || "";
    c.setAttribute("aria-label", "Code"); c.spellcheck = false; c.autocomplete = "off"; c.className = "code-in";
    var q = el("input");
    q.type = "number"; q.min = "1"; q.step = "1"; q.placeholder = "quantity"; q.value = qty || "";
    q.setAttribute("aria-label", "Quantity"); q.className = "qty-in";
    var unit = el("span", "unit");
    function showUnit() {
      var b = balances[c.value.trim().toUpperCase()];
      unit.textContent = b ? b.unit : "";
    }
    c.addEventListener("input", showUnit);
    showUnit();
    var rm = button("Remove", "", function () { container.removeChild(r); });
    var right = el("span");
    append(right, unit, document.createTextNode(" "), rm);
    append(r, c, q, right);
    container.appendChild(r);
  }

  function readLines(container, codeKey) {
    var out = [];
    Array.prototype.forEach.call(container.querySelectorAll(".linerow"), function (r) {
      var code = r.querySelector(".code-in").value.trim();
      var qty = r.querySelector(".qty-in").value.trim();
      if (!code && !qty) return;
      var item = { qty: qty === "" ? 0 : parseInt(qty, 10) };
      item[codeKey] = code;
      out.push(item);
    });
    return out;
  }

  function resetLines(container, listId, lines) {
    clear(container);
    (lines && lines.length ? lines : [{}]).forEach(function (l) { lineRow(container, listId, l.code || l.batch, l.qty); });
  }

  byId("batch-add-input").addEventListener("click", function () { lineRow(byId("batch-inputs"), "codes-inputs"); });
  byId("dispatch-add-line").addEventListener("click", function () { lineRow(byId("dispatch-lines"), "codes-batches"); });

  function formValues(form) {
    var out = {};
    Array.prototype.forEach.call(form.querySelectorAll("[name]"), function (input) {
      var v = input.value.trim();
      out[input.name] = input.type === "number" ? (v === "" ? 0 : parseInt(v, 10)) : v;
    });
    return out;
  }

  function fillForm(form, record) {
    Array.prototype.forEach.call(form.querySelectorAll("[name]"), function (input) {
      var v = record[input.name];
      input.value = v === undefined || v === null ? "" : String(v);
    });
  }

  function save(path, body, form, after) {
    return api("PUT", path, body).then(function (saved) {
      flash("Saved " + saved.code + ".", "ok");
      form.reset();
      if (after) after();
      return load();
    }).catch(fail);
  }

  function remove(code) {
    if (!window.confirm("Remove " + code + " from the register? This cannot be undone.")) return;
    api("DELETE", "/api/record?code=" + encodeURIComponent(code)).then(function () {
      flash("Removed " + code + ".", "ok");
      return load();
    }).catch(fail);
  }

  function actions(code, onEdit) {
    return { cls: "acts", nodes: [
      button("Trace", "", function () { runTrace(code); }),
      button("Edit", "", onEdit),
      button("Remove", "danger", function () { remove(code); })
    ] };
  }

  function warningsCell(code) {
    var b = balances[code];
    return b ? b.warnings.map(function (w) { return el("span", "warn", w); }) : [];
  }

  /* ---------- lots ---------- */

  var lotForm = byId("lot-form");
  lotForm.addEventListener("submit", function (e) {
    e.preventDefault();
    save("/api/lot", formValues(lotForm), lotForm);
  });

  function renderLots() {
    var t = byId("lots-table");
    clear(t);
    if (state.lots.length === 0) { t.appendChild(row([{ text: "No lots yet." }])); return; }
    head(t, ["Lot", "Material and supplier", "Received", { text: "In", cls: "num" }, { text: "Used", cls: "num" }, { text: "On hand", cls: "num" }, ""]);
    var tb = el("tbody");
    state.lots.forEach(function (l) {
      var b = balances[l.code] || { usedIn: 0, onHand: l.qty, warnings: [] };
      tb.appendChild(row([
        { text: l.code, cls: "mono" },
        { nodes: [el("span", "", l.material), el("span", "sub2", l.supplier + (l.supplierLot ? " · lot " + l.supplierLot : ""))].concat(warningsCell(l.code)) },
        { nodes: [el("span", "", l.receivedOn), l.useBy ? el("span", "sub2", "use by " + l.useBy) : null] },
        { text: num(l.qty, l.unit), cls: "num" },
        { text: num(b.usedIn, l.unit), cls: "num" },
        { text: num(b.onHand, l.unit), cls: "num" },
        actions(l.code, function () { fillForm(lotForm, l); lotForm.scrollIntoView(); })
      ], b.warnings.length ? "flag" : ""));
    });
    t.appendChild(tb);
  }

  /* ---------- batches ---------- */

  var batchForm = byId("batch-form");
  batchForm.addEventListener("submit", function (e) {
    e.preventDefault();
    var body = formValues(batchForm);
    body.inputs = readLines(byId("batch-inputs"), "code");
    save("/api/batch", body, batchForm, function () { resetLines(byId("batch-inputs"), "codes-inputs"); });
  });
  batchForm.addEventListener("reset", function () { resetLines(byId("batch-inputs"), "codes-inputs"); });
  resetLines(byId("batch-inputs"), "codes-inputs");

  function renderBatches() {
    var t = byId("batches-table");
    clear(t);
    if (state.batches.length === 0) { t.appendChild(row([{ text: "No batches yet." }])); return; }
    head(t, ["Batch", "Product and inputs", "Made", { text: "Made", cls: "num" }, { text: "Used / sent", cls: "num" }, { text: "On hand", cls: "num" }, ""]);
    var tb = el("tbody");
    state.batches.forEach(function (bt) {
      var b = balances[bt.code] || { usedIn: 0, dispatched: 0, onHand: bt.qty, warnings: [] };
      var inputs = bt.inputs.map(function (i) {
        var src = balances[i.code];
        return i.code + " " + num(i.qty, src ? src.unit : "");
      }).join(" · ");
      tb.appendChild(row([
        { text: bt.code, cls: "mono" },
        { nodes: [el("span", "", bt.product), el("span", "sub2", inputs)].concat(warningsCell(bt.code)) },
        { nodes: [el("span", "", bt.madeOn), bt.bestBefore ? el("span", "sub2", "best before " + bt.bestBefore) : null] },
        { text: num(bt.qty, bt.unit), cls: "num" },
        { text: num(b.usedIn + b.dispatched, bt.unit), cls: "num" },
        { text: num(b.onHand, bt.unit), cls: "num" },
        actions(bt.code, function () {
          fillForm(batchForm, bt);
          resetLines(byId("batch-inputs"), "codes-inputs", bt.inputs);
          batchForm.scrollIntoView();
        })
      ], b.warnings.length ? "flag" : ""));
    });
    t.appendChild(tb);
  }

  /* ---------- dispatches ---------- */

  var dispatchForm = byId("dispatch-form");
  dispatchForm.addEventListener("submit", function (e) {
    e.preventDefault();
    var body = formValues(dispatchForm);
    body.lines = readLines(byId("dispatch-lines"), "batch");
    save("/api/dispatch", body, dispatchForm, function () { resetLines(byId("dispatch-lines"), "codes-batches"); });
  });
  dispatchForm.addEventListener("reset", function () { resetLines(byId("dispatch-lines"), "codes-batches"); });
  resetLines(byId("dispatch-lines"), "codes-batches");

  function renderDispatches() {
    var t = byId("dispatches-table");
    clear(t);
    if (state.dispatches.length === 0) { t.appendChild(row([{ text: "No dispatches yet." }])); return; }
    head(t, ["Dispatch", "Customer", "Date", "Batches", ""]);
    var tb = el("tbody");
    state.dispatches.forEach(function (d) {
      var lines = d.lines.map(function (l) {
        var b = balances[l.batch];
        return l.batch + " " + num(l.qty, b ? b.unit : "");
      }).join(" · ");
      tb.appendChild(row([
        { text: d.code, cls: "mono" },
        { nodes: [el("span", "", d.customer), d.contact ? el("span", "sub2", d.contact) : null] },
        d.date,
        { text: lines, cls: "mono" },
        actions(d.code, function () {
          fillForm(dispatchForm, d);
          resetLines(byId("dispatch-lines"), "codes-batches", d.lines);
          dispatchForm.scrollIntoView();
        })
      ]));
    });
    t.appendChild(tb);
  }

  /* ---------- mock recall ---------- */

  byId("drill-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "/api/drill", { target: byId("drill-target").value, scenario: byId("drill-scenario").value }).then(function (d) {
      flash("Drill " + d.id + " started on " + d.target + ". The clock is running.", "ok");
      byId("drill-form").reset();
      return load();
    }).catch(fail);
  });

  function itemsTable(view, live) {
    var t = el("table", "breakdown board");
    head(t, ["Lot / batch", { text: "Total", cls: "num" }, { text: "Into traced batches", cls: "num" }, { text: "Accounted", cls: "num" }, { text: "Missing", cls: "num" }, { text: "Found", cls: "num" }]);
    var tb = el("tbody");
    view.report.items.forEach(function (it) {
      tb.appendChild(row([
        { nodes: [el("span", "mono", it.code), el("span", "sub2", it.label), it.overCount ? el("span", "warn", "more accounted for than was made or received — recount") : null] },
        { text: num(it.total, it.unit), cls: "num" },
        { text: num(it.usedIn, it.unit), cls: "num" },
        { text: num(it.accounted, it.unit), cls: "num" },
        { text: num(it.missing, it.unit), cls: "num" },
        { node: el("span", it.meetsMark ? "ok-t" : "bad-t", it.percent), cls: "num" }
      ], it.meetsMark ? "" : (live ? "" : "flag")));
    });
    t.appendChild(tb);
    return append(el("div", "tablewrap"), t);
  }

  function accountTable(drill) {
    var t = el("table", "breakdown board");
    head(t, ["Lot / batch", "Where", "Contact", { text: "Expected", cls: "num" }, "Accounted for", "Note", ""]);
    var tb = el("tbody");
    drill.items.forEach(function (it) {
      it.rows.forEach(function (r) {
        var qty = el("input"); qty.type = "number"; qty.min = "0"; qty.step = "1";
        qty.value = r.accountedAt ? String(r.accounted) : "";
        qty.placeholder = String(r.expected);
        qty.setAttribute("aria-label", "Quantity accounted for, " + it.code + " " + (r.dispatch || "own stock"));
        var note = el("input"); note.type = "text"; note.value = r.note || "";
        note.setAttribute("aria-label", "Note"); note.placeholder = r.dispatch ? "held / returned / destroyed" : "counted in store";
        var rec = button(r.accountedAt ? "Update" : "Record", "", function () {
          var v = qty.value.trim();
          api("POST", "/api/drill/account", { id: drill.id, item: it.code, dispatch: r.dispatch, qty: v === "" ? 0 : parseInt(v, 10), note: note.value })
            .then(function () { flash("Recorded " + it.code + " at " + (r.dispatch ? r.customer : "own stock") + ".", "ok"); return load(); })
            .catch(fail);
        });
        tb.appendChild(row([
          { nodes: [el("span", "mono", it.code), el("span", "sub2", it.label)] },
          { nodes: [el("span", "", r.customer), r.dispatch ? el("span", "sub2", r.dispatch + " · " + r.date) : null] },
          r.contact,
          { text: num(r.expected, it.unit), cls: "num" },
          { nodes: [qty, r.accountedAt ? el("span", "sub2", "at " + time(r.accountedAt)) : null] },
          { node: note },
          { node: rec, cls: "acts" }
        ], r.accountedAt ? "" : "flag"));
      });
    });
    t.appendChild(tb);
    return append(el("div", "tablewrap"), t);
  }

  function reportBlock(view) {
    var rep = view.report;
    var box = el("div", "report");
    box.appendChild(el("h3", "", "Mock recall " + view.id + " — " + view.target + (state.settings.business ? " · " + state.settings.business : "")));
    box.appendChild(el("p", "meta", "Started " + time(view.startedAt) + (view.closedAt ? " · closed " + time(view.closedAt) : "") +
      (view.scenario ? " · scenario: " + view.scenario : "")));
    var v = el("div", "verdict " + (rep.closed ? (rep.passed ? "yes" : "no") : ""));
    append(v, el("div", "k", "Verdict"), el("div", "v", rep.verdict),
      el("div", "sub", "Time " + rep.elapsed + " against a target of " + rep.targetMinutes + " min (" + (rep.withinTime ? "within" : "over") + ") · " +
        rep.customersContacted + " of " + rep.customers + " customers accounted for · target " + rep.targetPercent + "% of every lot and batch"));
    box.appendChild(v);
    box.appendChild(itemsTable(view, !rep.closed));
    if (view.suppliers.length) {
      box.appendChild(el("p", "meta", "Upstream supplier lots: " + view.suppliers.map(function (s) {
        return s.lot + " (" + s.material + ", " + s.supplier + (s.supplierLot ? " lot " + s.supplierLot : "") + ")";
      }).join("; ")));
    }
    var det = el("details");
    if (rep.closed) det.open = false;
    det.appendChild(el("summary", "", "Audit log (" + view.log.length + " entries)"));
    var ol = el("ol", "log");
    view.log.forEach(function (entry) {
      var li = el("li");
      append(li, el("span", "t", time(entry.at)), document.createTextNode(entry.text));
      ol.appendChild(li);
    });
    det.appendChild(ol);
    box.appendChild(det);
    return box;
  }

  function renderDrill() {
    if (ticker) { window.clearInterval(ticker); ticker = null; }
    var due = byId("drill-due");
    clear(due);
    var nd = state.nextDrill;
    var dv = el("div", "verdict" + (nd.overdue ? " due" : ""));
    append(dv, el("div", "k", "Next drill"),
      el("div", "v", nd.overdue ? "Due now" : "Due " + nd.dueOn),
      el("div", "sub", nd.lastClosed ? "Last drill closed " + nd.lastClosed + "; interval " + state.settings.drillEveryDays + " days (your setting)." : "No drill has been closed yet."));
    due.appendChild(dv);

    var open = state.drills.filter(function (d) { return !d.closedAt; })[0];
    byId("drill-start-box").hidden = !!open;
    var live = byId("drill-live");
    clear(live);
    if (open) {
      var clock = el("div", "clock", clockText(open.report.elapsedSeconds));
      var started = Date.parse(open.startedAt);
      ticker = window.setInterval(function () { clock.textContent = clockText((Date.now() - started) / 1000); }, 1000);
      append(live, el("h3", "sub", "Drill " + open.id + " running on " + open.target), clock,
        el("p", "hint", "Target " + open.targetMinutes + " minutes. Enter the quantity you have confirmed at each place — held by the customer, returned, or counted in your store — and press Record. Re-entering a row replaces it."));
      live.appendChild(accountTable(open));
      live.appendChild(reportBlock(open));
      var closeNote = el("input"); closeNote.type = "text"; closeNote.placeholder = "closing note, optional"; closeNote.setAttribute("aria-label", "Closing note");
      var btns = el("div", "btnrow");
      append(btns, closeNote, button("Stop the clock and close", "btn primary", function () {
        if (!window.confirm("Close drill " + open.id + "? The report becomes final.")) return;
        api("POST", "/api/drill/close", { id: open.id, note: closeNote.value }).then(function () {
          flash("Drill " + open.id + " closed.", "ok");
          return load();
        }).catch(fail);
      }));
      live.appendChild(btns);
    }

    var hist = byId("drill-history");
    clear(hist);
    var closed = state.drills.filter(function (d) { return !!d.closedAt; });
    if (closed.length === 0) hist.appendChild(el("p", "empty", "No closed drills yet."));
    closed.forEach(function (d) { hist.appendChild(reportBlock(d)); });
    if (closed.length) {
      hist.appendChild(append(el("div", "btnrow"), button("Print reports", "btn ghost", function () { window.print(); })));
    }
  }

  /* ---------- settings ---------- */

  function renderSettings() {
    byId("set-business").value = state.settings.business || "";
    byId("set-minutes").value = state.settings.targetMinutes;
    byId("set-percent").value = state.settings.targetPercent;
    byId("set-every").value = state.settings.drillEveryDays;
  }

  byId("settings-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "/api/settings", {
      business: byId("set-business").value,
      targetMinutes: parseInt(byId("set-minutes").value, 10) || 0,
      targetPercent: parseInt(byId("set-percent").value, 10) || 0,
      drillEveryDays: parseInt(byId("set-every").value, 10) || 0
    }).then(function () { flash("Settings saved. They apply to drills started from now on.", "ok"); return load(); }).catch(fail);
  });

  byId("load-example").addEventListener("click", function () {
    api("POST", "/api/example").then(function () {
      flash("Worked example loaded. Try tracing L-CHILLI-0412.", "ok");
      return load().then(function () { runTrace("L-CHILLI-0412"); });
    }).catch(fail);
  });

  load();
})();
