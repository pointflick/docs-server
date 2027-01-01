#!/usr/bin/env node
// ring board audit — geometry & consistency scan for ring.kicad_pcb
//
// Complements ring_footprint_audit.py: that one checks footprints/lands, this
// one checks copper consistency, zones, clearances, drills and DNP inventory.
// Connectivity authority remains `kicad-cli pcb drc --schematic-parity`
// (run_board_checks.cmd chains both). Findings here for nets claimed "split"
// should be cross-checked there before treating as real: KiCad joins pads
// through zone fills (thermal reliefs), which a track-graph cannot model.
//
// Usage:
//   node ring_board_audit.mjs [--pcb PATH] [--clearance 0.075] [--verbose]
//
// Exit codes: 0 clean, 1 any *** finding, 3 tooling/path error.

import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));

const argv = process.argv.slice(2);
function arg(name, def) {
  const i = argv.indexOf(name);
  return i >= 0 && i + 1 < argv.length ? argv[i + 1] : def;
}
const hasFlag = n => argv.includes(n);
const PCB = path.resolve(arg('--pcb', path.resolve(__dirname, '..', 'ring.kicad_pcb')));
const CLEAR = parseFloat(arg('--clearance', '0.075'));
const VERBOSE = hasFlag('--verbose');
if (!fs.existsSync(PCB)) { console.error(`error: PCB not found: ${PCB}`); process.exit(3); }

/* ---------------- s-expression parser ---------------- */
function parse(src) {
  let i = 0;
  function token() {
    while (i < src.length && /\s/.test(src[i])) i++;
    if (i >= src.length) return null;
    if (src[i] === '(' || src[i] === ')') return src[i++];
    if (src[i] === '"') {
      let j = i + 1, s = '';
      while (src[j] !== '"') { if (src[j] === '\\') { s += src[j + 1]; j += 2; } else s += src[j++]; }
      i = j + 1; return { str: s };
    }
    let j = i;
    while (j < src.length && !/[\s()]/.test(src[j])) j++;
    const a = src.slice(i, j); i = j; return a;
  }
  function norm(x) {
    if (Array.isArray(x)) return x.map(norm);
    if (x && typeof x === 'object' && 'str' in x) return x.str;
    return x;
  }
  function body() {
    const list = [];
    for (;;) {
      const x = token();
      if (x === null || x === ')') break;
      if (x === '(') list.push(body()); else list.push(x);
    }
    return list;
  }
  const first = token();
  return norm(first === '(' ? body() : first);
}
const CLS = parse(fs.readFileSync(PCB, 'utf8'));
function walk(n, tag, out = []) {
  if (!Array.isArray(n)) return out;
  if (n[0] === tag) out.push(n);
  for (const c of n) if (Array.isArray(c)) walk(c, tag, out);
  return out;
}
const num = (c, d = 0) => (typeof c === 'string' ? parseFloat(c) : d);
const EPS = 0.03;

const nets = {};
for (const nn of walk(CLS, 'net')) if (nn[1] !== undefined && nn[2] !== undefined) nets[String(nn[1])] = nn[2];
const netName = id => nets[String(id)] || String(id);

