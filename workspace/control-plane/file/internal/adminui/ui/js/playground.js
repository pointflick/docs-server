"use strict";
/* 3D playground: dependency-free canvas room rendering workloads at their
   advertised positions. Rings are listed but not plotted (always moving). */
(function () {
  const cv = document.getElementById("pgCanvas");
  if (!cv) return;
  const g = cv.getContext("2d");
  const ROOM = { x: 8, y: 6, z: 3 };
  const cam = { tx: 4, ty: 3, tz: 1, az: -0.7, el: 0.55, dist: 9, mode: "orbit" };
  let workloads = [], selectedKey = null, moveMode = false, showWalls = true;
  let drag = null, screenPos = new Map(), pgTimer = 0;
  let axisLock = null; // 'x' | 'y' | 'z' | null — Blender-style axis constraint for Move drags

  const icon = type => window.Icons.svg(type);
  const key = w => `${w.kind}/${w.id}`;
  const findByKey = k => workloads.find(w => key(w) === k);
  const typeOf = w => w.device_type || (w.kind === "device" ? "device" : w.kind);
  const stateOf = w => (w.state && typeof w.state === "object") ? w.state : {};
  const plotted = () => workloads.filter(w => w.position && w.kind !== "ring");
  const ringList = () => workloads.filter(w => w.kind === "ring");
  const unplaced = () => workloads.filter(w => !w.position && w.kind !== "ring");

  // --- vector helpers ---
  const sub = (a, b) => [a[0] - b[0], a[1] - b[1], a[2] - b[2]];
  const add = (a, b) => [a[0] + b[0], a[1] + b[1], a[2] + b[2]];
  const mul = (a, s) => [a[0] * s, a[1] * s, a[2] * s];
  const dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
  const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
  const len = a => Math.hypot(a[0], a[1], a[2]);
  const norm = a => { const l = len(a) || 1; return [a[0] / l, a[1] / l, a[2] / l]; };
  const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, v));

  function basis() {
    const target = [cam.tx, cam.ty, cam.tz];
    let eye;
    if (cam.mode === "walk") eye = [cam.tx, cam.ty, 1.6];
    else eye = add(target, [cam.dist * Math.cos(cam.el) * Math.cos(cam.az),
      cam.dist * Math.cos(cam.el) * Math.sin(cam.az), cam.dist * Math.sin(cam.el)]);
    const fwd = norm(sub(target, eye));
    let right = cross(fwd, [0, 0, 1]);
    if (len(right) < 1e-4) right = [1, 0, 0]; else right = norm(right);
    const up = cross(right, fwd);
    return { eye, fwd, right, up, target };
  }
  let B = basis(), W = 0, H = 0, FOCAL = 600;
  function project(p) {
    const v = sub(p, B.eye);
    const cz = dot(v, B.fwd);
    if (cz < 0.05) return null;
    return [W / 2 + dot(v, B.right) / cz * FOCAL, H / 2 - dot(v, B.up) / cz * FOCAL, cz];
  }
  function shade(hex, f) {
    const n = parseInt(hex.slice(1), 16);
    const r = clamp(((n >> 16) & 255) * f, 0, 255), gg = clamp(((n >> 8) & 255) * f, 0, 255), b = clamp((n & 255) * f, 0, 255);
    return `rgb(${r | 0},${gg | 0},${b | 0})`;
  }
  const LIGHT = norm([-0.45, -0.55, 0.75]);
  function face(pts, fill) {
    const sp = pts.map(project);
    if (sp.some(p => !p)) return;
    const n = norm(cross(sub(pts[1], pts[0]), sub(pts[2], pts[0])));
    const toEye = norm(sub(B.eye, pts[0]));
    if (dot(n, toEye) <= 0.02) return;
    g.beginPath();
    sp.forEach((p, i) => i ? g.lineTo(p[0], p[1]) : g.moveTo(p[0], p[1]));
    g.closePath();
    g.fillStyle = fill; g.fill();
    g.strokeStyle = "rgba(5,7,13,.45)"; g.lineWidth = 1; g.stroke();
  }
  function shadeFace(pts, hex) {
    const n = norm(cross(sub(pts[1], pts[0]), sub(pts[2], pts[0])));
    const f = 0.55 + 0.45 * Math.max(0, dot(n, LIGHT));
    face(pts, shade(hex, f));
  }
  function box(cx, cy, cz, sx, sy, sz, hex, frontHex) {
    const x0 = cx - sx / 2, x1 = cx + sx / 2, y0 = cy - sy / 2, y1 = cy + sy / 2, z0 = cz - sz / 2, z1 = cz + sz / 2;
    const c = [[x0, y0, z0], [x1, y0, z0], [x1, y1, z0], [x0, y1, z0], [x0, y0, z1], [x1, y0, z1], [x1, y1, z1], [x0, y1, z1]];
    shadeFace([c[4], c[5], c[6], c[7]], hex); // top
    shadeFace([c[0], c[1], c[5], c[4]], frontHex || hex); // front (-y)
    shadeFace([c[1], c[2], c[6], c[5]], hex); // right (+x)
    shadeFace([c[3], c[0], c[4], c[7]], hex); // left (-x)
    shadeFace([c[2], c[3], c[7], c[6]], hex); // back (+y)
  }
  function discXZ(cx, cy, cz, r, hex) {
    const pts = [];
    for (let i = 0; i < 16; i++) { const a = i / 16 * Math.PI * 2; pts.push([cx + Math.cos(a) * r, cy, cz + Math.sin(a) * r]); }
    face(pts, hex);
  }
  function pole(x, y, zTop, hex) {
    if (zTop <= 0.05) return;
    box(x, y, zTop / 2, 0.09, 0.09, zTop, hex);
  }
  function drawObject(w) {
    const p = w.position, st = stateOf(w), type = typeOf(w);
    const power = st.power === true;
    const sel = key(w) === selectedKey;
    switch (type) {
      case "fan": {
        pole(p.x, p.y, Math.max(0.2, p.z - 0.2), "#64748b");
        discXZ(p.x, p.y - 0.04, p.z, 0.34, power ? "rgba(148,163,184,.35)" : "rgba(100,116,139,.25)");
        const speed = typeof st.speed === "number" ? st.speed : 0;
        const ang = (power && speed > 0) ? (Date.now() / (700 / speed)) % (Math.PI * 2) : 0.6;
        for (let k = 0; k < 3; k++) {
          const a = ang + k * 2.094;
          face([[p.x, p.y - 0.05, p.z],
            [p.x + Math.cos(a) * 0.3, p.y - 0.05, p.z + Math.sin(a) * 0.3],
            [p.x + Math.cos(a + 0.5) * 0.3, p.y - 0.05, p.z + Math.sin(a + 0.5) * 0.3]], power ? "#cbd5e1" : "#94a3b8");
        }
        break;
      }
      case "light": {
        pole(p.x, p.y, Math.max(0.2, p.z - 0.1), "#475569");
        discXZ(p.x, p.y, p.z, 0.24, power ? "#ffd76a" : "#8ea0ba");
        break;
      }
      case "aircon": box(p.x, p.y, p.z, 1.1, 0.26, 0.38, "#cbd5e1", "#f1f5f9"); break;
      case "tv": box(p.x, p.y, p.z, 1.7, 0.08, 0.95, "#1e293b", power ? "#38bdf8" : "#0b1220"); pole(p.x, p.y, Math.max(0.15, p.z - 0.5), "#334155"); break;
      case "monitor": box(p.x, p.y, p.z, 0.95, 0.07, 0.55, "#1e293b", power ? "#93c5fd" : "#0b1220"); pole(p.x, p.y, Math.max(0.15, p.z - 0.28), "#334155"); break;
      case "speaker": box(p.x, p.y, p.z, 0.36, 0.36, 1.0, "#334155", power ? "#64748b" : "#475569"); break;
      case "rx": case "edge": box(p.x, p.y, p.z, 0.36, 0.22, 0.14, type === "rx" ? "#f59e0b" : "#8b5cf6"); break;
      default: box(p.x, p.y, p.z, 0.42, 0.42, 0.5, "#64748b");
    }
    if (sel) {
      const ring = [];
      for (let i = 0; i < 24; i++) { const a = i / 24 * Math.PI * 2; ring.push([p.x + Math.cos(a) * 0.5, p.y + Math.sin(a) * 0.5, 0.02]); }
      const sp = ring.map(project).filter(Boolean);
      if (sp.length > 2) {
        g.beginPath(); sp.forEach((q, i) => i ? g.lineTo(q[0], q[1]) : g.moveTo(q[0], q[1])); g.closePath();
        g.strokeStyle = "#e879f9"; g.lineWidth = 2.5; g.stroke();
      }
    }
    const c = project([p.x, p.y, p.z + 0.45]);
    if (c) {
      g.font = "600 11px Inter,system-ui,sans-serif"; g.textAlign = "center";
      g.lineWidth = 3; g.strokeStyle = "rgba(5,7,13,.85)";
      g.strokeText(w.label || key(w), c[0], c[1]); g.fillStyle = sel ? "#fbcfe8" : "#e8edf6"; g.fillText(w.label || key(w), c[0], c[1]);
    }
    return c;
  }
  function resize() {
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    const w = cv.clientWidth, h = cv.clientHeight;
    if (cv.width !== Math.round(w * dpr) || cv.height !== Math.round(h * dpr)) { cv.width = Math.round(w * dpr); cv.height = Math.round(h * dpr); }
    W = w; H = h; FOCAL = (h / 2) / Math.tan(0.48);
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
  }
  function draw() {
    if (cv.closest('[data-panel="playground"]').classList.contains("hidden")) return;
    resize(); B = basis();
    const light = document.documentElement.classList.contains("light");
    g.clearRect(0, 0, W, H);
    // floor + grid
    face([[0, 0, 0], [ROOM.x, 0, 0], [ROOM.x, ROOM.y, 0], [0, ROOM.y, 0]], light ? "#e8eef7" : "#0d1526");
    g.lineWidth = 1;
    for (let i = 0; i <= ROOM.x; i++) { const a = project([i, 0, 0.01]), b = project([i, ROOM.y, 0.01]); if (a && b) { g.strokeStyle = light ? "rgba(100,116,139,.35)" : "rgba(94,234,212,.14)"; g.beginPath(); g.moveTo(a[0], a[1]); g.lineTo(b[0], b[1]); g.stroke(); } }
    for (let j = 0; j <= ROOM.y; j++) { const a = project([0, j, 0.01]), b = project([ROOM.x, j, 0.01]); if (a && b) { g.beginPath(); g.moveTo(a[0], a[1]); g.lineTo(b[0], b[1]); g.stroke(); } }
    if (showWalls) {
      face([[0, ROOM.y, 0], [ROOM.x, ROOM.y, 0], [ROOM.x, ROOM.y, ROOM.z], [0, ROOM.y, ROOM.z]], light ? "rgba(203,213,225,.45)" : "rgba(30,42,66,.55)");
      face([[0, 0, 0], [0, ROOM.y, 0], [0, ROOM.y, ROOM.z], [0, 0, ROOM.z]], light ? "rgba(203,213,225,.35)" : "rgba(30,42,66,.4)");
      // window widget on back wall, door widget on left wall
      face([[2, ROOM.y - 0.01, 1.2], [4.6, ROOM.y - 0.01, 1.2], [4.6, ROOM.y - 0.01, 2.45], [2, ROOM.y - 0.01, 2.45]], "rgba(125,211,252,.5)");
      face([[0.01, 3.8, 0], [0.01, 4.9, 0], [0.01, 4.9, 2.1], [0.01, 3.8, 2.1]], "rgba(180,120,80,.55)");
    }
    screenPos = new Map();
    const objs = plotted().slice().sort((a, b) => {
      const da = project([a.position.x, a.position.y, a.position.z]), db = project([b.position.x, b.position.y, b.position.z]);
      return (db ? db[2] : 0) - (da ? da[2] : 0);
    });
    for (const w of objs) {
      const c = drawObject(w);
      if (c) screenPos.set(key(w), { x: c[0], y: c[1] });
    }
    // Axis guides for the selected device while a Move drag is armed/active:
    // locked axis bright + labelled, others faint; during a drag all three
    // show so the active constraint is visible (Blender-style).
    const guideW = (drag && drag.mode === "move") ? findByKey(drag.key) : (moveMode ? findByKey(selectedKey) : null);
    if (guideW && guideW.position) {
      const p0 = [guideW.position.x, guideW.position.y, guideW.position.z];
      const L = 1.4;
      for (const [ax, col] of [["x", "#f87171"], ["y", "#4ade80"], ["z", "#38bdf8"]]) {
        const active = axisLock === ax, dragging = drag && drag.mode === "move";
        if (!active && !dragging && axisLock) continue;
        const d = [0, 0, 0]; d["xyz".indexOf(ax)] = L;
        const a = project(sub(p0, d)), b = project(add(p0, d)), c = project(p0);
        if (!a || !b || !c) continue;
        g.strokeStyle = col; g.globalAlpha = active || dragging ? 0.95 : 0.35;
        g.lineWidth = active ? 2.5 : 1.5;
        g.beginPath(); g.moveTo(a[0], a[1]); g.lineTo(b[0], b[1]); g.stroke();
        g.globalAlpha = 1; g.fillStyle = col; g.font = "800 11px Inter,sans-serif"; g.textAlign = "center";
        g.fillText(ax.toUpperCase(), b[0], b[1] - 4);
      }
    }
    // N/E labels
    const n = project([ROOM.x - 0.3, ROOM.y - 0.2, 0.1]), e = project([ROOM.x - 0.3, 0.2, 0.1]);
    g.font = "700 12px Inter,sans-serif"; g.textAlign = "center"; g.fillStyle = light ? "#475569" : "#7d8aa0";
    if (n) g.fillText("N", n[0], n[1]); if (e) g.fillText("E", e[0], e[1]);
  }
  function loop() { draw(); requestAnimationFrame(loop); }
  requestAnimationFrame(loop);

  function pick(mx, my) {
    let best = null, bd = 48;
    for (const [k, s] of screenPos.entries()) {
      const d = Math.hypot(s.x - mx, s.y - my);
      if (d < bd) { bd = d; best = k; }
    }
    return best;
  }
  function evPos(e) { const r = cv.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; }
  function rayAt(mx, my) {
    const a = (mx - W / 2) / FOCAL, b = -(my - H / 2) / FOCAL;
    return norm(add(add(B.fwd, mul(B.right, a)), mul(B.up, b)));
  }
  cv.addEventListener("contextmenu", e => e.preventDefault());
  cv.addEventListener("pointerdown", e => {
    cv.focus(); cv.setPointerCapture(e.pointerId);
    const [mx, my] = evPos(e);
    const hit = pick(mx, my);
    if (hit) select(hit, false);
    if (hit && moveMode && !e.shiftKey) {
      const w = findByKey(hit);
      drag = { mode: "move", key: hit, start: w && w.position ? [w.position.x, w.position.y, w.position.z] : null, axis: axisLock };
    }
    else drag = { mode: (e.shiftKey || e.button === 2) ? "pan" : "orbit", x: mx, y: my };
  });
  cv.addEventListener("pointermove", e => {
    if (!drag) return;
    const [mx, my] = evPos(e);
    if (drag.mode === "move") {
      const w = findByKey(drag.key); if (!w || !w.position || !drag.start) return;
      const dir = rayAt(mx, my);
      const cand = [...drag.start];
      if (drag.axis === "z") {
        // Intersect the pointer ray with the view-perpendicular plane through
        // the grab point and take only Z (vertical) from it.
        const denom = dot(dir, B.fwd);
        if (Math.abs(denom) > 1e-4) {
          const t = dot(sub(drag.start, B.eye), B.fwd) / denom;
          if (t > 0) cand[2] = clamp(B.eye[2] + dir[2] * t, 0.05, ROOM.z);
        }
      } else if (Math.abs(dir[2]) > 1e-4) {
        // Floor-plane intersection at the grab height.
        const t = (drag.start[2] - B.eye[2]) / dir[2];
        if (t > 0) {
          const px = B.eye[0] + dir[0] * t, py = B.eye[1] + dir[1] * t;
          if (!drag.axis || drag.axis === "x") cand[0] = clamp(px, 0.2, ROOM.x - 0.2);
          if (!drag.axis || drag.axis === "y") cand[1] = clamp(py, 0.2, ROOM.y - 0.2);
        }
      }
      w.position.x = cand[0]; w.position.y = cand[1]; w.position.z = cand[2];
      syncPosInputs(w);
      return;
    }
    const dx = mx - drag.x, dy = my - drag.y; drag.x = mx; drag.y = my;
    if (drag.mode === "pan") {
      const s = cam.dist * 0.0016;
      let r = [B.right[0], B.right[1], 0], f = [B.fwd[0], B.fwd[1], 0];
      r = norm(r); f = norm(f);
      cam.tx = clamp(cam.tx - r[0] * dx * s + f[0] * dy * s, 0, ROOM.x);
      cam.ty = clamp(cam.ty - r[1] * dx * s + f[1] * dy * s, 0, ROOM.y);
    } else if (cam.mode === "walk") {
      cam.az -= dx * 0.005; cam.tz = clamp(cam.tz - dy * 0.008, 0.2, 2.8);
    } else {
      cam.az -= dx * 0.005; cam.el = clamp(cam.el - dy * 0.005, 0.08, 1.45);
    }
  });
  cv.addEventListener("pointerup", async e => {
    if (drag && drag.mode === "move") {
      const w = findByKey(drag.key);
      if (w) await savePosition(w);
    }
    drag = null;
  });
  cv.addEventListener("dblclick", e => {
    const [mx, my] = evPos(e); const hit = pick(mx, my);
    if (hit) select(hit, true);
  });
  cv.addEventListener("wheel", e => {
    e.preventDefault();
    cam.dist = clamp(cam.dist * Math.exp(e.deltaY * 0.001), 3, 30);
  }, { passive: false });
  cv.addEventListener("keydown", e => {
    const f = [Math.cos(cam.az), Math.sin(cam.az)], r = [-f[1], f[0]], step = 0.35;
    const k = e.key.toLowerCase();
    let used = true;
    if (k === "w" || k === "arrowup") { cam.tx = clamp(cam.tx + f[0] * step, 0, ROOM.x); cam.ty = clamp(cam.ty + f[1] * step, 0, ROOM.y); }
    else if (k === "s" || k === "arrowdown") { cam.tx = clamp(cam.tx - f[0] * step, 0, ROOM.x); cam.ty = clamp(cam.ty - f[1] * step, 0, ROOM.y); }
    else if (k === "a" || k === "arrowleft") { cam.tx = clamp(cam.tx - r[0] * step, 0, ROOM.x); cam.ty = clamp(cam.ty - r[1] * step, 0, ROOM.y); }
    else if (k === "d" || k === "arrowright") { cam.tx = clamp(cam.tx + r[0] * step, 0, ROOM.x); cam.ty = clamp(cam.ty + r[1] * step, 0, ROOM.y); }
    else if (k === "q") cam.tz = clamp(cam.tz - 0.2, 0.2, 2.8);
    else if (k === "e") cam.tz = clamp(cam.tz + 0.2, 0.2, 2.8);
    else if (k === "+" || k === "=") cam.dist = clamp(cam.dist * 0.85, 3, 30);
    else if (k === "-") cam.dist = clamp(cam.dist * 1.18, 3, 30);
    else used = false;
    if (used) e.preventDefault();
  });

  // --- toolbar ---
  function setView(mode) {
    cam.mode = mode;
    document.querySelectorAll("#pgToolbar [data-view]").forEach(b => b.classList.toggle("active", b.dataset.view === mode));
    if (mode === "top") { cam.el = 1.45; cam.dist = 14; cam.tx = 4; cam.ty = 3; cam.tz = 0.5; }
    if (mode === "front") { cam.mode = "orbit"; cam.az = -Math.PI / 2; cam.el = 0.18; cam.tx = 4; cam.ty = 3; cam.tz = 1.2; cam.dist = 11; document.querySelectorAll("#pgToolbar [data-view]").forEach(b => b.classList.toggle("active", b.dataset.view === "orbit")); }
    if (mode === "walk") { cam.tz = 1.4; }
  }
  document.querySelectorAll("#pgToolbar [data-view]").forEach(b => b.addEventListener("click", () => setView(b.dataset.view)));
  document.getElementById("pgReset").addEventListener("click", () => { cam.tx = 4; cam.ty = 3; cam.tz = 1; cam.az = -0.7; cam.el = 0.55; cam.dist = 9; setView("orbit"); });
  const moveBtn = document.getElementById("pgMove");
  moveBtn.addEventListener("click", () => { moveMode = !moveMode; moveBtn.classList.toggle("active", moveMode); syncAxisUI(); });
  // Axis lock (Blender-style): hold/press X, Y or Z — during a Move drag it
  // constrains translation to that axis only; with a device selected it arms
  // for the next drag; pressing the same key again releases; Esc cancels a drag.
  const AXES = { x: "#f87171", y: "#4ade80", z: "#38bdf8" };
  function syncAxisUI() {
    document.querySelectorAll("[data-axis]").forEach(b =>
      b.classList.toggle("active", b.dataset.axis === axisLock));
    const hint = document.getElementById("pgAxisHint");
    if (hint) {
      hint.textContent = !moveMode
        ? "Move mode off — click the move toggle, then drag a device; hold X / Y / Z while dragging to lock to one axis."
        : axisLock
          ? `${axisLock.toUpperCase()} axis locked — drag moves translation on ${axisLock.toUpperCase()} only · press ${axisLock.toUpperCase()} again to release · Esc cancels the drag.`
          : "Move mode: drag a device on the floor · hold X, Y or Z (or the axis buttons) to lock translation to that axis · Esc cancels.";
      hint.style.color = axisLock ? AXES[axisLock] : "";
    }
  }
  function setAxisLock(axis) {
    axisLock = (axisLock === axis) ? null : axis;
    if (drag && drag.mode === "move") drag.axis = axisLock;
    syncAxisUI();
  }
  document.querySelectorAll("[data-axis]").forEach(b =>
    b.addEventListener("click", () => setAxisLock(b.dataset.axis)));
  window.addEventListener("keydown", e => {
    const t = e.target;
    if (t && (t.tagName === "INPUT" || t.tagName === "SELECT" || t.tagName === "TEXTAREA" || t.isContentEditable)) return;
    const k = e.key.toLowerCase();
    if (drag && drag.mode === "move" && k === "escape") {
      const w = findByKey(drag.key);
      if (w && drag.start) { w.position.x = drag.start[0]; w.position.y = drag.start[1]; w.position.z = drag.start[2]; syncPosInputs(w); }
      drag = null; axisLock = null; syncAxisUI();
      toast("Move cancelled");
      e.preventDefault(); return;
    }
    if (moveMode && (k === "x" || k === "y" || k === "z")) { setAxisLock(k); e.preventDefault(); }
  });
  syncAxisUI();
  const wallsBtn = document.getElementById("pgWalls");
  wallsBtn.addEventListener("click", () => { showWalls = !showWalls; wallsBtn.classList.toggle("active", showWalls); });
  document.getElementById("pgZoomIn").addEventListener("click", () => cam.dist = clamp(cam.dist * 0.85, 3, 30));
  document.getElementById("pgZoomOut").addEventListener("click", () => cam.dist = clamp(cam.dist * 1.18, 3, 30));

  // --- selection / inspector ---
  let metaEditing = false;
  function select(k, focus) {
    selectedKey = k; metaEditing = false;
    const w = findByKey(k);
    if (focus && w && w.position) { cam.tx = w.position.x; cam.ty = w.position.y; cam.tz = Math.max(0.8, w.position.z); }
    renderChips(); renderInspector();
  }
  function syncPosInputs(w) {
    if (!w || !w.position) return;
    document.getElementById("pgPosX").value = w.position.x.toFixed(2);
    document.getElementById("pgPosY").value = w.position.y.toFixed(2);
    document.getElementById("pgPosZ").value = w.position.z.toFixed(2);
  }
  async function savePosition(w) {
    try {
      await api(`/v1/admin/workloads/${w.kind}/${w.id}`, { method: "PATCH", body: JSON.stringify({ position: w.position }) });
      toast(`Moved ${w.kind} #${w.id} to (${w.position.x.toFixed(1)}, ${w.position.y.toFixed(1)}, ${w.position.z.toFixed(1)})`);
      if (window.refreshAll) refreshAll();
    } catch (e) { toast(e.message); }
  }
  let stateControls = [];
  function renderInspector() {
    const w = findByKey(selectedKey);
    const body = document.getElementById("pgInspectorBody");
    const head = document.getElementById("pgInspector");
    const editBtn = document.getElementById("pgEditBtn");
    const headIcon = document.getElementById("pgHeadIcon"), headTitle = document.getElementById("pgHeadTitle");
    if (!w) {
      body.classList.add("hidden"); head.classList.remove("hidden");
      if (editBtn) editBtn.classList.add("hidden");
      if (headIcon) headIcon.innerHTML = window.Icons ? window.Icons.iconSpan("device", "Inspector") : "";
      if (headTitle) headTitle.textContent = "";
      return;
    }
    head.classList.add("hidden"); body.classList.remove("hidden");
    if (editBtn) editBtn.classList.toggle("hidden", metaEditing);
    if (headIcon) headIcon.innerHTML = window.Icons.iconSpan(typeOf(w), typeOf(w));
    if (headTitle) headTitle.textContent = `#${w.id} ${w.label || ""}`;
    const selTitle = document.getElementById("pgSelectedTitle");
    if (selTitle) { selTitle.innerHTML = window.Icons.iconSpan(typeOf(w), typeOf(w));
      const st2 = document.createElement("span"); st2.textContent = `#${w.id} ${w.label || ""}`; selTitle.appendChild(st2); }
    const st = stateOf(w);
    const leaseTxt = w.lease_expires_at ? `${new Date(w.lease_expires_at * 1000).toLocaleString()} (in ${Math.max(0, w.lease_expires_at - Math.floor(Date.now() / 1000))}s)` : "—";
    const enrolledPhone = (window.__phonesCache || []).find(p => p.enroll_device_id === w.enroll_device_id);
    const enrolledBy = !w.enroll_device_id ? "—"
      : enrolledPhone ? (enrolledPhone.label || w.enroll_device_id)
        : w.enroll_device_id + " (orphaned)";
    // [key, value, editableField?] — editable fields render as inputs in edit mode.
    const pairs = [
      ["Label", w.label || "", "label"],
      ["Enrolled by", enrolledBy],
      ["Status", w.status || "—"], ["Epoch", w.epoch],
      ["Public key", w.id_pub ? w.id_pub.slice(0, 16) + "…" : "keyless"],
      ["Created", w.created_at ? new Date(w.created_at * 1000).toLocaleString() : "—"],
      ["Last seen", w.last_seen_at ? new Date(w.last_seen_at * 1000).toLocaleString() : "—"],
      ["Linked device", w.device_id == null ? "" : w.device_id, "device_id"],
      ["On-select", w.on_select_action || 0, "on_select_action"],
      ["Allowed devices", (w.allowed_devices || []).join(", "), "allowed_devices"],
      ["Allowed actions", (w.allowed_actions || []).join(", "), "allowed_actions"],
      ["Adapter", w.adapter ? `${w.adapter.driver} ${w.adapter.address || ""}` : "—"],
      ["Lease", w.kind === "ring" ? `${w.lease_id || "—"} · expires ${leaseTxt}` : "—"],
      ["Scopes", (w.scopes || []).join(", ")],
    ];
    const kvEl = document.getElementById("pgMeta"); kvEl.textContent = "";
    for (const [k, v, field] of pairs) {
      const b = document.createElement("b"); b.textContent = k; kvEl.appendChild(b);
      const s = document.createElement("span");
      if (metaEditing && field) {
        const inp = document.createElement("input"); inp.id = "pgF-" + field; inp.value = v == null ? "" : String(v);
        if (field === "allowed_devices" || field === "allowed_actions") inp.placeholder = "comma list";
        if (field === "device_id") inp.placeholder = "device # (empty = none)";
        s.appendChild(inp);
      } else {
        s.textContent = (v === "" || v == null) ? (field ? "—" : "—") : String(v);
        if ((k === "Allowed devices" || k === "Allowed actions") && String(v) === "") s.textContent = "all";
      }
      kvEl.appendChild(s);
    }
    const editBar = document.getElementById("pgMetaEditBar");
    if (editBar) editBar.classList.toggle("hidden", !metaEditing);
    document.getElementById("pgLease").textContent = w.kind === "ring" ? `lease expires ${leaseTxt}` : "";
    syncPosInputs(w);
    const dt = document.getElementById("pgDeviceType");
    if (Array.from(dt.options).some(o => o.value === typeOf(w))) dt.value = typeOf(w);
    const tic = document.getElementById("pgTypeIcon");
    if (tic && window.Icons) tic.innerHTML = window.Icons.iconSpan(typeOf(w), typeOf(w));
    // state controls from advertised schema (fallback: infer from values)
    const wrap = document.getElementById("pgStateControls"); wrap.textContent = ""; stateControls = [];
    let schema = Array.isArray(w.state_schema) ? w.state_schema : [];
    if (!schema.length && Object.keys(st).length) {
      schema = Object.entries(st).map(([name, v]) => ({
        name, kind: typeof v === "boolean" ? "bool" : typeof v === "number" ? "number" : "string", writable: true }));
    }
    if (!schema.length) { const p = document.createElement("p"); p.className = "muted"; p.textContent = "No advertised state properties."; wrap.appendChild(p); return; }
    for (const prop of schema) {
      const row = document.createElement("div"); row.className = "staterow";
      const nm = document.createElement("div"); nm.className = "nm";
      nm.textContent = prop.name + (prop.unit ? ` (${prop.unit})` : "");
      if (prop.description) { const ds = document.createElement("div"); ds.className = "ds"; ds.textContent = prop.description; nm.appendChild(ds); }
      row.appendChild(nm);
      const cur = st[prop.name];
      let input = null, numInp = null;
      if (prop.kind === "bool") {
        input = document.createElement("input"); input.type = "checkbox"; input.checked = cur === true; input.disabled = prop.writable === false;
        stateControls.push({ prop, get: () => input.checked });
        row.appendChild(input);
      } else if (prop.kind === "number") {
        const cellEl = document.createElement("div"); cellEl.className = "row";
        const range = document.createElement("input"); range.type = "range";
        range.min = prop.min != null ? prop.min : 0; range.max = prop.max != null ? prop.max : 100; range.step = "any";
        range.value = typeof cur === "number" ? cur : (prop.min || 0); range.disabled = prop.writable === false;
        numInp = document.createElement("input"); numInp.type = "number"; numInp.step = "any"; numInp.value = range.value; numInp.disabled = prop.writable === false;
        range.addEventListener("input", () => numInp.value = range.value);
        numInp.addEventListener("input", () => range.value = numInp.value);
        cellEl.appendChild(range); cellEl.appendChild(numInp); row.appendChild(cellEl);
        stateControls.push({ prop, get: () => Number(numInp.value) });
      } else if (Array.isArray(prop.enum) && prop.enum.length) {
        input = document.createElement("select"); input.disabled = prop.writable === false;
        for (const v of prop.enum) { const o = document.createElement("option"); o.value = v; o.textContent = v; input.appendChild(o); }
        if (typeof cur === "string") input.value = cur;
        stateControls.push({ prop, get: () => input.value });
        row.appendChild(input);
      } else {
        input = document.createElement("input"); input.type = "text"; input.value = typeof cur === "string" ? cur : "";
        input.disabled = prop.writable === false;
        stateControls.push({ prop, get: () => input.value });
        row.appendChild(input);
      }
      wrap.appendChild(row);
    }
  }
  document.getElementById("pgPosApply").addEventListener("click", async () => {
    const w = findByKey(selectedKey); if (!w) return;
    w.position = { x: Number($("pgPosX").value), y: Number($("pgPosY").value), z: Number($("pgPosZ").value) };
    await savePosition(w);
  });
  document.getElementById("pgDeviceType").addEventListener("change", async e => {
    const w = findByKey(selectedKey); if (!w) return;
    try { await api(`/v1/admin/workloads/${w.kind}/${w.id}`, { method: "PATCH", body: JSON.stringify({ device_type: e.target.value }) }); toast("Device type updated"); refreshAll(); }
    catch (err) { toast(err.message); }
  });
  // Inspector metadata edit mode: one Save PATCHes the whole form
  // (label / linked device / on-select / allowed sets) via /v1/admin.
  const pgEditBtn = document.getElementById("pgEditBtn");
  if (pgEditBtn) pgEditBtn.addEventListener("click", () => { metaEditing = true; renderInspector(); });
  const pgMetaCancel = document.getElementById("pgMetaCancel");
  if (pgMetaCancel) pgMetaCancel.addEventListener("click", () => { metaEditing = false; renderInspector(); });
  const pgMetaSave = document.getElementById("pgMetaSave");
  if (pgMetaSave) pgMetaSave.addEventListener("click", async () => {
    const w = findByKey(selectedKey); if (!w) return;
    const val = id => document.getElementById(id)?.value.trim() ?? "";
    const list = t => t ? t.split(",").map(x => x.trim()).filter(x => x !== "").map(Number) : null;
    const body = { label: val("pgF-label") };
    const dev = val("pgF-device_id");
    body.device_id = dev === "" ? null : Number(dev);
    body.on_select_action = Number(val("pgF-on_select_action") || 0);
    const ad = list(val("pgF-allowed_devices")); if (ad) body.allowed_devices = ad;
    const aa = list(val("pgF-allowed_actions")); if (aa) body.allowed_actions = aa;
    try {
      await api(`/v1/admin/workloads/${w.kind}/${w.id}`, { method: "PATCH", body: JSON.stringify(body) });
      metaEditing = false; toast("Metadata saved"); refreshAll(); renderInspector();
    } catch (err) { toast(err.message); }
  });
  // Inspector sidebar collapse (toolbar toggle + in-panel toggle).
  const toggleSide = () => {
    const layout = document.getElementById("pgLayout"); if (!layout) return;
    const collapsed = layout.classList.toggle("side-collapsed");
    document.getElementById("pgSideToggleBtn")?.classList.toggle("active", !collapsed);
    requestAnimationFrame(() => draw());
  };
  document.getElementById("pgSideToggle")?.addEventListener("click", toggleSide);
  document.getElementById("pgSideToggleBtn")?.addEventListener("click", toggleSide);
  document.getElementById("pgStateSave").addEventListener("click", async () => {
    const w = findByKey(selectedKey); if (!w) return;
    const state = {};
    for (const c of stateControls) state[c.prop.name] = c.get();
    try { await api(`/v1/admin/workloads/${w.kind}/${w.id}`, { method: "PATCH", body: JSON.stringify({ state }) }); toast("State saved"); refreshAll(); }
    catch (err) { toast(err.message); }
  });

  function renderChips() {
    const wrap = document.getElementById("pgChips"); wrap.textContent = "";
    const mk = (w, plottedFlag) => {
      const b = document.createElement("button"); b.type = "button";
      b.className = "chip" + (key(w) === selectedKey ? " sel" : "");
      b.title = `${w.kind} #${w.id} · ${w.label || ""} · ${w.status || ""}${plottedFlag ? "" : " · ring (not plotted)"}`;
      b.innerHTML = icon(typeOf(w));
      const s = document.createElement("span"); s.textContent = `#${w.id} ${w.label || ""}`; b.appendChild(s);
      b.addEventListener("click", () => select(key(w), !!w.position));
      wrap.appendChild(b);
    };
    plotted().forEach(w => mk(w, true));
    ringList().forEach(w => mk(w, false));
    const un = document.getElementById("pgUnplaced"); un.textContent = "";
    const ups = unplaced();
    if (ups.length) {
      un.appendChild(document.createTextNode("Unplaced: "));
      for (const w of ups) {
        const b = document.createElement("button"); b.type = "button"; b.className = "chip";
        b.title = `Place ${w.kind} #${w.id} in the room`;
        b.innerHTML = icon(typeOf(w));
        const s = document.createElement("span"); s.textContent = `#${w.id} ${w.label || ""} +`; b.appendChild(s);
        b.addEventListener("click", async () => {
          const n = plotted().length;
          w.position = { x: 0.8 + (n % 4) * 1.9, y: 0.8 + Math.floor(n / 4) * 1.7, z: 0.6 };
          await savePosition(w);
        });
        un.appendChild(b);
      }
    }
  }
  function refreshLeaseCountdown() {
    const w = findByKey(selectedKey);
    if (w && w.lease_expires_at) {
      const left = Math.max(0, w.lease_expires_at - Math.floor(Date.now() / 1000));
      document.getElementById("pgLease").textContent = `lease ${w.lease_id || ""} expires in ${Math.floor(left / 60)}m ${String(left % 60).padStart(2, "0")}s`;
    }
  }
  setInterval(refreshLeaseCountdown, 1000);

  window.PG = {
    setWorkloads(list) {
      workloads = Array.isArray(list) ? list : [];
      if (selectedKey && !findByKey(selectedKey)) selectedKey = null;
      renderChips(); renderInspector();
    },
    select(keyStr) { select(keyStr, true); },
  };
})();
