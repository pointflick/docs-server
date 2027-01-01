import * as THREE from './vendor/three.module.js';

// Physical ring dimensions. The renderer applies one uniform visual
// magnification; these values are the actual component size in millimetres.
export const RING_DIMENSIONS_MM = Object.freeze({
  innerDiameter: 20, // 20 mm inside diameter
  outerDiameter: 27, // 27 mm outside diameter
  thickness: 8,      // 8 mm axial thickness
});

// BMI270 chip centre on the ring body frame, +X radial at angle 0, in mm.
// The marked chip rectangle is centred here; the Go backend lever-arm
// correction defaults to the same 12.5mm (0.0125m) — keep them in sync.
export const BMI270_LEVER_ARM_MM = 12.5;

export const RING_VISUAL_MAGNIFICATION = 45; // rendered scene scale only
export const MM_TO_SCENE = 0.001 * RING_VISUAL_MAGNIFICATION;

export function ringRenderScale() { return MM_TO_SCENE; }

// Solid annular cylinder ("washer" ring) with independently settable inner
// diameter, outer diameter, axial thickness. Geometry units are millimetres;
// caller applies ringRenderScale(). Symmetry axis is scene/world +Z.
//
// Cross-section in the radial/axial plane is a rectangle revolved 360°:
//   innerRadius..outerRadius × -thickness/2..+thickness/2
// `LatheGeometry` revolves around +Y; rotateX(π/2) makes revolution axis +Z.
export function createRingGeometry({
  innerDiameter = RING_DIMENSIONS_MM.innerDiameter,
  outerDiameter = RING_DIMENSIONS_MM.outerDiameter,
  thickness = RING_DIMENSIONS_MM.thickness,
  segments = 128,
} = {}) {
  const innerRadius = innerDiameter / 2;
  const outerRadius = outerDiameter / 2;
  const halfThickness = thickness / 2;

  if (!(innerRadius > 0) || !(outerRadius > innerRadius) || !(thickness > 0)) {
    throw new Error('Ring requires 0 < innerDiameter < outerDiameter and thickness > 0');
  }

  const profile = [
    new THREE.Vector2(innerRadius, -halfThickness),
    new THREE.Vector2(outerRadius, -halfThickness),
    new THREE.Vector2(outerRadius, halfThickness),
    new THREE.Vector2(innerRadius, halfThickness),
    new THREE.Vector2(innerRadius, -halfThickness),
  ];

  const geometry = new THREE.LatheGeometry(profile, segments);
  geometry.rotateX(Math.PI / 2);
  geometry.computeVertexNormals();
  geometry.computeBoundingBox();
  return geometry;
}

export function addRingSurfaceDetails(ring, dimensions = RING_DIMENSIONS_MM) {
  const innerRadius = dimensions.innerDiameter / 2;
  const outerRadius = dimensions.outerDiameter / 2;
  const halfThickness = dimensions.thickness / 2;
  const meanRadius = (innerRadius + outerRadius) / 2;

  // Evenly spaced white perimeter loops snapped EXACTLY to ring perimeters.
  // At each angular station, `LineLoop` follows the shortest cross-section:
  // inner + outer radial + axial edges, closing along exact ring boundaries.
  // No floating +0.12/+0.10 offsets; stations + edges are uniformly spaced.
  const tickCount = 24;
  const tickMaterial = new THREE.LineBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.62 });
  const zAxis = new THREE.Vector3(0, 0, 1);

  for (let i = 0; i < tickCount; i++) {
    const angle = (i * Math.PI * 2) / tickCount;
    const radial = new THREE.Vector3(Math.cos(angle), Math.sin(angle), 0);
    const inner = radial.clone().multiplyScalar(innerRadius);
    const outer = radial.clone().multiplyScalar(outerRadius);
    const points = [
      inner.clone().addScaledVector(zAxis, -halfThickness),
      outer.clone().addScaledVector(zAxis, -halfThickness),
      outer.clone().addScaledVector(zAxis, +halfThickness),
      inner.clone().addScaledVector(zAxis, +halfThickness),
    ];

    const tick = new THREE.LineLoop(new THREE.BufferGeometry().setFromPoints(points), tickMaterial);
    tick.name = `ring-tick-${i}`;
    tick.renderOrder = 2;
    ring.add(tick);
  }

  // Marked BMI270 chip rectangle on the circumference at angle 0 (+X radial).
  // Proportionate to the real ~2.5x2.0mm package (radial depth exaggerated
  // slightly so it sits proud of the outer surface and reads clearly), with a
  // white edge outline marking it out. Centre = BMI270_LEVER_ARM_MM so the
  // backend lever-arm correction matches this visual position. The old yellow
  // orientation pip was removed; this rectangle now shows rotation about Z.
  const chipGeometry = new THREE.BoxGeometry(2.4, 2.5, 2.0); // radial x tangential x axial, mm
  const chip = new THREE.Mesh(
    chipGeometry,
    new THREE.MeshStandardMaterial({
      color: 0x8b5cf6, // purple fill marks the BMI270 chip
      emissive: 0x4c1d95,
      emissiveIntensity: 0.45,
      metalness: 0.3,
      roughness: 0.35,
    })
  );
  chip.name = 'bmi270-chip';
  chip.position.set(BMI270_LEVER_ARM_MM, 0, 0);
  chip.castShadow = true;
  const chipOutline = new THREE.LineSegments(
    new THREE.EdgesGeometry(chipGeometry),
    new THREE.LineBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.9 })
  );
  chipOutline.name = 'bmi270-chip-outline';
  chip.add(chipOutline);
  ring.add(chip);

  return ring;
}