/* ---------------- collect electrical items ---------------- */
const pads = [];      // oriented rects
const gauges = [];    // net-less paste-only pads (KiCad-10 style paste gauges)
for (const fp of walk(CLS, 'footprint')) {
  let reference = null, isDNP = false;
  for (const n of fp) if (Array.isArray(n) && n[0] === 'property' && n[1] === 'Reference') reference = n[2];
  for (const n of fp) if (Array.isArray(n) && n[0] === 'attr') for (const a of n.slice(1)) if (a === 'dnp') isDNP = true;
  const fpAt = fp.find(n => Array.isArray(n) && n[0] === 'at');
  const fx = num(fpAt[1]), fy = num(fpAt[2]), frot = num(fpAt[3] ?? 0);
  for (const p of fp.filter(n => Array.isArray(n) && n[0] === 'pad')) {
    const pAt = p.find(n => Array.isArray(n) && n[0] === 'at');
    const lx = num(pAt[1]), ly = num(pAt[2]), prot = num(pAt[3] ?? 0);
    const r = frot * Math.PI / 180;
    const cx = fx + lx * Math.cos(r) + ly * Math.sin(r);
    const cy = fy - lx * Math.sin(r) + ly * Math.cos(r);
    const size = p.find(n => Array.isArray(n) && n[0] === 'size');
    const w = num(size[1]), h = num(size[2]);
    const netN = p.find(n => Array.isArray(n) && n[0] === 'net');
    const layers = (p.find(n => Array.isArray(n) && n[0] === 'layers') || []).slice(1).map(String);
    const drillN = p.find(n => Array.isArray(n) && n[0] === 'drill');
    const pad = {
      ref: reference, pad: p[1], x: cx, y: cy, w, h, rotAbs: frot + prot,
      net: netN ? netName(netN[1]) : null,
      layers, drill: drillN ? num(drillN[1]) : 0, dnp: isDNP,
    };
    pads.push(pad);
    if (pad.net === null || pad.net === '0') gauges.push(pad);
  }
}
const tracks = []; // arcs split into two half-pieces (joined at mid)
for (const s of walk(CLS, 'segment'))
  tracks.push({ x1: num(s[1][1]), y1: num(s[1][2]), x2: num(s[2][1]), y2: num(s[2][2]), w: num(s[3][1]), layer: s[4][1], net: netName(s[5][1]) });
for (const a of walk(CLS, 'arc')) {
  const start = a.find(n => Array.isArray(n) && n[0] === 'start');
  const mid = a.find(n => Array.isArray(n) && n[0] === 'mid');
  const end = a.find(n => Array.isArray(n) && n[0] === 'end');
  const w = num((a.find(n => Array.isArray(n) && n[0] === 'width') || [])[1]);
  const layer = (a.find(n => Array.isArray(n) && n[0] === 'layer') || [])[1];
  const net = netName((a.find(n => Array.isArray(n) && n[0] === 'net') || [])[1]);
  if (start && mid && end) {
    tracks.push({ x1: num(start[1]), y1: num(start[2]), x2: num(mid[1]), y2: num(mid[2]), w, layer, net, arc: true });
    tracks.push({ x1: num(mid[1]), y1: num(mid[2]), x2: num(end[1]), y2: num(end[2]), w, layer, net, arc: true });
  }
}
const vias = [];
for (const v of walk(CLS, 'via')) {
  const at = v.find(n => Array.isArray(n) && n[0] === 'at');
  vias.push({
    x: num(at[1]), y: num(at[2]),
    r: num((v.find(n => Array.isArray(n) && n[0] === 'size'))[1]) / 2,
    drill: num((v.find(n => Array.isArray(n) && n[0] === 'drill'))[1]),
    layers: (v.find(n => Array.isArray(n) && n[0] === 'layers')).slice(1),
    net: netName((v.find(n => Array.isArray(n) && n[0] === 'net'))[1]),
  });
}
console.log(`board: ${pads.length} pads, ${tracks.length} track pieces, ${vias.length} vias, ${walk(CLS, 'footprint').length} footprints`);
let findings = 0;

/* ---------------- union-find connectivity (advisory only) ---------------- */
const parent = {}; let uid = 0;
const find = x => parent[x] === x ? x : (parent[x] = find(parent[x]));
const uni = (a, b) => { parent[find(a)] = find(b); };
const mkNode = tag => { const k = tag + (uid++); parent[k] = k; return k; };

const netPads = {}, netTracks = {}, netVias = {};
for (const p of pads) if (p.net && p.net !== '0') (netPads[p.net] ||= []).push(p);
for (const t of tracks) (netTracks[t.net] ||= []).push(t);
for (const v of vias) (netVias[v.net] ||= []).push(v);

