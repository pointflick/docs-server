import fs from 'fs';
const FILE = 'C:/Users/t11zw/OneDrive/Documents/projects/pilOt/kicad/tx-ir/ring/ring/ring.kicad_pcb';
const src = fs.readFileSync(FILE, 'utf8');
function parse(str) {
  let i = 0;
  function tok() {
    while (i < str.length && /\s/.test(str[i])) i++;
    if (i >= str.length) return null;
    if (str[i] === '(' || str[i] === ')') return str[i++];
    if (str[i] === '"') { let j = i + 1, r = ''; while (str[j] !== '"') { r += str[j] === '\\' ? str[j + 1] : str[j]; j += str[j] === '\\' ? 2 : 1; } i = j + 1; return { q: r }; }
    let j = i; while (j < str.length && !/[\s()]/.test(str[j])) j++;
    const a = str.slice(i, j); i = j; return a;
  }
  function n(x) { return Array.isArray(x) ? x.map(n) : (x && typeof x === 'object' ? x.q : x); }
  function bod() { const l = []; for (;;) { const t = tok(); if (t === null || t === ')') break; if (t === '(') l.push(bod()); else l.push(t); } return l; }
  const f = tok(); return n(f === '(' ? bod() : f);
}
const T = parse(src);
function walk(n_, tag, out = []) { if (!Array.isArray(n_)) return out; if (n_[0] === tag) out.push(n_); for (const c of n_) if (Array.isArray(c)) walk(c, tag, out); return out; }
const num = x => parseFloat(x) || 0;

// ---- Edge_Cuts segments/arcs/circles -> list of boundary segments
const edges = [];  // {x1,y1,x2,y2}
function addSegsFromItem(it) {
  const st = it.find(x => x[0] === 'start'), en = it.find(x => x[0] === 'end'),
        mi = it.find(x => x[0] === 'mid'), ce = it.find(x => x[0] === 'center');
  if (it[0] === 'gr_line' || it[0] === 'gr_rect') {
    const s = it.find(x => x[0] === 'start'), e = it.find(x => x[0] === 'end');
    if (it[0] === 'gr_rect') {
      edges.push({ x1: num(s[1]), y1: num(s[2]), x2: num(e[1]), y2: num(s[2]) });
      edges.push({ x1: num(e[1]), y1: num(s[2]), x2: num(e[1]), y2: num(e[2]) });
      edges.push({ x1: num(e[1]), y1: num(e[2]), x2: num(s[1]), y2: num(e[2]) });
      edges.push({ x1: num(s[1]), y1: num(e[2]), x2: num(s[1]), y2: num(s[2]) });
    } else edges.push({ x1: num(s[1]), y1: num(s[2]), x2: num(e[1]), y2: num(e[2]) });
  } else if (it[0] === 'gr_arc' && st && en && mi) {
    // approximate arc with chords through 12 points
    const pts = [st, mi, en].map(p => p ? [num(p[1]), num(p[2])] : null);
    // fit circle through 3 pts (for sampling; use quadratic bezier as fallback)
    for (let k = 0; k < 12; k++) {
      const t0 = k / 12, t1 = (k + 1) / 12;
      const B = t => {
        const u = 1 - t;
        return [u * u * pts[0][0] + 2 * u * t * pts[1][0] + t * t * pts[2][0],
                u * u * pts[0][1] + 2 * u * t * pts[1][1] + t * t * pts[2][1]];
      };
      const a = B(t0), b = B(t1);
      edges.push({ x1: a[0], y1: a[1], x2: b[0], y2: b[1] });
    }
  } else if (it[0] === 'gr_circle' && ce && en) {
    const cx = num(ce[1]), cy = num(ce[2]), r = Math.hypot(num(en[1]) - cx, num(en[2]) - cy);
    for (let k = 0; k < 36; k++) {
      const a = [cx + r * Math.cos(k / 36 * 2 * Math.PI), cy + r * Math.sin(k / 36 * 2 * Math.PI)];
      const b = [cx + r * Math.cos((k + 1) / 36 * 2 * Math.PI), cy + r * Math.sin((k + 1) / 36 * 2 * Math.PI)];
      edges.push({ x1: a[0], y1: a[1], x2: b[0], y2: b[1] });
    }
  }
}
for (const it of walk(T, 'gr_line')) if ((it.find(x => x[0] === 'layer') || [])[1] === 'Edge.Cuts') addSegsFromItem(it);
for (const it of walk(T, 'gr_arc')) if ((it.find(x => x[0] === 'layer') || [])[1] === 'Edge.Cuts') addSegsFromItem(it);
for (const it of walk(T, 'gr_rect')) if ((it.find(x => x[0] === 'layer') || [])[1] === 'Edge.Cuts') addSegsFromItem(it);
console.log(`Edge_Cuts boundary segments: ${edges.length}`);

