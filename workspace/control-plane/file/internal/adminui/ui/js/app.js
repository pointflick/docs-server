"use strict";
/* Shared helpers ($/api/toast/kv/…) come from js/util.js; icons from js/icons.js. */
const { $, api, toast, kv, fp, fmtTime, fillSelect, cell, pillCell, kindCheckbox } = window.UI;
const IC = window.Icons;
const KINDS = ["ring", "rx", "edge", "device"];
/* Table cell with a leading type icon (icon span + text span, text set via
   textContent so labels can never inject markup). */
function iconCell(tr, iconName, text, cls) {
  const td = document.createElement("td"); if (cls) td.className = cls;
  td.innerHTML = IC.iconSpan(iconName, text && String(text).length < 40 ? String(text) : iconName);
  const s = document.createElement("span"); s.textContent = text; td.appendChild(s);
  tr.appendChild(td); return td;
}
function setIcon(elId, name) { const el = $(elId); if (el) el.innerHTML = IC.iconSpan(name); }
/* Icon-only cell: the icon itself carries the kind/type (no word beside it);
   the kind name stays in the tooltip/title for accessibility. */
function iconOnlyCell(tr, iconName, title) {
  const td = document.createElement("td"); td.title = title || iconName;
  td.innerHTML = IC.iconSpan(iconName, title || iconName);
  tr.appendChild(td); return td;
}
let info = null, authed = false;

function logLine(text) {
  const el = $("activityLog");
  const t = new Date().toLocaleTimeString();
  el.textContent += `[${t}] ${text}\n`;
  el.scrollTop = el.scrollHeight;
}
function simLog(text) { const el = $("simResult"); el.textContent += `${text}\n`; }
function buildKindChecks(containerId) {
  const c = $(containerId); c.textContent = "";
  for (const k of KINDS) c.appendChild(kindCheckbox(k, true));
}
function checkedKinds(containerId) {
  return Array.from($(containerId).querySelectorAll("input:checked")).map(i => i.value);
}
let deviceTypesLoaded = false;
async function loadDeviceTypesOnce() {
  if (deviceTypesLoaded) return;
  try {
    const out = await api("/ui-api/device-types");
    const types = (out.types || []).filter(t => t.type !== "rx" && t.type !== "edge" && t.type !== "ring");
    fillSelect($("seDeviceType"), types, t => t.label || t.type, t => t.type);
    fillSelect($("pgDeviceType"), out.types || [], t => t.label || t.type, t => t.type);
    deviceTypesLoaded = true;
  } catch { /* keep static fallback options */ }
}