// physical span of a via: a via listed "F.Cu".."B.Cu" is a through via and its
// barrel passes through every inner layer between the two ends (the s-expr
// layers list never names inner layers for through vias).
const STACK = ['F.Cu', 'In1.Cu', 'In2.Cu', 'B.Cu'];
const viaSpan = v => {
  const a = STACK.indexOf(v.layers[0]), b = STACK.indexOf(v.layers[v.layers.length - 1]);
  if (a < 0 || b < 0) return new Set(v.layers);
  const [lo, hi] = a <= b ? [a, b] : [b, a];
  return new Set(lo <= b && a <= hi ? STACK.slice(Math.min(a, b), Math.max(a, b) + 1) : v.layers);
};
const viaSpans = (v, layer) => viaSpan(v).has(layer);
for (const p of pads) if (p.net && p.net !== '0') p.node = mkNode('pad');
const trkEnds = [];
for (const t of tracks) trkEnds.push({ t, na: mkNode('tp'), nb: mkNode('tp') });
const viaNodes = new Map();
for (const v of vias) viaNodes.set(v, mkNode('via'));

function distPointSeg(x, y, x1, y1, x2, y2) {
  const dx = x2 - x1, dy = y2 - y1; const L2 = dx * dx + dy * dy;
  let t = L2 ? ((x - x1) * dx + (y - y1) * dy) / L2 : 0;
  t = Math.max(0, Math.min(1, t));
  return Math.hypot(x - (x1 + t * dx), y - (y1 + t * dy));
}
const padTouch = (px, py, pad, extra = 0.05) => {
  const th = pad.rotAbs * Math.PI / 180, c = Math.cos(th), s = Math.sin(th);
  const dx = px - pad.x, dy = py - pad.y;
  const rx = dx * c + dy * s, ry = -dx * s + dy * c;
  return (Math.max(0, Math.abs(rx) - pad.w / 2) ** 2 + Math.max(0, Math.abs(ry) - pad.h / 2) ** 2) <= extra ** 2;
};
const padOnLayers = (p, ls) => p.layers.some(pl => ls.some(l => String(pl) === l || String(pl).includes(l) || String(pl) === '*'));

// GND pour polygons per layer (thermal connectivity is what KiCad proves; we
// can only note which pads reach the pour directly)
const pourPolys = {};
for (const z of walk(CLS, 'zone')) {
  const net = z.find(n => Array.isArray(n) && n[0] === 'net');
  if (!net || netName(net[1]) !== 'GND') continue;
  for (const fp of z.filter(n => Array.isArray(n) && n[0] === 'filled_polygon')) {
    const layer = (fp.find(n => Array.isArray(n) && n[0] === 'layer') || [])[1] || '?';
    const pts = fp.find(n => Array.isArray(n) && n[0] === 'pts');
    const coords = pts ? pts.filter(x => Array.isArray(x) && x[0] === 'xy').map(x => [num(x[1]), num(x[2])]) : [];
    if (coords.length > 2) (pourPolys[layer] ||= []).push(coords);
  }
}
function inPour(layer, x, y) {
  for (const poly of pourPolys[layer] || []) if (pointInPoly(x, y, poly)) return true;
  return false;
}
function pointInPoly(x, y, poly) {
  let inside = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const [xi, yi] = poly[i], [xj, yj] = poly[j];
    if (((yi > y) !== (yj > y)) && (x < (xj - xi) * (y - yi) / (yj - yi) + xi)) inside = !inside;
  }
  return inside;
}

