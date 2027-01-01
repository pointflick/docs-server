"use strict";
/* Self-monitoring: polls GET /ui-api/monitor every 2s while the Dashboard
   or Process page is visible. Fuel gauges (SVG arcs) render on the
   Dashboard; the Process page adds a separate time-series panel with
   every headline Go-server metric charted side by side (last hour, 1s
   server samples, p95 dashed line, max dot, hover) and an expandable
   goroutine flame graph over a configurable window (Now / 1m / 5m / 15m
   — 5m default; server aggregates 5s stack samples, width =
   goroutine-samples, root at bottom). */
(function () {
  const { $, api, kv, fmtTime } = window.UI;
  const METRICS = [
    { k: "cpu_pct", label: "CPU", color: "#f472b6", fmt: v => v == null ? "—" : v.toFixed(1) + " %" },
    { k: "resident_mb", label: "RSS resident", color: "#7dd3fc", fmt: v => v == null ? "—" : v.toFixed(1) + " MB" },
    { k: "heap_alloc_mb", label: "Heap alloc", color: "#a78bfa", fmt: v => v == null ? "—" : v.toFixed(1) + " MB" },
    { k: "heap_sys_mb", label: "Heap sys", color: "#c084fc", fmt: v => v == null ? "—" : v.toFixed(1) + " MB" },
    { k: "goroutines", label: "Goroutines", color: "#34d399", fmt: v => v == null ? "—" : String(Math.round(v)) },
    { k: "threads", label: "OS threads", color: "#38bdf8", fmt: v => v == null ? "—" : String(Math.round(v)) },
    { k: "gc_cpu_pct", label: "GC CPU", color: "#fbbf24", fmt: v => v == null ? "—" : v.toFixed(2) + " %" }
  ];
  let flame = null, flameRects = [], flameHover = -1, last = null, tick = 0;
  let flameMeta = { samples: 0, covered: 0 };
  let flameWindow = 300; // seconds; 1 = instantaneous
  const chartHover = {};

  function pct(v, max) { return max > 0 ? Math.min(1, Math.max(0, v / max)) : 0; }
  function gaugeSVG(label, frac, valueText, sub, color) {
    const r = 34, cx = 50, cy = 46, circ = Math.PI * r;
    const ang = (-90 + frac * 180) * Math.PI / 180;
    const nx = cx + 24 * Math.cos(ang), ny = cy - 24 * Math.sin(ang);
    let ticks = "";
    for (let i = 0; i <= 4; i++) {
      const a = Math.PI - i * Math.PI / 4;
      const x1 = cx + (r - 5) * Math.cos(a), y1 = cy - (r - 5) * Math.sin(a);
      const x2 = cx + (r + 1) * Math.cos(a), y2 = cy - (r + 1) * Math.sin(a);
      ticks += `<line x1="${x1.toFixed(1)}" y1="${y1.toFixed(1)}" x2="${x2.toFixed(1)}" y2="${y2.toFixed(1)}"/>`;
    }
    return `<div class="gauge-card"><svg viewBox="0 0 100 62" role="img" aria-label="${label}">
      <path d="M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}" class="g-track"/>
      <path d="M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}" class="g-fill" stroke="${color}"
        stroke-dasharray="${(frac * circ).toFixed(1)} ${circ.toFixed(1)}"/>
      <g class="g-ticks">${ticks}</g>
      <line x1="${cx}" y1="${cy}" x2="${nx.toFixed(1)}" y2="${ny.toFixed(1)}" class="g-needle"/>
      <circle cx="${cx}" cy="${cy}" r="3.2" class="g-hub"/>
      </svg><div class="g-val">${valueText}</div><div class="g-lab">${label}</div><div class="g-sub">${sub}</div></div>`;
  }
  function renderGauges(m) {
    const el = $("monGauges"); if (!el) return;
    const gMax = Math.max(50, ...((m.series || []).map(s => s.goroutines)), m.goroutines);
    el.innerHTML = [
      gaugeSVG("CPU", pct(m.cpu_pct, 100), m.cpu_pct.toFixed(1) + " %", `of 1 core · ${m.num_cpu} cores`, "#f472b6"),
      gaugeSVG("Heap in use", pct(m.heap_alloc_mb, Math.max(m.heap_sys_mb, 0.01)),
        m.heap_alloc_mb.toFixed(1) + " MB", `of ${m.heap_sys_mb.toFixed(1)} MB sys`, "#a78bfa"),
      gaugeSVG("RSS resident", pct(m.resident_mb, Math.max(m.virtual_mb, 0.01)),
        m.resident_mb.toFixed(1) + " MB", `virt ${m.virtual_mb.toFixed(1)} MB`, "#7dd3fc"),
      gaugeSVG("Goroutines", pct(m.goroutines, gMax * 1.2), String(m.goroutines), `threads ${m.threads}`, "#34d399"),
      gaugeSVG("GC CPU", pct(m.gc_cpu_pct, 25), m.gc_cpu_pct.toFixed(2) + " %", `${m.num_gc} cycles`, "#fbbf24")
    ].join("");
  }
  function summarize(vals) {
    if (!vals.length) return {};
    const s = [...vals].sort((a, b) => a - b);
    const q = p => s[Math.min(s.length - 1, Math.floor(p * s.length))];
    return { cur: vals[vals.length - 1], avg: vals.reduce((a, b) => a + b, 0) / vals.length,
      p50: q(0.5), p95: q(0.95), max: s[s.length - 1], min: s[0], n: vals.length };
  }
  function setupCanvas(cv) {
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    const W = cv.clientWidth || 300, H = cv.clientHeight || 120;
    if (cv.width !== Math.round(W * dpr) || cv.height !== Math.round(H * dpr)) {
      cv.width = Math.round(W * dpr); cv.height = Math.round(H * dpr);
    }
    const ctx = cv.getContext("2d"); ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    return { ctx, W, H };
  }
  /* One time-series chart (all metrics shown at once in the panel grid). */
  function drawChart(metricKey) {
    const M = METRICS.find(x => x.k === metricKey); if (!M || !last) return;
    const card = document.querySelector(`[data-mchart="${metricKey}"]`); if (!card) return;
    const cv = card.querySelector("canvas");
    const { ctx, W, H } = setupCanvas(cv);
    const series = last.series || [];
    const pts = series.map(s => [s[metricKey === "cpu_pct" ? "t" : "t"], s[metricKey]]).filter(p => p[1] != null);
    const times = series.map(s => s.t);
    const curEl = card.querySelector("[data-cur]"), subEl = card.querySelector("[data-sub]");
    if (pts.length < 2) {
      ctx.fillStyle = "#7d8aa0"; ctx.font = "11px Inter,sans-serif";
      ctx.fillText("collecting samples (1/s)…", 8, H / 2);
      if (curEl) curEl.textContent = "—"; if (subEl) subEl.textContent = "collecting…";
      return;
    }
    const vals = pts.map(p => p[1]), sum = summarize(vals);
    const t1 = times[times.length - 1], span = Math.max(60, t1 - times[0]);
    const ymax = Math.max(sum.max * 1.08, 1);
    const padL = 6, padR = 44, padT = 12, padB = 18, iw = W - padL - padR, ih = H - padT - padB;
    const X = t => padL + (t - (t1 - span)) / span * iw, Y = v => padT + ih - v / ymax * ih;
    ctx.font = "10px Inter,sans-serif";
    ctx.strokeStyle = "rgba(125,138,160,.18)"; ctx.fillStyle = "#7d8aa0"; ctx.lineWidth = 1;
    [0, .5, 1].forEach(f => { const y = padT + ih * (1 - f);
      ctx.beginPath(); ctx.moveTo(padL, y); ctx.lineTo(padL + iw, y); ctx.stroke();
      ctx.fillText(M.fmt(ymax * f).replace(/ MB$/, "M"), padL + iw + 4, y + 3); });
    if (sum.p95 != null) { ctx.save(); ctx.setLineDash([4, 3]); ctx.strokeStyle = "#fbbf24";
      ctx.beginPath(); ctx.moveTo(padL, Y(sum.p95)); ctx.lineTo(padL + iw, Y(sum.p95)); ctx.stroke(); ctx.restore();
      ctx.fillStyle = "#fbbf24"; ctx.fillText("p95", padL + 2, Y(sum.p95) - 3); }
    ctx.beginPath();
    pts.forEach((p, i) => { const x = X(p[0]), y = Y(p[1]); i ? ctx.lineTo(x, y) : ctx.moveTo(x, y); });
    ctx.strokeStyle = M.color; ctx.lineWidth = 1.7; ctx.stroke();
    ctx.lineTo(X(pts[pts.length - 1][0]), padT + ih);
    ctx.lineTo(X(Math.max(times[0], t1 - span)), padT + ih); ctx.closePath();
    ctx.globalAlpha = .2; ctx.fillStyle = M.color; ctx.fill(); ctx.globalAlpha = 1;
    let mi = 0; pts.forEach((p, i) => { if (p[1] > pts[mi][1]) mi = i; });
    ctx.beginPath(); ctx.arc(X(pts[mi][0]), Y(pts[mi][1]), 3, 0, 7); ctx.fillStyle = "#fff"; ctx.fill();
    ctx.strokeStyle = M.color; ctx.lineWidth = 2; ctx.stroke();
    ctx.fillStyle = "#7d8aa0";
    ctx.fillText("-" + Math.round(span / 60) + "m", padL, H - 4);
    ctx.fillText("-" + Math.round(span / 120) + "m", padL + iw / 2 - 8, H - 4);
    ctx.fillText("now", padL + iw - 20, H - 4);
    const hov = chartHover[metricKey];
    if (hov != null && pts[hov]) {
      const x = X(pts[hov][0]), y = Y(pts[hov][1]);
      ctx.strokeStyle = "rgba(255,255,255,.5)"; ctx.beginPath(); ctx.moveTo(x, padT); ctx.lineTo(x, padT + ih); ctx.stroke();
      ctx.beginPath(); ctx.arc(x, y, 3.5, 0, 7); ctx.fillStyle = M.color; ctx.fill();
      const label = M.fmt(pts[hov][1]); ctx.font = "700 10px Inter,sans-serif";
      const tw = ctx.measureText(label).width, tx = Math.min(Math.max(x - tw / 2, padL), padL + iw - tw);
      ctx.fillStyle = "rgba(22,11,46,.92)"; ctx.fillRect(tx - 3, padT - 9, tw + 6, 13);
      ctx.fillStyle = "#fbcfe8"; ctx.fillText(label, tx, padT + 2); ctx.font = "10px Inter,sans-serif";
    }
    if (curEl) curEl.textContent = M.fmt(sum.cur);
    if (subEl) subEl.textContent = `avg ${M.fmt(sum.avg)} · p50 ${M.fmt(sum.p50)} · p95 ${M.fmt(sum.p95)} · max ${M.fmt(sum.max)} · ${sum.n} samples`;
  }
  function drawAllCharts() { METRICS.forEach(m => drawChart(m.k)); }
  function buildCharts() {
    const grid = $("tsGrid"); if (!grid || grid.dataset.built) return; grid.dataset.built = "1";
    for (const M of METRICS) {
      const card = document.createElement("div"); card.className = "tscard"; card.dataset.mchart = M.k;
      card.innerHTML = `<div class="lc"><span>${M.label}</span><b data-cur>—</b></div><canvas title="${M.label}: last hour (dashed amber = p95, dot = max)"></canvas><div class="sub" data-sub>collecting…</div>`;
      grid.appendChild(card);
      const cv = card.querySelector("canvas");
      cv.addEventListener("mousemove", e => {
        if (!last?.series?.length) return;
        const r = cv.getBoundingClientRect(), padL = 6, padR = 44, iw = r.width - padL - padR;
        const frac = Math.min(1, Math.max(0, (e.clientX - r.left - padL) / iw));
        const idx = Math.round(frac * (last.series.length - 1));
        if (chartHover[M.k] !== idx) { chartHover[M.k] = idx; drawChart(M.k); }
      });
      cv.addEventListener("mouseleave", () => { delete chartHover[M.k]; drawChart(M.k); });
    }
  }
  function flameColor(name) {
    let h = 0; for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
    const palette = ["#f97316", "#ef4444", "#ec4899", "#f59e0b", "#fb923c", "#e879f9", "#dc2626", "#f43f5e"];
    return palette[h % palette.length];
  }
  function flameDepth(n) { return n.children?.length ? 1 + Math.max(...n.children.map(flameDepth)) : 0; }
  function drawFlame() {
    const cv = $("monFlame"); if (!cv) return;
    const { ctx, W, H } = setupCanvas(cv);
    flameRects = [];
    if (!flame || !flame.value) { ctx.fillStyle = "#7d8aa0"; ctx.font = "11px Inter,sans-serif";
      ctx.fillText("no goroutine profile yet", 8, H / 2); return; }
    const depth = flameDepth(flame) + 1, rowH = Math.max(10, (H - 18) / depth), total = flame.value;
    const layout = (n, x, w, d) => {
      const y = H - 14 - (d + 1) * rowH;
      const rect = { x, y: y - rowH + 2, w, h: rowH - 2, name: n.name, value: n.value, depth: d };
      flameRects.push(rect);
      ctx.fillStyle = flameColor(n.name); ctx.globalAlpha = .88;
      ctx.fillRect(x, rect.y, Math.max(0, w - 1), rect.h); ctx.globalAlpha = 1;
      if (w > 46 && rect.h >= 11) { ctx.fillStyle = "rgba(10,0,20,.85)"; ctx.font = "9px ui-monospace,monospace";
        const t = n.name.length > 22 ? n.name.slice(0, 21) + "…" : n.name;
        ctx.fillText(t, x + 3, rect.y + rect.h / 2 + 3); }
      let cx = x;
      for (const c of (n.children || [])) { const cw = w * c.value / n.value; layout(c, cx, cw, d + 1); cx += cw; }
    };
    layout(flame, 4, W - 8, 0);
    if (flameHover >= 0 && flameRects[flameHover]) {
      const r = flameRects[flameHover];
      ctx.strokeStyle = "#fff"; ctx.lineWidth = 1.6; ctx.strokeRect(r.x, r.y, r.w, r.h);
    }
    ctx.font = "10px Inter,sans-serif";
    const win = flameMeta.samples ? ` · last ${Math.round(flameMeta.covered / 60 * 10) / 10}m, ${flameMeta.samples} samples` : " · now";
    const head = `${total} goroutine-samples · ${depth} levels${win}`;
    ctx.fillStyle = "rgba(5,7,13,.82)"; ctx.fillRect(4, 2, ctx.measureText(head).width + 8, 14);
    ctx.fillStyle = "#cbd5e1"; ctx.fillText(head, 8, 12);
  }
  function renderInfo(m) {
    const secs = s => { s = Math.round(s); const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), mm = Math.floor(s % 3600 / 60);
      return (d ? d + "d " : "") + (h ? h + "h " : "") + mm + "m " + (s % 60) + "s"; };
    kv($("monInfo"), [
      ["Version", m.version], ["PID / PPID", `${m.pid} / ${m.ppid}`],
      ["Started", fmtTime(m.started_at)], ["Uptime", secs(m.uptime_s)],
      ["Platform", `${m.goos}/${m.goarch}`], ["Go", m.go_version],
      ["CPU time (total)", m.process_cpu_seconds.toFixed(1) + " s"],
      ["Workloads", `${m.workloads.rings} rings · ${m.workloads.rx} rx · ${m.workloads.edges} edges · ${m.workloads.devices} devices`],
      ["Streams", `${m.streams.rx} rx · ${m.streams.edge} edge`]
    ]);
    kv($("monRuntime"), [
      ["Goroutines / threads", `${m.goroutines} / ${m.threads}`],
      ["GOMAXPROCS / CPUs", `${m.gomaxprocs} / ${m.num_cpu}`],
      ["Heap alloc / sys", `${m.heap_alloc_mb.toFixed(2)} / ${m.heap_sys_mb.toFixed(2)} MB`],
      ["Heap idle / inuse / released", `${m.heap_idle_mb.toFixed(2)} / ${m.heap_inuse_mb.toFixed(2)} / ${m.heap_released_mb.toFixed(2)} MB`],
      ["Heap objects", m.heap_objects], ["Stack", m.stack_mb.toFixed(2) + " MB"],
      ["Total allocated", m.total_alloc_mb.toFixed(1) + " MB"], ["Next GC target", m.next_gc_mb.toFixed(2) + " MB"],
      ["GC cycles / last / pause total", `${m.num_gc} / ${m.last_gc_ago_s.toFixed(1)}s ago / ${m.pause_total_s.toFixed(3)}s`],
      ["GC CPU", m.gc_cpu_pct.toFixed(2) + " %"]
    ]);
  }
  async function refresh(forceFlame) {
    const procPanel = document.querySelector('[data-panel="process"]');
    const dashPanel = document.querySelector('[data-panel="dashboard"]');
    const onDash = dashPanel && !dashPanel.classList.contains("hidden");
    const onProc = procPanel && !procPanel.classList.contains("hidden");
    if (!onDash && !onProc) return;
    buildCharts();
    try {
      const withFlame = forceFlame || !flame || tick % 5 === 0; tick++;
      const m = await api("/ui-api/monitor?flame=" + (withFlame ? flameWindow : 0));
      last = m;
      if (m.flame) { flame = m.flame; flameMeta = { samples: m.flame_samples || 0, covered: m.flame_window_s || 0 }; }
      renderGauges(m); if (onProc) { drawAllCharts(); drawFlame(); renderInfo(m); }
      const u = $("monUpdated"); if (u) u.textContent = "updated " + new Date().toLocaleTimeString() + ` · pid ${m.pid} · ${m.go_version}`;
      const tip = $("monFlameTip");
      if (tip && flameHover < 0) tip.textContent = flameMeta.samples
        ? `last ${Math.round(flameMeta.covered / 60 * 10) / 10}m · ${flameMeta.samples} stack samples (5s) · hover a frame · width = goroutine-samples`
        : "instantaneous stacks · hover a frame · width = goroutines through that frame";
    } catch { /* session gone — next login refresh resumes polling */ }
  }
  function setFlameExpanded(expanded) {
    const panel = $("flamePanel"); if (!panel) return;
    panel.classList.toggle("expanded", expanded);
    const lbl = $("flameExpandLbl"); if (lbl) lbl.textContent = expanded ? "Collapse" : "Expand";
    requestAnimationFrame(() => drawFlame());
  }
  function wire() {
    buildCharts();
    document.querySelectorAll("#flameWinSeg button").forEach(b => b.addEventListener("click", () => {
      document.querySelectorAll("#flameWinSeg button").forEach(x => x.classList.toggle("active", x === b));
      flameWindow = Number(b.dataset.fw); flameHover = -1;
      refresh(true);
    }));
    const expBtn = $("flameExpandBtn");
    if (expBtn) expBtn.addEventListener("click", () =>
      setFlameExpanded(!$("flamePanel").classList.contains("expanded")));
    const fv = $("monFlame");
    if (fv) {
      fv.addEventListener("dblclick", () => setFlameExpanded(!$("flamePanel").classList.contains("expanded")));
      fv.addEventListener("mousemove", e => {
        const r = fv.getBoundingClientRect(), x = e.clientX - r.left, y = e.clientY - r.top;
        let hit = -1;
        flameRects.forEach((rc, i) => { if (x >= rc.x && x <= rc.x + rc.w && y >= rc.y && y <= rc.y + rc.h) hit = i; });
        if (hit !== flameHover) {
          flameHover = hit; drawFlame();
          const tip = $("monFlameTip");
          if (tip && hit >= 0) { const rc = flameRects[hit], pct2 = flame ? (100 * rc.value / flame.value).toFixed(1) : "0";
            tip.textContent = `${rc.name} — ${rc.value} goroutine-samples (${pct2}%) · depth ${rc.depth}`; }
        }
      });
      fv.addEventListener("mouseleave", () => { flameHover = -1; drawFlame(); refresh(false); });
    }
  }
  wire();
  setInterval(() => refresh(false), 2000);
  refresh(true);
  window.Mon = { refresh, drawAllCharts, drawFlame, setFlameExpanded };
})();