const xs = edges.flatMap(e => [e.x1, e.x2]), ys = edges.flatMap(e => [e.y1, e.y2]);
console.log(`Outline bbox: x ${Math.min(...xs).toFixed(3)} .. ${Math.max(...xs).toFixed(3)}   y ${Math.min(...ys).toFixed(3)} .. ${Math.max(...ys).toFixed(3)}`);

const holeStats = [];
function d2Seg(px, py, s) {
  const vx = s.x2 - s.x1, vy = s.y2 - s.y1;
  const L2 = vx * vx + vy * vy;
  let t = L2 ? ((px - s.x1) * vx + (py - s.y1) * vy) / L2 : 0;
  t = Math.max(0, Math.min(1, t));
  return Math.hypot(px - (s.x1 + t * vx), py - (s.y1 + t * vy));
}
function distToEdge(px, py) {  let m = Infinity;
  for (const s of edges) { const d = d2Seg(px, py, s); if (d < m) m = d; }
  return m;
}

// ---- copper items
const items = [];  // {layer, kind, label, x, y, rEff, clearance}
for (const fp of walk(T, 'footprint')) {
  const ref = (fp.find(x => x[0] === 'property' && x[1] === 'Reference') || [])[2];
  const fAt = fp.find(x => x[0] === 'at');
  const rot = num(fAt[3] ?? 0) * Math.PI / 180, fcx = num(fAt[1]), fcy = num(fAt[2]);
  for (const p of fp.filter(c => c[0] === 'pad')) {
    const at = p.find(c => c[0] === 'at'), size = p.find(x => x[0] === 'size');
    const la = p.find(c => c[0] === 'at') && [p.find(x => x[0] === 'at')];
    const layers = (p.find(x => x[0] === 'layers') || []).slice(1);
    const lx = num(at[1]), ly = num(at[2]), prot = (num(at[3] ?? 0)) * Math.PI / 180;
    const px = fcx + lx * Math.cos(rot) - ly * Math.sin(rot);
    const py = fcy + lx * Math.sin(rot) + ly * Math.cos(rot);
    const w = num(size[1]), h = num(size[2]);
    // copper-ish radius: half of smaller dimension (conservative); +drill offset ignored
    const rEff = Math.min(w, Math.abs(h)) / 2;
    for (const L of layers.filter(l => /Cu/.test(l) && !/Mask|Paste/.test(l))) {
      const d = distToEdge(px, py) - rEff;
      if (d < 0.6) items.push({ layer: L, kind: 'pad', label: `${ref}.${p[1]}`, x: px, y: py, r: rEff, clearance: Math.max(d, 0) });
    }
  }
}
for (const v of walk(T, 'via')) {
  const at = v.find(x => x[0] === 'at'), sz = v.find(x => x[0] === 'size'), dr = v.find(x => x[0] === 'drill');
  const x = num(at[1]), y = num(at[2]), r = num(sz[1]) / 2, drill = num(dr && dr[1]) || 0;
  const dC = distToEdge(x, y);
  const d = dC - r;
  const dHole = dC - drill / 2;
  if (d < 0.6) items.push({ layer: 'via', kind: 'via', label: 'via', x, y, r, clearance: Math.max(d, 0) });
  holeStats.push({ x, y, drill, dCenter: dC, dHole, kind: v.find(c => c[0] === 'layers') ? 'blind/through?' : 'via' });
}
for (const it of [...walk(T, 'gr_line'), ...walk(T, 'gr_arc')]) {
  const la = (it.find(x => x[0] === 'layer') || [])[1];
  if (!la || !/Cu$/.test(la) || /Mask|Paste|Adhes|GuideCmt|Cmt/.test(la)) continue;
  const pts = it[0] === 'gr_line'
    ? [[it.find(x => x[0] === 'start'), it.find(x => x[0] === 'end')]]
    : [it.find(x => x[0] === 'start')].map(() => []);
  if (it[0] === 'gr_line') {
    const st = it.find(x => x[0] === 'start'), en = it.find(x => x[0] === 'end');
    const x1 = num(st[1]), y1 = num(st[2]), x2 = num(en[1]), y2 = num(en[2]);
    // sample along
    const len = Math.hypot(x2 - x1, y2 - y1), nS = Math.max(2, Math.ceil(len / 0.15));
    for (let k = 0; k <= nS; k++) {
      const t = k / nS, px = x1 + t * (x2 - x1), py = y1 + t * (y2 - y1);
      const d = distToEdge(px, py);
      if (d < 0.6) items.push({ layer: la, kind: 'track', label: `${it[0]} seg ${(x1.toFixed(1))},${(y1.toFixed(1))}→${(x2.toFixed(1))},${(y2.toFixed(1))}`, x: px, y: py, r: 0, clearance: d });
    }
  }
}
for (const z of walk(T, 'zone')) {
  const zl = (z.find(x => x[0] === 'layer') || [])[1];
  for (const fp2 of z.filter(c => c[0] === 'filled_polygon')) {
    const la = (fp2.find(x => x[0] === 'layer') || [])[1] || zl;
    let prev = null;
    for (const xy of walk(fp2, 'xy')) {
      const px = num(xy[1]), py = num(xy[2]);
      if (prev) {
        const len = Math.hypot(px - prev[0], py - prev[1]), nS = Math.max(1, Math.ceil(len / 0.2));
        for (let k = 0; k <= nS; k++) {
          const t = k / nS, q = [prev[0] + t * (px - prev[0]), prev[1] + t * (py - prev[1])];
          const d = distToEdge(q[0], q[1]);
          if (d < 0.6) items.push({ layer: la, kind: 'zone-fill', label: 'zone', x: q[0], y: q[1], r: 0, clearance: d });
        }
      }
      prev = [px, py];
    }
  }
}