for (const e of trkEnds) uni(e.na, e.nb);
for (const e of trkEnds) {
  const t = e.t;
  for (const p of netPads[t.net] || []) {
    if (padTouch(t.x1, t.y1, p)) uni(e.na, p.node);
    if (padTouch(t.x2, t.y2, p)) uni(e.nb, p.node);
    if (distPointSeg(p.x, p.y, t.x1, t.y1, t.x2, t.y2) <= 0.02) uni(e.na, p.node);
  }
  for (const v of netVias[t.net] || []) {
    if (!viaSpans(v, t.layer)) continue;
    if (distPointSeg(v.x, v.y, t.x1, t.y1, t.x2, t.y2) <= v.r + 0.02) uni(e.na, viaNodes.get(v));
  }
  for (const f of trkEnds) {
    if (f === e || f.t.net !== t.net || f.t.layer !== t.layer) continue;
    const lim = (f.t.w + t.w) / 2 + EPS;
    if (distPointSeg(t.x1, t.y1, f.t.x1, f.t.y1, f.t.x2, f.t.y2) <= lim) uni(e.na, f.na);
    if (distPointSeg(t.x2, t.y2, f.t.x1, f.t.y1, f.t.x2, f.t.y2) <= lim) uni(e.nb, f.na);
    if (lim && distPointSeg(f.t.x1, f.t.y1, t.x1, t.y1, t.x2, t.y2) <= lim) uni(e.na, f.na);
    if (lim && distPointSeg(f.t.x2, f.t.y2, t.x1, t.y1, t.x2, t.y2) <= lim) uni(e.na, f.na);
  }
}
for (const v of vias) {
  const n = viaNodes.get(v);
  for (const e of trkEnds) {
    if (e.t.net !== v.net) continue;
    if (!viaSpans(v, e.t.layer)) continue;
    if (distPointSeg(v.x, v.y, e.t.x1, e.t.y1, e.t.x2, e.t.y2) <= v.r + 0.02) uni(n, e.na);
  }
  for (const p of netPads[v.net] || [])
    if (padTouch(v.x, v.y, p) && padOnLayers(p, [...viaSpan(v)])) uni(n, p.node);
  for (const o of vias) {
    if (o === v || o.net !== v.net) continue;
    const overlap = [...viaSpan(v)].some(l => viaSpan(o).has(l));
    if (overlap && Math.hypot(o.x - v.x, o.y - v.y) <= v.r + o.r + 0.02) uni(n, viaNodes.get(o));
  }
}

/* ---------------- A. connectivity islands (advisory) ---------------- */
console.log('\n===== A. ISLAND SUMMARY (advisory — verify with kicad-cli DRC) =====');
const allNets = new Set([...Object.keys(netPads), ...Object.keys(netTracks), ...Object.keys(netVias)]);
let islandFlag = 0;
for (const net of [...allNets].sort()) {
  if (net.startsWith('unconnected-')) continue;
  const P = netPads[net] || [];
  const comps = new Map();
  for (const p of P) comps.set(find(p.node), (comps.get(find(p.node)) || 0) + 1);
  if (P.length > 1 && comps.size > 1) {
    islandFlag++;
    const parts = [];
    for (const root of comps.keys()) {
      const PL = P.filter(p => find(p.node) === root);
      let pourTag = '';
      if (net === 'GND') {
        const viaInPour = vias.some(v => viaNodes.has(v) && find(viaNodes.get(v)) === root &&
          [...viaSpan(v)].some(L => pourPolys[L] && inPour(L, v.x, v.y)));
        const directPad = PL.some(p => p.layers.filter(l => ['F.Cu', 'In1.Cu', 'In2.Cu', 'B.Cu'].includes(l)).some(l => inPour(l, p.x, p.y)));
        pourTag = viaInPour || directPad ? ' (bridged by pour)' : ' *** nothing touches GND pour ***';
      }
      parts.push(`[${PL.map(p => p.ref + '.' + p.pad).join(', ')}]${pourTag}`);
    }
    console.log(`island-split "${net}": ${parts.join(' vs ')}`);
    if (VERBOSE) console.log(`  (kicad-cli DRC is the authority: zone thermal reliefs bridge these in a track-graph check)`);
  }
}
if (!islandFlag) console.log('none — every net\'s pads sit on one track-graph island ✓');

