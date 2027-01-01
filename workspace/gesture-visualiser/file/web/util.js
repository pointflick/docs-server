// Pure formatting/math/DOM helpers shared across the web app.
// Kept dependency-free so they are unit-testable under plain `node --test`.

export function num(v, digits = 3) {
  return (Number.isFinite(v) ? v : 0).toFixed(digits);
}

export function clamp(v, lo, hi) {
  return Math.max(lo, Math.min(hi, v));
}

export function finiteNumber(v, fallback = 0) {
  return Number.isFinite(Number(v)) ? Number(v) : fallback;
}

// Fraction (0..1) or percent (>1) -> "NN%"; non-finite -> em dash.
export function mlPct(v) {
  const n = Number(v);
  if (!Number.isFinite(n)) return '—';
  return (n <= 1 ? n * 100 : n).toFixed(0) + '%';
}

// Fuzzy subsequence match: every query char must appear in order in text
// (case-insensitive). Returns a score (>0, higher = better: bonuses for
// consecutive and word-boundary hits) or -1 for no match. Empty query = 0.
export function fuzzyMatch(query, text) {
  const q = String(query || '').toLowerCase();
  const t = String(text || '').toLowerCase();
  if (!q) return 0;
  let qi = 0, score = 0, streak = 0;
  for (let i = 0; i < t.length && qi < q.length; i++) {
    if (t[i] === q[qi]) {
      streak++;
      score += 1 + streak;
      if (i === 0 || t[i - 1] === '-' || t[i - 1] === ' ' || t[i - 1] === '_') score += 3;
      qi++;
    } else {
      streak = 0;
    }
  }
  return qi === q.length ? score : -1;
}

// Persisted UI state (localStorage JSON): parse tolerates missing/corrupt
// data by falling back to {} so a bad value can never break boot.
export function parseUiState(raw) {
  try {
    const v = JSON.parse(raw);
    return v && typeof v === 'object' && !Array.isArray(v) ? v : {};
  } catch {
    return {};
  }
}

export function serializeUiState(state) {
  return JSON.stringify(state || {});
}

// Relative activity per raw stream (accel / gyro / gravity / quaternion),
// each scaled to a comparable range then normalized to shares summing to 1.
// Streams absent from a rep (legacy 6ch) contribute 0. Orthogonal to the
// silhouette score: this describes what the gesture is made of, not how
// separable it is.
export function streamShares(datas) {
  const totals = { acc: 0, gyro: 0, grav: 0, quat: 0 };
  let used = 0;
  for (const d of datas) {
    if (!d.length) continue;
    used++;
    const n = d.length;
    const mean = [0, 0, 0];
    for (const r of d) for (let a = 0; a < 3; a++) mean[a] += (Number(r[a]) || 0) / n;
    let accVar = 0, gyroSq = 0, gravVar = 0, gravN = 0, quatDeg = 0, quatN = 0;
    const gMean = [0, 0, 0];
    if (d[0].length > 8) for (const r of d) for (let a = 0; a < 3; a++) gMean[a] += (Number(r[6 + a]) || 0) / n;
    const q0 = d[0].length > 12 ? [0, 1, 2, 3].map((i) => Number(d[0][9 + i]) || 0) : null;
    for (const r of d) {
      for (let a = 0; a < 3; a++) {
        const da = (Number(r[a]) || 0) - mean[a];
        accVar += da * da;
        const gv = Number(r[3 + a]) || 0;
        gyroSq += gv * gv;
      }
      if (r.length > 8) {
        for (let a = 0; a < 3; a++) { const dg = (Number(r[6 + a]) || 0) - gMean[a]; gravVar += dg * dg; }
        gravN++;
      }
      if (q0) {
        const q = [0, 1, 2, 3].map((i) => Number(r[9 + i]) || 0);
        const dot = Math.abs(q[0] * q0[0] + q[1] * q0[1] + q[2] * q0[2] + q[3] * q0[3]);
        quatDeg += (2 * Math.acos(Math.min(1, dot)) * 180) / Math.PI;
        quatN++;
      }
    }
    totals.acc += Math.sqrt(accVar / n) / 1.0; // g deviation from mean accel
    totals.gyro += Math.sqrt(gyroSq / n) / 150; // RMS dps vs 150 dps scale
    if (gravN) totals.grav += Math.sqrt(gravVar / gravN) / 0.5;
    if (quatN) totals.quat += (quatDeg / quatN) / 90;
  }
  if (!used) return null;
  const sum = totals.acc + totals.gyro + totals.grav + totals.quat;
  if (sum <= 0) return null;
  return { acc: totals.acc / sum, gyro: totals.gyro / sum, grav: totals.grav / sum, quat: totals.quat / sum };
}

// Cross-rep statistics at one normalized time point: mean, variance,
// std, min/max and p10/p90. Used by the Inspect modal's click-to-inspect
// readout (and mirrors the backend tube envelope percentiles).
export function pointStats(values) {
  const xs = (values || []).filter((v) => Number.isFinite(Number(v))).map(Number);
  if (!xs.length) return null;
  const sorted = [...xs].sort((a, b) => a - b);
  const mean = xs.reduce((a, b) => a + b, 0) / xs.length;
  const variance = xs.reduce((a, v) => a + (v - mean) * (v - mean), 0) / xs.length;
  const pct = (q) => {
    const p = q * (sorted.length - 1);
    const lo = Math.floor(p), hi = Math.min(sorted.length - 1, lo + 1), f = p - lo;
    return sorted[lo] * (1 - f) + sorted[hi] * f;
  };
  return {
    n: xs.length, mean, variance, std: Math.sqrt(variance),
    min: sorted[0], max: sorted[sorted.length - 1],
    p10: pct(0.10), p25: pct(0.25), p50: pct(0.5), p75: pct(0.75), p90: pct(0.90),
  };
}

// Separation between two mean curves, standardized by pooled within-class
// spread: score = RMS(meanA-meanB) / RMS(pooledStd). Higher = the metric's
// typical shapes differ more relative to rep-to-rep variability.
export function curveDiff(meanA, meanB, pooledStd) {
  const n = Math.min((meanA || []).length, (meanB || []).length, (pooledStd || []).length);
  if (!n) return { rms: 0, pooled: 0, score: 0 };
  let d2 = 0, p2 = 0;
  for (let i = 0; i < n; i++) {
    const d = (Number(meanA[i]) || 0) - (Number(meanB[i]) || 0);
    const p = Number(pooledStd[i]) || 0;
    d2 += d * d;
    p2 += p * p;
  }
  const rms = Math.sqrt(d2 / n), pooled = Math.sqrt(p2 / n);
  return { rms, pooled, score: pooled > 1e-12 ? rms / pooled : (rms > 0 ? Infinity : 0) };
}

// Tiny element factory: el('span', 'cls', 'text').
export function mlEl(tag, cls, text) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (text != null) el.textContent = text;
  return el;
}
