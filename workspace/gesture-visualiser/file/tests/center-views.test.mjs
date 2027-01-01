import test from 'node:test';
import assert from 'node:assert/strict';

import {
  CenterViewRegistry,
  clampThreshold,
  createDeviceSelectionView,
  createGridCursor,
  gestureDirection,
  wrapIndex,
} from '../web/center-views.js';

test('gestureDirection reads the directional prefix token', () => {
  assert.equal(gestureDirection('left'), 'left');
  assert.equal(gestureDirection('left-loop'), 'left');
  assert.equal(gestureDirection('Right Swipe'), 'right');
  assert.equal(gestureDirection('UP'), 'up');
  assert.equal(gestureDirection('down_swipe'), 'down');
  assert.equal(gestureDirection('wave-right'), null); // directional word is not the prefix
  assert.equal(gestureDirection('flick'), null);
  assert.equal(gestureDirection(''), null);
  assert.equal(gestureDirection(undefined), null);
});

test('wrapIndex wraps both directions incl. negatives', () => {
  assert.equal(wrapIndex(0, 8), 0);
  assert.equal(wrapIndex(8, 8), 0);
  assert.equal(wrapIndex(-1, 8), 7);
  assert.equal(wrapIndex(9, 8), 1);
});

test('grid cursor moves one cell and wraps at every edge', () => {
  const c = createGridCursor(8, 8, 3, 3);
  c.move('left'); assert.deepEqual([c.col, c.row], [2, 3]);
  c.move('right'); c.move('right'); assert.deepEqual([c.col, c.row], [4, 3]);
  c.move('up'); assert.deepEqual([c.col, c.row], [4, 2]);
  c.move('down'); assert.deepEqual([c.col, c.row], [4, 3]);
  c.set(0, 0);
  c.move('left'); assert.deepEqual([c.col, c.row], [7, 0]);
  c.move('up'); assert.deepEqual([c.col, c.row], [7, 7]);
  c.move('right'); assert.deepEqual([c.col, c.row], [0, 7]);
  c.move('down'); assert.deepEqual([c.col, c.row], [0, 0]);
  assert.equal(c.move('spin'), false);
  assert.equal(c.index(), 0);
});

test('move confidence threshold clamps to the slider range', () => {
  assert.equal(clampThreshold(0.95), 0.95);
  assert.equal(clampThreshold('0.8'), 0.8);
  assert.equal(clampThreshold(0.2), 0.5);
  assert.equal(clampThreshold(2), 0.99);
  assert.equal(clampThreshold('junk'), 0.9);
});

test('device view def carries id/label and a wrappable cursor', () => {
  const def = createDeviceSelectionView({ col: 0, row: 0 });
  assert.equal(def.id, 'device-selection');
  assert.equal(def.label, 'Directional interface');
  assert.equal(def.cursor.cols, 5);
  assert.equal(def.cursor.rows, 5);
});

test('registry: tabs come from registrations; gestures go to the active view only', () => {
  const reg = new CenterViewRegistry();
  const seen = [];
  reg.register({ id: 'ring', label: 'Ring 3D', create: () => ({}) });
  reg.register({
    id: 'device-selection', label: 'Device selection',
    create: () => ({ onGesture: (g) => seen.push(g) }),
  });
  reg.register({ id: 'future', label: 'Future', create: () => ({}) });
  assert.deepEqual(reg.list().map((v) => v.id), ['ring', 'device-selection', 'future']);
  assert.equal(reg.setActive('nope', null), false);
  assert.equal(reg.setActive('ring', null), true);
  reg.dispatchGesture('left');
  assert.deepEqual(seen, []); // ring is active: device view gets nothing
  reg.setActive('device-selection', null);
  reg.dispatchGesture('left');
  assert.deepEqual(seen, ['left']);
  assert.throws(() => reg.register({ id: 'x' }), /needs id, label and create/);
});