async function refreshAll() {
  if (!authed) return;
  try {
    const [health, workloads, phones, nodes] = await Promise.all([
      api("/v1/health"),
      api("/v1/admin/workloads"),
      api("/v1/admin/enroll-devices"),
      api("/ui-api/sim/nodes").catch(() => ({ nodes: [] })),
    ]);
    await loadDeviceTypesOnce();
    renderStats(health, phones.devices.length);
    renderWorkloads(workloads.workloads || [], phones.devices || []);
    // While a row is being edited, keep its DOM (typed label, checkbox
    // states, focus) intact across refresh ticks; the server list is
    // cached and re-rendered on Save/Cancel.
    if (edEditingId) window.__phonesCache = phones.devices || [];
    else renderPhones(phones.devices || []);
    renderSimNodes(nodes.nodes || []);
    logLine(`loaded: ${workloads.workloads.length} workloads, ${phones.devices.length} phones, ${nodes.nodes.length} sim nodes`);
  } catch (e) { logLine("refresh failed: " + e.message); }
}
async function refreshInfo() {
  const s = await api("/ui-api/session").catch(() => ({ info: null, authenticated: false }));
  info = s.info || info;
  authed = !!s.authenticated;
  renderInfo();
  $("loginView").classList.toggle("hidden", authed);
  $("appView").classList.toggle("hidden", !authed);
  $("logoutBtn").classList.toggle("hidden", !authed);
  if (authed) refreshAll();
}
function renderInfo() {
  const tls = info && info.tls ? "TLS" : "plaintext";
  const mtls = info && info.mtls ? " · mTLS" : "";
  $("tlsBadge").textContent = info ? `${tls}${mtls} · ${fp(info.tls_fingerprint || "")}` : "TLS …";
  const pairs = info ? [
    ["TLS", info.tls ? "enabled" : "disabled"],
    ["mTLS client certs", info.mtls ? "verified where presented" : "off"],
    ["Cert fingerprint", info.tls_fingerprint || "—"],
    ["Cert expires", fmtTime(info.cert_not_after)],
    ["SANs", (info.sans || []).join(", ")],
    ["Version", info.version || "—"],
  ] : [["TLS", "…"]];
  kv($("loginInfo"), pairs);
  kv($("tlsInfo"), pairs);
  kv($("issInfo"), [["iss_pub", info ? info.iss_pub : "—"], ["Pin", "rings verify iss_sig against this key"]]);
  if (info) kv($("serverInfo"), [...pairs, ["iss_pub", fp(info.iss_pub)]]);
  const sf = $("sideFoot"); if (sf && info) sf.textContent = "control-plane " + (info.version || "");
}
function renderStats(h, phoneCount) {
  const w = h.workloads || {}, s = h.streams || {};
  $("stats").textContent = "";
  for (const [label, n, icon] of [["Rings", w.rings, "ring"], ["Rx", w.rx, "rx"], ["Edges", w.edges, "edge"],
    ["Devices", w.devices, "device"], ["Phones", phoneCount == null ? "—" : phoneCount, "phone"],
    ["Rx streams", s.rx, "rx"], ["Edge streams", s.edge, "edge"],
    ["Uptime (s)", h.uptime_s, "clock"], ["Version", h.version || "—", "server"]]) {
    const d = document.createElement("div"); d.className = "stat";
    const ic = document.createElement("div"); ic.className = "stat-ic"; ic.innerHTML = IC.iconSpan(icon, label); d.appendChild(ic);
    const nn = document.createElement("div"); nn.className = "n" + (typeof n === "string" ? " small-n" : ""); nn.textContent = n; d.appendChild(nn);
    const ll = document.createElement("div"); ll.className = "l"; ll.textContent = label; d.appendChild(ll);
    $("stats").appendChild(d);
  }
}
function renderWorkloads(list, phones) {
  window.__allWorkloads = list;
  const phoneMap = new Map((phones || window.__phonesCache || []).map(p => [p.enroll_device_id, p]));
  if (window.PG) PG.setWorkloads(list);
  const q = ($("wlSearch").value || "").toLowerCase(), kindF = window.__wlKind || "";
  const body = $("workloadsBody"); body.textContent = "";
  for (const w of list.filter(w => (!kindF || w.kind === kindF) &&
      (!q || String(w.id).includes(q) || (w.label || "").toLowerCase().includes(q)))) {
    const tr = document.createElement("tr");
    iconOnlyCell(tr, w.kind, IC.kinds[w.kind]?.label || w.kind); cell(tr, w.id);
    iconCell(tr, w.device_type || w.kind, w.label || "—");
    { const tdE = document.createElement("td");
      const devId = w.enroll_device_id || "";
      if (!devId) tdE.textContent = "—";
      else {
        const dev = phoneMap.get(devId);
        tdE.innerHTML = IC.iconSpan("phone", dev ? (dev.label || devId) : devId);
        const s = document.createElement("span"); s.textContent = dev ? (dev.label || devId) : devId; tdE.appendChild(s);
        if (!dev) {
          const pill = document.createElement("span");
          pill.className = "pill pending"; pill.textContent = "orphaned"; pill.style.marginLeft = "6px";
          tdE.appendChild(pill);
        }
      }
      tr.appendChild(tdE); }
    pillCell(tr, w.status);
    cell(tr, w.epoch);
    cell(tr, w.id_pub ? fp(w.id_pub) : "—", "mono");
    if (w.device_id == null) cell(tr, "—"); else iconCell(tr, "device", w.device_id);
    cell(tr, w.adapter ? `${w.adapter.driver} ${w.adapter.address || ""}` : "—");
    const td = document.createElement("td");
    if (w.status !== "revoked") {
      const b = document.createElement("button"); b.className = "btn danger small"; b.textContent = "Revoke";
      b.addEventListener("click", async () => {
        if (!confirm(`Revoke ${w.kind} #${w.id}?`)) return;
        try { await api(`/v1/admin/workloads/${w.kind}/${w.id}/revoke`, { method: "POST", body: "{}" }); toast("Revoked"); refreshAll(); }
        catch (e) { toast(e.message); }
      });
      td.appendChild(b);
    }
    tr.appendChild(td); body.appendChild(tr);
  }
}
/* Revoke an enrollment phone (same path from the table and the pairing
   done-banner): DELETE /v1/admin/enroll-devices/<id>, then refresh. */