// ---- report
items.sort((a, b) => a.clearance - b.clearance);
console.log(`\nItems with copper-to-edge < 0.6 mm: ${items.length}`);
const kinds = k => items.filter(i => i.kind === k).slice(0, 6);
for (const k of ['pad', 'via', 'track']) {
  console.log(`worst ${k}s:`);
  for (const it of kinds(k)) console.log(`  ${it.clearance.toFixed(3)} mm  ${it.label} @ (${it.x.toFixed(2)}, ${it.y.toFixed(2)})  layer ${it.layer}${it.r ? ' r~' + it.r.toFixed(2) : ''}`);
}
for (const th of [0.2, 0.3, 0.5]) {
  const n = items.filter(i => i.clearance < th).length;
  console.log(`count < ${th} mm: ${n}`);
}
// per-kind minima
for (const k of ['pad', 'via', 'track', 'zone-fill']) {
  const arr = items.filter(i => i.kind === k);
  if (arr.length) console.log(`min ${k}: ${Math.min(...arr.map(i => i.clearance)).toFixed(3)} mm`);
}
// ---- hole-to-outline statistics (PCBWay advisory: hole to outline >= 0.5 mm)
holeStats.sort((a, b) => a.dHole - b.dHole);
console.log(`\n--- hole-outline report (${holeStats.length} vias)`);
console.log(`drill centers closer than 0.55 mm to outline: ${holeStats.filter(h => h.dCenter < 0.55).length}`);
for (const h of holeStats.filter(h => h.dCenter < 0.55)) {
  console.log(`  drill ${h.drill.toFixed(2)} @ (${h.x.toFixed(2)}, ${h.y.toFixed(2)})  center->edge ${h.dCenter.toFixed(3)}  hole(edge)->edge ${h.dHole.toFixed(3)}`);
}
console.log(`drill edges closer than 0.5 mm to outline: ${holeStats.filter(h => h.dHole < 0.5).length}`);