// Faint orthogonal 3D grid through origin on XY, XZ, YZ planes.
// Lines are generated in scene units; `size` total width, `divisions` per plane.
export function createFaint3DGrid(size = 2.4, divisions = 8, opacity = 0.085) {
  const points = [];
  const half = size / 2;
  const step = size / divisions;
  const eps = 1e-9;

  function addGridPlane(plane) {
    for (let i = 0; i <= divisions; i++) {
      const p = -half + i * step;
      if (plane === 'xy') {
        points.push(-half, p, 0, half, p, 0); // varying X at fixed Y
        points.push(p, -half, 0, p, half, 0); // varying Y at fixed X
      } else if (plane === 'xz') {
        points.push(-half, 0, p, half, 0, p); // varying X at fixed Z
        points.push(p, 0, -half, p, 0, half); // varying Z at fixed X
      } else if (plane === 'yz') {
        points.push(0, -half, p, 0, half, p); // varying Y at fixed Z
        points.push(0, p, -half, 0, p, half); // varying Z at fixed Y
      }
    }
  }

  addGridPlane('xy');
  addGridPlane('xz');
  addGridPlane('yz');

  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.Float32BufferAttribute(points, 3));
  const material = new THREE.LineBasicMaterial({
    color: 0x5d7895,
    transparent: true,
    opacity,
    depthWrite: false,
  });
  const grid = new THREE.LineSegments(geometry, material);
  grid.name = 'faint-3d-grid';
  grid.renderOrder = -1;
  // Silence accidental floating-point zero -0 from generated lines.
  const pos = geometry.attributes.position;
  for (let i = 0; i < pos.array.length; i++) if (Math.abs(pos.array[i]) < eps) pos.array[i] = 0;
  return grid;
}

// Procedurally repeated infinite XY + XZ + YZ grid. No generated line-count
// limit + no finite GridHelper extent: each world-space plane uses repeated
// fragment-shader cells. `cellSize` in scene units; `opacity` shared clarity.
export function createInfiniteFaint3DGrid(cellSize = 0.5, opacity = 0.085, color = 0x5d7895) {
  const safeCellSize = Number.isFinite(cellSize) && cellSize > 0 ? cellSize : 0.5;
  const safeOpacity = clampGrid(opacity, 0, 1);
  const uniforms = {
    cellSize: { value: safeCellSize },
    opacity: { value: safeOpacity },
    gridColor: { value: new THREE.Color(color) },
  };

  const vertexShader = `
    varying vec3 vWorldPosition;
    void main() {
      vec4 worldPosition = modelMatrix * vec4(position, 1.0);
      vWorldPosition = worldPosition.xyz;
      gl_Position = projectionMatrix * viewMatrix * worldPosition;
    }
  `;

  function fragmentShader(coordExpression, planeNormal) {
    return `
      uniform float cellSize;
      uniform float opacity;
      uniform vec3 gridColor;
      varying vec3 vWorldPosition;

      float gridLine(vec2 p) {
        vec2 derivative = max(fwidth(p), vec2(0.00001));
        vec2 distanceToLine = abs(fract(p - 0.5) - 0.5);
        vec2 lines = vec2(1.0) - smoothstep(vec2(0.0), derivative * 1.5, distanceToLine);
        return max(lines.x, lines.y);
      }

      void main() {
        vec2 p = (${coordExpression}) / cellSize;
        float strength = gridLine(p);

        // Selective hiding: fade this plane out when seen edge-on (its dots
        // compress into shimmering streaks) and when fragments pass very
        // close to the camera, instead of smearing across the view.
        vec3 viewVector = cameraPosition - vWorldPosition;
        float cameraDistance = length(viewVector);
        float facing = abs(dot(viewVector, ${planeNormal})) / max(cameraDistance, 0.00001);
        float facingFade = smoothstep(0.03, 0.22, facing);
        float nearFade = smoothstep(0.6, 2.5, cameraDistance);

        float alpha = strength * opacity * facingFade * nearFade;
        if (alpha < 0.001) discard;
        gl_FragColor = vec4(gridColor, alpha);
      }
    `;
  }

  // Large rendered patch + world-space shader repetition. We don't expose a
  // finite grid extent; coverage doesn't depend on `rendered` ring extents.
  const renderedPatchSize = 100000;
  const sharedGeometry = new THREE.PlaneGeometry(renderedPatchSize, renderedPatchSize);
  sharedGeometry.boundingSphere = new THREE.Sphere(new THREE.Vector3(), renderedPatchSize);
  const group = new THREE.Group();
  group.name = 'faint-3d-grid-infinite';
  group.renderOrder = -1;
  group.userData.uniforms = uniforms;

  function addPlane(name, fragmentCoord, planeNormal, rotationX = 0, rotationY = 0) {
    const material = new THREE.ShaderMaterial({
      uniforms,
      vertexShader,
      fragmentShader: fragmentShader(fragmentCoord, planeNormal),
      transparent: true,
      depthWrite: false,
      side: THREE.DoubleSide,
    });
    const mesh = new THREE.Mesh(sharedGeometry, material);
    mesh.name = name;
    mesh.rotation.set(rotationX, rotationY, 0);
    mesh.frustumCulled = false;
    mesh.renderOrder = -1;
    group.add(mesh);
  }

  addPlane('infinite-grid-xy', 'vWorldPosition.xy', 'vec3(0.0, 0.0, 1.0)');
  addPlane('infinite-grid-xz', 'vWorldPosition.xz', 'vec3(0.0, 1.0, 0.0)', -Math.PI / 2, 0);
  addPlane('infinite-grid-yz', 'vWorldPosition.yz', 'vec3(1.0, 0.0, 0.0)', 0, Math.PI / 2);

  return group;
}

function clampGrid(value, lo, hi) {
  const v = Number.isFinite(Number(value)) ? Number(value) : lo;
  return Math.max(lo, Math.min(hi, v));
}