async function revokePhone(id, label) {
  if (!id) return;
  if (!confirm(`Revoke enrollment phone "${label || id}" (${id})? It will no longer be able to enroll workloads.`)) return;
  const mine = (window.__allWorkloads || []).filter(w =>
    w.enroll_device_id === id && w.status !== "revoked");
  let cascade = false;
  if (mine.length) {
    cascade = confirm(`${mine.length} peripheral(s) were enrolled by this phone. Also revoke them?\n\n` +
      "OK = revoke phone + its peripherals\n" +
      "Cancel = revoke phone only (peripherals stay registered as orphaned workloads traced to this phone)");
  }
  try {
    const res = await api(`/v1/admin/enroll-devices/${encodeURIComponent(id)}${cascade ? "?revoke_workloads=true" : ""}`, { method: "DELETE" });
    toast(cascade && res && res.revoked_workloads
      ? `Phone revoked (+${res.revoked_workloads} peripheral(s) revoked)`
      : "Phone revoked: " + id);
    try {
      const done0 = JSON.parse(sessionStorage.getItem("cp.pair.done") || "null");
      if (done0 && done0.id === id) hidePairDone();
    } catch {}
    refreshAll();
  } catch (e) { toast(e.message); }
}
let edEditingId = null;
function renderPhones(list) {
  window.__phonesCache = list;
  const body = $("phonesBody"); body.textContent = "";
  for (const p of list) {
    const tr = document.createElement("tr");
    tr.dataset.enrollId = p.enroll_device_id;
    tr.dataset.source = p.source || "";
    tr.dataset.search = `${p.enroll_device_id} ${p.label || ""} ${p.credential_id || ""}`.toLowerCase();
    const editing = edEditingId === p.enroll_device_id && p.status !== "revoked";
    { const idTd = iconCell(tr, "phone", p.enroll_device_id, "mono");
      if (p.credential_id) {
        const sub = document.createElement("div");
        sub.className = "muted small mono trunc";
        sub.textContent = p.credential_id;
        sub.title = p.credential_id;
        idTd.appendChild(sub);
      } }
    let labelInput = null;
    if (editing) {
      const td = document.createElement("td"); td.className = "wrapcell";
      labelInput = document.createElement("input");
      labelInput.className = "ed-label-input"; labelInput.value = p.label || "";
      labelInput.setAttribute("aria-label", "Label");
      td.appendChild(labelInput); tr.appendChild(td);
    } else {
      const ltd = cell(tr, p.label); ltd.classList.add("wrapcell");
    }
    { const src = p.source || "";
      const srcIcon = src === "simulator" ? "sim" : src === "paired" ? "key" : src === "manual" ? "phone" : "device";
      const srcLabel = src === "simulator" ? "Simulator" : src === "paired" ? "Paired" : src === "manual" ? "Manual" : "—";
      const srcTd = iconCell(tr, srcIcon, srcLabel);
      if (p.admin_ui) {
        const ad = document.createElement("div");
        ad.className = "muted small"; ad.textContent = "Admin UI access";
        srcTd.appendChild(ad);
      } }
    { const td = document.createElement("td"); td.className = "wrapcell"; const d = p.device;
      if (d && (d.model || d.os || d.browser)) {
        const t1 = document.createElement("div"); t1.textContent = d.model || "—"; td.appendChild(t1);
        const sub = [d.os, d.browser].filter(Boolean).join(" · ");
        if (sub) { const t2 = document.createElement("div"); t2.className = "muted small"; t2.textContent = sub; td.appendChild(t2); }
        td.title = [d.locale, d.timezone].filter(Boolean).join(" · ");
      } else td.textContent = "—";
      tr.appendChild(td); }
    cell(tr, fp(p.public_key), "mono");
    const kindsTd = document.createElement("td");
    if (editing) {
      kindsTd.title = "Authorized kinds";
      const wrap = document.createElement("span"); wrap.className = "kind-edit";
      for (const k of KINDS) {
        const nowChecked = !(p.kinds || []).length || p.kinds.includes(k);
        wrap.appendChild(kindCheckbox(k, nowChecked));
      }
      const adminLab = document.createElement("label");
      const adminCb = document.createElement("input");
      adminCb.type = "checkbox"; adminCb.className = "ed-adminui"; adminCb.checked = !!p.admin_ui;
      adminLab.appendChild(adminCb);
      adminLab.appendChild(document.createTextNode("Admin UI access"));
      adminLab.addEventListener("click", e => {
        if (e.target === adminCb) return;
        e.preventDefault(); adminCb.checked = !adminCb.checked;
      });
      wrap.appendChild(adminLab);
      kindsTd.appendChild(wrap);
    } else {
      kindsTd.title = (p.kinds || ["all"]).join(", ");
      for (const k of (p.kinds || [])) { const sp = document.createElement("span"); sp.innerHTML = IC.iconSpan(k); kindsTd.appendChild(sp); }
      if (!(p.kinds || []).length) kindsTd.textContent = "all";
    }
    tr.appendChild(kindsTd);
    cell(tr, p.last_used_at ? fmtTime(p.last_used_at) : "—");
    const td = document.createElement("td");
    if (p.status === "revoked") {
      td.textContent = "revoked"; td.className = "muted";
    } else if (editing) {
      const save = document.createElement("button");
      save.type = "button";
      save.className = "btn primary small"; save.textContent = "Save";
      save.addEventListener("click", async () => {
        const label = labelInput.value.trim();
        const kinds = [...kindsTd.querySelectorAll("input:checked")].map(i => i.value);
        if (!label) { toast("Label must not be empty"); return; }
        if (!kinds.length) { toast("Select at least one authorized kind"); return; }
        try {
          const adminUI = !!kindsTd.querySelector(".ed-adminui")?.checked;
          await api(`/v1/admin/enroll-devices/${encodeURIComponent(p.enroll_device_id)}`,
            { method: "PATCH", body: JSON.stringify({ label, kinds, admin_ui: adminUI }) });
          edEditingId = null;
          toast("Phone updated: " + p.enroll_device_id);
          refreshAll();
        } catch (e) { toast(e.message); }
      });
      const cancel = document.createElement("button");
      cancel.type = "button";
      cancel.className = "btn ghost small"; cancel.textContent = "Cancel";
      cancel.addEventListener("click", () => { edEditingId = null; renderPhones(window.__phonesCache || []); });
      td.appendChild(save); td.appendChild(document.createTextNode(" ")); td.appendChild(cancel);
    } else {
      const edit = document.createElement("button");
      edit.type = "button";
      edit.className = "btn ghost small"; edit.textContent = "Edit";
      edit.title = "Edit label and authorized kinds";
      edit.addEventListener("click", () => { edEditingId = p.enroll_device_id; renderPhones(window.__phonesCache || []); });
      const b = document.createElement("button"); b.type = "button"; b.className = "btn danger small"; b.textContent = "Revoke";
      b.addEventListener("click", () => revokePhone(p.enroll_device_id, p.label));
      td.appendChild(edit); td.appendChild(document.createTextNode(" ")); td.appendChild(b);
    }
    tr.appendChild(td); body.appendChild(tr);
  }
  fillSelect($("sePhone"), list, p => `${p.label} (${p.enroll_device_id})`, p => p.enroll_device_id);
  applyEdFilter();
}
/* Enrollment-devices page filter: text search + source (simulator/paired/manual). */
function applyEdFilter() {
  const q = (($("edSearch") || {}).value || "").toLowerCase();
  const src = ($("edSourceFilter") || {}).value || "";
  document.querySelectorAll("#phonesBody tr").forEach(tr => {
    const ok = (!src || tr.dataset.source === src) && (!q || (tr.dataset.search || "").includes(q));
    tr.style.display = ok ? "" : "none";
  });
}
function renderSimNodes(list) {
  const body = $("simNodesBody"); body.textContent = "";
  for (const n of list) {
    const tr = document.createElement("tr");
    iconOnlyCell(tr, n.kind, IC.kinds[n.kind]?.label || n.kind); cell(tr, n.workload_id);
    iconCell(tr, n.device_type || n.kind, n.label || "—");
    pillCell(tr, n.status);
    cell(tr, n.public_key ? fp(n.public_key) : "—", "mono");
    cell(tr, n.enrollment_id || "—", "mono");
    cell(tr, [n.lease_id, n.request_id].filter(Boolean).join(" / ") || "—", "mono");
    body.appendChild(tr);
  }
  const byKind = k => list.filter(n => n.kind === k);
  fillSelect($("wfDevice"), byKind("device"), n => `#${n.workload_id} ${n.label}`, n => n.workload_id);
  fillSelect($("wfRx"), byKind("rx"), n => `#${n.workload_id} ${n.label}`, n => n.workload_id);
  fillSelect($("wfEdge"), byKind("edge"), n => `#${n.workload_id} ${n.label}`, n => n.workload_id);
  fillSelect($("wfRing"), byKind("ring"), n => `#${n.workload_id} ${n.label}`, n => n.workload_id);
}

