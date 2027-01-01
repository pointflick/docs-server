import test from 'node:test';
import assert from 'node:assert/strict';
import * as THREE from '../web/vendor/three.module.js';

import {
  RING_DIMENSIONS_MM,
  BMI270_LEVER_ARM_MM,
  createRingGeometry,
  addRingSurfaceDetails,
  createFaint3DGrid,
  createInfiniteFaint3DGrid,
  ringRenderScale,
} from '../web/ring.js';

test('physical ring dimensions: ID 20mm OD 27mm thickness 8mm', () => {
  assert.equal(RING_DIMENSIONS_MM.innerDiameter, 20);
  assert.equal(RING_DIMENSIONS_MM.outerDiameter, 27);
  assert.equal(RING_DIMENSIONS_MM.thickness, 8);

  const geometry = createRingGeometry();
  const size = new THREE.Vector3();
  geometry.boundingBox.getSize(size);

  // Outer bounding diameter + axial thickness. Inner diameter can't come
  // from bounding box; profile construction uses innerDiameter / 2.
  assert.ok(Math.abs(size.x - RING_DIMENSIONS_MM.outerDiameter) < 1e-6, `size.x=${size.x}`);
  assert.ok(Math.abs(size.y - RING_DIMENSIONS_MM.outerDiameter) < 1e-6, `size.y=${size.y}`);
  assert.ok(Math.abs(size.z - RING_DIMENSIONS_MM.thickness) < 1e-6, `size.z=${size.z}`);

  const innerRadius = RING_DIMENSIONS_MM.innerDiameter / 2;
  const outerRadius = RING_DIMENSIONS_MM.outerDiameter / 2;
  let innerSeen = false;
  let outerSeen = false;
  const p = geometry.attributes.position;
  for (let i = 0; i < p.count; i++) {
    const r = Math.hypot(p.getX(i), p.getY(i));
    if (Math.abs(r - innerRadius) < 1e-5) innerSeen = true;
    if (Math.abs(r - outerRadius) < 1e-5) outerSeen = true;
  }
  assert.ok(innerSeen, 'no inner radius vertices');
  assert.ok(outerSeen, 'no outer radius vertices');
  assert.ok(ringRenderScale() > 0);
});

test('invalid ring dimensions rejected', () => {
  assert.throws(() => createRingGeometry({ innerDiameter: 30, outerDiameter: 27, thickness: 8 }));
  assert.throws(() => createRingGeometry({ innerDiameter: 20, outerDiameter: 27, thickness: 0 }));
});

test('faint 3D grid has XY XZ YZ segments', () => {
  const grid = createFaint3DGrid(2, 4, 0.1);
  const p = grid.geometry.attributes.position;
  assert.ok(p.count > 24);
  assert.ok(p.count % 2 === 0);
  assert.ok(grid.material.transparent);
  assert.ok(grid.material.opacity < 0.15);
  // points on all three axial coordinates
  let hasX = false, hasY = false, hasZ = false;
  for (let i = 0; i < p.array.length; i += 3) {
    if (Math.abs(p.array[i]) > 0.1) hasX = true;
    if (Math.abs(p.array[i + 1]) > 0.1) hasY = true;
    if (Math.abs(p.array[i + 2]) > 0.1) hasZ = true;
  }
  assert.ok(hasX && hasY && hasZ);
});