/* ---------------- B. floating vias ---------------- */
console.log('\n===== B. FLOATING / DEAD-END VIAS =====');
let floatVias = 0;
for (const net of [...allNets].sort()) {
  const V = netVias[net] || [], T = netTracks[net] || [], P = netPads[net] || [];
  for (const v of V) {
    const near = x => distPointSeg(v.x, v.y, x.x1, x.y1, x.x2, x.y2) <= v.r + x.w / 2 + EPS;
    const span = [...viaSpan(v)];
    const touchesAny = span.some(L =>
      T.some(t => t.layer === L && near(t)) ||
      P.some(p => padOnLayers(p, [L]) && padTouch(v.x, v.y, p)) ||
      (net === 'GND' && pourPolys[L] && inPour(L, v.x, v.y)));
    if (net === 'GND' && touchesAny) continue;
    // non-GND via is floating when no same-net copper exists on ANY span layer
    const copperAt = L => T.some(t => t.layer === L && near(t)) || P.some(p => padOnLayers(p, [L]) && padTouch(v.x, v.y, p));
    const dead = [...viaSpan(v)].every(L => !copperAt(L));
    if (dead) {
      floatVias++; findings++;
      console.log(`*** floating via: (${v.x.toFixed(2)},${v.y.toFixed(2)}) net ${net} layers ${v.layers.join('>')}`);
    }
  }
}
// vias touching only one neighbor = dead-end via (legal but suspicious)
let deadEnd = 0;
for (const net of [...allNets].sort()) {
  if (net.startsWith('unconnected-')) continue;
  const V = netVias[net] || [];
  for (const v of V) {
    let contacts = 0;
    for (const t of netTracks[net] || [])
      if (viaSpans(v, t.layer))
        if (distPointSeg(v.x, v.y, t.x1, t.y1, t.x2, t.y2) <= v.r + t.w / 2 + EPS) { contacts++; break; }
    if (!contacts) for (const p of netPads[net] || [])
      if (padTouch(v.x, v.y, p) && padOnLayers(p, [...viaSpan(v)])) { contacts++; break; }
    if (!contacts) for (const o of V)
      if (o !== v && viaSpan(v).some(l => viaSpan(o).has(l)) && Math.hypot(o.x - v.x, o.y - v.y) <= v.r + o.r + EPS) { contacts++; break; }
    if (!contacts) for (const L of viaSpan(v))
      if (net === 'GND' && pourPolys[L] && inPour(L, v.x, v.y)) { contacts++; break; }
    if (contacts === 0) { deadEnd++; console.log(`*** via with zero contacts: (${v.x.toFixed(2)},${v.y.toFixed(2)}) net ${net} layers ${v.layers.join('>')}`); }
  }
}
if (!floatVias && !deadEnd) console.log('none ✓');
if (VERBOSE && !floatVias && !deadEnd) {
  const oneSided = vias.filter(v => !netPads[v.net]?.some(p => padTouch(v.x, v.y, p) && padOnLayers(p, [...viaSpan(v)])));
  if (oneSided.length) console.log(`  (${oneSided.length} vias touch no same-net pad — fine if fed by tracks)`);
}

/* ---------------- C. dangling track legs ---------------- */
console.log('\n===== C. DANGLING TRACK LEGS (copy-paste remnants?) =====');
let dang = 0;
for (const net of [...allNets].sort()) {
  if (net.startsWith('unconnected-')) continue;
  const P = netPads[net] || [];
  if (!P.length) {
    for (const t of netTracks[net] || []) { dang++; findings++; console.log(`*** no-pad net "${net}": (${t.x1.toFixed(2)},${t.y1.toFixed(2)})-(${t.x2.toFixed(2)},${t.y2.toFixed(2)}) L=${t.layer}`); }
  }
  const rootHasPads = new Map();
  for (const p of P) rootHasPads.set(find(p.node), true);
  for (const e of trkEnds) {
    if (e.t.net !== net) continue;
    if (!rootHasPads.get(find(e.na))) { dang++; findings++; console.log(`*** dangling leg "${net}": (${e.t.x1.toFixed(2)},${e.t.y1.toFixed(2)})-(${e.t.x2.toFixed(2)},${e.t.y2.toFixed(2)}) w${e.t.w} L=${e.t.layer}`); }
  }
}
if (!dang) console.log('none ✓');