function switchTab(name) {
  document.querySelectorAll("[data-tab]").forEach(t => t.classList.toggle("active", t.dataset.tab === name));
  document.querySelectorAll("[data-panel]").forEach(p => p.classList.toggle("hidden", p.dataset.panel !== name));
  // Selecting a page opens its sidebar group and closes the mobile drawer.
  const item = document.querySelector(`[data-tab="${name}"]`);
  const group = item?.closest(".side-group");
  if (group) group.classList.remove("closed");
  document.body.classList.remove("side-open");
}

async function postJSON(path, obj) { return api(path, { method: "POST", body: JSON.stringify(obj) }); }

/* Phone pairing (Enroll real phone page): start a session, show QR + code,
   poll status until the phone signs + enrolls itself (internal/pair.go). */
let pairTimer = null, pairSessionID = null, pairURLText = "", pairExpiresAt = 0, pairCountTimer = null, pairDoneID = null;
function pairSetStatus(msg) { const el = $("pairStatus"); if (el) el.textContent = msg; }
let pairDoneTimer = null;
function hidePairDone() {
  if (pairDoneTimer) { clearTimeout(pairDoneTimer); pairDoneTimer = null; }
  $("pairDone").classList.add("hidden");
  pairDoneID = null;
  try { sessionStorage.removeItem("cp.pair.done"); } catch {}
  const btn = $("pairStartBtn");
  if (btn && !pairSessionID) { btn.disabled = false; btn.textContent = "Start phone pairing"; }
}
function pairShowDone(msg, muted, enrollId) {
  pairDoneID = enrollId || null;
  $("pairShow").classList.add("hidden");
  const done = $("pairDone"), txt = $("pairDoneText");
  txt.textContent = msg;
  done.classList.toggle("muteded", !!muted);
  $("pairDoneCheck").textContent = muted ? "!" : "✓";
  $("pairViewBtn").classList.toggle("hidden", !enrollId);
  $("pairRevokeBtn").classList.toggle("hidden", !enrollId);
  done.classList.remove("hidden");
  const btn = $("pairStartBtn");
  btn.disabled = false;
  btn.textContent = muted ? "Start phone pairing" : "Pair another phone";
  // Success check auto-dismisses after 20s (hover pauses); expiry stays
  // until the next pairing attempt.
  if (pairDoneTimer) { clearTimeout(pairDoneTimer); pairDoneTimer = null; }
  if (!muted && enrollId) pairDoneTimer = setTimeout(hidePairDone, 20000);
}
function stopPairPoll() { if (pairTimer) { clearInterval(pairTimer); pairTimer = null; } }
function stopPairTimers() {
  stopPairPoll();
  if (pairCountTimer) { clearInterval(pairCountTimer); pairCountTimer = null; }
}
function pairTickCountdown() {
  const el = $("pairCountdown"); if (!el) return;
  const remaining = pairExpiresAt - Math.floor(Date.now() / 1000);
  if (remaining <= 0) {
    const id = pairSessionID;
    stopPairTimers(); pairSessionID = null;
    pairShowDone("Pairing expired — start again to get a new code.", true);
    if (id) postJSON("/ui-api/pair/cancel", { session_id: id }).catch(() => {});
    return;
  }
  el.textContent = Math.floor(remaining / 60) + ":" + String(remaining % 60).padStart(2, "0");
  el.classList.toggle("warn", remaining <= 30);
}
async function pollPair() {
  if (!pairSessionID) return;
  try {
    const st = await api("/ui-api/pair/status?session=" + encodeURIComponent(pairSessionID));
    if (st.state === "consumed") {
      stopPairTimers();
      pairSessionID = null;
      try { sessionStorage.setItem("cp.pair.done", JSON.stringify({ id: st.enroll_device_id, label: st.label || "phone" })); } catch {}
      pairShowDone("✓ Enrolled: " + (st.label || "phone") + " (" + st.enroll_device_id + ")", false, st.enroll_device_id);
      toast("Phone paired: " + st.enroll_device_id);
      logLine("phone paired: " + st.enroll_device_id + " " + (st.label || ""));
      refreshAll();
    } else if (st.state === "expired") {
      stopPairTimers();
      pairSessionID = null;
      pairShowDone("Pairing expired — start again to get a new code.", true);
    }
  } catch { /* transient; next poll retries */ }
}
async function startPairing() {
  stopPairTimers();
  hidePairDone();
  const kinds = checkedKinds("pairKinds");
  if (!kinds.length) { toast("Select at least one authorized kind for this phone"); return; }
  try {
    const out = await postJSON("/ui-api/pair/start", { kinds, admin_ui: $("pairAdminUI").checked });
    pairSessionID = out.session_id; pairURLText = out.url; pairExpiresAt = out.expires_at;
    $("pairDone").classList.add("hidden");
    const startBtn = $("pairStartBtn");
    startBtn.disabled = true; startBtn.textContent = "Waiting for phone…";
    $("pairShow").classList.remove("hidden");
    $("pairCode").textContent = out.code;
    $("pairURL").textContent = out.url;
    const qrEl = $("pairQR");
    const svg = window.QR ? window.QR.svg(out.url) : null;
    qrEl.innerHTML = svg || "";
    qrEl.classList.toggle("hidden", !svg);
    pairSetStatus("Waiting for the phone… expires " + fmtTime(out.expires_at) + " — scan the QR code or open the link on the phone.");
    pairTickCountdown();
    pairCountTimer = setInterval(pairTickCountdown, 250);
    pairTimer = setInterval(pollPair, 2000);
    pollPair();
  } catch (e) {
    toast(e.message);
    const btn = $("pairStartBtn");
    btn.disabled = false; btn.textContent = "Start phone pairing";
  }
}
async function cancelPairing() {
  const id = pairSessionID;
  stopPairTimers(); pairSessionID = null;
  $("pairShow").classList.add("hidden");
  hidePairDone();
  if (id) await postJSON("/ui-api/pair/cancel", { session_id: id }).catch(() => {});
}