test('infinite grid exposes shared clarity + XY XZ YZ world-space planes', () => {
  const grid = createInfiniteFaint3DGrid(0.5, 0.3);
  assert.equal(grid.children.length, 3);
  assert.ok(grid.children.some(child => child.name === 'infinite-grid-xy'));
  assert.ok(grid.children.some(child => child.name === 'infinite-grid-xz'));
  assert.ok(grid.children.some(child => child.name === 'infinite-grid-yz'));
  assert.equal(grid.userData.uniforms.opacity.value, 0.3);
  assert.equal(grid.userData.uniforms.cellSize.value, 0.5);
  assert.ok(grid.children.every(child => child.frustumCulled === false));
  assert.ok(grid.children.every(child => child.material.transparent));
  assert.ok(grid.children.every(child => child.material.depthWrite === false));
  // Edge-on / near-camera planes fade out instead of streaking across view.
  assert.ok(grid.children.every(child => child.material.fragmentShader.includes('cameraPosition')));
  assert.ok(grid.children.every(child => child.material.fragmentShader.includes('facingFade')));
  assert.ok(grid.children.every(child => child.material.fragmentShader.includes('nearFade')));
  // Lines restored (dots reverted); no latticeDot shader remains.
  assert.ok(grid.children.every(child => child.material.fragmentShader.includes('gridLine')));
  assert.ok(grid.children.every(child => !child.material.fragmentShader.includes('latticeDot')));
});

test('white perimeter loops snap to exact perimeters + are evenly spaced', () => {
  const ring = new THREE.Group();
  addRingSurfaceDetails(ring);
  const ticks = ring.children.filter(child => /^ring-tick-\d+$/.test(child.name));
  const innerRadius = RING_DIMENSIONS_MM.innerDiameter / 2;
  const outerRadius = RING_DIMENSIONS_MM.outerDiameter / 2;
  const halfThickness = RING_DIMENSIONS_MM.thickness / 2;

  assert.equal(ticks.length, 24);
  assert.ok(ticks.every(tick => tick.material.color.getHex() === 0xffffff));
  assert.ok(ticks.every(tick => tick.geometry.attributes.position.count === 4)); // closed rectangle perimeter

  // At station 0, radial=+X. Exact inner + outer radial + axial boundaries;
  // no floating +0.12 / +0.10 padding; no unrelated Y travel.
  const first = ticks[0].geometry.attributes.position;
  const expectedPoints = [
    [innerRadius,0,-halfThickness],
    [outerRadius,0,-halfThickness],
    [outerRadius,0,+halfThickness],
    [innerRadius,0,+halfThickness],
  ];
  for (let i=0;i<first.count;i++) {
    assert.ok(Math.abs(first.getX(i)-expectedPoints[i][0])<1e-5);
    assert.ok(Math.abs(first.getY(i)-expectedPoints[i][1])<1e-5);
    assert.ok(Math.abs(first.getZ(i)-expectedPoints[i][2])<1e-5);
  }

  // Station angles + perimeter-point spacing are uniformly distributed.
  const angles = ticks.map(tick => {
    const p = tick.geometry.attributes.position;
    return (Math.atan2(p.getY(0),p.getX(0))+Math.PI*2)%(Math.PI*2);
  }).sort((a,b)=>a-b);
  const expectedAngle = Math.PI*2 / ticks.length;
  for(let i=1;i<angles.length;i++) assert.ok(Math.abs((angles[i]-angles[i-1])-expectedAngle)<1e-6);
});

test('marked BMI270 chip rectangle on circumference; yellow pip removed', () => {
  const ring = new THREE.Group();
  addRingSurfaceDetails(ring);

  assert.ok(!ring.children.some(child => child.name === 'ring-orientation-pip'), 'yellow pip must be gone');

  const chip = ring.children.find(child => child.name === 'bmi270-chip');
  assert.ok(chip, 'bmi270-chip missing');
  assert.equal(chip.position.x, BMI270_LEVER_ARM_MM);
  assert.equal(chip.position.y, 0);
  assert.equal(chip.position.z, 0);

  // Proportionate rectangle (~2.5 x 2.0 mm footprint), radial depth 2.4mm.
  const size = new THREE.Vector3();
  chip.geometry.computeBoundingBox();
  chip.geometry.boundingBox.getSize(size);
  assert.ok(Math.abs(size.x - 2.4) < 1e-6 && Math.abs(size.y - 2.5) < 1e-6 && Math.abs(size.z - 2.0) < 1e-6);

  const outline = chip.children.find(child => child.name === 'bmi270-chip-outline');
  assert.ok(outline, 'chip outline marking missing');
});
