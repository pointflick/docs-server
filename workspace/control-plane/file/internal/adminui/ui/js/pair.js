"use strict";
/* Phone pairing page (/pair): generate/load this device's Ed25519 identity
   (private key stays in IndexedDB on the phone, non-extractable), fetch the
   pairing challenge for the operator-supplied code, sign it, and submit the
   public key — the server whitelists the phone only if the signature
   verifies (proof of possession). Message format must match pairMessage in
   internal/pair.go: "pilOt-phone-pair:v1:<nonce>:<session_id>". */
(function () {
  const $ = id => document.getElementById(id);
  const status = (msg, cls) => { const el = $("status"); el.textContent = msg; el.className = cls || "muted"; };
  const hex = buf => [...new Uint8Array(buf)].map(b => b.toString(16).padStart(2, "0")).join("");
  const rndHex = n => { const a = new Uint8Array(n); crypto.getRandomValues(a); return hex(a.buffer); };

  let currentEnrolled = null;
  function idb() {
    return new Promise((resolve, reject) => {
      const req = indexedDB.open("pilot-pair", 2);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains("identity")) db.createObjectStore("identity");
        if (!db.objectStoreNames.contains("peripherals")) db.createObjectStore("peripherals");
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error);
    });
  }
  const hexToBytes = h => Uint8Array.from(h.match(/../g).map(x => parseInt(x, 16)));
  const concatBytes = parts => {
    const out = new Uint8Array(parts.reduce((s, p) => s + p.length, 0));
    let off = 0;
    for (const p of parts) { out.set(p, off); off += p.length; }
    return out;
  };
  function idbGet(db, key) {
    return new Promise((resolve, reject) => {
      const req = db.transaction("identity").objectStore("identity").get(key);
      req.onsuccess = () => resolve(req.result); req.onerror = () => reject(req.error);
    });
  }
  function idbPut(db, key, val) {
    return new Promise((resolve, reject) => {
      const req = db.transaction("identity", "readwrite").objectStore("identity").put(val, key);
      req.onsuccess = () => resolve(); req.onerror = () => reject(req.error);
    });
  }
  async function loadOrCreateIdentity() {
    const db = await idb();
    const saved = await idbGet(db, "phone-key");
    if (saved && saved.pair && saved.pubHex) return saved;
    const pair = await crypto.subtle.generateKey({ name: "Ed25519" }, false, ["sign", "verify"]);
    const pubRaw = await crypto.subtle.exportKey("raw", pair.publicKey);
    const rec = { pair, pubHex: hex(pubRaw), credId: rndHex(16) };
    await idbPut(db, "phone-key", rec);
    return rec;
  }
  /* Best-effort device metadata: navigator.userAgentData high-entropy values
     where available (Android model, platform, full browser version), else UA
     parsing. The user-set device name is not exposed by browsers; the Label
     field above is where the operator records it. */
  function parseUA() {
    const ua = navigator.userAgent || "";
    const info = {};
    let m;
    if ((m = ua.match(/Android (\d+)/))) info.os = "Android " + m[1];
    else if ((m = ua.match(/(iPhone|iPad|iPod).*?OS (\d+)/))) info.os = (m[1] === "iPad" ? "iPadOS " : "iOS ") + m[2];
    else if (/Windows NT 10/.test(ua)) info.os = "Windows 11 / 10";
    else if ((m = ua.match(/Mac OS X (\d+)[_.](\d+)/))) info.os = "macOS " + m[1] + "." + m[2];
    else if (/CrOS/.test(ua)) info.os = "ChromeOS";
    else if (/Linux/.test(ua)) info.os = "Linux";
    if ((m = ua.match(/;\s*([^;)]+?)(?:\s+Build\/|\))/))) {
      const cand = m[1].trim();
      if (cand && !/^(x64|x86|arm|aarch64|Win64|WOW64|Linux|Macintosh|Intel|Mobile|Safari|Chrome|Edge|AppleWebKit|Mozilla|Android|CPU|U;)/i.test(cand)) info.model = cand;
    }
    if (!info.model && /iPhone/.test(ua)) info.model = "iPhone";
    if (!info.model && /iPad/.test(ua)) info.model = "iPad";
    if ((m = ua.match(/(Edg|OPR|SamsungBrowser|CriOS|FxiOS|Chrome|Firefox)\/([\d.]+)/))) {
      const names = { Edg: "Edge", OPR: "Opera", SamsungBrowser: "Samsung Internet", CriOS: "Chrome", FxiOS: "Firefox", Chrome: "Chrome", Firefox: "Firefox" };
      info.browser = (names[m[1]] || m[1]) + " " + m[2].split(".")[0];
    }
    return info;
  }
  async function collectDeviceInfo() {
    const info = parseUA();
    try {
      const uad = navigator.userAgentData;
      if (uad && uad.getHighEntropyValues) {
        const hv = await uad.getHighEntropyValues(["model", "platform", "platformVersion", "uaFullVersion", "fullVersionList"]);
        if (hv.model) info.model = hv.model;
        const major = parseInt((hv.platformVersion || "").split(".")[0], 10) || 0;
        if (hv.platform === "Android") info.os = ("Android " + major).trim();
        else if (hv.platform === "Windows") info.os = major >= 13 ? "Windows 11" : "Windows 10";
        else if (hv.platform === "macOS" && major) info.os = "macOS " + major;
        else if (hv.platform && hv.platform !== "Unknown") info.os = (hv.platform + (major ? " " + major : "")).trim();
        const list = hv.fullVersionList || [];
        const pick = list.find(b => /Chrome|Edge|Samsung|Opera|Vivaldi|Brave/i.test(b.brand) && !/Not/.test(b.brand)) || list[0];
        if (pick) info.browser = pick.brand + " " + pick.version.split(".")[0];
        else if (hv.uaFullVersion) info.browser = "Chromium " + hv.uaFullVersion.split(".")[0];
      }
    } catch { /* high-entropy values unavailable; UA fallback stands */ }
    try { if (navigator.language) info.locale = navigator.language; } catch {}
    try { const tz = Intl.DateTimeFormat().resolvedOptions().timeZone; if (tz) info.timezone = tz; } catch {}
    for (const k of Object.keys(info)) if (!info[k]) delete info[k];
    return Object.keys(info).length ? info : null;
  }
  async function api(path, opts) {
    const res = await fetch(path, Object.assign({ credentials: "omit" }, opts || {}));
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.message || ("HTTP " + res.status));
    return data;
  }
  /* Own dashboard: prove this device's key over a fresh nonce and render
     the server's enrollment record for this phone. */
  async function loadOwnDashboard() {
    const box = $("ownData");
    if (!box || !$("ownDashboard")) return;
    $("ownDashboard").hidden = false;
    try {
      const rec = await loadOrCreateIdentity();
      const devId = currentEnrolled && currentEnrolled.id;
      if (!devId) throw new Error("not enrolled");
      const ch = await api("/ui-api/phone-data/challenge", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enroll_device_id: devId }) });
      const msg = new TextEncoder().encode("pilOt-phone-data:v1:" + ch.nonce + ":" + devId);
      const sig = await crypto.subtle.sign({ name: "Ed25519" }, rec.pair.privateKey, msg);
      const dev = await api("/ui-api/phone-data", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enroll_device_id: devId, signature: hex(sig) }) });
      const fmtT = s => s ? new Date(s * 1000).toLocaleString() : "—";
      const d = dev.device || {};
      const rows = [
        ["Label", dev.label || "—"],
        ["Device ID", dev.enroll_device_id],
        ["Status", dev.status || "—"],
        ["Source", dev.source || "—"],
        ["Kinds", (dev.kinds && dev.kinds.length) ? dev.kinds.join(", ") : "all kinds"],
        ["Admin UI", dev.admin_ui ? "Yes — full Admin UI sign-in allowed" : "No"],
        ["Model", d.model || "—"],
        ["OS", d.os || "—"],
        ["Browser", d.browser || "—"],
        ["Locale", d.locale || "—"],
        ["Timezone", d.timezone || "—"],
        ["Created", fmtT(dev.created_at)],
        ["Last used", fmtT(dev.last_used_at)]
      ];
      box.textContent = "";
      for (const [k, v] of rows) {
        const b = document.createElement("b"); b.textContent = k; box.appendChild(b);
        const s = document.createElement("span"); s.textContent = String(v); box.appendChild(s);
      }
    } catch (e) {
      box.textContent = "Could not load server record: " + e.message;
    }
  }
  /* Toast notifications: stacked, max 7 visible, fade out after ~4.2s. */
  function toast(msg, type) {
    const box = $("toasts"); if (!box) return;
    while (box.children.length >= 7) box.removeChild(box.firstChild);
    const el = document.createElement("div");
    el.className = "toast-item" + (type ? " " + type : "");
    el.textContent = msg;
    const dismiss = () => {
      el.classList.add("fade");
      setTimeout(() => el.remove(), 550);
    };
    el.addEventListener("click", dismiss);
    el._fadeTimer = setTimeout(dismiss, 4200);
    box.appendChild(el);
  }
  function showPage(name) {
    if ((name === "dashboard" || name === "peripheral") && !currentEnrolled) {
      toast("This phone is not enrolled yet — pair it first.", "err");
      name = "pair";
    }
    for (const p of ["dashboard", "peripheral", "pair"])
      $("page-" + p).hidden = p !== name;
    document.querySelectorAll("[data-page]").forEach(b =>
      b.classList.toggle("active", b.dataset.page === name));
    document.body.classList.remove("side-open");
    window.scrollTo(0, 0);
  }
  function showDone(enrolled) {
    currentEnrolled = enrolled;
    $("enrollFields").disabled = true;
    $("enrollBtn").hidden = true;
    $("navDashboard").hidden = false;
    $("navPeripheral").hidden = false;
    $("navPairLabel").textContent = "Re-enroll";
    const chip = $("enrollChip");
    chip.textContent = "enrolled"; chip.classList.add("on");
    $("phoneAdminBtn").hidden = !enrolled.adminUI;
    const lines = ["✓ This phone is enrolled", (enrolled.label || "") + " · " + enrolled.id];
    if (enrolled.device) {
      const d = enrolled.device;
      const l = [d.model, d.os, d.browser].filter(Boolean).join(" · ");
      if (l) lines.push(l);
    }
    $("doneText").textContent = lines.join("\n");
    const st = $("status"); st.textContent = ""; st.className = "muted";
    showPage("dashboard");
    loadOwnDashboard();
  }
  function resetToEnroll() {
    $("enrollFields").disabled = false;
    $("enrollBtn").hidden = false;
    $("codeInput").value = "";
    status("Enter a fresh pairing code from the Admin UI — this phone’s existing key will be reused.");
    showPage("pair");
    $("codeInput").focus();
  }
  async function rememberEnrolled(out) {
    try {
      const db = await idb();
      const rec = await idbGet(db, "phone-key");
      if (rec) { rec.enrolled = { id: out.enroll_device_id, label: out.label || "", kinds: out.kinds || [], adminUI: !!out.admin_ui, device: out.device || null, at: Date.now() }; await idbPut(db, "phone-key", rec); }
    } catch { /* done-panel still shows for this visit */ }
  }
  async function enroll() {
    const btn = $("enrollBtn"); btn.disabled = true;
    try {
      if (!crypto.subtle) throw new Error("WebCrypto unavailable — open this page over HTTPS (or localhost) in a current browser.");
      const code = $("codeInput").value.trim().toUpperCase().replace(/-/g, "");
      if (!code) throw new Error("Enter the pairing code shown in the Admin UI.");
      status("Creating/loading this phone’s key…");
      const id = await loadOrCreateIdentity().catch(e => {
        throw new Error("Ed25519 key generation unavailable in this browser (" + e.message + ") — use Chrome/Edge on desktop or Android over HTTPS, or enroll manually from the Admin UI.");
      });
      status("Fetching pairing challenge…");
      const ch = await api("/ui-api/pair/challenge?code=" + encodeURIComponent(code));
      // Authorized kinds are whatever the operator set when starting the
      // pairing — displayed read-only; the phone does not choose them.
      $("authorizedKinds").textContent = (ch.kinds && ch.kinds.length) ? ch.kinds.join(", ") : "all kinds";
      const msg = new TextEncoder().encode("pilOt-phone-pair:v1:" + ch.nonce + ":" + ch.session_id);
      const sig = await crypto.subtle.sign({ name: "Ed25519" }, id.pair.privateKey, msg);
      const device = await collectDeviceInfo();
      status("Signing done — enrolling…");
      const body = {
        session_id: ch.session_id, code,
        label: $("labelInput").value.trim() || "paired phone",
        credential_id: id.credId, public_key: id.pubHex,
        signature: hex(sig)
      };
      if (device) body.device = device;
      const out = await api("/ui-api/pair/enroll", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body)
      });
      await rememberEnrolled(out);
      status("Enrolled ✓\nphone id: " + out.enroll_device_id + "\nlabel: " + (out.label || ""), "ok");
      showDone({ id: out.enroll_device_id, label: out.label || "", kinds: out.kinds || [], adminUI: !!out.admin_ui, device: out.device || device });
      toast("Enrolled ✓ " + (out.label || "phone") + " (" + out.enroll_device_id + ")", "ok");
    } catch (e) {
      status("Failed: " + e.message, "err");
      toast("Enrollment failed: " + e.message, "err");
    } finally { btn.disabled = false; }
  }
  /* Enroll a peripheral with this registered phone's key: mirror of the
     simulator flow over the real HTTP enrollment protocol — canonical
     digest (internal/crypto), phone proof over nonce||digest, workload
     signature over the canonical bytes. */
  const PERIPH_SCOPES = { ring: ["sign_challenge"], rx: ["ir_select"], edge: ["edge_relay"], device: ["verify_and_exec"] };
  function canonicalEnrollment(kind, id, label, scopes, pubBytes) {
    const enc = new TextEncoder();
    const ib = new Uint8Array(2);
    new DataView(ib.buffer).setUint16(0, id, true);
    const parts = [enc.encode("pilOt/enroll/v1"), enc.encode(kind), ib, enc.encode(label), enc.encode(scopes.join(","))];
    if (pubBytes) parts.push(pubBytes);
    return concatBytes(parts);
  }
  async function idbPutPeripheral(rec) {
    const db = await idb();
    return new Promise((resolve, reject) => {
      const r = db.transaction("peripherals", "readwrite").objectStore("peripherals").put(rec, rec.id);
      r.onsuccess = () => resolve(); r.onerror = () => reject(r.error);
    });
  }
  /* Nearby Bluetooth browse/fetch (Web Bluetooth): pick a device, read its
     advertisements + GATT characteristics, then enroll it below with the
     fetched values as advertised state. */
  let bleDevice = null, bleFetched = null;
  function bleSet(msg, cls) {
    const el = $("bleStatus");
    if (el) { el.textContent = msg; el.className = cls || "muted small"; }
  }
  async function bleScan() {
    if (!navigator.bluetooth) {
      bleSet("Web Bluetooth is not available in this browser (needs Chrome/Edge on Android or desktop over HTTPS; iOS Safari does not support it). Use the manual form below.", "err");
      return;
    }
    try {
      bleSet("Opening Bluetooth picker…");
      const device = await navigator.bluetooth.requestDevice({
        acceptAllDevices: true,
        optionalServices: ["battery_service", "device_information", "generic_access", "generic_attribute", "heart_rate", "environmental_sensing"]
      });
      bleDevice = device; bleFetched = null;
      $("bleEnrollBtn").hidden = true;
      const info = $("bleInfo"); info.hidden = false; info.textContent = "";
      const addRow = (k, v) => {
        const b = document.createElement("b"); b.textContent = k; info.appendChild(b);
        const s = document.createElement("span"); s.textContent = v; info.appendChild(s);
      };
      addRow("Name", device.name || "(unnamed)");
      addRow("Bluetooth ID", device.id || "—");
      if (device.name) $("periphLabel").value = device.name;
      try {
        if (device.watchAdvertisements) {
          await device.watchAdvertisements();
          device.addEventListener("advertisementreceived", ev => {
            const parts = [];
            if (ev.rssi !== undefined) parts.push("RSSI " + ev.rssi + " dBm");
            if (ev.manufacturerData) for (const [k, v] of ev.manufacturerData)
              parts.push("mfr 0x" + k.toString(16) + "=" + [...new Uint8Array(v)].map(b => b.toString(16).padStart(2, "0")).join(" "));
            if (parts.length) bleSet(`Selected ${device.name || device.id} · ${parts.join(" · ")}`);
          });
        }
      } catch {}
      bleSet(`Selected ${device.name || device.id}. Fetching GATT data…`);
      await bleFetch(device);
    } catch (e) {
      if (e.name !== "NotFoundError") bleSet("Bluetooth scan failed: " + e.message, "err");
      else bleSet("No device selected.");
    }
  }
  async function bleFetch(device) {
    try {
      if (!device.gatt.connected) await device.gatt.connect();
      const services = await device.gatt.getPrimaryServices();
      const schema = [], state = {}, lines = [];
      for (const svc of services.slice(0, 12)) {
        let chars = [];
        try { chars = await svc.getCharacteristics(); } catch { continue; }
        for (const ch of chars.slice(0, 40)) {
          if (!ch.properties.read) continue;
          try {
            const v = await ch.readValue();
            const bytes = new Uint8Array(v.buffer, v.byteOffset, v.byteLength);
            let txt = "";
            try {
              txt = new TextDecoder().decode(bytes);
              if (!/^[\x20-\x7E\s]+$/.test(txt)) throw new Error("binary");
            } catch {
              txt = [...bytes.slice(0, 32)].map(b => b.toString(16).padStart(2, "0")).join(" ");
            }
            if (txt.length > 256) txt = txt.slice(0, 256) + "…";
            const svcUuid = svc.uuid || "unknown-service";
            const chUuid = ch.uuid || "unknown-char";
            const key = (svcUuid.slice(0, 8) + "-" + chUuid.slice(0, 8)).toLowerCase();
            schema.push({ name: key, kind: "string", writable: false, description: svcUuid + " / " + chUuid });
            state[key] = txt;
            lines.push(`${svcUuid.slice(0, 13)}… / ${chUuid.slice(0, 13)}… = ${txt}`);
          } catch {}
        }
      }
      if (device.gatt.connected) device.gatt.disconnect();
      bleFetched = { schema, state };
      const dataEl = $("bleData");
      dataEl.hidden = false;
      dataEl.textContent = lines.length ? lines.join("\n") : "No readable GATT characteristics found.";
      $("bleEnrollBtn").hidden = false;
      bleSet(`Fetched ${schema.length} readable characteristic(s) from ${device.name || device.id}. Review kind/label below, then enroll.`, "ok");
    } catch (e) {
      bleSet("Fetch failed: " + e.message, "err");
    }
  }
  async function enrollPeripheral(over = {}) {
    const st = $("periphStatus");
    const set = (m, c) => { st.textContent = m; st.className = c || "muted"; };
    const btn = $("periphBtn"); btn.disabled = true;
    try {
      if (!currentEnrolled || !currentEnrolled.id) throw new Error("This phone is not enrolled yet — pair it first above.");
      const kind = over.kind || $("periphKind").value;
      const label = (over.label || $("periphLabel").value).trim();
      if (!label) throw new Error("Enter a peripheral label.");
      const scopes = PERIPH_SCOPES[kind];
      let wPair = null, pubBytes = null, pubHex = "";
      if (kind !== "device") {
        wPair = await crypto.subtle.generateKey({ name: "Ed25519" }, false, ["sign", "verify"]);
        pubBytes = new Uint8Array(await crypto.subtle.exportKey("raw", wPair.publicKey));
        pubHex = hex(pubBytes);
      }
      let idVal = 0;
      if (kind === "ring" && $("periphRingID").value.trim() !== "") {
        const v = parseInt($("periphRingID").value, 10);
        if (!Number.isInteger(v) || v < 1 || v > 32) throw new Error("Ring ID must be 1..32 or empty.");
        idVal = v;
      }
      const canon = canonicalEnrollment(kind, idVal, label, scopes, pubBytes);
      const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", canon));
      const phone = await loadOrCreateIdentity();
      const ch = await api("/v1/enroll/challenge", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enroll_device_id: currentEnrolled.id, kind, submission_digest: hex(digest) }) });
      const proof = await crypto.subtle.sign({ name: "Ed25519" }, phone.pair.privateKey, concatBytes([hexToBytes(ch.nonce), digest]));
      let sig = "";
      if (wPair) sig = hex(await crypto.subtle.sign({ name: "Ed25519" }, wPair.privateKey, canon));
      const body = { kind, label, scopes, id_pub: pubHex, sig,
        enroll_device_id: currentEnrolled.id, proof_nonce: ch.nonce, enroll_proof: hex(proof) };
      if (kind === "ring" && idVal) body.id = idVal;
      if (kind === "device") {
        body.adapter = { driver: over.driver || $("periphDriver").value, address: (over.adapterAddress || $("periphAddress").value).trim() };
        body.device_type = over.deviceType || $("periphType").value;
        if (over.schema && over.state) { body.state_schema = over.schema; body.state = over.state; }
      }
      set("Enrolling…");
      const out = await api("/v1/enroll", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
      try { await idbPutPeripheral({ id: rndHex(8), workloadId: out.workload_id, kind, label, pair: wPair, pubHex }); } catch {}
      set(`Enrolled ✓ ${kind} #${out.workload_id} ${label} (${out.status})` +
        (kind === "ring" ? " — pending lease: complete it from an edge (Simulator lab / real edge)." : ""), "ok");
      toast(`Enrolled ✓ ${kind} #${out.workload_id} ${label}`, "ok");
    } catch (e) {
      set("Failed: " + e.message, "err");
      toast("Peripheral enrollment failed: " + e.message, "err");
    } finally { btn.disabled = false; }
  }
  async function phoneAdminSignIn() {
    const st = $("periphStatus");
    try {
      const rec = await loadOrCreateIdentity();
      const devId = (currentEnrolled && currentEnrolled.id) || (rec.enrolled && rec.enrolled.id);
      if (!devId) throw new Error("This phone is not enrolled yet.");
      const ch = await api("/ui-api/phone-login/challenge", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enroll_device_id: devId }) });
      const msg = new TextEncoder().encode("pilOt-phone-login:v1:" + ch.nonce + ":" + devId);
      const sig = await crypto.subtle.sign({ name: "Ed25519" }, rec.pair.privateKey, msg);
      await api("/ui-api/phone-login", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enroll_device_id: devId, signature: hex(sig) }) });
      location.href = "/admin/";
    } catch (e) {
      st.textContent = "Admin sign-in failed: " + e.message; st.className = "err";
      toast("Admin sign-in failed: " + e.message, "err");
    }
  }
  const params = new URLSearchParams(location.search);
  if (params.get("code")) $("codeInput").value = params.get("code").toUpperCase();
  // Suggest the detected model as the label placeholder (the browser cannot
  // read the user-set device name; the operator confirms via Label).
  collectDeviceInfo().then(info => {
    if (info && info.model) $("labelInput").placeholder = info.model;
  }).catch(() => {});
  $("enrollBtn").addEventListener("click", enroll);
  $("reenrollBtn").addEventListener("click", resetToEnroll);
  document.querySelectorAll("[data-page]").forEach(b =>
    b.addEventListener("click", () => showPage(b.dataset.page)));
  $("dashPeripheralBtn").addEventListener("click", () => showPage("peripheral"));
  $("sideToggle").addEventListener("click", () => {
    if (window.innerWidth <= 680) document.body.classList.toggle("side-open");
    else document.body.classList.toggle("side-collapsed");
  });
  $("sideScrim").addEventListener("click", () => document.body.classList.remove("side-open"));
  $("periphBtn").addEventListener("click", () => enrollPeripheral());
  $("bleScanBtn").addEventListener("click", bleScan);
  $("bleEnrollBtn").addEventListener("click", () => enrollPeripheral({
    label: (bleDevice && bleDevice.name) || $("periphLabel").value,
    adapterAddress: bleDevice ? (bleDevice.id || bleDevice.name || "") : "",
    schema: bleFetched ? bleFetched.schema : undefined,
    state: bleFetched ? bleFetched.state : undefined
  }));
  $("phoneAdminBtn").addEventListener("click", phoneAdminSignIn);
  $("periphKind").addEventListener("change", e => {
    $("periphRingFields").hidden = e.target.value !== "ring";
    $("periphDeviceFields").hidden = e.target.value !== "device";
  });
  // Returning visits: if this device already enrolled, show the done state
  // (with Re-enroll) instead of the enrollment form.
  (async () => {
    try {
      const db = await idb();
      const rec = await idbGet(db, "phone-key");
      const deviceParam = params.get("device");
      if (rec && rec.enrolled) {
        if (rec.enrolled.label) $("labelInput").value = rec.enrolled.label;
        if (params.get("code")) {
          // A fresh QR/link scan means "enroll again": go straight to the
          // form (same key reused; server returns the existing entry).
          resetToEnroll();
          $("codeInput").value = params.get("code").toUpperCase();
        } else {
          showDone(rec.enrolled);
        }
        if (deviceParam && deviceParam !== rec.enrolled.id) {
          status("This link is for a different enrolled phone (" + deviceParam + "). Showing this phone's own dashboard below.", "err");
          toast("This link belongs to a different enrolled phone.", "err");
        } else if (deviceParam) {
          status("This is your own phone dashboard (server-verified).", "ok");
        }
      } else if (deviceParam) {
        status("This QR belongs to an already-enrolled phone. This browser has no matching key — enroll this phone with a fresh pairing code below.", "err");
      }
    } catch { /* first visit or storage unavailable: plain enroll form */ }
  })();
})();