/* ---------------- D. clearance hotspots ---------------- */
console.log(`\n===== D. CLEARANCE < ${CLEAR} (same layer, different nets) =====`);
function segPairMin(a, b) {
  return Math.min(
    distPointSeg(a.x1, a.y1, b.x1, b.y1, b.x2, b.y2),
    distPointSeg(a.x2, a.y2, b.x1, b.y1, b.x2, b.y2),
    distPointSeg(b.x1, b.y1, a.x1, a.y1, a.x2, a.y2),
    distPointSeg(b.x2, b.y2, a.x1, a.y1, a.x2, a.y2),
  ) - (a.w + b.w) / 2;
}
function segToOBB(pad, t) {
  const d = (x, y) => {
    const th = pad.rotAbs * Math.PI / 180, c = Math.cos(th), s = Math.sin(th);
    const dx = x - pad.x, dy = y - pad.y;
    const rx = dx * c + dy * s, ry = -dx * s + dy * c;
    const ox = Math.max(0, Math.abs(rx) - pad.w / 2), oy = Math.max(0, Math.abs(ry) - pad.h / 2);
    return Math.hypot(ox, oy) - t.w / 2;
  };
  return Math.min(d(t.x1, t.y1), d(t.x2, t.y2));
}
function obbDist(p, q) {
  const mk = r => ({ c: Math.cos(r.rotAbs * Math.PI / 180), s: Math.sin(r.rotAbs * Math.PI / 180), hw: r.w / 2, hh: r.h / 2, x: r.x, y: r.y });
  const A = mk(p), B = mk(q);
  const sat = (a, b) => {
    const axes = [[a.c, a.s], [-a.s, a.c], [b.c, b.s], [-b.s, b.c]];
    const dx = b.x - a.x, dy = b.y - a.y;
    let worst = -Infinity;
    for (const [ax, ay] of axes) {
      const proj = Math.abs(dx * ax + dy * ay);
      const ra = a.hw * Math.abs(a.c * ax + a.s * ay) + a.hh * Math.abs(-a.s * ax + a.c * ay);
      const rb = b.hw * Math.abs(b.c * ax + b.s * ay) + b.hh * Math.abs(-b.s * ax + b.c * ay);
      worst = Math.max(worst, proj - ra - rb);
    }
    return Math.max(0, worst);
  };
  return Math.min(sat(A, B), sat(B, A));
}
const tt = [], tp = [], pp = [];
for (const [layer, arr] of Object.entries(tracks.reduce((m, t) => ((m[t.layer] ||= []).push(t), m), {}))) {
  for (let i = 0; i < arr.length; i++) {
    for (let j = i + 1; j < arr.length; j++) {
      const a = arr[i], b = arr[j];
      if (!a.net || !b.net || a.net === b.net) continue;
      const gap = segPairMin(a, b);
      if (gap < CLEAR) tt.push({ layer, gap, d: `${a.net} <-> ${b.net} @(${b.x1.toFixed(1)},${b.y1.toFixed(1)})` });
    }
    const t = arr[i];
    for (const p of pads) {
      if (p.ref === t.net || !p.net || p.net === t.net || p.net === '0') continue;
      if (!padOnLayers(p, [layer])) continue;
      const gap = segToOBB(p, t);
      if (gap < CLEAR - 0.001) tp.push({ layer, gap, d: `${t.net} -> ${p.ref}.${p.pad}(${p.net}) @(${p.x.toFixed(2)},${p.y.toFixed(2)})` });
    }
  }
}
for (let i = 0; i < pads.length; i++) {
  const p = pads[i];
  if (!p.net || p.net === '0') continue;
  for (let j = i + 1; j < pads.length; j++) {
    const q = pads[j];
    if (!q.net || q.net === p.net || q.net === '0' || q.ref === p.ref) continue;
    if (!q.layers.some(l => p.layers.some(m => m === l || l === '*' || m === '*'))) continue;
    const d = obbDist(p, q);
    if (d < CLEAR) pp.push({ gap: d, d: `${p.ref}.${p.pad}(${p.net}) <--> ${q.ref}.${q.pad}(${q.net})` });
  }
}
const show = (list, k) => {
  for (const h of list) console.log(`${k} ${h.layer || ''} gap=${h.gap.toFixed(3)} ${h.d}`);
  console.log(`${k}: ${list.length}`);
};
show(tt, 'track-track');
show(tp, 'track-pad  ');
show(pp, 'pad-pad    ');