/* Phone dashboard QR (Enrollment devices header): one shared link for every
   enrolled phone — identity is proven afterwards by the phone signing a
   challenge on its own page, so the QR itself carries no identity. */
let currentPhoneQRURL = "";
async function openPhoneQR(deviceId) {
  try {
    const path = deviceId ? "/ui-api/phone-qr?device=" + encodeURIComponent(deviceId) : "/ui-api/phone-qr";
    const out = await api(path);
    currentPhoneQRURL = out.url;
    $("phoneQRTitle").textContent = out.device_id ? "Phone access: " + (out.label || out.device_id) : "Phone dashboard QR";
    $("phoneQRURL").textContent = out.url;
    const area = $("phoneQRArea");
    area.innerHTML = window.QR ? window.QR.svg(out.url) : "";
    area.classList.toggle("hidden", !area.innerHTML);
    $("phoneQRModal").classList.remove("hidden");
  } catch (e) { toast(e.message); }
}
function hidePhoneQR() { $("phoneQRModal").classList.add("hidden"); }

/* Phone sign-in: if this browser holds a paired phone identity with Admin
   UI permission, sign its login challenge and enter the Admin UI. */
function idbIdentity() {
  return new Promise(resolve => {
    try {
      const req = indexedDB.open("pilot-pair", 2);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains("identity")) db.createObjectStore("identity");
        if (!db.objectStoreNames.contains("peripherals")) db.createObjectStore("peripherals");
      };
      req.onsuccess = () => {
        try {
          const g = req.result.transaction("identity").objectStore("identity").get("phone-key");
          g.onsuccess = () => resolve(g.result || null);
          g.onerror = () => resolve(null);
        } catch { resolve(null); }
      };
      req.onerror = () => resolve(null);
    } catch { resolve(null); }
  });
}
async function phoneSignIn() {
  try {
    const rec = await idbIdentity();
    const devId = rec && rec.enrolled && rec.enrolled.id;
    if (!devId) throw new Error("No enrolled phone in this browser — pair it first on the Enroll real phone page.");
    const ch = await api("/ui-api/phone-login/challenge", { method: "POST", body: JSON.stringify({ enroll_device_id: devId }) });
    const msg = new TextEncoder().encode("pilOt-phone-login:v1:" + ch.nonce + ":" + devId);
    const sig = await crypto.subtle.sign({ name: "Ed25519" }, rec.pair.privateKey, msg);
    const sigHex = [...new Uint8Array(sig)].map(b => b.toString(16).padStart(2, "0")).join("");
    await api("/ui-api/phone-login", { method: "POST", body: JSON.stringify({ enroll_device_id: devId, signature: sigHex }) });
    toast("Signed in with this phone");
    await refreshInfo();
  } catch (e) { toast(e.message); }
}

