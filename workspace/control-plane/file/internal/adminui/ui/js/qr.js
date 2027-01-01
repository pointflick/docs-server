"use strict";
/* Minimal QR Code generator (byte mode, ECC level M, versions 1-6) for the
   phone-pairing link: sufficiently long codes fall back to the printed URL.
   Pure implementation of the QR model-2 encoding: Reed-Solomon over
   GF(256), block interleaving, mask evaluation by penalty score. */
(function () {
  // Per version (1..6): ECC codewords per block, [blocks, data codewords/block] groups.
  const ECC_M = [
    { ec: 10, groups: [[1, 16]] },
    { ec: 16, groups: [[1, 28]] },
    { ec: 26, groups: [[1, 44]] },
    { ec: 18, groups: [[2, 32]] },
    { ec: 24, groups: [[2, 43]] },
    { ec: 16, groups: [[4, 27]] }
  ];
  const ALIGN = [[], [6, 18], [6, 22], [6, 26], [6, 30], [6, 34]];
  const REMAINDER = [0, 7, 7, 7, 7, 7];

  const EXP = new Array(512), LOG = new Array(256);
  (() => {
    let x = 1;
    for (let i = 0; i < 255; i++) {
      EXP[i] = x; LOG[x] = i;
      x <<= 1; if (x & 0x100) x ^= 0x11d;
    }
    for (let i = 255; i < 512; i++) EXP[i] = EXP[i - 255];
  })();
  const gfMul = (a, b) => (a && b) ? EXP[LOG[a] + LOG[b]] : 0;

  function rsGenerator(deg) {
    // Coefficients highest-degree first; multiply by (x + alpha^i) each round:
    // result[j] gains poly[j] (x term), result[j+1] gains poly[j]*alpha^i.
    let poly = [1];
    for (let i = 0; i < deg; i++) {
      const next = new Array(poly.length + 1).fill(0);
      for (let j = 0; j < poly.length; j++) {
        next[j] ^= poly[j];
        next[j + 1] ^= gfMul(poly[j], EXP[i]);
      }
      poly = next;
    }
    return poly;
  }
  function rsCompute(data, ecLen) {
    const gen = rsGenerator(ecLen);
    const work = [...data, ...new Array(ecLen).fill(0)];
    for (let i = 0; i < data.length; i++) {
      const coef = work[i];
      if (!coef) continue;
      for (let j = 0; j < gen.length; j++) work[i + j] ^= gfMul(gen[j], coef);
    }
    return work.slice(data.length);
  }
  function dataCapacity(version) {
    return ECC_M[version - 1].groups.reduce((s, [n, d]) => s + n * d, 0);
  }
  function encodeData(text, version) {
    const bytes = new TextEncoder().encode(text);
    const capBits = dataCapacity(version) * 8;
    const bits = [];
    const push = (val, n) => { for (let i = n - 1; i >= 0; i--) bits.push((val >>> i) & 1); };
    push(0b0100, 4);           // byte mode
    push(bytes.length, 8);     // length (versions 1-9)
    for (const b of bytes) push(b, 8);
    if (bits.length > capBits) return null;
    push(0, Math.min(4, capBits - bits.length)); // terminator
    while (bits.length % 8) bits.push(0);
    const out = [];
    for (let i = 0; i < bits.length; i += 8)
      out.push(bits.slice(i, i + 8).reduce((a, b) => (a << 1) | b, 0));
    for (let pad = 0xec; out.length < dataCapacity(version); pad ^= 0xec ^ 0x11) out.push(pad);
    return out;
  }
  function interleave(data, version) {
    const { ec, groups } = ECC_M[version - 1];
    const blocks = [], eccs = [];
    let off = 0;
    for (const [count, dlen] of groups) {
      for (let i = 0; i < count; i++) {
        const blk = data.slice(off, off + dlen); off += dlen;
        blocks.push(blk); eccs.push(rsCompute(blk, ec));
      }
    }
    const out = [];
    const maxD = Math.max(...blocks.map(b => b.length));
    for (let i = 0; i < maxD; i++) for (const b of blocks) if (i < b.length) out.push(b[i]);
    for (let i = 0; i < ec; i++) for (const e of eccs) out.push(e[i]);
    return out;
  }
  function formatBits(mask) {
    const data = (0 << 3) | mask; // ECC level M = 00
    let rem = data;
    for (let i = 0; i < 10; i++) rem = (rem << 1) ^ ((rem >>> 9) * 0x537);
    return ((data << 10) | rem) ^ 0x5412;
  }
  function buildMatrix(version, finalBytes, mask) {
    const size = 17 + 4 * version;
    const dark = Array.from({ length: size }, () => new Array(size).fill(false));
    const reserved = Array.from({ length: size }, () => new Array(size).fill(false));
    const set = (x, y, v) => { if (x >= 0 && x < size && y >= 0 && y < size) { dark[y][x] = v; } };
    const res = (x, y) => { if (x >= 0 && x < size && y >= 0 && y < size) reserved[y][x] = true; };
    // Finder patterns + separators.
    const finder = (x0, y0) => {
      for (let dy = -1; dy <= 7; dy++) for (let dx = -1; dx <= 7; dx++) {
        const x = x0 + dx, y = y0 + dy;
        if (x < 0 || x >= size || y < 0 || y >= size) continue;
        res(x, y);
        const inRing = dx >= 0 && dx <= 6 && dy >= 0 && dy <= 6 &&
          (dx === 0 || dx === 6 || dy === 0 || dy === 6);
        const inCore = dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4;
        set(x, y, inRing || inCore);
      }
    };
    finder(0, 0); finder(size - 7, 0); finder(0, size - 7);
    // Timing patterns (only where finder patterns didn't already claim cells).
    for (let i = 0; i < size; i++) {
      if (!reserved[6][i]) { res(i, 6); set(i, 6, i % 2 === 0); }
      if (!reserved[i][6]) { res(6, i); set(6, i, i % 2 === 0); }
    }
    // Alignment patterns (2-center versions: single interior pattern).
    const centers = ALIGN[version - 1];
    for (const cy of centers) for (const cx of centers) {
      const corner = (cx === centers[0] && cy === centers[0]) ||
        (cx === centers[0] && cy === centers[centers.length - 1]) ||
        (cx === centers[centers.length - 1] && cy === centers[0]);
      if (corner && centers.length > 1) continue;
      for (let dy = -2; dy <= 2; dy++) for (let dx = -2; dx <= 2; dx++) {
        res(cx + dx, cy + dy);
        set(cx + dx, cy + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
      }
    }
    // Reserve format bits.
    for (let i = 0; i < 9; i++) { res(8, i); res(i, 8); }
    for (let i = 0; i < 8; i++) { res(size - 1 - i, 8); res(8, size - 1 - i); }
    res(8, size - 8);
    // Data placement (zigzag from bottom-right, skipping column 6).
    const bits = [];
    for (const b of finalBytes) for (let i = 7; i >= 0; i--) bits.push((b >>> i) & 1);
    for (let i = 0; i < REMAINDER[version - 1]; i++) bits.push(0);
    let bi = 0;
    for (let right = size - 1; right >= 1; right -= 2) {
      if (right === 6) right = 5;
      for (let vert = 0; vert < size; vert++) {
        for (let j = 0; j < 2; j++) {
          const x = right - j;
          const upward = ((right + 1) & 2) === 0;
          const y = upward ? size - 1 - vert : vert;
          if (!reserved[y][x]) {
            let v = bi < bits.length ? bits[bi++] === 1 : false;
            if (maskApplies(mask, x, y)) v = !v;
            dark[y][x] = v; reserved[y][x] = true;
          }
        }
      }
    }
    // Format bits (both copies) + dark module.
    const fb = formatBits(mask);
    const bit = i => ((fb >>> i) & 1) === 1;
    for (let i = 0; i <= 6; i++) set(8, i, bit(i));
    for (let i = 7; i <= 8; i++) set(8, i, bit(i));
    for (let i = 9; i <= 14; i++) set(14 - i, 8, bit(i));
    for (let i = 0; i <= 7; i++) set(size - 1 - i, 8, bit(i));
    for (let i = 8; i <= 14; i++) set(8, size - 15 + i, bit(i));
    set(8, size - 8, true);
    return dark;
  }
  function maskApplies(mask, x, y) {
    switch (mask) {
      case 0: return (y + x) % 2 === 0;
      case 1: return y % 2 === 0;
      case 2: return x % 3 === 0;
      case 3: return (y + x) % 3 === 0;
      case 4: return (Math.floor(y / 2) + Math.floor(x / 3)) % 2 === 0;
      case 5: return (y * x) % 2 + (y * x) % 3 === 0;
      case 6: return ((y * x) % 2 + (y * x) % 3) % 2 === 0;
      case 7: return ((y + x) % 2 + (y * x) % 3) % 2 === 0;
    }
    return false;
  }
  function penalty(m) {
    const size = m.length;
    let score = 0;
    const runScore = line => {
      let s = 0, run = 1;
      for (let i = 1; i <= line.length; i++) {
        if (i < line.length && line[i] === line[i - 1]) run++;
        else { if (run >= 5) s += 3 + (run - 5); run = 1; }
      }
      return s;
    };
    for (let y = 0; y < size; y++) score += runScore(m[y]);
    for (let x = 0; x < size; x++) score += runScore(m.map(r => r[x]));
    for (let y = 0; y < size - 1; y++) for (let x = 0; x < size - 1; x++)
      if (m[y][x] === m[y][x + 1] && m[y][x] === m[y + 1][x] && m[y][x] === m[y + 1][x + 1]) score += 3;
    const pat = [1, 0, 1, 1, 1, 0, 1];
    const patScore = line => {
      let s = 0;
      for (let i = 0; i + 7 <= line.length; i++) {
        let match = true;
        for (let j = 0; j < 7; j++) if ((line[i + j] ? 1 : 0) !== pat[j]) { match = false; break; }
        const before = i >= 4 && line.slice(i - 4, i).every(v => !v);
        const after = i + 11 <= line.length && line.slice(i + 7, i + 11).every(v => !v);
        if (match && (before || after)) s += 40;
      }
      return s;
    };
    for (let y = 0; y < size; y++) score += patScore(m[y]);
    for (let x = 0; x < size; x++) score += patScore(m.map(r => r[x]));
    let darkCount = 0;
    for (const row of m) for (const v of row) if (v) darkCount++;
    const total = size * size;
    const k = Math.ceil(Math.abs(darkCount * 20 - total * 10) / total) - 1;
    score += Math.max(0, k) * 10;
    return score;
  }
  function encode(text) {
    for (let version = 1; version <= 6; version++) {
      const data = encodeData(text, version);
      if (!data) continue;
      const finalBytes = interleave(data, version);
      let best = null, bestScore = Infinity;
      for (let mask = 0; mask < 8; mask++) {
        const matrix = buildMatrix(version, finalBytes, mask);
        const sc = penalty(matrix);
        if (sc < bestScore) { bestScore = sc; best = { matrix, version, mask }; }
      }
      return best;
    }
    return null;
  }
  function svg(text) {
    const enc = encode(text);
    if (!enc) return null;
    const size = enc.matrix.length, q = 4, dim = size + 2 * q;
    let path = "";
    for (let y = 0; y < size; y++) for (let x = 0; x < size; x++)
      if (enc.matrix[y][x]) path += `M${x + q} ${y + q}h1v1h-1z`;
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${dim} ${dim}" role="img" aria-label="QR code: ${text.replace(/"/g, "&quot;")}" style="width:100%;height:auto;display:block;background:#fff"><rect width="${dim}" height="${dim}" fill="#fff"/><path d="${path}" fill="#111"/></svg>`;
  }
  const api = { encode, svg };
  if (typeof window !== "undefined") window.QR = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})();