/* ---------------- E. drills / annular ---------------- */
console.log('\n===== E. DRILLS & ANNULAR RINGS =====');
console.log('via drill/pad sizes:', JSON.stringify(vias.reduce((m, v) => { const k = `${v.drill}/${(v.r * 2).toFixed(2)}`; m[k] = (m[k] || 0) + 1; return m; }, {})));
const padDrills = pads.filter(p => p.drill);
console.log('pads with drill (through-hole parts):', padDrills.length ? JSON.stringify(padDrills.reduce((m, p) => { const k = p.ref; m[k] = (m[k] || 0) + 1; return m; }, {})) : 'none (all SMD) ✓');

/* ---------------- F. RF keepout spot-checks (ring-specific) ---------------- */
console.log('\n===== F. In1 GND POUR vs ANT1 KEEPOUT =====');
const gndFills = Object.entries(pourPolys).flatMap(([l, ps]) => ps.map(p => ({ l, p })));
console.log(`GND filled polygons: ${gndFills.length} on layers ${[...new Set(gndFills.map(g => g.l))].join(',')}`);
if (gndFills.length) {
  const tests = [
    ['antenna keepout center (2.0,1.3)', 2.0, 1.3, true],
    ['ANT1.2 pad area (3.85,1.25)', 3.85, 1.25, true],
    ['should be solid (20,4)', 20, 4, false],
    ['should be solid (45,4.5)', 45, 4.5, false],
  ];
  for (const [label, x, y, expectVoid] of tests) {
    const inside = gndFills.some(g => g.l.includes('In1') && pointInPoly(x, y, g.p));
    const verdict = inside ? 'copper' : 'void';
    const ok = (expectVoid && !inside) || (!expectVoid && inside);
    console.log(`  ${label}: ${verdict} ${ok ? 'EXPECTED ✓' : '*** UNEXPECTED ***'}`);
    if (!ok) findings++;
  }
} else { console.log('*** no GND pour fills found'); findings++; }

/* ---------------- G. inventory: paste gauges, DNP, net-less pads ---------------- */
console.log('\n===== G. INVENTORY =====');
const gaugeByRef = gauges.reduce((m, p) => (m[p.ref] = (m[p.ref] || 0) + 1, m), {});
console.log(`net-less paste-gauge pads (KiCad-10 style, intentional): ${gauges.length} on ${Object.keys(gaugeByRef).length} refs: ${JSON.stringify(gaugeByRef)}`);
const dnps = pads.reduce((m, p) => (p.dnp && (m[p.ref] = 1), m), {});
console.log(`DNP footprints in PCB file: ${Object.keys(dnps).join(', ') || 'none'}`);
const unconn = pads.filter(p => p.net && p.net.startsWith('unconnected-'));
console.log(`NC pads (unconnected-<pin> convention): ${unconn.map(p => p.ref + '.' + p.pad).join(', ') || 'none'}`);

console.log(`\n===== RESULT: ${findings} finding(s) =====`);
process.exit(findings ? 1 : 0);