function wire() {
  IC.decorate(document);
  try {
    const done0 = JSON.parse(sessionStorage.getItem("cp.pair.done") || "null");
    if (done0 && done0.id) pairShowDone("✓ Enrolled: " + (done0.label || "phone") + " (" + done0.id + ")", false, done0.id);
  } catch {}
  buildKindChecks("spKinds"); buildKindChecks("pairKinds");
  // Hierarchical collapsible sidebar (Cloudflare-style): group heads fold
  // their items; the topbar toggle collapses to an icon rail on desktop
  // and opens/closes the drawer on small screens. Rail state persists.
  document.querySelectorAll("[data-group]").forEach(h =>
    h.addEventListener("click", () => h.closest(".side-group").classList.toggle("closed")));
  if (localStorage.getItem("cp.admin.side") === "collapsed") document.body.classList.add("side-collapsed");
  $("sidebarToggle").addEventListener("click", () => {
    if (window.innerWidth <= 900) { document.body.classList.toggle("side-open"); return; }
    const collapsed = document.body.classList.toggle("side-collapsed");
    localStorage.setItem("cp.admin.side", collapsed ? "collapsed" : "expanded");
  });
  document.querySelectorAll("[data-goto]").forEach(b =>
    b.addEventListener("click", () => switchTab(b.dataset.goto)));
  setIcon("seKindIcon", $("seKind").value); setIcon("seTypeIcon", $("seDeviceType").value);
  setIcon("pgTypeIcon", $("pgDeviceType").value);
  $("seKind").addEventListener("change", () => setIcon("seKindIcon", $("seKind").value));
  $("seDeviceType").addEventListener("change", () => setIcon("seTypeIcon", $("seDeviceType").value));
  const pgDT = $("pgDeviceType"); if (pgDT) pgDT.addEventListener("change", () => setIcon("pgTypeIcon", pgDT.value));
  document.querySelectorAll("[data-tab]").forEach(t => t.addEventListener("click", () => switchTab(t.dataset.tab)));
  document.documentElement.classList.toggle("light", localStorage.getItem("cp.admin.theme") === "light");
  $("themeToggle").addEventListener("click", () => {
    const light = document.documentElement.classList.toggle("light");
    localStorage.setItem("cp.admin.theme", light ? "light" : "dark");
  });
  $("loginForm").addEventListener("submit", async e => {
    e.preventDefault();
    const token = $("tokenInput").value.trim();
    try {
      await postJSON("/ui-api/login", { token });
      sessionStorage.setItem("cp.admin.token", token);
      toast("Signed in"); await refreshInfo();
    } catch (err) { toast(err.message); }
  });
  $("logoutBtn").addEventListener("click", async () => {
    await api("/ui-api/logout", { method: "POST", body: "{}" }).catch(() => {});
    sessionStorage.removeItem("cp.admin.token");
    authed = false; await refreshInfo();
  });
  $("wlSearch").addEventListener("input", refreshAll);
  document.querySelectorAll("#wlKindFilter .kf").forEach(b => b.addEventListener("click", () => {
    window.__wlKind = b.dataset.kind;
    document.querySelectorAll("#wlKindFilter .kf").forEach(x => x.classList.toggle("active", x === b));
    refreshAll();
  }));
  $("wlRefresh").addEventListener("click", refreshAll);
  $("seKind").addEventListener("change", () => {
    $("seAdapterFields").classList.toggle("hidden", $("seKind").value !== "device");
  });
  $("simPhoneForm").addEventListener("submit", async e => {
    e.preventDefault();
    try {
      const rec = await postJSON("/ui-api/sim/phones", { label: $("spLabel").value, kinds: checkedKinds("spKinds") });
      toast("Sim phone whitelisted: " + rec.enroll_device_id); logLine("sim phone " + rec.enroll_device_id); refreshAll();
    } catch (err) { toast(err.message); }
  });
  $("edSearch").addEventListener("input", applyEdFilter);
  $("edSourceFilter").addEventListener("change", applyEdFilter);
  $("pairDone").addEventListener("mouseenter", () => {
    if (pairDoneTimer) { clearTimeout(pairDoneTimer); pairDoneTimer = null; }
  });
  $("pairDone").addEventListener("mouseleave", () => {
    if (pairDoneID && !$("pairDone").classList.contains("hidden")) {
      if (pairDoneTimer) clearTimeout(pairDoneTimer);
      pairDoneTimer = setTimeout(hidePairDone, 20000);
    }
  });
  $("phoneLoginBtn").addEventListener("click", phoneSignIn);
  idbIdentity().then(rec => {
    if (rec && rec.enrolled && rec.enrolled.adminUI) $("phoneLoginBtn").classList.remove("hidden");
  }).catch(() => {});
  $("pairStartBtn").addEventListener("click", startPairing);
  $("pairCancelBtn").addEventListener("click", cancelPairing);
  $("pairViewBtn").addEventListener("click", () => {
    switchTab("enrolldevices");
    const id = pairDoneID;
    setTimeout(() => {
      if (!id) return;
      const sel = window.CSS && CSS.escape ? CSS.escape(id) : id;
      const row = document.querySelector(`tr[data-enroll-id="${sel}"]`);
      if (row) {
        row.classList.add("row-flash");
        row.scrollIntoView({ block: "center", behavior: "smooth" });
        setTimeout(() => row.classList.remove("row-flash"), 2600);
      }
    }, 350);
  });
  $("pairRevokeBtn").addEventListener("click", () => {
    const id = pairDoneID;
    const label = ($("pairDoneText").textContent || "").replace(/^✓ Enrolled: /, "").split(" (")[0];
    revokePhone(id, label || undefined);
  });
  $("pairCopyBtn").addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(pairURLText); toast("Pairing link copied"); }
    catch { toast(pairURLText); }
  });
  $("phoneQRBtn").addEventListener("click", () => openPhoneQR(""));
  $("phoneQRClose").addEventListener("click", hidePhoneQR);
  $("phoneQRModal").addEventListener("click", e => { if (e.target === $("phoneQRModal")) hidePhoneQR(); });
  document.addEventListener("keydown", e => { if (e.key === "Escape") hidePhoneQR(); });
  $("phoneQRCopy").addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(currentPhoneQRURL); toast("Phone link copied"); }
    catch { toast(currentPhoneQRURL); }
  });
  $("simEnrollForm").addEventListener("submit", async e => {
    e.preventDefault();
    const kind = $("seKind").value;
    const body = { kind, label: $("seLabel").value, phone_id: $("sePhone").value };
    if (kind === "device") { body.adapter = { driver: $("seDriver").value, address: $("seAddress").value }; body.device_type = $("seDeviceType").value; }
    const ringID = $("seRingID").value;
    if (kind === "ring" && ringID) body.ring_id = Number(ringID);
    try {
      const n = await postJSON("/ui-api/sim/enroll", body);
      toast(`Enrolled ${n.kind} #${n.workload_id} (${n.status})`);
      simLog(`enrolled ${n.kind} #${n.workload_id} status=${n.status} lease=${n.lease_id || "—"}`);
      refreshAll();
    } catch (err) { toast(err.message); simLog("enroll failed: " + err.message); }
  });
  const wfNum = id => Number($(id).value || 0);
  $("wfLink").addEventListener("click", async () => {
    try {
      const onSelect = Number($("wfOnSelect").value);
      const w = await postJSON("/ui-api/sim/link", { rx_id: wfNum("wfRx"), device_id: wfNum("wfDevice"), on_select_action: onSelect || null });
      toast(`rx #${w.id} linked to device #${wfNum("wfDevice")}`); simLog(JSON.stringify(w)); refreshAll();
    } catch (e) { toast(e.message); }
  });
  $("wfEdgeBtn").addEventListener("click", async () => {
    try {
      const r = await postJSON("/ui-api/sim/edge/connect", { workload_id: wfNum("wfEdge"), ring_id: wfNum("wfRing") });
      toast("Edge connected" + (r.lease_id ? " · lease active" : "")); simLog("edge connected " + JSON.stringify(r)); refreshAll();
    } catch (e) { toast(e.message); simLog("edge connect failed: " + e.message); }
  });
  $("wfRxBtn").addEventListener("click", async () => {
    try { await postJSON("/ui-api/sim/rx/connect", { workload_id: wfNum("wfRx") }); toast("Rx connected"); simLog(`rx #${wfNum("wfRx")} connected`); }
    catch (e) { toast(e.message); }
  });
  $("wfSelectBtn").addEventListener("click", async () => {
    try {
      const r = await postJSON("/ui-api/sim/rx/select", { rx_id: wfNum("wfRx"), ring_id: wfNum("wfRing") });
      toast(`select: ${r.status}`); simLog("select_result " + JSON.stringify(r)); refreshAll();
    } catch (e) { toast(e.message); simLog("select failed: " + e.message); }
  });
  $("wfCmdBtn").addEventListener("click", async () => {
    try {
      const r = await postJSON("/ui-api/sim/ring/command", { ring_id: wfNum("wfRing"), action: Number($("wfAction").value), arg_hex: $("wfArg").value.trim() });
      toast(`command: ${r.status}`); simLog("command_result " + JSON.stringify(r));
    } catch (e) { toast(e.message); simLog("command failed: " + e.message); }
  });
}

wire();
refreshInfo().catch(() => {});
setInterval(() => { if (authed) refreshAll(); }, 8000);
