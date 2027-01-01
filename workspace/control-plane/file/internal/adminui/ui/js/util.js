"use strict";
/* Shared admin UI helpers: $.api/toast/kv/table cell builders. Loaded
   before app.js and playground.js; also exposed as globals for them. */
(function () {
  const $ = id => document.getElementById(id);

  function toast(msg) {
    const t = $("toast"); t.textContent = msg; t.classList.remove("hidden");
    setTimeout(() => t.classList.add("hidden"), 3200);
  }
  async function api(path, opts = {}) {
    const headers = Object.assign({ "Content-Type": "application/json" }, opts.headers || {});
    const tok = sessionStorage.getItem("cp.admin.token");
    if (tok && path.startsWith("/v1/")) headers["Authorization"] = "Bearer " + tok;
    if (opts.method && opts.method !== "GET") headers["X-PilOt-Admin"] = "1";
    const res = await fetch(path, Object.assign({ credentials: "same-origin" }, opts, { headers }));
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : {}; } catch { data = { error: "unparsable", message: text }; }
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${data.message || data.error || res.statusText}`);
    return data;
  }
  function kv(el, pairs) {
    el.textContent = "";
    for (const [k, v] of pairs) {
      const b = document.createElement("b"); b.textContent = k; el.appendChild(b);
      const s = document.createElement("span"); s.textContent = v == null || v === "" ? "—" : String(v); el.appendChild(s);
    }
  }
  function fp(hex) { return hex ? hex.slice(0, 8) + "…" + hex.slice(-4) : "—"; }
  function fmtTime(sec) { return sec ? new Date(sec * 1000).toLocaleString() : "—"; }
  function fillSelect(sel, items, textFn, valueFn) {
    const cur = sel.value; sel.textContent = "";
    for (const it of items) {
      const o = document.createElement("option"); o.value = valueFn(it); o.textContent = textFn(it); sel.appendChild(o);
    }
    if (Array.from(sel.options).some(o => o.value === cur)) sel.value = cur;
  }
  function cell(tr, text, cls) {
    const td = document.createElement("td"); td.textContent = text; if (cls) td.className = cls; tr.appendChild(td); return td;
  }
  /* A kind checkbox label (input + icon + name) with exactly-once toggle
     semantics: clicking the input itself uses native activation (handler
     stands down); clicking the label/icons/text toggles explicitly and
     suppresses native label forwarding so it cannot double-toggle. */
  function kindCheckbox(kind, checked) {
    const lab = document.createElement("label");
    const inp = document.createElement("input");
    inp.type = "checkbox"; inp.value = kind; inp.dataset.kind = kind; inp.checked = !!checked;
    lab.appendChild(inp);
    const ic = document.createElement("span");
    ic.innerHTML = (window.Icons && window.Icons.iconSpan) ? window.Icons.iconSpan(kind) : "";
    lab.appendChild(ic);
    lab.appendChild(document.createTextNode(kind));
    lab.addEventListener("click", e => {
      if (e.target === inp) return; // native activation already toggled it
      e.preventDefault();
      inp.checked = !inp.checked;
    });
    return lab;
  }
  function pillCell(tr, status) {
    const td = document.createElement("td");
    const s = document.createElement("span"); s.className = "pill " + status; s.textContent = status;
    td.appendChild(s); tr.appendChild(td);
  }

  window.UI = { $, toast, api, kv, fp, fmtTime, fillSelect, cell, pillCell, kindCheckbox };
  window.$ = $; window.toast = toast; window.api = api; window.kv = kv;
  window.fp = fp; window.fmtTime = fmtTime; window.fillSelect = fillSelect;
  window.cell = cell; window.pillCell = pillCell; window.kindCheckbox = kindCheckbox;
})();
