import test from 'node:test';
import assert from 'node:assert/strict';

import { clamp, curveDiff, finiteNumber, fuzzyMatch, mlPct, num, parseUiState, pointStats, serializeUiState, streamShares } from '../web/util.js';
import { ML_ICONS, mlIcon, setBtnIcon } from '../web/icons.js';

test('clamp bounds values', () => {
  assert.equal(clamp(5, 0, 10), 5);
  assert.equal(clamp(-1, 0, 10), 0);
  assert.equal(clamp(11, 0, 10), 10);
});

test('num formats with digits and guards non-finite', () => {
  assert.equal(num(1.23456), '1.235');
  assert.equal(num(1.2, 1), '1.2');
  assert.equal(num(NaN), '0.000');
  assert.equal(num(undefined), '0.000');
});

test('finiteNumber coerces or falls back', () => {
  assert.equal(finiteNumber('2.5'), 2.5);
  assert.equal(finiteNumber('x', 7), 7);
  assert.equal(finiteNumber(undefined), 0);
});

test('mlPct handles fraction, percent, and junk', () => {
  assert.equal(mlPct(0.82), '82%');
  assert.equal(mlPct(82), '82%');
  assert.equal(mlPct(0), '0%');
  assert.equal(mlPct(NaN), '—');
});

test('icons render named svg and degrade on unknown names', () => {
  assert.ok(mlIcon('record').includes('btn-icon icon-record'));
  assert.ok(mlIcon('record').includes('<svg'));
  assert.ok(mlIcon('nope').includes('btn-icon icon-nope'));
  assert.equal(mlIcon('nope').includes('<svg'), false);
  for (const name of ['record', 'play', 'stop', 'trash', 'plus', 'loop', 'reset', 'train', 'model', 'detect', 'pencil', 'search', 'close', 'link', 'acc', 'cached', 'grav', 'quat', 'chart']) {
    assert.ok(ML_ICONS[name], `missing icon ${name}`);
  }
  const btn = { innerHTML: '' };
  setBtnIcon(btn, 'play', 'Play');
  assert.ok(btn.innerHTML.includes('Play'));
  assert.ok(btn.innerHTML.includes('icon-play'));
});

test('ui state parse/serialize round-trips and tolerates junk', () => {
  assert.deepEqual(parseUiState('{"mlTab":"detect","gridMode":"velocity"}'), { mlTab: 'detect', gridMode: 'velocity' });
  assert.deepEqual(parseUiState(serializeUiState({ a: 1 })), { a: 1 });
  assert.deepEqual(parseUiState('not json'), {});
  assert.deepEqual(parseUiState(null), {});
  assert.deepEqual(parseUiState('[1,2]'), {});
  assert.deepEqual(parseUiState('42'), {});
});

test('streamShares normalizes per-stream activity and handles missing streams', () => {
  // Gyro-dominant 6-channel rep (no gravity/quaternion): gyro share wins, others 0.
  const gyroRep = Array.from({ length: 10 }, (_, i) => [Math.sin(i), 0, 1, 200, 0, 0]);
  const s1 = streamShares([gyroRep]);
  assert.ok(s1.gyro > s1.acc && s1.gyro > 0.5, JSON.stringify(s1));
  assert.equal(s1.grav, 0);
  assert.equal(s1.quat, 0);
  assert.ok(Math.abs(s1.acc + s1.gyro + s1.grav + s1.quat - 1) < 1e-9);
  // 13-channel rotating rep: quaternion travel and gravity deviation register.
  const rotRep = Array.from({ length: 20 }, (_, i) => {
    const th = (i / 19) * Math.PI / 2;
    return [0, 0, 1, 0, 0, 90, 0, Math.sin(th), Math.cos(th), Math.cos(th / 2), 0, 0, Math.sin(th / 2)];
  });
  const s2 = streamShares([rotRep]);
  assert.ok(s2.quat > 0 && s2.grav > 0, JSON.stringify(s2));
  assert.equal(streamShares([]), null);
  assert.equal(streamShares([[]]), null);
});

test('pointStats summarizes a cross-rep time point', () => {
  const s = pointStats([10, 20, 30, 40]);
  assert.equal(s.n, 4);
  assert.equal(s.mean, 25);
  assert.equal(s.variance, 125); // ((15)^2+(5)^2+(5)^2+(15)^2)/4
  assert.ok(Math.abs(s.std - Math.sqrt(125)) < 1e-9);
  assert.equal(s.min, 10);
  assert.equal(s.max, 40);
  assert.ok(s.p10 < s.p50 && s.p50 < s.p90);
  assert.equal(pointStats([]), null);
  assert.equal(pointStats([NaN, 'x']), null);
});

test('curveDiff standardizes separation by pooled spread', () => {
  const d = curveDiff([0, 10, 0], [0, 20, 0], [1, 1, 1]);
  assert.ok(Math.abs(d.rms - Math.sqrt(100 / 3)) < 1e-9);
  assert.equal(d.pooled, 1);
  assert.ok(Math.abs(d.score - d.rms) < 1e-9);
  // Same separation, larger spread => smaller score.
  const d2 = curveDiff([0, 10, 0], [0, 20, 0], [4, 4, 4]);
  assert.ok(d2.score < d.score);
  assert.deepEqual(curveDiff([], [1], [1]), { rms: 0, pooled: 0, score: 0 });
});

test('fuzzyMatch: subsequence, scoring, and misses', () => {
  assert.equal(fuzzyMatch('', 'anything'), 0);
  assert.ok(fuzzyMatch('krc', 'knob-rotate-clockwise') > 0);
  assert.ok(fuzzyMatch('KNOB', 'knob-rotate-clockwise') > 0); // case-insensitive
  assert.equal(fuzzyMatch('xyz', 'knob-rotate-clockwise'), -1);
  assert.equal(fuzzyMatch('clk', 'knob-rotate-clockwise') > 0, true);
  // Word-boundary + consecutive hit beats a scattered subsequence.
  assert.ok(fuzzyMatch('rot', 'rotate') > fuzzyMatch('rot', 'rxoxt'));
});
