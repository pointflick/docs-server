// Gesture Visualiser — 3D accelerometer renderer for BMI270 streams.
//
// Receives accelerometer samples over WebSocket (/ws); see docs/PROTOCOL.md.
// Ring rendering per sample:
//   renderSpatial(sample)  -> actual 6DOF `sample.spatial`, when supplied
//   renderAcceleration(s)  -> acceleration-driven preview otherwise
// Primary object: torus ring with body/world axes; roll/pitch/yaw + XYZ,
// ring-centre trail. Acceleration remains on sensor body X/Y/Z in g.
// No mounting remap; actual world pose requires producer-side frame alignment.

import * as THREE from 'three';
import { TrackballControls } from './vendor/TrackballControls.js';
import {
  RING_DIMENSIONS_MM,
  createRingGeometry,
  addRingSurfaceDetails,
  createInfiniteFaint3DGrid,
  ringRenderScale,
} from './ring.js';
import { clamp, curveDiff, finiteNumber, fuzzyMatch, mlEl, mlPct, num, parseUiState, pointStats, serializeUiState, streamShares } from './util.js';
import { CenterViewRegistry, createDeviceSelectionView, gestureDirection } from './center-views.js';
import { mlIcon, setBtnIcon } from './icons.js';

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------

const COLORS = {
  x: 0xff5c5c,
  y: 0x5cff8a,
  z: 0x5c9cff,
  accel: 0x67d5f5,
  trail: 0xa78bfa,
  reference: 0x39506e,
  grid: 0x22304a,
  gridCenter: 0x3a4a68,
};

const CONFIG = {
  maxTrail: 600,
  vectorScale: 1.0,
  smoothing: 0.25, // 0 = raw, →1 = heavy
};

// Persisted UI configuration (tab, vector mode, sliders, toggles, detect
// threshold/on-state, ...). localStorage survives browser + server restarts;
// applied at boot by applyPersistedUiState(). The sidebar collapsed flag
// predates this and keeps its own key (GESTURE_SIDEBAR_STATE_KEY).
const UI_STATE_KEY = 'gesture-visualiser.uiState.v1';
let uiState = {};
try { uiState = parseUiState(window.localStorage?.getItem(UI_STATE_KEY)); } catch { /* storage unavailable */ }
// Snapshot of the values as loaded; init-time defaults (e.g. gridMode) may
// overwrite uiState before applyPersistedUiState() reads it at boot.
const persistedUiState = { ...uiState };

function setUiState(key, value) {
  if (uiState[key] === value) return;
  uiState[key] = value;
  try { window.localStorage?.setItem(UI_STATE_KEY, serializeUiState(uiState)); } catch { /* ignore */ }
}

// ---------------------------------------------------------------------------
// DOM
// ---------------------------------------------------------------------------

const $ = (id) => document.getElementById(id);
const els = {
  viewport: $('viewport'),
  viewportWrap: $('viewportWrap'),
  centerViewTabs: $('centerViewTabs'),
  centerViewHost: $('centerViewHost'),
  axisCompassWrap: $('axisCompass'),
  readout: $('readout'),
  connDot: $('connDot'),
  connStatus: $('connStatus'),
  ax: $('ax'),
  ay: $('ay'),
  az: $('az'),
  mag: $('mag'),
  magSi: $('magSi'),
  srcScenario: $('srcScenario'),
  srcBleState: $('srcBleState'),
  srcLastSample: $('srcLastSample'),
  srcBleError: $('srcBleError'),
  srcBleErrorLabel: $('srcBleErrorLabel'),
  srcBmi270State: $('srcBmi270State'),
  srcBmi270Error: $('srcBmi270Error'),

  // Separate MCU BLE + BMI270 I2C + sample stream + backend WS connections.
  bleDot: $('bleDot'),
  bleStatus: $('bleStatus'),
  bleReconnectBtn: $('bleReconnectBtn'),
  srcMps: $('srcMps'),
  scenarioCard: $('scenarioCard'),
  scenarioSelect: $('scenarioSelect'),
  scenarioDesc: $('scenarioDesc'),
  scenarioTourTag: $('scenarioTourTag'),
  scenarioPauseBtn: $('scenarioPauseBtn'),
  scenarioRestartBtn: $('scenarioRestartBtn'),
  scenarioPlaybackStatus: $('scenarioPlaybackStatus'),
  scenarioIndicator: $('scenarioIndicator'),
  vectorScale: $('vectorScale'),
  vectorScaleOut: $('vectorScaleOut'),
  dofRoll: $('dofRoll'),
  dofPitch: $('dofPitch'),
  dofYaw: $('dofYaw'),
  dofTilt: $('dofTilt'),
  dofX: $('dofX'),
  dofY: $('dofY'),
  dofZ: $('dofZ'),
  dofSpeed: $('dofSpeed'),
  poseSource: $('poseSource'),
  calibrationPanel: $('calibrationPanel'),
  calibrationState: $('calibrationState'),
  calibrationTimer: $('calibrationTimer'),
  calibrationBarFill: $('calibrationBarFill'),
  calibrationResults: $('calibrationResults'),
  calOffsetX: $('calOffsetX'),
  calOffsetY: $('calOffsetY'),
  calOffsetZ: $('calOffsetZ'),
  calSamples: $('calSamples'),
  calMeasuredG: $('calMeasuredG'),
  calThresholds: $('calThresholds'),
  calYawState: $('calYawState'),

  // Optional BMI270 full inertial + gravity output
  gyroX: $('gyroX'),
  gyroY: $('gyroY'),
  gyroZ: $('gyroZ'),
  gravX: $('gravX'),
  gravY: $('gravY'),
  gravZ: $('gravZ'),
  gravMag: $('gravMag'),
  sensorTemp: $('sensorTemp'),
  inertialSource: $('inertialSource'),

  trailLength: $('trailLength'),
  trailLengthOut: $('trailLengthOut'),
  gridClarity: $('gridClarity'),
  gridClarityOut: $('gridClarityOut'),
  gridPlaneXY: $('gridPlaneXY'),
  gridPlaneXZ: $('gridPlaneXZ'),
  gridPlaneYZ: $('gridPlaneYZ'),
  smoothing: $('smoothing'),
  smoothingOut: $('smoothingOut'),
  pauseBtn: $('pauseBtn'),
  integrationToggle: $('integrationToggle'),
  zuptRamp: $('zuptRamp'),
  zuptRampOut: $('zuptRampOut'),
  resetTrailBtn: $('resetTrailBtn'),
  resetOriginBtn: $('resetOriginBtn'),

  // Gesture recording + recognition sidebar (embedded ML pipeline)
  layout: $('layout'),
  gestureSidebar: $('gestureSidebar'),
  gestureSidebarToggle: $('gestureSidebarToggle'),
  mlGestureCards: $('mlGestureCards'),
  mlGestureSearch: $('mlGestureSearch'),
  mlGestureSearchIcon: $('mlGestureSearchIcon'),
  mlGestureSearchClear: $('mlGestureSearchClear'),
  mlNewGestureName: $('mlNewGestureName'),
  mlNewKindBtn: $('mlNewKindBtn'),
  mlCreateGestureBtn: $('mlCreateGestureBtn'),
  mlFolderBar: $('mlFolderBar'),
  mlActiveSetSelect: $('mlActiveSetSelect'),
  mlActiveSetNote: $('mlActiveSetNote'),
  mlRecordBanner: $('mlRecordBanner'),
  mlRecStatus: $('mlRecStatus'),
  mlRecordStopBtn: $('mlRecordStopBtn'),
  mlCvAcc: $('mlCvAcc'),
  mlTrainAcc: $('mlTrainAcc'),
  mlRetrainBtn: $('mlRetrainBtn'),
  mlValidateBtn: $('mlValidateBtn'),
  mlSilhouette: $('mlSilhouette'),
  mlConfusion: $('mlConfusion'),
  mlModelNote: $('mlModelNote'),
  mlThreshold: $('mlThreshold'),
  mlThresholdOut: $('mlThresholdOut'),
  mlLiveBanner: $('mlLiveBanner'),
  mlTop3: $('mlTop3'),
  mlHistoryExpandBtn: $('mlHistoryExpandBtn'),
  mlResetCountsBtn: $('mlResetCountsBtn'),
  mlCounters: $('mlCounters'),
  mlDetectionHistory: $('mlDetectionHistory'),
  mlClearHistoryBtn: $('mlClearHistoryBtn'),
  mlAnalyticsModal: $('mlAnalyticsModal'),
  mlAnalyticsTitle: $('mlAnalyticsTitle'),
  mlAnalyticsClose: $('mlAnalyticsClose'),
  mlAnalyticsGroups: $('mlAnalyticsGroups'),
  mlAnalyticsCanvas: $('mlAnalyticsCanvas'),
  mlAnalyticsStats: $('mlAnalyticsStats'),
  mlAnalyticsMetrics: $('mlAnalyticsMetrics'),
  mlAnalyticsPoint: $('mlAnalyticsPoint'),
  mlAnalyticsCompare: $('mlAnalyticsCompare'),
  mlAnalyticsCompareNote: $('mlAnalyticsCompareNote'),
  mlAnalyticsDiff: $('mlAnalyticsDiff'),
  mlTubeToggle: $('mlTubeToggle'),
  mlTubeTol: $('mlTubeTol'),
  mlTubeTolOut: $('mlTubeTolOut'),
  mlTubeStatus: $('mlTubeStatus'),
  mlTubeToggleM: $('mlTubeToggleM'),
  mlTubeTolM: $('mlTubeTolM'),
  mlTubeTolOutM: $('mlTubeTolOutM'),
  mlTubeStatusM: $('mlTubeStatusM'),
  mlTubeList: $('mlTubeList'),
  mlFolderModes: $('mlFolderModes'),
  mlNegativesDetect: $('mlNegativesDetect'),
  mlTunnelNote: $('mlTunnelNote'),
  mlTunnelWiden: $('mlTunnelWiden'), mlTunnelWidenOut: $('mlTunnelWidenOut'),
  mlTunnelSmooth: $('mlTunnelSmooth'), mlTunnelSmoothOut: $('mlTunnelSmoothOut'),
  mlTunnelTurnW: $('mlTunnelTurnW'), mlTunnelTurnWOut: $('mlTunnelTurnWOut'),
  mlTunnelProm: $('mlTunnelProm'), mlTunnelPromOut: $('mlTunnelPromOut'),
  mlTunnelCalib: $('mlTunnelCalib'), mlTunnelCalibOut: $('mlTunnelCalibOut'),
  mlTunnelReset: $('mlTunnelReset'),
  mlWindow: $('mlWindow'),
  mlWindowFill: $('mlWindowFill'),
  mlWindowRestFill: $('mlWindowRestFill'),
  mlWindowState: $('mlWindowState'),
  mlWindowBanner: $('mlWindowBanner'),
  mlWindowResetBtn: $('mlWindowResetBtn'),
  mlWindowUndoBtn: $('mlWindowUndoBtn'),
  playbackInfo: $('playbackInfo'),
  playbackCanvas: $('playbackCanvas'),
  playbackTimeline: $('playbackTimeline'),
  playbackPlayBtn: $('playbackPlayBtn'),
  playbackFrame: $('playbackFrame'),
  playbackSpeed: $('playbackSpeed'),
};

// ---------------------------------------------------------------------------
// Three.js scene
// ---------------------------------------------------------------------------

let scene;
let camera;
let renderer;
let controls;
const HOME_CAMERA_POSITION = new THREE.Vector3(3.2, 2.4, 3.6);
let ring;       // solid annular ring object rendered in 3D space
let trailLine;  // ring-centre 3D history line
let trailPoints; // faint per-sample points + colour progression along trail
let grid;       // procedurally repeated infinite orthogonal grid
let gridModeProbe; // arrow + vector shown for displacement / velocity / acceleration
let gridClarity = 0.16;
let gridPlaneVisible = { xy: true, xz: true, yz: true }; // manual selective plane hiding

const GRID_MODES = Object.freeze([
  { key: 'displacement', label: 'Displacement', unit: 'm', color: 0xaebccc },
  { key: 'velocity', label: 'Velocity', unit: 'm/s', color: 0x67d5f5 },
  { key: 'acceleration', label: 'Acceleration', unit: 'm/s²', color: 0xff5c5c },
]);
let gridMode = 'velocity'; // displacement | velocity | acceleration; default velocity
let renderedAccelerationMs2 = new THREE.Vector3(0, 0, 0); // raw measured acceleration incl. gravity unless producer supplies otherwise
let accelRendered = new THREE.Vector3(0, 0, 1); // smoothed acceleration in g

// Acceleration-driven preview state. NOT measured world tracking: rendered
// translation is a damped response to dynamic acceleration; `renderSpatial`
// replaces it whenever real `sample.spatial` pose data is supplied.
let ringPosition = new THREE.Vector3(0, 0, 0);
let ringVelocity = new THREE.Vector3(0, 0, 0);
let gravityBaseline = new THREE.Vector3(0, 0, 1); // slowly learned gravity/rest vector
let lastRingFrameMs = performance.now();
let poseSource = 'acceleration preview';
let poseSpeedDisplay = null; // actual spatial velocity magnitude, when supplied
let poseCalibrationUntil = 0; // performance.now() + server calibration duration
let translationIntegrationEnabled = true; // off = orientation-only 3DOF; XYZ stays at origin
let calibrationDurationMs = 5000; // from /api/status calibration.durationMs

let renderedTrails = { displacement: [], velocity: [], acceleration: [] };
let trail = renderedTrails.velocity; // active rendered trail; `trail` = rendered output, not raw sensor trail
let renderedDisplacementPosition = new THREE.Vector3(); // actual rendered displacement; separate from mode output

// Frame-rate-independent damping, tuned per grid mode. Rendered ring
// position, camera pan target, and orientation chase their raw targets
// exponentially instead of snapping per-sample (velocity/acceleration are
// noisier per unit and scaled up, so they get much heavier smoothing).
// A small deadband holds the ring perfectly still under micro-jitter.
const RENDERED_POSITION_SMOOTHING_PER_S = Object.freeze({
  displacement: 8,   // ~125ms time constant
  velocity: 3.5,     // ~285ms
  acceleration: 3,   // ~330ms
});
const CAMERA_PAN_SMOOTHING_PER_S = 5; // second stage: camera lags ring slightly
const ORIENTATION_SMOOTHING_PER_S = 8;
const RENDERED_POSITION_DEADBAND = 0.004; // scene units; below this, hold still
let smoothedRenderedPosition = new THREE.Vector3();
let smoothedCameraTarget = new THREE.Vector3();
let desiredOrientation = new THREE.Quaternion();
let lastRenderFrameMs = performance.now();

function renderedPositionSmoothingPerS() {
  return RENDERED_POSITION_SMOOTHING_PER_S[gridMode] ?? RENDERED_POSITION_SMOOTHING_PER_S.velocity;
}

// Ghost trail: faint ring afterimages, newest bright cyan -> oldest magenta.
// Hue + opacity both encode *actual age* (wall-clock since snapshot); every
// ghost expires after ghostTtlMs (trail-length driven) even at rest. Snapshots
// are taken from the smoothed rendered ring so ghosts don't inherit jitter.
const GHOST_COUNT = 14;
const GHOST_INTERVAL_MS = 70;
const GHOST_MIN_MOVE = 0.02; // scene units; avoids stacking ghosts at rest
// Movement slower than this (scene units/s, measured per 70ms window) is
// sub-threshold damped drift (e.g. after calibration/ZUPT zeroes velocity):
// no ghost snapshot is created at all until real movement resumes.
const GHOST_MIN_SPEED_PER_S = 0.25;
let ghostWindowPos = null; // smoothed position at start of current speed window
// Afterimage lifetime is driven by the Trail length slider: minimum (50)
// removes ghosts almost immediately, default (600) -> 1800ms, max -> 6000ms.
function ghostTtlForTrailLength(samples) {
  const n = Number.isFinite(Number(samples)) ? Number(samples) : CONFIG.maxTrail;
  return Math.min(6000, Math.max(150, n * 3));
}
let ghostTtlMs = ghostTtlForTrailLength(CONFIG.maxTrail);
const GHOST_NEW_COLOR = new THREE.Color(0x67d5f5); // initial material color; per-age hue set in updateGhostRings()
let ghostRings = [];
let ghostHistory = []; // {position, quaternion, time}, oldest first
let lastGhostMs = 0;
let homeRing; // translucent origin pose; fades out over ghostTtlMs after reset
let homeGhostBornMs = performance.now();

let maxTrail = CONFIG.maxTrail;
let vectorScale = CONFIG.vectorScale;
let smoothing = CONFIG.smoothing;
let paused = false;

// Ring mesh is rendered with uniform `ringRenderScale()` magnification. Scale
// rendered world translation by same amount so movement stays proportional to
// rendered ring; readouts + `renderSpatial` input remain raw metres.
const RENDERED_TRANSLATION_SCALE = ringRenderScale() * 1000; // physical ring mm→scene * view scale; ringRenderScale returns mm→scene
const GRID_CELL_SIZE_M = 0.05; // each grid cell is 5cm x 5cm in world metres
const GRID_CELL_SIZE_SCENE = GRID_CELL_SIZE_M * RENDERED_TRANSLATION_SCALE; // scene units per cell (45 units/m -> 2.25)

let sampleCount = 0;
let msgTimes = []; // recent message timestamps for messages/sec
let lastScenarioInfo = []; // scenario infos from hello
let currentScenario = '';
let scenarioPaused = false;   // scenario playback paused (source phase held)
let spatialSupported = false; // server `spatialSupported`; synthetic `six_dof` + renderer

function initScene() {
  scene = new THREE.Scene();
  scene.background = new THREE.Color(0x070b12);
  scene.fog = null; // no zoom-out fog fade on ring + grid

  camera = new THREE.PerspectiveCamera(50, 1, 0.01, 100);
  camera.position.copy(HOME_CAMERA_POSITION);

  renderer = new THREE.WebGLRenderer({ antialias: true });
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.PCFSoftShadowMap;
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.08;
  els.viewport.appendChild(renderer.domElement);

  // TrackballControls: unrestricted orientation around the ring centre.
  // Panning disabled; target follows ring.position, which is ring-centre
  // origin for all rotation. Scene/home origin is (0,0,0).
  controls = new TrackballControls(camera, renderer.domElement);
  controls.target.set(0, 0, 0);
  controls.noPan = true;
  controls.noRotate = false;
  controls.noZoom = false;
  controls.rotateSpeed = 1.0;
  controls.zoomSpeed = 1.1;
  controls.staticMoving = false;
  controls.dynamicDampingFactor = 0.12;
  controls.minDistance = 0.5;
  controls.maxDistance = 30;

  // ------------------------------ Ring + 6DOF scene ---------------------------
  // Solid annular ring: orientation (roll/pitch/yaw) + translation X/Y/Z move
  // ring in world space. Physical ring ID/OD/thickness are in ring.js; render
  // uses uniform magnification only. Ghost home + current + 3D trail + surface
  // perimeter loops + marked BMI270 chip make movements obvious. Faint 3D grid, not 3 axes.
  const renderScale = ringRenderScale();
  ring = new THREE.Mesh(
    createRingGeometry(RING_DIMENSIONS_MM),
    new THREE.MeshPhysicalMaterial({
      color: COLORS.accel,
      metalness: 0.42,
      roughness: 0.14,
      clearcoat: 1.0,
      clearcoatRoughness: 0.12,
      emissive: 0x082c3d,
      emissiveIntensity: 0.30,
    })
  );
  ring.name = 'accelerometer-ring';
  ring.scale.setScalar(renderScale);
  ring.castShadow = true;
  ring.receiveShadow = true;
  addRingSurfaceDetails(ring, RING_DIMENSIONS_MM);
  scene.add(ring);

  gridModeProbe = new THREE.ArrowHelper(new THREE.Vector3(1, 0, 0), new THREE.Vector3(), 0.4, 0x67d5f5, 0.12, 0.07);
  gridModeProbe.name = 'grid-mode-vector-probe';
  scene.add(gridModeProbe);

  // Translucent home pose at scene origin: compare roll/pitch/yaw + XYZ.
  // Fades out over ghostTtlMs after init/reset (see updateHomeGhost).
  homeRing = new THREE.Mesh(
    createRingGeometry(RING_DIMENSIONS_MM),
    new THREE.MeshBasicMaterial({ color: 0x6b7c93, wireframe: true, transparent: true, opacity: 0.11 })
  );
  homeRing.name = 'home-pose-ghost';
  homeRing.scale.setScalar(renderScale);
  scene.add(homeRing);

  // Full-scene faint 3D grid; no shiny platform clipping it. Lines span
  // XY / XZ / YZ planes through origin; clearer opacity + finer divisions.
  rebuildGrid();
  setGridModeStep(1); // default grid mode = Velocity

  // Ghost afterimage trail (replaces the old centre-line): shared ring
  // geometry, per-ghost material so age hue/opacity differ per snapshot.
  ghostRings = [];
  for (let i = 0; i < GHOST_COUNT; i++) {
    const ghost = new THREE.Mesh(
      ring.geometry,
      new THREE.MeshBasicMaterial({
        color: GHOST_NEW_COLOR.clone(),
        transparent: true,
        opacity: 0,
        depthWrite: false,
        wireframe: true,
      })
    );
    ghost.name = `ring-ghost-${i}`;
    ghost.scale.copy(ring.scale);
    ghost.visible = false;
    ghost.renderOrder = 1;
    ghostRings.push(ghost);
    scene.add(ghost);
  }

  scene.add(new THREE.HemisphereLight(0xcfe8ff, 0x070b12, 0.85));
  scene.add(new THREE.AmbientLight(0xffffff, 0.22));

  const keyLight = new THREE.DirectionalLight(0xffffff, 2.1);
  keyLight.position.set(3.5, 5.2, 4.0);
  keyLight.castShadow = true;
  keyLight.shadow.mapSize.width = 1024;
  keyLight.shadow.mapSize.height = 1024;
  keyLight.shadow.camera.near = 0.5;
  keyLight.shadow.camera.far = 15;
  scene.add(keyLight);

  const rimLight = new THREE.PointLight(COLORS.accel, 1.5, 8);
  rimLight.position.set(-2.5, 1.4, -2.2);
  scene.add(rimLight);

  onResize();
  window.addEventListener('resize', onResize);
  new ResizeObserver(onResize).observe(els.viewport);

  renderer.setAnimationLoop(render);
}

function onResize() {
  if (!renderer || !camera) return;
  const w = els.viewport.clientWidth || 1;
  const h = els.viewport.clientHeight || 1;
  renderer.setSize(w, h, true);
  camera.aspect = w / h;
  camera.updateProjectionMatrix();
}

let activeCameraView = 'auto';

// Compass selection state: selected axis highlighted, label shows +X/-X sign.
function updateCompassSelection() {
  for (const axis of ['x', 'y', 'z']) {
    const key = axis.toUpperCase();
    const group = document.getElementById(`axisCompass${key}`);
    const label = document.getElementById(`axisCompass${key}Label`);
    const negative = activeCameraView === `-${axis}`;
    const selected = negative || activeCameraView === axis;
    if (group) group.classList.toggle('selected', selected);
    if (label) label.textContent = negative ? `-${key}` : `+${key}`;
  }
}

// Quick-view buttons (viewport overlay): preset views + camera translations.
// Translation moves target AND camera by the same step (pan), keeping view dir.
const TRANSLATE_STEP = 0.5;
function translateCamera(axis, sign) {
  if (!camera || !controls) return;
  const d = new THREE.Vector3(
    axis === 'x' ? sign * TRANSLATE_STEP : 0,
    axis === 'y' ? sign * TRANSLATE_STEP : 0,
    axis === 'z' ? sign * TRANSLATE_STEP : 0,
  );
  controls.target.add(d);
  smoothedCameraTarget.add(d);
  camera.position.add(d);
  controls.update();
}
document.querySelectorAll('[data-view]').forEach(btn => {
  btn.addEventListener('click', () => setCameraView(btn.getAttribute('data-view')));
});
document.querySelectorAll('[data-translate]').forEach(btn => {
  btn.addEventListener('click', () => {
    const t = btn.getAttribute('data-translate');
    const sign = t.startsWith('-') ? -1 : 1;
    translateCamera(t.replace('-', ''), sign);
  });
});

// Clicking a compass arrow cycles that axis: +axis -> -axis -> Auto (free).
function onCompassAxisClick(axis) {
  if (activeCameraView === axis) setCameraView(`-${axis}`);
  else if (activeCameraView === `-${axis}`) setCameraView('auto');
  else setCameraView(axis);
}

function setCameraView(view = 'auto') {
  if (!camera || !controls) return;
  const name = ['x', '-x', 'y', '-y', 'z', '-z', 'auto'].includes(view) ? view : 'auto';
  activeCameraView = name;

  const target = smoothedRenderedPosition.clone(); // camera target tracks damped rendered output
  controls.target.copy(target);
  smoothedCameraTarget.copy(target); // keep pan-smoothing stage in sync (no yank)

  if (name === 'auto') {
    camera.up.set(0, 1, 0);
    camera.position.addVectors(target, HOME_CAMERA_POSITION);
  } else {
    // Preset applies ONCE here; render() no longer re-snaps, so manual
    // orbit/zoom remain free afterwards in every view (incl. ±axis views).
    applyFixedCameraView(name);
  }

  camera.lookAt(target);
  controls.update();
  updateCompassSelection();
}

function gridModeInfo() { return GRID_MODES.find(mode => mode.key === gridMode) || GRID_MODES[1]; }

function gridModeVector() {
  if (gridMode === 'displacement') return ringPosition.clone();
  if (gridMode === 'acceleration') return renderedAccelerationMs2.clone();
  return ringVelocity.clone(); // default `velocity`
}

function updateGridModeReadout() {
  const info = gridModeInfo();
  const value = gridModeVector();
  updateGridModeProbe(info, value);
}

function updateGridModeProbe(info, value) {
  if (!gridModeProbe) return;

  // No arrow in displacement mode: ring position itself already shows it.
  if (gridMode === 'displacement') { gridModeProbe.visible = false; return; }

  // Anchor at the ring's rendered position (scene units), not the raw
  // displacement origin — otherwise it floats detached at the world origin.
  gridModeProbe.position.copy(smoothedRenderedPosition);
  gridModeProbe.position.z += 0.15;
  gridModeProbe.setColor(info.color);

  const magnitude = value.length();
  // Hide below a meaningful threshold so micro-jitter doesn't show a stray
  // minimum-length tick flipping direction at rest.
  const eps = gridMode === 'velocity' ? 0.02 : 0.05; // m/s | m/s²
  if (!Number.isFinite(magnitude) || magnitude <= eps) { gridModeProbe.visible = false; return; }
  gridModeProbe.setDirection(value.clone().normalize());

  // Scale different physical units into readable scene length without changing
  // numeric readouts. Displacement keeps 1 scene-rendered unit per world metre
  // convention only for probe scaling; raw readouts remain actual metres.
  let unitScale = 1;
  if (gridMode === 'velocity') unitScale = 0.12;
  else if (gridMode === 'acceleration') unitScale = 0.015;
  const shownLength = clamp(magnitude * unitScale, 0.04, 3);
  gridModeProbe.setLength(shownLength, Math.min(0.16, shownLength * 0.25), Math.min(0.09, shownLength * 0.15));
  gridModeProbe.visible = true;
}

function setGridMode(key) {
  const index = GRID_MODES.findIndex((m) => m.key === key);
  if (index >= 0) setGridModeStep(index);
}

function syncGridModeButtons() {
  document.querySelectorAll('[data-grid-mode]').forEach((btn) => {
    const active = btn.dataset.gridMode === gridMode;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-checked', String(active));
  });
}

function setGridModeStep(step) {
  const index = clamp(Math.round(Number(step)) || 0, 0, GRID_MODES.length - 1);
  const info = GRID_MODES[index];
  gridMode = info.key;
  setUiState('gridMode', gridMode);
  syncGridModeButtons();
  renderedTrails[gridMode] ||= [];
  trail = renderedTrails[gridMode];
  if (grid?.userData?.uniforms?.gridColor) grid.userData.uniforms.gridColor.value.setHex(info.color);
  // Snap smoothed output to the new mode so ghosts/trail don't glide between
  // physical variables; clear ghosts whose positions used the old variable.
  smoothedRenderedPosition.copy(renderedScenePositionForGridMode());
  ghostHistory = [];
  ghostWindowPos = null;
  lastGhostMs = 0;
  if (ring) ring.position.copy(smoothedRenderedPosition);
  updateGhostRings();
  updateTrailGeometry();
  updateGridModeReadout();
}

function rebuildGrid() {
  const replacement = createInfiniteFaint3DGrid(GRID_CELL_SIZE_SCENE, gridClarity, 0x5d7895);
  replacement.name = 'faint-3d-grid';
  replacement.renderOrder = -1;

  if (grid) {
    scene.remove(grid);
    disposeGrid(grid);
  }
  grid = replacement;
  scene.add(grid);
}

function disposeGrid(root) {
  const geometries = new Set();
  const materials = new Set();
  root.traverse((obj) => {
    if (obj.geometry && !geometries.has(obj.geometry)) { obj.geometry.dispose(); geometries.add(obj.geometry); }
    if (obj.material) {
      const list = Array.isArray(obj.material) ? obj.material : [obj.material];
      for (const material of list) { if (!materials.has(material)) { material.dispose(); materials.add(material); } }
    }
  });
}

function setGridClarity(value) {
  const parsed = Number(value);
  gridClarity = clamp(Number.isFinite(parsed) ? parsed : gridClarity, 0.02, 0.85);
  if (els.gridClarityOut) els.gridClarityOut.textContent = gridClarity.toFixed(2);
  if (els.gridClarity) els.gridClarity.value = gridClarity.toFixed(2);
  if (grid?.userData?.uniforms?.opacity) grid.userData.uniforms.opacity.value = gridClarity;
}

function snappedGridValue(value, step) {
  const safeValue = Number.isFinite(value) ? value : 0;
  return Math.round(safeValue / step) * step;
}

function updateGridCoverage() {
  // Blender/game-style infinite treadmill grid:
  //  • world-space cells remain snapped to cellSize (no pattern swimming)
  //  • rendered patch follows ring in cell-sized increments
  //  • fixed 5cm cells (GRID_CELL_SIZE_SCENE); no zoom-adaptive rescaling/pops
  //  • no finite rendered extent / expansion cap
  //  • origin grid pattern + home pose + camera auto-pan remain available
  if (!grid?.userData?.uniforms) return;

  const cellUniform = grid.userData.uniforms.cellSize;
  const anchor = smoothedCameraTarget || controls?.target || new THREE.Vector3();

  const cellSize = GRID_CELL_SIZE_SCENE; // true 5cm world cells at every zoom
  if (cellUniform) cellUniform.value = cellSize;

  function child(name) { return grid.children.find(candidate => candidate.name === name); }

  const xy = child('infinite-grid-xy');
  if (xy) {
    xy.visible = gridPlaneVisible.xy;
    xy.position.x = snappedGridValue(anchor.x, cellSize);
    xy.position.y = snappedGridValue(anchor.y, cellSize);
    xy.position.z = 0;
  }

  const xz = child('infinite-grid-xz');
  if (xz) {
    xz.visible = gridPlaneVisible.xz;
    xz.position.x = snappedGridValue(anchor.x, cellSize);
    xz.position.y = 0;
    xz.position.z = snappedGridValue(anchor.z, cellSize);
  }

  const yz = child('infinite-grid-yz');
  if (yz) {
    yz.visible = gridPlaneVisible.yz;
    yz.position.x = 0;
    yz.position.y = snappedGridValue(anchor.y, cellSize);
    yz.position.z = snappedGridValue(anchor.z, cellSize);
  }
}

function fixedViewOffset(view, distance) {
  if (view === 'x') return new THREE.Vector3(distance, 0, 0);
  if (view === '-x') return new THREE.Vector3(-distance, 0, 0);
  if (view === 'y') return new THREE.Vector3(0, distance, 0);
  if (view === '-y') return new THREE.Vector3(0, -distance, 0);
  if (view === 'z') return new THREE.Vector3(0, 0, distance);
  if (view === '-z') return new THREE.Vector3(0, 0, -distance);
  return new THREE.Vector3(0, 0, 0);
}

function applyFixedCameraView(view) {
  if (!camera || !controls) return;

  let distance = camera.position.distanceTo(controls.target);
  const homeDistance = HOME_CAMERA_POSITION.length();
  distance = clamp(Number.isFinite(distance) && distance > 0.05 ? distance : homeDistance, 0.05, 30);

  if (view === 'x' || view === '-x' || view === 'y' || view === '-y') camera.up.set(0, 0, 1);
  else camera.up.set(0, 1, 0); // ±z (and auto): +Y up is orthogonal to view dir

  camera.position.copy(controls.target).add(fixedViewOffset(view, distance));
  camera.lookAt(controls.target);
}

// ---------------------------------------------------------------------------
// Center visualisation views (ring 3D + registry-driven alternatives)
// ---------------------------------------------------------------------------
// The tab bar is generated from this registry (see web/center-views.js for
// the view contract). Registering a new view here is all it takes to add a
// tab; fired detections are dispatched to the ACTIVE view only.
const centerViews = new CenterViewRegistry();

// Prompt-driven scoring session in Device selection: random directional
// instruction, model score + raw stream + correct (asked) move logged to the
// backend /api/eval/* session files under data/eval/.
const CENTER_DIRECTIONS = ['left', 'right', 'up', 'down'];
let centerScoringMode = persistedUiState.deviceScoringMode !== false; // false = Free (plain directional interface, no consoles)
let lastSensorSampleTms = 0;
let centerTrialQueue = Promise.resolve();
const centerSession = {
  active: false,
  starting: false,
  id: '',
  trials: 0,
  correct: 0,
  expectedScoreSum: 0,
  expectedScoreCount: 0,
  expected: null,
  expectedSlug: null,
  phase: 'idle', // idle | awaiting_action
  mode: persistedUiState.deviceSessionMode === 'train' ? 'train' : 'score', // score: count prompt trials; train: harvest reps
  harvested: 0, // training mode: reps saved this session
  harvestStack: [], // training mode: [{slug, id, expected}] for remove-last/redo
  lastHarvestOk: null, // training mode: last harvest outcome for lastText styling
  moving: false,
  liveArmed: true, // ready to accept a live recognition for the current instruction
  episodeDone: false, // trial already captured during this motion episode
  motionStartedAt: 0,
  countedSegStartMs: 0, // segStartMs of the segment already scored (live/fallback dedupe)
  lastTrialAt: 0, // performance.now() of the last finalized trial (split-guard recency)
  promptShownAt: 0, // performance.now() when the current prompt appeared (reset-override reaction guard)
  lastSegEndMs: 0, // endMs of the last completed segment (split-adjacency detection)
  liveCandidateSlug: null, // split-guard stability: previous tick's slug
  liveCandidateCount: 0, // split-guard stability: consecutive ticks agreeing on it
  pendingPromptAdvance: false, // live-counted trial whose prompt advances when its segment completes
  segMotionStartAt: 0, // performance.now() when the current open segment was first seen moving
  segMotionSegStartMs: 0, // segStartMs matching segMotionStartAt
  latest: null, // last model snapshot seen while moving in current action
  lastResult: null,
  lastText: '',
  infoText: '',
};

function setRingChromeVisible(visible) {
  for (const el of [els.viewport, els.axisCompassWrap, els.readout]) {
    if (el) el.style.display = visible ? '' : 'none';
  }
  if (visible) onResize(); // canvas was display:none -> client size was 0
}

function initCenterViews() {
  centerViews.register({
    id: 'ring',
    label: 'Ring 3D',
    // Owns the pre-existing Three.js viewport + compass/readout chrome
    // instead of building its own element under the host.
    create: () => ({
      onShow: () => setRingChromeVisible(true),
      onHide: () => setRingChromeVisible(false),
    }),
  });
  centerViews.register(createDeviceSelectionView({
    cols: 5,
    rows: 5,
    col: Number.isFinite(Number(persistedUiState.deviceGridCol)) ? Number(persistedUiState.deviceGridCol) : 2,
    row: Number.isFinite(Number(persistedUiState.deviceGridRow)) ? Number(persistedUiState.deviceGridRow) : 2,
    sessionMode: centerSession.mode,
    onSessionMode: (mode) => setCenterSessionMode(mode),
    onModeSelect: (state) => setDeviceSessionState(state),
    onRemoveLastSample: () => { removeLastHarvestedSample(); },
    onPositionChange: (cursor) => {
      setUiState('deviceGridCol', cursor.col);
      setUiState('deviceGridRow', cursor.row);
    },
    scoring: centerScoringMode,
    onScoringToggle: (enabled) => setCenterScoringMode(enabled),
    onStartSession: () => { startCenterScoringSession(); },
    onRestartSession: () => { restartCenterScoringSession(); },
    onStopSession: () => { stopCenterScoringSession(); },
    onViewHide: () => {
      if (centerSession.active) stopCenterScoringSession();
    },
  }));

  if (els.centerViewTabs) {
    els.centerViewTabs.innerHTML = '';
    for (const def of centerViews.list()) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.dataset.centerView = def.id;
      btn.textContent = def.label;
      btn.setAttribute('role', 'tab');
      btn.addEventListener('click', () => setCenterView(def.id));
      els.centerViewTabs.appendChild(btn);
    }
  }
  setCenterView(centerViews.has(persistedUiState.centerView) ? persistedUiState.centerView : 'ring');
  updateCenterScoringUI();
}

function setCenterView(id) {
  if (!centerViews.setActive(id, els.centerViewHost)) return;
  // Ring-only chrome (Three.js viewport, compass map, readout) must stay
  // hidden in every other view, including when booting straight into one.
  setRingChromeVisible(id === 'ring');
  setUiState('centerView', id);
  syncCenterSessionWithDetect();
  document.querySelectorAll('[data-center-view]').forEach((btn) => {
    const on = btn.dataset.centerView === id;
    btn.classList.toggle('active', on);
    btn.setAttribute('aria-selected', on ? 'true' : 'false');
  });
}

function getDeviceViewHandle() {
  return centerViews.handleFor('device-selection', els.centerViewHost);
}

function activeDirectionalGestures() {
  const matches = mlGestures.filter((g) => !mlActiveFolder || String(g.folder || '').toLowerCase() === mlActiveFolder.toLowerCase());
  return matches.length ? matches : mlGestures;
}

function findGestureForDirection(dir) {
  const list = activeDirectionalGestures();
  return list.find((g) => gestureDirection(g.slug) === dir)
    || list.find((g) => gestureDirection(g.name) === dir)
    || null;
}

function centerDirectionScores(probs) {
  const out = { left: 0, right: 0, up: 0, down: 0 };
  if (!probs) return out;
  for (const [slug, p] of Object.entries(probs)) {
    const d = gestureDirection(slug);
    if (d) out[d] += Number(p) || 0;
  }
  return out;
}

function setCenterScoringMode(enabled) {
  centerScoringMode = Boolean(enabled);
  setUiState('deviceScoringMode', centerScoringMode);
  if (!centerScoringMode && centerSession.active) stopCenterScoringSession();
  updateCenterScoringUI();
  syncCenterSessionWithDetect();
}

// Session lifecycle follows the Detect toggle while scoring mode is active
// in the Device selection view: Detect ON starts a session, Detect OFF stops it.
function syncCenterSessionWithDetect() {
  const inDevice = centerViews.activeId === 'device-selection';
  if (!inDevice) {
    if (centerSession.active) stopCenterScoringSession();
    return;
  }
  if (!centerScoringMode) return;
  if (mlDetectOn && !centerSession.active && !centerSession.starting) {
    startCenterScoringSession();
  } else if (!mlDetectOn && centerSession.active) {
    stopCenterScoringSession();
  }
}

// Combined bottom toolbar switch: Scoring | Training. Sessions
// start/stop with the Detect toggle; switching mode mid-session restarts it.
function setDeviceSessionState(state) {
  if (state === 'free') {
    // Plain directional interface: consoles hidden, any session stopped.
    // centerSession.mode is preserved for when Scoring/Training resumes.
    if (centerScoringMode) setCenterScoringMode(false);
    updateCenterScoringUI();
    return;
  }
  if (state !== 'score' && state !== 'train') return;
  const mode = state === 'train' ? 'train' : 'score';
  const prev = centerSession.mode;
  centerSession.mode = mode;
  setUiState('deviceSessionMode', mode);
  if (!centerScoringMode) {
    setCenterScoringMode(true); // session sync starts it in the new mode
  } else if (prev !== mode && centerSession.active) {
    restartCenterScoringSession();
  }
  updateCenterScoringUI();
}

function setCenterSessionMode(mode) {
  const next = mode === 'train' ? 'train' : 'score';
  if (next === centerSession.mode) { updateCenterScoringUI(); return; }
  centerSession.mode = next;
  setUiState('deviceSessionMode', next);
  // Trials/harvests from the other mode would pollute this session's
  // counters, so a mid-session switch restarts it clean.
  if (centerSession.active) restartCenterScoringSession();
  else updateCenterScoringUI();
}

function updateCenterScoringUI() {
  const h = getDeviceViewHandle();
  if (!h) return;
  h.setScoringEnabled(centerScoringMode);
  if (centerScoringMode && centerSession.active) {
    if (centerSession.expected) {
      h.setInstruction(centerSession.expected, 'Perform the gesture');
    } else {
      h.setInstruction(null, 'Starting session…');
    }
  } else {
    h.setInstruction(null, centerScoringMode ? 'Start session' : '');
  }
  const trials = centerSession.trials;
  const train = centerSession.mode === 'train';
  h.setSessionState({
    recording: centerSession.active,
    trials,
    correct: train ? (centerSession.harvested || 0) : (centerSession.correct || 0),
    accuracy: train || trials === 0 ? null : (centerSession.correct || 0) / trials,
    avgScore: !train && centerSession.expectedScoreCount > 0
      ? centerSession.expectedScoreSum / centerSession.expectedScoreCount
      : null,
    subText: train ? `${centerSession.harvested || 0} harvested` : null,
    scoreCaption: train ? 'HARVESTED / ATTEMPTS' : 'SCORE / TOTAL',
    mode: centerSession.mode,
    canUndo: train && centerSession.active && (centerSession.harvestStack || []).length > 0,
    lastText: centerSession.lastText || '',
    lastOk: train
      ? centerSession.lastHarvestOk
      : (centerSession.lastResult ? centerSession.lastResult.correct : null),
    infoText: centerSession.infoText || '',
  });
}

function nextCenterInstruction() {
  const prev = centerSession.expected;
  const choices = CENTER_DIRECTIONS.filter((d) => d !== prev);
  const dir = choices[Math.floor(Math.random() * choices.length)];
  const g = findGestureForDirection(dir);
  centerSession.expected = dir;
  centerSession.expectedSlug = g ? g.slug : null;
  centerSession.promptShownAt = performance.now();
  centerSession.phase = 'awaiting_action';
  centerSession.latest = null;
  centerSession.motionStartedAt = 0;
  updateCenterScoringUI();
}

async function startCenterScoringSession() {
  if (!centerScoringMode || centerSession.active || centerSession.starting) return;
  centerSession.starting = true;
  try {
    if (!mlDetectOn) await setMlDetect(true, mlThreshold);
    if (!mlDetectOn) throw new Error('enable Detect to run a scoring session');
    const res = await mlApi('/api/eval/start', { method: 'POST', body: JSON.stringify({}) });
    centerSession.active = true;
    centerSession.id = res.id || '';
    centerSession.trials = 0;
    centerSession.correct = 0;
    centerSession.expectedScoreSum = 0;
    centerSession.expectedScoreCount = 0;
    centerSession.expected = null;
    centerSession.expectedSlug = null;
    centerSession.phase = 'awaiting_action';
    centerSession.moving = false;
    centerSession.liveArmed = true;
    centerSession.episodeDone = false;
    centerSession.motionStartedAt = 0;
    centerSession.countedSegStartMs = 0;
    centerSession.pendingPromptAdvance = false;
    centerSession.lastTrialAt = 0;
    centerSession.lastSegEndMs = 0;
    centerSession.liveCandidateSlug = null;
    centerSession.liveCandidateCount = 0;
    centerSession.segMotionStartAt = 0;
    centerSession.segMotionSegStartMs = 0;
    centerSession.harvested = 0;
    centerSession.harvestStack = [];
    centerSession.lastHarvestOk = null;
    centerSession.latest = null;
    centerSession.lastResult = null;
    centerSession.lastText = '';
    centerSession.infoText = `Session ${centerSession.id} \u00b7 recording raw \u00b7 ${centerSession.mode === 'train' ? 'training (harvest reps)' : 'scoring'}`;
    centerTrialQueue = Promise.resolve();
    nextCenterInstruction();
    updateCenterScoringUI();
  } catch (err) {
    alert(err.message);
  } finally {
    centerSession.starting = false;
  }
}

async function stopCenterScoringSession(skipStagingModal = false) {
  if (!centerSession.active) return;
  const sessionId = centerSession.id;
  const wasTrain = centerSession.mode === 'train';
  centerSession.active = false;
  centerSession.moving = false;
  centerSession.liveArmed = false;
  centerSession.phase = 'idle';
  try {
    await centerTrialQueue.catch(() => {});
    const res = await mlApi('/api/eval/stop', { method: 'POST', body: JSON.stringify({}) });
    centerSession.infoText = `Saved ${res.jsonFile || ''} \u00b7 ${res.trialCount ?? centerSession.trials} trials \u00b7 ${res.sampleCount ?? 0} samples${res.trimmedSamples ? ` \u00b7 ${res.trimmedSamples} idle trimmed` : ''}`;
  } catch (err) {
    centerSession.infoText = 'Session stopped';
    console.warn('eval stop failed', err);
  }
  updateCenterScoringUI();
  // Training sessions end with the staging choice: keep selected samples
  // as training data or discard them (see openStagingModal).
  if (!skipStagingModal && wasTrain && sessionId) openStagingModal(sessionId);
}

async function restartCenterScoringSession() {
  if (centerSession.active) await stopCenterScoringSession(true);
  if (centerScoringMode) await startCenterScoringSession();
}

function finalizeCenterScoringTrial() {
  const expected = centerSession.expected;
  if (!expected) return;
  centerSession.lastTrialAt = performance.now();
  const snap = centerSession.latest;
  const probs = snap && snap.probs ? snap.probs : null;
  const expectedClass = centerSession.expectedSlug || (findGestureForDirection(expected)?.slug ?? null);
  const hasExpectedClass = probs
    ? Object.keys(probs).some((slug) => gestureDirection(slug) === expected)
    : false;
  const expectedScore = hasExpectedClass ? centerDirectionScores(probs)[expected] : null;
  const predicted = snap && snap.gesture ? snap.gesture : null;
  const predictedDirection = gestureDirection(predicted);
  const score = snap ? Number(snap.confidence) || 0 : 0;
  const correct = predictedDirection === expected;
  const trial = {
    index: centerSession.trials + 1,
    expected, // the instructed / correct move
    expectedClass,
    expectedScore: expectedScore == null ? null : Number(expectedScore.toFixed(6)),
    score: Number(score.toFixed(6)),
    predicted,
    predictedDirection,
    correct,
    top3: snap ? snap.top3 : [],
    probs,
    at: new Date().toISOString(),
    lastTms: lastSensorSampleTms,
    motionMs: centerSession.motionStartedAt ? Math.round(performance.now() - centerSession.motionStartedAt) : null,
  };
  centerSession.trials += 1;
  if (correct) centerSession.correct += 1;
  if (expectedScore != null) {
    centerSession.expectedScoreSum += expectedScore;
    centerSession.expectedScoreCount += 1;
  }
  centerSession.lastResult = trial;
  const pct = (v) => (v == null ? '\u2014' : Math.round(v * 100) + '%');
  centerSession.lastText = `#${trial.index} ${expected.toUpperCase()} \u2192 ${predicted || '\u2014'} ${pct(score)} (asked ${pct(expectedScore)}) ${correct ? '\u2713' : '\u2717'}`;
  centerTrialQueue = centerTrialQueue
    .then(() => mlApi('/api/eval/trial', { method: 'POST', body: JSON.stringify(trial) }))
    .catch((err) => console.warn('eval trial save failed', err));
  // "Assume the user does it correctly": the dot follows the instruction.
  getDeviceViewHandle()?.move(expected);
  getDeviceViewHandle()?.flashFeedback(correct);
  return trial;
}

// Live recognition for scoring: same condition/timing as the Detect live
// banner (confidence >= Detect threshold, directional, non-negative, not
// tube-rejected/dropped-reset). Fires immediately during the motion and
// disarms until the backend completes that segment (ml_segment) so one
// motion cannot count twice.
// Live-trial age gates. Max: a live window integrates the whole open
// segment, so once a segment has run long (fused multi-gesture motion
// whose user pause stayed under the segmenter's quiet tail) its ticks
// are contaminated. In session 20261217-231500 every live wrong fired
// >=960 ms into its segment while correct trials fired at a median of
// 580 ms. Past the gate we do not score live; the completed-segment
// fallback scores it instead. Raised 900 -> 1400 ms after burst-anchored
// windows made late ticks burst-relative (session 20261219-003452: half
// the trials fell back to segment completion, ~1.1 s onset-to-success).
const CENTER_LIVE_MAX_SEG_AGE_MS = 1400;
// Minimum segment age for a live trial: first-tick windows are mostly
// pre-roll/stale content and fire instagarbage verdicts at segment onset
// (measured garbage fires were at 0-96 ms; early partial windows also
// misread up-gestures at 240-340 ms in session 20261219-141506).
const CENTER_LIVE_MIN_SEG_AGE_MS = 350;
// Live trials use the Detect slider threshold (default 0.9): partial
// windows cross 0.55-0.85 with wrong classes (session 141506 wrongs at
// 0.66/0.88), so the slider default is high; segment-completion fallback
// uses the same slider value.
// Split-segment guard: a segment that starts exactly at the previous
// segment's end (reversal split / immediate next motion) counted within
// this window of the last trial is usually the previous gesture's return
// phase, not the prompted gesture (0/11 correct in sessions 140220/140456
// for <1000 ms pairs). Such segments must age 600 ms and agree on two
// consecutive ticks before counting; all other segments are unaffected.
const CENTER_SPLIT_GUARD_WINDOW_MS = 1000;
const CENTER_SPLIT_MIN_SEG_AGE_MS = 600;

function onCenterScoringLive(msg) {
  if (!centerScoringMode || !centerSession.active) return;
  if (centerViews.activeId !== 'device-selection') return;
  // Training mode harvests on segment completion only (full filtered
  // window); live partial-window ticks never count as samples.
  if (centerSession.mode === 'train') return;
  if (!msg.moving) {
    centerSession.liveArmed = true;
    centerSession.segMotionStartAt = 0;
    centerSession.segMotionSegStartMs = 0;
    centerSession.liveCandidateSlug = null;
    centerSession.liveCandidateCount = 0;
    return;
  }
  // Track when this open segment started moving (age gate + trial motionMs).
  const segStartMs = Number(msg.segStartMs) || 0;
  if (!centerSession.segMotionStartAt || (segStartMs && segStartMs !== centerSession.segMotionSegStartMs)) {
    centerSession.segMotionStartAt = performance.now();
    centerSession.segMotionSegStartMs = segStartMs;
    centerSession.liveCandidateSlug = null;
    centerSession.liveCandidateCount = 0;
  }
  if (!centerSession.liveArmed) return;
  // Dedupe: this segment was already scored (segment fallback beat this tick).
  if (segStartMs && segStartMs === centerSession.countedSegStartMs) return;
  if (performance.now() - centerSession.segMotionStartAt > CENTER_LIVE_MAX_SEG_AGE_MS) return;
  // Split-segment guard (see constants): split-adjacent segment starting
  // within the guard window of the last counted trial must age longer.
  const splitGuarded = Boolean(segStartMs && centerSession.lastSegEndMs && segStartMs === centerSession.lastSegEndMs
    && centerSession.lastTrialAt && performance.now() - centerSession.lastTrialAt < CENTER_SPLIT_GUARD_WINDOW_MS);
  const minAgeMs = splitGuarded ? CENTER_SPLIT_MIN_SEG_AGE_MS : CENTER_LIVE_MIN_SEG_AGE_MS;
  if (performance.now() - centerSession.segMotionStartAt < minAgeMs) return;
  if (centerSession.phase !== 'awaiting_action' || !centerSession.expected) return;
  const top3 = Array.isArray(msg.top3) ? msg.top3 : [];
  const slug = msg.gesture || (top3[0] && top3[0][0]) || null;
  if (!gestureDirection(slug)) return;
  // NOTE: no prompt-aware override here. The prompt is ground truth for
  // scoring only; using it to accept/reject detections would leak the
  // label into the detector and inflate measured accuracy (tried in
  // 3a6fdd6, reverted — real usage has no prompt to lean on).
  if (msg.droppedReset || msg.negativeTop || msg.tubeReject) return;
  const confidence = Number(msg.confidence) || 0;
  if (!(confidence >= mlThreshold)) return;
  // Stability: require the same slug on two consecutive ticks before
  // counting (early partial-window misreads flip class as the gesture
  // completes; split-guard segments additionally waited out the return
  // phase via the higher min-age above).
  if (centerSession.liveCandidateSlug === slug) {
    centerSession.liveCandidateCount++;
  } else {
    centerSession.liveCandidateSlug = slug;
    centerSession.liveCandidateCount = 1;
  }
  if (centerSession.liveCandidateCount < 2) return;
  centerSession.motionStartedAt = centerSession.segMotionStartAt || performance.now();
  if (segStartMs) centerSession.countedSegStartMs = segStartMs;
  centerSession.latest = {
    gesture: slug,
    confidence,
    top3,
    probs: msg.probs || null,
    negativeTop: false,
  };
  finalizeCenterScoringTrial();
  // Deferred prompt advance: success feedback (flash, dot, score) is
  // instant, but the next prompt only appears when this segment
  // completes. Immediate advance was tried (commit 2e937ec) and failed:
  // sessions 151321/151432 dropped to 16/28 with segments fusing up to
  // 8 s because the next gesture starts inside the still-open segment.
  centerSession.pendingPromptAdvance = true;
  centerSession.liveArmed = false;
}

// Segment completion events re-arm live scoring for the next gesture (and
// serve as a fallback if a live tick was missed). Negatives, tube-rejected
// and reset segments are ignored.
function onCenterScoringSegment(msg) {
  if (!centerScoringMode || !centerSession.active) return;
  if (centerViews.activeId !== 'device-selection') return;
  if (centerSession.mode === 'train') { onCenterScoringTrainSegment(msg); return; }
  if (Number(msg.endMs)) centerSession.lastSegEndMs = Number(msg.endMs);
  centerSession.liveCandidateSlug = null;
  centerSession.liveCandidateCount = 0;
  const wasArmed = centerSession.liveArmed;
  centerSession.liveArmed = true;
  centerSession.segMotionStartAt = 0;
  centerSession.segMotionSegStartMs = 0;
  // Deferred prompt advance: the live-counted segment just completed, so
  // the next prompt goes up only now (not mid-segment).
  if (centerSession.pendingPromptAdvance && Number(msg.startMs) && Number(msg.startMs) === centerSession.countedSegStartMs) {
    centerSession.pendingPromptAdvance = false;
    nextCenterInstruction();
  }
  if (!wasArmed) return; // this segment's live recognition already counted
  // Dedupe vs the live path: handleSegment is spawned as a goroutine on the
  // server, so an idle tick can re-arm scoring before this message arrives
  // and the same motion would otherwise be scored twice (once live, once
  // here against the next instruction).
  if (Number(msg.startMs) && Number(msg.startMs) === centerSession.countedSegStartMs) return;
  if (centerSession.phase !== 'awaiting_action' || !centerSession.expected) return;
  const verdict = String(msg.verdict || '');
  const top3 = Array.isArray(msg.top3) ? msg.top3 : [];
  const slug = msg.gesture || (top3[0] && top3[0][0]) || null;
  if (!gestureDirection(slug)) return; // negatives/non-directional never count
  if (verdict === 'reset' || verdict === 'dropped-reset' || verdict === 'tube-reject') return;
  if (msg.negativeTop || msg.tubeReject) return;
  const confidence = Number(msg.confidence) || 0;
  if (!(confidence >= mlThreshold)) return; // aligned to Confidence threshold
  if (Number(msg.startMs)) centerSession.countedSegStartMs = Number(msg.startMs);
  centerSession.motionStartedAt = performance.now() - (Number(msg.durMs) || 0);
  centerSession.latest = {
    gesture: slug,
    confidence,
    top3,
    probs: msg.probs || null,
    negativeTop: false,
  };
  finalizeCenterScoringTrial();
  nextCenterInstruction();
}

// Training mode: a completed segment becomes a candidate rep for the
// prompted gesture. The server filters (verdict/duration/peak/burst) and
// burst-crops; accepted reps advance the prompt, rejected attempts keep
// the prompt so the user simply redoes the gesture. The audit trial is
// still logged via finalizeCenterScoringTrial.
function onCenterScoringTrainSegment(msg) {
  centerSession.liveArmed = true;
  centerSession.segMotionStartAt = 0;
  centerSession.segMotionSegStartMs = 0;
  if (centerSession.phase !== 'awaiting_action' || !centerSession.expected) return;
  const verdict = String(msg.verdict || '');
  if (verdict === 'reset' || verdict === 'dropped-reset' || verdict === 'tube-reject') return;
  if (msg.negativeTop || msg.tubeReject) return;
  const expected = centerSession.expected;
  const slug = centerSession.expectedSlug || (findGestureForDirection(expected)?.slug ?? null);
  if (!slug) return;
  const top3 = Array.isArray(msg.top3) ? msg.top3 : [];
  const topSlug = msg.gesture || (top3[0] && top3[0][0]) || null;
  centerSession.motionStartedAt = performance.now() - (Number(msg.durMs) || 0);
  centerSession.latest = {
    gesture: topSlug,
    confidence: Number(msg.confidence) || 0,
    top3,
    probs: msg.probs || null,
    negativeTop: false,
  };
  finalizeCenterScoringTrial();
  const payload = { sessionId: centerSession.id, slug, startMs: Number(msg.startMs) || 0, endMs: Number(msg.endMs) || 0, verdict };
  centerTrialQueue = centerTrialQueue.then(async () => {
    let res = null;
    try {
      const r = await fetch('/api/eval/harvest', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      res = await r.json().catch(() => null);
    } catch { res = null; }
    if (res && res.ok) {
      centerSession.harvested = (centerSession.harvested || 0) + 1;
      centerSession.harvestStack.push({ slug, id: res.id, expected });
      centerSession.lastHarvestOk = true;
      centerSession.lastText = `#${centerSession.harvested} ${expected.toUpperCase()} staged #${res.id} \u00b7 peak ${Math.round(Number(res.peakGyro) || 0)}\u00b0/s`;
      nextCenterInstruction();
    } else {
      centerSession.lastHarvestOk = false;
      centerSession.lastText = `${expected.toUpperCase()} rejected (${(res && res.reason) || 'harvest unavailable'}) \u2014 redo`;
    }
    updateCenterScoringUI();
  });
}

// Remove the last harvested sample and re-ask for that gesture (redo).
async function removeLastHarvestedSample() {
  const stack = centerSession.harvestStack || [];
  const item = stack[stack.length - 1];
  if (!item) return;
  try {
    await mlApi('/api/eval/harvest/undo', { method: 'POST', body: JSON.stringify({ sessionId: centerSession.id, slug: item.slug, id: item.id }) });
    stack.pop();
    centerSession.harvested = Math.max(0, (centerSession.harvested || 0) - 1);
    centerSession.expected = item.expected;
    centerSession.expectedSlug = item.slug;
    centerSession.phase = 'awaiting_action';
    centerSession.latest = null;
    centerSession.motionStartedAt = 0;
    centerSession.liveArmed = true;
    centerSession.lastHarvestOk = null;
    centerSession.lastResult = null;
    centerSession.lastText = `Removed ${item.slug} rep${item.id} \u2014 redo ${item.expected.toUpperCase()}`;
  } catch (err) {
    centerSession.lastHarvestOk = false;
    centerSession.lastText = `Remove failed: ${err.message}`;
  }
  updateCenterScoringUI();
}

// End-of-training-session staging modal: harvested samples are held in
// staging (not yet training data). One column per gesture, card rows like
// the Train tab rep list; tick samples to keep (per-gesture Select all in
// the column header, or Select everything), then Keep selected commits
// them to the store and retrains; Discard all throws the staging away.
async function openStagingModal(sessionId) {
  let data = null;
  try {
    data = await mlApi(`/api/eval/harvest/staged?sessionId=${encodeURIComponent(sessionId)}`);
  } catch (err) {
    console.warn('staging list failed', err);
    return;
  }
  const staged = (data && data.staged) || {};
  if (!data || !data.total) return;
  document.querySelector('.harvest-modal-overlay')?.remove();
  const el = (tag, cls, text) => {
    const n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  };
  const overlay = el('div', 'harvest-modal-overlay');
  const modal = el('div', 'harvest-modal');
  const header = el('div', 'harvest-modal-head');
  header.appendChild(el('h2', 'harvest-modal-title', 'Training samples'));
  const countEl = el('span', 'gesture-meta harvest-selected-count', '0 selected');
  const selectAllBtn = el('button', 'ml-mini-btn', 'Select everything');
  header.append(countEl, selectAllBtn);
  modal.appendChild(header);
  modal.appendChild(el('p', 'gesture-meta harvest-modal-sub', 'Tick the samples to keep as training data. Nothing is saved until you confirm.'));

  const cols = el('div', 'harvest-cols');
  const slugOrder = ['left', 'right', 'up', 'down', ...Object.keys(staged).filter((s) => !['left', 'right', 'up', 'down'].includes(s)).sort()];
  const keepBoxes = [];
  for (const slug of slugOrder) {
    const items = staged[slug];
    if (!items || !items.length) continue;
    const col = el('div', 'harvest-col');
    const colHead = el('div', 'harvest-col-head');
    const title = el('span', 'harvest-col-title', `${slug} \u00b7 ${items.length}`);
    const selectAll = document.createElement('input');
    selectAll.type = 'checkbox';
    selectAll.className = 'harvest-select-all';
    selectAll.title = `Select all ${slug}`;
    const selectAllLabel = el('label', 'harvest-select-all-label');
    selectAllLabel.append(selectAll, el('span', null, 'Select all'));
    colHead.append(title, selectAllLabel);
    col.appendChild(colHead);
    const boxes = [];
    for (const m of items) {
      const row = el('label', 'ml-rep-row harvest-rep-row');
      const box = document.createElement('input');
      box.type = 'checkbox';
      box.className = 'harvest-keep';
      box.dataset.slug = slug;
      box.dataset.id = String(m.id);
      keepBoxes.push(box);
      boxes.push(box);
      row.append(
        box,
        el('span', 'ml-rep-id', `#${m.id}`),
        el('span', 'gesture-meta harvest-rep-meta', `${Math.round(Number(m.peakGyro) || 0)}\u00b0/s \u00b7 ${m.burstMs || 0}ms \u00b7 ${m.frames || 0}f`),
      );
      col.appendChild(row);
    }
    selectAll.addEventListener('change', () => {
      for (const b of boxes) b.checked = selectAll.checked;
      refreshCount();
    });
    for (const b of boxes) {
      b.addEventListener('change', () => {
        selectAll.checked = boxes.every((x) => x.checked);
        refreshCount();
      });
    }
    cols.appendChild(col);
  }
  modal.appendChild(cols);

  const footer = el('div', 'harvest-modal-foot');
  const discardBtn = el('button', 'ml-mini-btn harvest-discard', 'Discard all');
  const keepBtn = el('button', 'ml-mini-btn harvest-keep-btn', 'Keep selected');
  keepBtn.disabled = true;
  footer.append(discardBtn, keepBtn);
  modal.appendChild(footer);
  overlay.appendChild(modal);
  document.body.appendChild(overlay);

  function refreshCount() {
    const n = keepBoxes.filter((b) => b.checked).length;
    countEl.textContent = `${n} selected`;
    keepBtn.textContent = n > 0 ? `Keep selected (${n})` : 'Keep selected';
    keepBtn.disabled = n === 0;
  }
  selectAllBtn.addEventListener('click', () => {
    for (const b of keepBoxes) b.checked = true;
    document.querySelectorAll('.harvest-select-all').forEach((b) => { b.checked = true; });
    refreshCount();
  });
  const close = () => overlay.remove();
  discardBtn.addEventListener('click', async () => {
    try {
      await mlApi('/api/eval/harvest/discard', { method: 'POST', body: JSON.stringify({ sessionId }) });
      centerSession.infoText = 'Staged samples discarded';
    } catch (err) {
      centerSession.infoText = `Discard failed: ${err.message}`;
    }
    close();
    updateCenterScoringUI();
  });
  keepBtn.addEventListener('click', async () => {
    const keep = keepBoxes.filter((b) => b.checked).map((b) => ({ slug: b.dataset.slug, id: Number(b.dataset.id) }));
    try {
      const res = await mlApi('/api/eval/harvest/commit', { method: 'POST', body: JSON.stringify({ sessionId, keep }) });
      centerSession.infoText = `Kept ${res.kept ?? keep.length} staged samples \u00b7 retraining`;
      close();
    } catch (err) {
      centerSession.infoText = `Keep failed: ${err.message}`;
    }
    updateCenterScoringUI();
  });
  refreshCount();
}

function render() {
  const nowMs = performance.now();
  const dt = clamp((nowMs - lastRenderFrameMs) / 1000, 0.001, 0.05);
  lastRenderFrameMs = nowMs;

  // Damped rendered output: the ring (and therefore camera + ghosts) chase
  // the raw per-sample mode vector exponentially instead of snapping to it.
  // Velocity/acceleration modes use a much slower chase + deadband hold.
  const playbackPosNow = tickPlayback(dt);
  if (ring) {
    // Playback syncs pos/vel/accel into the same globals, so the selected
    // Vector (Displacement/Velocity/Acceleration) drives playback like live.
    const desired = renderedScenePositionForGridMode();
    if (playbackPosNow && playbackQuat) desiredOrientation.copy(playbackQuat);
    if (smoothedRenderedPosition.distanceTo(desired) > RENDERED_POSITION_DEADBAND) {
      smoothedRenderedPosition.lerp(
        desired,
        1 - Math.exp(-dt * renderedPositionSmoothingPerS()),
      );
    }
    ring.position.copy(smoothedRenderedPosition);
  }

  if (ring) {
    ring.quaternion.slerp(desiredOrientation, 1 - Math.exp(-dt * ORIENTATION_SMOOTHING_PER_S));
  }

  snapshotGhost(nowMs);
  updateGhostRings(nowMs);
  updateHomeGhost(nowMs);

  updateMlWindowVisual(nowMs);

  // Smooth calibration countdown (detailed state/results refresh on 1s poll).
  if (els.calibrationPanel && !els.calibrationPanel.hidden && poseCalibrationUntil > 0) {
    const remainingMs = Math.max(0, poseCalibrationUntil - nowMs);
    if (els.calibrationTimer) els.calibrationTimer.textContent = (remainingMs / 1000).toFixed(1) + 's';
    if (els.calibrationBarFill) {
      const pct = clamp(100 * (1 - remainingMs / Math.max(1, calibrationDurationMs)), 0, 100);
      els.calibrationBarFill.style.width = pct.toFixed(1) + '%';
    }
  }

  // Non-ring center views (e.g. device selection) replace the ring visual
  // entirely: skip the Three.js camera/grid/compass work below (pose state
  // above still tracks, so switching back to the ring is seamless).
  if (centerViews.activeId && centerViews.activeId !== 'ring') return;

  // Orbit/zoom pivot = ring centre. Ring itself moves; target + camera
  // auto-pan to the smoothed rendered output, preserving current viewing
  // direction + zoom. ±X/±Y/±Z presets apply once on selection (compass);
  // manual orbit stays free afterwards in every view — nothing re-snaps.
  if (controls && camera) {
    // Second smoothing stage for the camera only: pan target lags the ring
    // slightly but never snaps/jitters with per-sample velocity noise.
    smoothedCameraTarget.lerp(smoothedRenderedPosition, 1 - Math.exp(-dt * CAMERA_PAN_SMOOTHING_PER_S));
    const newTarget = smoothedCameraTarget.clone();
    const previousTarget = controls.target.clone();
    const targetDelta = newTarget.clone().sub(previousTarget);

    if (targetDelta.lengthSq() > 1e-12) camera.position.add(targetDelta);
    controls.target.copy(newTarget);
    controls.update();
  }

  updateGridCoverage();
  updateGridModeReadout();
  updatePoseReadout();
  updateAxisCompass();
  if (renderer && scene && camera) renderer.render(scene, camera);
}

function updateAxisCompass() {
  if (!camera) return;

  // World axes expressed in camera coordinates. SVG y points down; Blender
  // compass uses screen +x right / +y up. Keep axis colors + layout in theme.
  const inverseCameraQuaternion = camera.quaternion.clone().invert();
  const radius = 32;
  const axisLength = 1.25; // label placement just outside positive poles
  const axes = [
    { key: 'X', vector: new THREE.Vector3(1, 0, 0).applyQuaternion(inverseCameraQuaternion) },
    { key: 'Y', vector: new THREE.Vector3(0, 1, 0).applyQuaternion(inverseCameraQuaternion) },
    { key: 'Z', vector: new THREE.Vector3(0, 0, 1).applyQuaternion(inverseCameraQuaternion) },
  ];

  for (const { key, vector } of axes) {
    const line = document.getElementById(`axisCompass${key}Line`);
    const cap = document.getElementById(`axisCompass${key}Cap`);
    const label = document.getElementById(`axisCompass${key}Label`);
    const group = document.getElementById(`axisCompass${key}`);
    if (!line || !cap || !label || !group) continue;

    const x = clamp(vector.x * radius, -radius, radius);
    const y = clamp(-vector.y * radius, -radius, radius);
    const labelX = clamp(vector.x * radius * axisLength, -radius * 1.4, radius * 1.4);
    const labelY = clamp(-vector.y * radius * axisLength, -radius * 1.4, radius * 1.4);

    line.setAttribute('x1', '0');
    line.setAttribute('y1', '0');
    line.setAttribute('x2', x.toFixed(3));
    line.setAttribute('y2', y.toFixed(3));
    cap.setAttribute('cx', x.toFixed(3));
    cap.setAttribute('cy', y.toFixed(3));
    label.setAttribute('x', labelX.toFixed(3));
    label.setAttribute('y', (labelY + 4).toFixed(3));

    // Slight depth cue, matching Blender's orientation gizmo without changing
    // any actual viewport axis alignment. Front-facing axes are clearer.
    group.setAttribute('opacity', clamp(0.55 + vector.z * 0.35, 0.45, 1).toFixed(3));
  }
}

// ---------------------------------------------------------------------------
// Trail
// ---------------------------------------------------------------------------

function resetTrail() {
  renderedTrails = { displacement: [], velocity: [], acceleration: [] };
  trail = renderedTrails[gridMode] || renderedTrails.velocity;
  ghostHistory = [];
  ghostWindowPos = null;
  lastGhostMs = 0;
  updateGhostRings();
  updateTrailGeometry();
}

function snapshotGhost(nowMs) {
  if (!ring) return;
  if (ghostWindowPos === null) ghostWindowPos = smoothedRenderedPosition.clone();
  if (nowMs - lastGhostMs < GHOST_INTERVAL_MS) return;

  // Per-window speed gate: restart the measurement window every interval so
  // slow sub-threshold drift never accumulates into a ghost snapshot.
  const elapsedS = Math.max((nowMs - lastGhostMs) / 1000, 0.001);
  const windowSpeed = smoothedRenderedPosition.distanceTo(ghostWindowPos) / elapsedS;
  lastGhostMs = nowMs;
  ghostWindowPos = smoothedRenderedPosition.clone();
  if (windowSpeed < GHOST_MIN_SPEED_PER_S) return; // damped/calibrated rest: no ghost

  const last = ghostHistory[ghostHistory.length - 1];
  if (last && smoothedRenderedPosition.distanceTo(last.position) < GHOST_MIN_MOVE) return;
  ghostHistory.push({ position: smoothedRenderedPosition.clone(), quaternion: ring.quaternion.clone(), time: nowMs });
  while (ghostHistory.length > GHOST_COUNT) ghostHistory.shift();
}

function updateGhostRings(nowMs = performance.now()) {
  if (!ghostRings?.length) return;

  // Expire by wall-clock age first: at rest no new snapshots arrive, so
  // without this the last ghosts would linger forever.
  ghostHistory = ghostHistory.filter(snap => nowMs - snap.time <= ghostTtlMs);

  const count = ghostHistory.length;
  ghostRings.forEach((ghost, i) => {
    const snap = ghostHistory[count - 1 - i]; // i=0 is newest
    if (!snap) { ghost.visible = false; return; }
    const age = clamp((nowMs - snap.time) / ghostTtlMs, 0, 1); // 0 fresh -> 1 expiring
    ghost.visible = age < 1;
    ghost.position.copy(snap.position);
    ghost.quaternion.copy(snap.quaternion);
    // Hue encodes age: bright cyan (new) sweeps through blue/violet to
    // magenta (old), darkening + fading to transparent at expiry.
    ghost.material.color.setHSL(
      0.52 + age * 0.33, // cyan -> blue -> violet -> magenta
      0.9 - age * 0.25,
      0.65 - age * 0.23,
    );
    ghost.material.opacity = 0.3 * Math.pow(1 - age, 1.4);
  });
}

// Origin home ghost also expires: faded out over ghostTtlMs since init/reset,
// then hidden until the next reset. Trail-length minimum => disappears fast.
function updateHomeGhost(nowMs = performance.now()) {
  if (!homeRing) return;
  const age = clamp((nowMs - homeGhostBornMs) / Math.max(1, ghostTtlMs), 0, 1);
  homeRing.material.opacity = 0.11 * (1 - age);
  homeRing.visible = homeRing.material.opacity > 0.005;
}

function resetRingMotion() {
  ringPosition.set(0, 0, 0);
  ringVelocity.set(0, 0, 0);
  renderedDisplacementPosition.set(0, 0, 0);
  smoothedRenderedPosition.set(0, 0, 0);
  smoothedCameraTarget.set(0, 0, 0); // camera glides home with pan smoothing
  homeGhostBornMs = performance.now();
  if (homeRing) { homeRing.material.opacity = 0.11; homeRing.visible = true; }
  // Orientation intentionally NOT reset: desiredOrientation/ring quaternion
  // stay faithful to the sensor-detected orientation; render() keeps slerping
  // toward the latest detected quaternion from renderSpatial().
  lastRenderFrameMs = performance.now();
  gravityBaseline.set(0, 0, 1);
  accelRendered.set(0, 0, 1); // resting accelerometer magnitude; not pose
  renderedAccelerationMs2.set(0, 0, 0);
  if (ring) {
    ring.position.set(0, 0, 0);
    // ring.quaternion untouched: orientation remains as detected.
  }
  lastRingFrameMs = performance.now();
}

async function setTranslationIntegration(enabled) {
  translationIntegrationEnabled = !!enabled;
  resetRingMotion();
  resetTrail();
  poseSpeedDisplay = null;
  poseCalibrationUntil = 0;

  if (translationIntegrationEnabled) {
    poseSource = 'orientation + experimental translation';
  } else {
    poseSource = 'tilts · orientation only · 3DOF';
  }

  try {
    await fetch('/api/pose/integration', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: translationIntegrationEnabled }),
    });
  } catch (err) {
    poseSource = translationIntegrationEnabled
      ? 'rendered toggle · backend integration reset failed'
      : 'rendered toggle · backend integration disable failed';
  }
  updatePoseReadout();
}

async function resetOrigin() {
  // Calibrate also arms an explicit yaw capture: the post-click still
  // run (the 5s calibration hold, in gesture posture) re-anchors the
  // twist heading delta, which then freezes at the next gesture onset.
  // Result arrives via /api/status yawCaptureState (shown in the
  // calibration panel); on accept, show capturing feedback immediately.
  fetch('/api/ml/resetYaw', { method: 'POST' })
    .then((r) => r.json())
    .then((res) => {
      if (!res || !res.ok) return;
      yawCaptureUi = { state: 'capturing', deltaDeg: null };
      renderCalYawLine();
      if (els.calibrationPanel) els.calibrationPanel.hidden = false;
    })
    .catch(() => {});
  // Reset rendered XYZ + trail + acceleration-preview state only.
  // Orientation is NOT reset — it stays faithful to sensor detection.
  resetRingMotion();
  resetTrail();
  poseSpeedDisplay = null;
  poseCalibrationUntil = 0;

  try {
    const response = await fetch('/api/pose/reset', { method: 'POST' });
    const result = await response.json();
    if (result.orientation) {
      const q = result.orientation;
      desiredOrientation.set(finiteNumber(q.x), finiteNumber(q.y), finiteNumber(q.z), finiteNumber(q.w, 1));
      if (desiredOrientation.lengthSq() > 1e-12) desiredOrientation.normalize();
    }
    if (result.supported) {
      const calibrationMs = Number(result.calibrationMs) || 0;
      poseCalibrationUntil = calibrationMs > 0 ? performance.now() + calibrationMs : 0;
      poseSource = calibrationMs > 0
        ? `calibrating · keep still · ${Math.ceil(calibrationMs / 1000)}s`
        : 'origin reset · orientation-only 3DOF';
    } else {
      poseSource = 'rendered reset · acceleration-driven preview';
    }
  } catch (err) {
    poseSource = 'rendered reset · backend reset failed';
  }
  updatePoseReadout();
}

function poseCalibrationRemainingS() {
  return Math.max(0, Math.ceil((poseCalibrationUntil - performance.now()) / 1000));
}

function updateTrailGeometry() {
  if (!trailLine) return;
  const count = trail.length;
  const arr = new Float32Array(count * 3);
  const colors = new Float32Array(count * 3);
  const color = new THREE.Color();

  for (let i = 0; i < count; i++) {
    arr[i * 3 + 0] = trail[i].x;
    arr[i * 3 + 1] = trail[i].y;
    arr[i * 3 + 2] = trail[i].z;

    // Older samples fade/darken; recent samples brighten + shift colour.
    const t = count <= 1 ? 1 : i / (count - 1);
    color.setHSL(0.53 - 0.32 * t, 0.78, 0.24 + 0.48 * t);
    colors[i * 3 + 0] = color.r;
    colors[i * 3 + 1] = color.g;
    colors[i * 3 + 2] = color.b;
  }

  const oldGeometry = trailLine.geometry;
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.BufferAttribute(arr, 3));
  geometry.setAttribute('color', new THREE.BufferAttribute(colors, 3));
  trailLine.geometry = geometry;
  if (trailPoints) trailPoints.geometry = geometry;
  if (oldGeometry) oldGeometry.dispose();
}

function pushTrailPoint(p) {
  trail.push(p.clone());
  while (trail.length > maxTrail) trail.shift();
  updateTrailGeometry();
}

// ---------------------------------------------------------------------------
// Sample rendering
// ---------------------------------------------------------------------------

function updateReadout(sample, raw) {
  els.ax.textContent = num(raw.x);
  els.ay.textContent = num(raw.y);
  els.az.textContent = num(raw.z);
  const mag = Number.isFinite(sample.magnitudeG) ? sample.magnitudeG : raw.length();
  els.mag.textContent = num(mag);
  const magSi = Number.isFinite(sample.magnitudeMs2) ? sample.magnitudeMs2 : mag * 9.80665;
  els.magSi.textContent = num(magSi, 3);

  els.srcScenario.textContent = sample.scenario || (spatialSupported ? '—' : 'n/a');

  const now = performance.now();
  msgTimes.push(now);
  while (msgTimes.length && msgTimes[0] < now - 1000) msgTimes.shift();
  els.srcMps.textContent = String(msgTimes.length);

  // Optional full BMI270 inertial + gravity fields (six-dof BLE format).
  if (els.gyroX) {
    if (sample.gyroDps) {
      els.gyroX.textContent = num(sample.gyroDps.x) + '°/s';
      els.gyroY.textContent = num(sample.gyroDps.y) + '°/s';
      els.gyroZ.textContent = num(sample.gyroDps.z) + '°/s';
    }
    if (sample.gravity) {
      els.gravX.textContent = num(sample.gravity.x);
      els.gravY.textContent = num(sample.gravity.y);
      els.gravZ.textContent = num(sample.gravity.z);
      els.gravMag.textContent = num(new THREE.Vector3(sample.gravity.x || 0, sample.gravity.y || 0, sample.gravity.z || 0).length());
    }
    if (sample.temperatureC != null) els.sensorTemp.textContent = num(sample.temperatureC, 1) + '°C';
    if (els.inertialSource) {
      els.inertialSource.textContent = sample.gyroDps || sample.gravity || sample.temperatureC != null
        ? (sample.source || 'ble') + (sample.gravity ? ' · gravity' : '') + (sample.spatial?.orientation ? ' · orientation' : '')
        : 'acceleration only';
    }
  }

  if (currentScenario !== sample.scenario) {
    currentScenario = sample.scenario || '';
    updateScenarioDescription(currentScenario);
    els.scenarioIndicator.textContent = currentScenario ? 'scenario: ' + currentScenario : '';
  }
}

// ---------------------------------------------------------------------------
// Ring rendering + six-degree-of-freedom pose (XYZ + roll/pitch/yaw)
// ---------------------------------------------------------------------------

const Z_AXIS = new THREE.Vector3(0, 0, 1);

function updateRingMotion(accelerationG, dt, motionScale = 1) {
  // ------------------------- illustrative motion preview ---------------------
  // We can NOT recover measured world translation from BMI270 acceleration
  // alone. For accelerometer-only streams, drive a bounded spring-damped
  // preview with *dynamic* acceleration = accel - slowly learned gravity.
  // Real world pose uses renderSpatial() when `sample.spatial` is supplied.
  const a = accelerationG.clone();

  // Slowly learn resting gravity direction + any slowly varying bias.
  const baselineAlpha = clamp(dt * 0.55, 0, 0.04);
  gravityBaseline.lerp(a, baselineAlpha);
  if (gravityBaseline.lengthSq() < 1e-6) gravityBaseline.set(0, 0, 1);

  const dynamicAcceleration = a.clone().sub(gravityBaseline);
  if (dynamicAcceleration.length() < 0.035) dynamicAcceleration.set(0, 0, 0);

  // A gentle acceleration response + return spring + damping. Visualization
  // scaling only; this is not accelerometer integration into measured XYZ.
  const driveGain = 0.42 * clamp(motionScale, 0.1, 3);
  const acceleration = dynamicAcceleration.multiplyScalar(driveGain)
    .addScaledVector(ringPosition, -5.5)
    .addScaledVector(ringVelocity, -4.0);

  ringVelocity.addScaledVector(acceleration, dt);
  ringVelocity.clampLength(0, 2.5);
  ringPosition.addScaledVector(ringVelocity, dt);

  // Keep clean demo bounded; actual spatial rendering uses measured extents.
  if (ringPosition.length() > 1.35) {
    ringPosition.clampLength(0, 1.35);
    ringVelocity.multiplyScalar(0.45);
  }

  renderedDisplacementPosition.copy(ringPosition).multiplyScalar(RENDERED_TRANSLATION_SCALE); // actual rendered displacement, separate from mode output
  applyRenderedRingOutput();

  // Orientation preview: ring plane normal follows smoothed acceleration;
  // synthetic / real 6DOF `spatial.orientation` overrides this branch.
  if (a.lengthSq() > 1e-9) {
    const targetNormal = a.clone().normalize();
    const targetQuaternion = new THREE.Quaternion().setFromUnitVectors(Z_AXIS, targetNormal);
    desiredOrientation.copy(targetQuaternion); // render() applies the damped slerp
  }
}

function renderAcceleration(sample) {
  const a = sample.accelG || {};
  const raw = new THREE.Vector3(finiteNumber(a.x), finiteNumber(a.y), finiteNumber(a.z));
  updateRenderedAcceleration(sample);

  // Exponential smoothing on measured acceleration (not on position).
  const alpha = clamp(1 - smoothing, 0.05, 1);
  accelRendered.lerp(raw, alpha);

  const nowMs = performance.now();
  const dt = clamp((nowMs - lastRingFrameMs) / 1000, 0.001, 0.05);
  lastRingFrameMs = nowMs;

  updateRingMotion(accelRendered, dt, vectorScale);
  poseSource = 'acceleration-driven preview';
  poseSpeedDisplay = null;

  if (!paused) pushRenderedModePoint();

  updateReadout(sample, raw);
}

// ---------------------------------------------------------------------------
// Gesture ML sidebar (embedded 6dof-trainer pipeline, server-side)
//
// Backend: internal/mlsvc + internal/ml/*, routes /api/ml/* . Samples are fed
// server-side from the same BLE/synthetic stream that drives rendering, so
// recording/detection work without a second transport. Live updates arrive as
// WebSocket messages: ml_rec, ml_rep, ml_model, ml_detection, ml_detect.
// ---------------------------------------------------------------------------

const GESTURE_SIDEBAR_STATE_KEY = 'gesture-visualiser.sidebarCollapsed';

function safeLocalStorage() {
  try { return window.localStorage; } catch { return null; }
}

let mlGestures = [];        // [{slug,name,color,createdAt,repCount,reps:[{id,at,t0,rawSamples,quality}]}]
let mlSearchQuery = '';     // fuzzy filter over gesture name/slug (Train tab)
const mlExpandedSamples = new Set(); // slugs whose Samples list is expanded (survives re-renders)
let mlModelReport = null;   // last ml_model payload {class[],accuracy,accTrain,silhouette,repAnalysis}
let mlDetectOn = false;
let mlThreshold = 0.9;
// True while the local slider value hasn't been acknowledged by the backend:
// the 1 s status poll must not clobber it back to the server default (82%).
let mlThresholdDirty = Number.isFinite(Number(persistedUiState.mlThreshold));
// Tube reject gate (veto-only; softmax still recognizes). Tolerance
// multiplies each gesture's calibrated envelope threshold (1.5 = as fitted).
// Defaults v2 (one-time): threshold 0.9, tube gate off, drop-resets on
// (server-side per folder). Pre-v2 persisted browser values are ignored
// once so the new defaults actually take effect.
let mlTubeEnabled = persistedUiState.defaultsV2 ? persistedUiState.mlTubeEnabled === true : false;
let mlTubeTolerance = Number.isFinite(Number(persistedUiState.mlTubeTolerance))
  ? clamp(Number(persistedUiState.mlTubeTolerance), 0.5, 3) : 1.5;
let mlTubeSummary = null; // last {enabled,tolerance,gestures:[{slug,threshold}]} from backend
let mlCounts = {};          // slug -> detections
let mlRecording = null;     // {slug,done,target} while capturing
let mlLastRep = null;       // {slug,id} of most recently captured rep (highlight + undo)
let mlBleConnected = true;  // last known MCU BLE state (Train buttons grey out when false)
let mlBleErrorText = 'MCU BLE disconnected';

function setMlBleConnected(connected, errorText) {
  const changed = connected !== mlBleConnected;
  mlBleConnected = connected;
  if (errorText) mlBleErrorText = errorText;
  if (changed) renderMlGestureCards();
}
let mlAwaitingReset = false; // action+reset capture: action held, inverse pending
let mlResetRejected = false; // last candidate looked like another action, not the reset
let mlResetMove = false;     // current/last motion started as the reset attempt

function mlRecordingKind() {
  if (!mlRecording) return 'loop';
  const g = mlGestures.find((x) => x.slug === mlRecording.slug);
  return g && g.kind === 'action-reset' ? 'action-reset' : 'loop';
}

// Capture kind chosen for the NEXT gesture being created (icon toggle).
let mlNewKind = 'loop';

// Gesture folders (Train grouping + active dataset set). mlActiveFolder ""
// means all gestures train/detect; a folder name restricts the model to
// that folder's gestures. Collapsed group headers persist in ui state.
let mlFolders = []; // [{name, count, mode}]
let mlAllMode = 'softmax'; // model mode for the "" (all gestures) set
let mlAllDropResets = false; // drop-resets toggle for the "" (all) set
let mlActiveFolder = '';
const mlCollapsedFolders = new Set(Array.isArray(persistedUiState.mlCollapsedFolders) ? persistedUiState.mlCollapsedFolders : []);

// Reps per Train press. Parked at a hardcoded 20 for now (per-session
// constant, no UI selector); append more anytime with another press.
const ML_RECORD_TARGET = 20;

function syncMlNewKindBtn() {
  const btn = els.mlNewKindBtn;
  if (!btn) return;
  const isReset = mlNewKind === 'action-reset';
  btn.innerHTML = mlIcon(isReset ? 'reset' : 'loop');
  const label = isReset ? 'Action + reset' : 'Loop';
  btn.title = `Capture mode: ${label} — click to toggle (loop: each motion is a rep; action+reset: action plus its inverse return)`;
  btn.setAttribute('aria-label', `Capture mode: ${label}`);
}

// Playback of one stored rep window ([300][6] accel-g / gyro-dps rows at the
// 100 Hz ingest grid). Live samples are ignored for ring pose while active;
// Stop/Play-end restores live rendering.
let playbackData = null;    // rows
let playbackMeta = null;
let playbackSlug = '';
let playbackId = -1;
let playbackActive = false;
let playbackHold = false; // paused on a scrubbed frame: ring holds that pose
let playbackIdx = 0;        // float frame position
let playbackLastIdx = 0;    // last integer frame already integrated
let playbackQuat = null;    // integrated orientation (gyro-only)
let playbackPos = null;     // double-integrated position (m, clamped)
let playbackVel = null;
let playbackAccW = null; // last stepped world linear accel (m/s²), for Acceleration mode

async function mlApi(path, options = {}) {
  const res = await fetch(path, { headers: { 'Content-Type': 'application/json' }, ...options });
  const body = await res.json().catch(() => ({}));
  if (!body.ok) throw new Error(body.error || `request failed (${res.status})`);
  return body;
}

function setSidebarCollapsed(collapsed) {
  if (!els.gestureSidebar || !els.gestureSidebarToggle) return;
  els.gestureSidebar.classList.toggle('collapsed', collapsed);
  els.gestureSidebarToggle.setAttribute('aria-expanded', String(!collapsed));
  els.gestureSidebarToggle.title = collapsed ? 'Expand gesture panel' : 'Collapse gesture panel';
  if (els.layout) els.layout.classList.toggle('gesture-collapsed', collapsed);
  try { safeLocalStorage()?.setItem(GESTURE_SIDEBAR_STATE_KEY, collapsed ? '1' : '0'); } catch { /* ignore */ }
  onResize();
}

function switchMlTab(name) {
  setUiState('mlTab', name);
  if (name !== 'playback' && (playbackActive || playbackHold)) stopPlayback(true); // back to live pose
  document.querySelectorAll('[data-ml-tab]').forEach((b) => b.classList.toggle('active', b.dataset.mlTab === name));
  for (const t of ['record', 'model', 'detect', 'playback']) {
    const panel = document.getElementById('mlPanel' + t[0].toUpperCase() + t.slice(1));
    if (panel) panel.hidden = t !== name;
  }
  if (name === 'playback') drawPlaybackCanvas();
}

async function loadMlGestures() {
  try {
    const body = await mlApi('/api/ml/gestures');
    mlGestures = body.gestures || [];
    await loadMlFolders();
    renderMlGestureCards();
  } catch (err) {
    if (els.mlGestureCards) els.mlGestureCards.textContent = 'ML unavailable: ' + err.message;
  }
}

async function loadMlFolders() {
  try {
    const body = await mlApi('/api/ml/folders');
    mlFolders = body.folders || [];
    if (typeof body.activeFolder === 'string') mlActiveFolder = body.activeFolder;
    if (typeof body.allMode === 'string') mlAllMode = body.allMode;
    if (typeof body.allDropResets === 'boolean') mlAllDropResets = body.allDropResets;
    if (body.marks) mlNegativeMarks = body.marks;
  } catch { /* older backend without folders: bar stays empty */ }
  renderMlFolderBar();
  renderMlFolderModes();
}

// Model-tab per-folder recognizer picker: Softmax | Tunnel per folder,
// with the currently active set badged. Changes apply immediately when
// the folder is active (backend switches the engine mode).
let mlFolderModesSig = '';
function renderMlFolderModes() {
  const host = els.mlFolderModes;
  if (!host) return;
  const rows = [{ name: '', label: 'All gestures', mode: mlAllMode, dropResets: mlAllDropResets }, ...mlFolders.map((f) => ({ name: f.name, label: f.name, mode: f.mode || 'softmax', dropResets: !!f.dropResets }))];
  const sig = JSON.stringify([rows, mlActiveFolder, [...mlExpandedNegativeFolders], mlNegativeMarks, mlGestures.map((g) => g.slug + ':' + (g.folder || ''))]);
  if (sig === mlFolderModesSig) return;
  mlFolderModesSig = sig;
  host.innerHTML = '';
  for (const row of rows) {
    const line = mlEl('div', 'ml-folder-mode-row');
    const nameEl = mlEl('span', 'ml-folder-mode-name', row.label + (mlActiveFolder === row.name ? ' ●' : ''));
    nameEl.title = mlActiveFolder === row.name ? 'Active set (Train chips / Detect dataset)' : 'Activate via Train folder chips or Detect dataset selector';
    line.appendChild(nameEl);
    for (const mode of ['softmax', 'tunnel', 'axis']) {
      const btn = mlEl('button', 'ml-mini-btn' + (row.mode === mode ? ' active' : ''), mode === 'softmax' ? 'Softmax' : mode === 'tunnel' ? 'Tunnel' : 'Axis');
      btn.type = 'button';
      btn.title = mode === 'softmax'
        ? 'Linear softmax classifier; tube only vetoes outliers'
        : mode === 'tunnel'
          ? 'Nearest tube envelope decides; fires only inside its calibrated envelope (else UNKNOWN)'
          : 'World-frame axis LDA (Δv + net gyro in world axes): flip-invariant direction classifier; tube veto still applies';
      btn.addEventListener('click', async () => {
        try {
          const body = await mlApi('/api/ml/folders/mode', { method: 'POST', body: JSON.stringify({ folder: row.name, mode }) });
          if (body.folders) mlFolders = body.folders;
          mlFolderModesSig = '';
          renderMlFolderModes();
          renderMlFolderBar();
        } catch (err) { alert(err.message); }
      });
      line.appendChild(btn);
    }
    const dropLabel = mlEl('label', 'check-row ml-folder-drop');
    dropLabel.title = 'Silently drop live reset (return-to-rest) segments for this folder: no RESET OF banner or history entry. Training already stores action segments only.';
    const dropBox = document.createElement('input');
    dropBox.type = 'checkbox';
    dropBox.checked = !!row.dropResets;
    dropBox.addEventListener('change', async () => {
      try {
        const body = await mlApi('/api/ml/folders/dropResets', { method: 'POST', body: JSON.stringify({ folder: row.name, drop: dropBox.checked }) });
        if (body.folders) mlFolders = body.folders;
        if (row.name === '' && typeof body.dropResets === 'boolean') mlAllDropResets = body.dropResets;
        mlFolderModesSig = '';
        renderMlFolderModes();
      } catch (err) { alert(err.message); dropBox.checked = !!row.dropResets; }
    });
    dropLabel.appendChild(dropBox);
    dropLabel.appendChild(mlEl('span', '', 'Drop resets'));
    line.appendChild(dropLabel);
    const expanded = mlExpandedNegativeFolders.has(row.name);
    const expBtn = mlEl('button', 'ml-mini-btn', expanded ? '▾ Negatives' : '▸ Negatives');
    expBtn.type = 'button';
    expBtn.title = 'Mark gestures in this folder as negative classes (train normally, never fire)';
    expBtn.addEventListener('click', () => {
      if (mlExpandedNegativeFolders.has(row.name)) mlExpandedNegativeFolders.delete(row.name);
      else mlExpandedNegativeFolders.add(row.name);
      setUiState('mlExpandedNegativeFolders', [...mlExpandedNegativeFolders]);
      mlFolderModesSig = '';
      renderMlFolderModes();
    });
    line.appendChild(expBtn);
    host.appendChild(line);
    if (expanded) {
      const panel = mlEl('div', 'ml-folder-negatives');
      const gs = row.name === ''
        ? mlGestures.filter((g) => !(g.folder || ''))
        : mlGestures.filter((g) => (g.folder || '') === row.name);
      if (!gs.length) panel.appendChild(mlEl('p', 'gesture-meta', 'No gestures in this folder.'));
      for (const g of gs) panel.appendChild(mlNegativeCheckbox(g));
      host.appendChild(panel);
    }
  }
}

// Explicit per-gesture negative marks. Effective negative = explicit mark
// if present, else slug-name convention (other*/negatives*). Rendered both
// in the Model-tab per-folder expandable panels and on the Detect page
// (active set) — same checkbox component, shared state.
let mlNegativeMarks = {};
let mlNegativesSig = '';
const mlExpandedNegativeFolders = new Set(Array.isArray(persistedUiState.mlExpandedNegativeFolders) ? persistedUiState.mlExpandedNegativeFolders : []);
function isNegativeSlug(slug) {
  return slug === 'other' || slug === 'negative' || slug === 'negatives' ||
    slug.startsWith('other-') || slug.startsWith('negative-') || slug.startsWith('negatives-') || slug.startsWith('neg-');
}
function mlNegativeCheckbox(g) {
  const hasMark = Object.prototype.hasOwnProperty.call(mlNegativeMarks, g.slug);
  const effective = hasMark ? !!mlNegativeMarks[g.slug] : isNegativeSlug(g.slug);
  const auto = !hasMark && isNegativeSlug(g.slug);
  const label = mlEl('label', 'check-row ml-folder-drop');
  label.title = 'Negative class: trains normally but never fires (top-1 = UNKNOWN)';
  const box = document.createElement('input');
  box.type = 'checkbox';
  box.checked = effective;
  box.addEventListener('change', async () => {
    try {
      const body = await mlApi('/api/ml/negatives', { method: 'POST', body: JSON.stringify({ slug: g.slug, negative: box.checked }) });
      if (body.marks) mlNegativeMarks = body.marks;
      mlNegativesSig = '';
      mlFolderModesSig = '';
      renderMlNegatives();
      renderMlFolderModes();
    } catch (err) { alert(err.message); box.checked = effective; }
  });
  label.appendChild(box);
  label.appendChild(mlEl('span', '', g.name + (auto ? ' (auto by name)' : '')));
  return label;
}
function renderMlNegatives() {
  const host = els.mlNegativesDetect;
  if (!host) return;
  const rows = mlGestures.filter((g) => !mlActiveFolder || (g.folder || '') === mlActiveFolder);
  const sig = JSON.stringify([rows.map((g) => g.slug), mlNegativeMarks, mlActiveFolder]);
  if (sig === mlNegativesSig) return;
  mlNegativesSig = sig;
  host.innerHTML = '';
  if (!rows.length) {
    host.appendChild(mlEl('p', 'gesture-meta', 'No gestures in the active set.'));
    return;
  }
  for (const g of rows) host.appendChild(mlNegativeCheckbox(g));
}

function renderMlFolderBar() {
  const host = els.mlFolderBar;
  if (!host) return;
  host.innerHTML = '';
  const mkChip = (label, active, title, onClick) => {
    const chip = mlEl('button', active ? 'ml-mini-btn active' : 'ml-mini-btn', label);
    chip.type = 'button';
    chip.title = title;
    chip.addEventListener('click', onClick);
    host.appendChild(chip);
    return chip;
  };
  mkChip('All', mlActiveFolder === '', 'Train/detect on all gestures', () => setMlActiveFolder(''));
  for (const f of mlFolders) {
    mkChip(f.name, mlActiveFolder === f.name,
      `Active set: only “${f.name}” gestures (${f.count}) train/detect`,
      () => setMlActiveFolder(f.name));
  }
  const add = mkChip('+ Folder', false, 'Create a folder (then assign gestures via the folder picker on each card)', async () => {
    const name = prompt('New folder name (a dataset grouping — selecting it later trains/detects only its gestures):');
    if (name == null || !name.trim()) return;
    try {
      const body = await mlApi('/api/ml/folders', { method: 'POST', body: JSON.stringify({ name: name.trim() }) });
      mlFolders = body.folders || mlFolders;
      await setMlActiveFolder(body.folder || name.trim());
      await loadMlGestures();
    } catch (err) { alert(err.message); }
  });
  add.classList.add('ml-folder-add');
  host.appendChild(mlEl('span', 'gesture-meta',
    mlActiveFolder ? `Active set: “${mlActiveFolder}” only` : 'Active set: all gestures'));
  syncMlActiveSetSelect();
}

// Detect-tab dataset selector mirrors the same active-folder setting.
function syncMlActiveSetSelect() {
  const sel = els.mlActiveSetSelect;
  if (sel) {
    const prev = sel.value;
    sel.innerHTML = '';
    const all = document.createElement('option');
    all.value = '';
    all.textContent = 'All gestures';
    sel.appendChild(all);
    for (const f of mlFolders) {
      const opt = document.createElement('option');
      opt.value = f.name;
      opt.textContent = `${f.name} (${f.count})`;
      sel.appendChild(opt);
    }
    sel.value = mlFolders.some((f) => f.name === mlActiveFolder) || mlActiveFolder === '' ? mlActiveFolder : prev;
    if (sel.value !== mlActiveFolder) sel.value = mlActiveFolder;
  }
  if (els.mlActiveSetNote) {
    els.mlActiveSetNote.textContent = mlActiveFolder
      ? `Detecting with the “${mlActiveFolder}” dataset only (model + tubes retrained on it). Other folders' data is kept untouched.`
      : 'Detecting with all gestures (every folder + ungrouped).';
  }
}

async function setMlActiveFolder(folder) {
  mlActiveFolder = folder || '';
  renderMlFolderBar();
  renderMlGestureCards();
  try {
    const body = await mlApi('/api/ml/activeFolder', { method: 'POST', body: JSON.stringify({ folder: mlActiveFolder }) });
    if (typeof body.activeFolder === 'string') mlActiveFolder = body.activeFolder;
    renderMlFolderBar();
    renderMlGestureCards();
    mlApi('/api/ml/tunnelParams').then((b) => { if (b && b.params) syncMlTunnelUI(b.params); }).catch(() => {});
  } catch (err) { alert(err.message); }
}

async function setGestureFolder(slug, folder) {
  try {
    const body = await mlApi(`/api/ml/gestures/${encodeURIComponent(slug)}/folder`, { method: 'POST', body: JSON.stringify({ folder }) });
    if (body.folders) mlFolders = body.folders;
    await loadMlGestures();
  } catch (err) { alert(err.message); }
}

// Best-fit gesture icon: averaged signal envelopes across the first few reps
// (|accel| cyan, |gyro| orange — same color codes as the playback graph —
// roll/pitch/yaw orange shades). Magnitude lines normalize to their own max;
// angle lines to their own min-max range. Cached per rep-set signature;
// fetched from /api/ml/reps/data. Reps may have variable frame counts:
// averaging is per-index over covering reps. Legacy 6-channel reps (no
// stored quaternion) derive angles from the cumulative gyro integral, so
// they render the same five lines. (Linear accel remains a model feature
// but is no longer plotted — it duplicated accel shape in previews.)
const mlSparkCache = new Map(); // slug -> {sig, series|null, promise|null}
// Gyro-family metrics (gyro/roll/pitch/yaw) share orange shades so their
// relatedness is visible at a glance, distinct from accel cyan, gravity
// violet (bars) and quaternion blue (bars).
const SPARK_COLORS = { ax: '#67d5f5', ay: '#38bdf8', az: '#818cf8', gyro: '#f97316', roll: '#fdba74', pitch: '#fb923c', yaw: '#ea580c' };
const SPARK_ANGLE_KEYS = new Set(['roll', 'pitch', 'yaw']);
const SPARK_ZERO_KEYS = new Set(['ax', 'ay', 'az']); // signed, shared zero-centered scale

// Per-rep derived series: magnitudes + orientation angles (degrees, unwrapped).
function sparkSeriesForRep(d) {
  const n = d.length;
  const ax = [], ay = [], az = [], gyro = [], roll = [], pitch = [], yaw = [];
  const gxA = [], gyA = [], gzA = [], linMag = [], lx = [], ly = [], lz = [], gravx = [], gravy = [], gravz = [];
  const wxA = [], wyA = [], wzA = [], wlinMag = [];
  const hasGrav = d[0] && d[0].length > 8;
  const hasQuat = d[0] && d[0].length > 12;
  // Gravity estimate for legacy reps lacking stored gravity (for linear accel):
  // centered moving average of accel (±25 frames ≈ 0.5 s).
  const gravEst = [];
  if (!hasGrav) {
    for (let axis = 0; axis < 3; axis++) {
      const prefix = [0];
      for (let i = 0; i < n; i++) prefix.push(prefix[i] + (Number((d[i] || [])[axis]) || 0));
      gravEst[axis] = d.map((_, i) => {
        const lo = Math.max(0, i - 25), hi = Math.min(n - 1, i + 25);
        return (prefix[hi + 1] - prefix[lo]) / (hi - lo + 1);
      });
    }
  }
  let cumRoll = 0, cumPitch = 0, cumYaw = 0;
  const unwrap = (vals, first) => {
    if (first) return vals;
    let off = 0;
    return vals.map((v, i) => {
      if (i > 0) {
        const diff = v - vals[i - 1];
        if (diff > 180) off -= 360; else if (diff < -180) off += 360;
      }
      return v + off;
    });
  };
  let rawAngles = [];
  for (let i = 0; i < n; i++) {
    const r = d[i] || [];
    const vx = Number(r[0]) || 0, vy = Number(r[1]) || 0, vz = Number(r[2]) || 0;
    const gx = Number(r[3]) || 0, gy = Number(r[4]) || 0, gz = Number(r[5]) || 0;
    ax.push(vx); ay.push(vy); az.push(vz);
    gyro.push(Math.hypot(gx, gy, gz));
    gxA.push(gx); gyA.push(gy); gzA.push(gz);
    const gv = hasGrav ? [Number(r[6]) || 0, Number(r[7]) || 0, Number(r[8]) || 0] : [gravEst[0][i], gravEst[1][i], gravEst[2][i]];
    gravx.push(gv[0]); gravy.push(gv[1]); gravz.push(gv[2]);
    lx.push(vx - gv[0]); ly.push(vy - gv[1]); lz.push(vz - gv[2]);
    linMag.push(Math.hypot(vx - gv[0], vy - gv[1], vz - gv[2]));
    // World-frame linear accel (filled below once quat is parsed; defaults
    // to body linear when no quaternion is stored).
    wxA.push(vx - gv[0]); wyA.push(vy - gv[1]); wzA.push(vz - gv[2]); wlinMag.push(linMag[linMag.length - 1]);
    cumRoll += gx * 0.01; cumPitch += gy * 0.01; cumYaw += gz * 0.01;
    if (hasQuat) {
      const qw = Number(r[9]) || 0, qx = Number(r[10]) || 0, qy = Number(r[11]) || 0, qz = Number(r[12]) || 0;
      const norm = Math.hypot(qw, qx, qy, qz) || 1;
      const w = qw / norm, x = qx / norm, y = qy / norm, z = qz / norm;
      const toDeg = 180 / Math.PI;
      rawAngles.push([
        Math.atan2(2 * (w * x + y * z), 1 - 2 * (x * x + y * y)) * toDeg,
        Math.asin(Math.max(-1, Math.min(1, 2 * (w * y - z * x)))) * toDeg,
        Math.atan2(2 * (w * z + x * y), 1 - 2 * (y * y + z * z)) * toDeg,
      ]);
      // World linear accel = R(q) * body linear accel for this sample.
      const lvx = vx - gv[0], lvy = vy - gv[1], lvz = vz - gv[2];
      const tx = 2 * (y * lvz - z * lvy), ty = 2 * (z * lvx - x * lvz), tz = 2 * (x * lvy - y * lvx);
      wxA[i] = lvx + w * tx + (y * tz - z * ty);
      wyA[i] = lvy + w * ty + (z * tx - x * tz);
      wzA[i] = lvz + w * tz + (x * ty - y * tx);
    } else {
      rawAngles.push([cumRoll, cumPitch, cumYaw]);
    }
  }
  const cols = [0, 1, 2].map((a) => unwrap(rawAngles.map((t) => t[a]), !hasQuat));
  return { ax, ay, az, gyro, gx: gxA, gy: gyA, gz: gzA, linMag, lx, ly, lz, wx: wxA, wy: wyA, wz: wzA, wlinMag, gravx, gravy, gravz, roll: cols[0], pitch: cols[1], yaw: cols[2] };
}

async function fetchGestureSparkSeries(slug, reps) {
  const ids = reps.slice(0, 5).map((r) => r.id);
  if (!ids.length) return null;
  const datas = await Promise.all(ids.map((id) =>
    mlApi(`/api/ml/reps/data?slug=${encodeURIComponent(slug)}&id=${encodeURIComponent(id)}`)
      .then((b) => b.data).catch(() => null)));
  const ok = datas.filter((d) => Array.isArray(d) && d.length);
  if (!ok.length) return null;
  const n = Math.max(...ok.map((d) => d.length));
  const sums = { ax: new Array(n).fill(0), ay: new Array(n).fill(0), az: new Array(n).fill(0), gyro: new Array(n).fill(0), roll: new Array(n).fill(0), pitch: new Array(n).fill(0), yaw: new Array(n).fill(0) };
  const cnt = new Array(n).fill(0);
  for (const d of ok) {
    const s = sparkSeriesForRep(d);
    for (let i = 0; i < d.length; i++) {
      for (const k of Object.keys(sums)) sums[k][i] += s[k][i];
      cnt[i]++;
    }
  }
  const out = {};
  for (const k of Object.keys(sums)) out[k] = sums[k].map((v, i) => (cnt[i] ? v / cnt[i] : 0));
  out.shares = streamShares(ok);
  return out;
}

function drawGestureSpark(canvas, series) {
  if (!series) return;
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height;
  ctx.clearRect(0, 0, W, H);
  ctx.lineWidth = 2.5;
  ctx.lineJoin = 'round';
  // Accel axes share one zero-centered scale so direction/magnitude compare.
  let accScale = 1e-6;
  for (const k of ['ax', 'ay', 'az']) {
    if (series[k]) for (const v of series[k]) accScale = Math.max(accScale, Math.abs(v));
  }
  for (const key of ['ax', 'ay', 'az', 'gyro', 'roll', 'pitch', 'yaw']) {
    const line = series[key];
    if (!line || !line.length) continue;
    const isAngle = SPARK_ANGLE_KEYS.has(key);
    const isZero = SPARK_ZERO_KEYS.has(key);
    const lo = isAngle ? Math.min(...line) : 0;
    const span = Math.max((isAngle ? Math.max(...line) - lo : Math.max(...line)), 1e-6);
    ctx.beginPath();
    ctx.strokeStyle = SPARK_COLORS[key];
    line.forEach((v, i) => {
      const x = 2 + (i / Math.max(1, line.length - 1)) * (W - 4);
      const y = isZero ? H / 2 - (v / accScale) * (H / 2 - 2) : H - 3 - ((v - lo) / span) * (H - 6);
      if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.stroke();
  }
}

function drawFlatSpark(canvas) {
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height;
  ctx.clearRect(0, 0, W, H);
  ctx.beginPath();
  ctx.moveTo(2, H / 2);
  ctx.lineTo(W - 2, H / 2);
  ctx.strokeStyle = '#5b6b82';
  ctx.lineWidth = 2.5;
  ctx.lineCap = 'round';
  ctx.stroke();
}

// Signal-mix bars: fill widths = each raw stream's share of activity.
function paintStreamBars(barsEl, shares) {
  if (!barsEl || !shares) return;
  const keys = ['acc', 'gyro', 'grav', 'quat'];
  [...barsEl.children].forEach((row, i) => {
    const fill = row.children[1]?.firstChild;
    if (fill) fill.style.width = ((shares[keys[i]] || 0) * 100).toFixed(1) + '%';
  });
}

// ---- Inspect / analytics modal (per-gesture rep distributions) ----
// Faint per-rep traces overlaid against the mean, grouped by stream so
// individual groups (accel / gyro / linear / gravity / orientation) can be
// toggled to isolate patterns and spot outlier reps (stray faint lines).
const ANALYTICS_GROUPS = [
  { id: 'accel', label: 'Accel', metrics: [['ax', '#67d5f5', 'zero'], ['ay', '#38bdf8', 'zero'], ['az', '#818cf8', 'zero']] },
  { id: 'gyro', label: 'Gyro', metrics: [['gyro', '#f97316', 'mag'], ['gx', '#fdba74', 'zero'], ['gy', '#fb923c', 'zero'], ['gz', '#ea580c', 'zero']] },
  { id: 'linear', label: 'Linear accel', metrics: [['linMag', '#34d399', 'mag'], ['lx', '#6ee7b7', 'zero'], ['ly', '#10b981', 'zero'], ['lz', '#059669', 'zero']] },
  { id: 'world', label: 'World linear', metrics: [['wlinMag', '#2dd4bf', 'mag'], ['wx', '#5eead4', 'zero'], ['wy', '#14b8a6', 'zero'], ['wz', '#0d9488', 'zero']] },
  { id: 'gravity', label: 'Gravity', metrics: [['gravx', '#c4b5fd', 'zero'], ['gravy', '#a78bfa', 'zero'], ['gravz', '#8b5cf6', 'zero']] },
  { id: 'orientation', label: 'Orientation', metrics: [['roll', '#f9a8d4', 'angle'], ['pitch', '#f472b6', 'angle'], ['yaw', '#e879f9', 'angle']] },
];
const ANALYTICS_UNITS = { ax: 'g', ay: 'g', az: 'g', gx: '°/s', gy: '°/s', gz: '°/s', gyro: '°/s', linMag: 'g', lx: 'g', ly: 'g', lz: 'g', wx: 'g', wy: 'g', wz: 'g', wlinMag: 'g', gravx: '', gravy: '', gravz: '', roll: '°', pitch: '°', yaw: '°' };
const ANALYTICS_EPS = { ax: 0.06, ay: 0.06, az: 0.06, gx: 18, gy: 18, gz: 18, gyro: 18, linMag: 0.06, lx: 0.06, ly: 0.06, lz: 0.06, wx: 0.06, wy: 0.06, wz: 0.06, wlinMag: 0.06, gravx: 0.07, gravy: 0.07, gravz: 0.07, roll: 10, pitch: 10, yaw: 10 };
const ANALYTICS_N = 120;
let mlAnalyticsState = null; // {slug, name, pairs, enabled:Set<groupId>, enabledMetrics:Set<key>, selectedIdx, cache}

function resampleSeries(arr, n) {
  if (!arr.length) return [];
  if (arr.length === 1) return new Array(n).fill(arr[0]);
  const out = [];
  for (let i = 0; i < n; i++) {
    const p = (i / (n - 1)) * (arr.length - 1);
    const lo = Math.floor(p), hi = Math.min(arr.length - 1, lo + 1), f = p - lo;
    out.push(arr[lo] * (1 - f) + arr[hi] * f);
  }
  return out;
}

function drawMlAnalytics() {
  const canvas = els.mlAnalyticsCanvas;
  const st = mlAnalyticsState;
  if (!canvas) return;
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height, PAD = 10, N = ANALYTICS_N, AXIS_H = 24;
  const plotH = H - AXIS_H, plotTop = PAD;
  ctx.clearRect(0, 0, W, H);
  ctx.font = '12px sans-serif';
  ctx.fillStyle = 'rgba(255,255,255,0.55)';
  if (!st || !st.pairs.length) {
    ctx.fillText('No rep data loaded.', PAD, 24);
    return;
  }
  // Duration outliers (frames >40% off median) get stronger faint alpha so
  // stray reps stand out from the bundle.
  const frameOf = (p) => Number(p.rep.frames) || p.series.gyro.length;
  const sortedFrames = st.pairs.map(frameOf).sort((a, b) => a - b);
  const medianFrames = sortedFrames.length ? sortedFrames[Math.floor(sortedFrames.length / 2)] : 0;
  const outlierIds = new Set(st.pairs.filter((p) => medianFrames > 0 && Math.abs(frameOf(p) - medianFrames) / medianFrames > 0.4).map((p) => p.rep.id));
  // Mean curve per metric (time-normalized resample, then average). Scales
  // span all reps (not just the mean) so faint outliers are not clipped.
  const drawList = [];
  for (const group of ANALYTICS_GROUPS) {
    if (!st.enabled.has(group.id)) continue;
    const groupMetrics = group.metrics.filter(([key]) => !st.enabledMetrics || st.enabledMetrics.has(key));
    if (!groupMetrics.length) continue;
    let zeroScale = 1e-6;
    const means = {}, resampled = {};
    for (const [key] of groupMetrics) {
      const mean = new Array(N).fill(0);
      resampled[key] = st.pairs.map(({ series }) => resampleSeries(series[key] || [], N));
      for (const rs of resampled[key]) for (let i = 0; i < N; i++) mean[i] += (rs[i] || 0) / st.pairs.length;
      means[key] = mean;
    }
    for (const [key, color, kind] of groupMetrics) {
      if (kind === 'zero') for (const rs of resampled[key]) for (const v of rs) zeroScale = Math.max(zeroScale, Math.abs(v));
      if (kind === 'zero' && st.compareMeans && st.compareMeans[key]) {
        for (const v of st.compareMeans[key]) zeroScale = Math.max(zeroScale, Math.abs(v));
      }
    }
    for (const [key, color, kind] of groupMetrics) {
      const mean = means[key];
      let lo = Infinity, hi = -Infinity;
      for (const rs of resampled[key]) for (const v of rs) { lo = Math.min(lo, v); hi = Math.max(hi, v); }
      if (st.compareMeans && st.compareMeans[key]) {
        for (const v of st.compareMeans[key]) { lo = Math.min(lo, v); hi = Math.max(hi, v); }
      }
      if (!Number.isFinite(lo)) { lo = 0; hi = 1e-6; }
      if (kind !== 'angle') lo = 0;
      const span = Math.max(hi - lo, 1e-6);
      const yOf = kind === 'zero'
        ? (v) => plotTop + plotH / 2 - (v / zeroScale) * (plotH / 2 - PAD)
        : (v) => plotTop + plotH - PAD - ((v - lo) / span) * (plotH - 2 * PAD);
      // Tube envelope band (p10–p90 widened 35% + eps), mirroring the backend fit.
      const eps = ANALYTICS_EPS[key] || 0;
      const bandLo = [], bandHi = [];
      for (let t = 0; t < N; t++) {
        const s = pointStats(resampled[key].map((rs) => rs[t]));
        if (!s) { bandLo.push(lo); bandHi.push(hi); continue; }
        const c = (s.p10 + s.p90) / 2, half = (s.p90 - s.p10) / 2 * 1.35 + eps;
        bandLo.push(c - half); bandHi.push(c + half);
      }
      drawList.push({ key, color, kind, mean, yOf, resampled: resampled[key], outlierIds, bandLo, bandHi });
    }
  }
  if (drawList.some((d) => d.kind === 'zero')) {
    ctx.strokeStyle = 'rgba(255,255,255,0.14)';
    ctx.beginPath(); ctx.moveTo(PAD, plotTop + plotH / 2); ctx.lineTo(W - PAD, plotTop + plotH / 2); ctx.stroke();
  }
  // Timeline axis: vertical gridlines + seconds labels over the median
  // rep duration (chart x is time-normalized 0..1 of each rep).
  const medianDurSec = medianFrames * 0.01;
  ctx.font = '11px sans-serif';
  ctx.textAlign = 'center';
  for (let i = 0; i <= 4; i++) {
    const frac = i / 4;
    const x = PAD + frac * (W - 2 * PAD);
    ctx.strokeStyle = 'rgba(255,255,255,0.07)';
    ctx.beginPath(); ctx.moveTo(x, plotTop); ctx.lineTo(x, plotTop + plotH); ctx.stroke();
    ctx.fillStyle = 'rgba(255,255,255,0.55)';
    ctx.fillText(`${(frac * medianDurSec).toFixed(1)}s`, x, H - 6);
  }
  ctx.textAlign = 'left';
  const xOfIdx = (i) => PAD + (i / (N - 1)) * (W - 2 * PAD);
  // Compared gesture is rendered in a distinct "negative" rose palette:
  // wash = its envelope, faint lines = its reps, dashed = its mean.
  const CMP_COLOR = '#ff4d6d';
  for (const d of drawList) {
    if (st.compareResampled && st.compareResampled[d.key]?.length) {
      const cres = st.compareResampled[d.key];
      const epsC = ANALYTICS_EPS[d.key] || 0;
      const cLo = [], cHi = [];
      for (let t = 0; t < N; t++) {
        const s = pointStats(cres.map((rs) => rs[t]));
        if (!s) { cLo.push(d.mean[t]); cHi.push(d.mean[t]); continue; }
        const c = (s.p10 + s.p90) / 2, half = (s.p90 - s.p10) / 2 * 1.35 + epsC;
        cLo.push(c - half); cHi.push(c + half);
      }
      ctx.beginPath();
      ctx.fillStyle = CMP_COLOR + '2e';
      cHi.forEach((v, i) => { const x = xOfIdx(i), y = d.yOf(v); if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y); });
      for (let i = cLo.length - 1; i >= 0; i--) ctx.lineTo(xOfIdx(i), d.yOf(cLo[i]));
      ctx.closePath();
      ctx.fill();
      ctx.lineWidth = 1;
      for (const line of cres) {
        if (!line.length) continue;
        ctx.beginPath();
        ctx.strokeStyle = CMP_COLOR + '59';
        line.forEach((v, i) => { const x = xOfIdx(i), y = d.yOf(v); if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y); });
        ctx.stroke();
      }
    }
    // Envelope band behind the faint reps.
    ctx.beginPath();
    ctx.fillStyle = d.color + '1f';
    d.bandHi.forEach((v, i) => { const x = xOfIdx(i), y = d.yOf(v); if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y); });
    for (let i = d.bandLo.length - 1; i >= 0; i--) ctx.lineTo(xOfIdx(i), d.yOf(d.bandLo[i]));
    ctx.closePath();
    ctx.fill();
    // Faint per-rep traces (time-normalized like the mean); duration
    // outliers drawn stronger so they pop from the bundle.
    ctx.lineWidth = 1;
    d.resampled.forEach((line, pi) => {
      if (!line.length) return;
      ctx.beginPath();
      ctx.strokeStyle = d.color + (d.outlierIds.has(st.pairs[pi].rep.id) ? '8c' : '2e');
      line.forEach((v, i) => {
        const x = PAD + (i / (line.length - 1)) * (W - 2 * PAD);
        const y = d.yOf(v);
        if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
      });
      ctx.stroke();
    });
    // Mean curve.
    ctx.beginPath();
    ctx.strokeStyle = d.color;
    ctx.lineWidth = 2;
    d.mean.forEach((v, i) => {
      const x = PAD + (i / (N - 1)) * (W - 2 * PAD);
      const y = d.yOf(v);
      if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.stroke();
    // Compared gesture's mean (bright rose, dashed, pale underlay for
    // contrast on the dark panel), when a compare target is selected.
    if (st.compareMeans && st.compareMeans[d.key]) {
      const traceCmp = () => {
        ctx.beginPath();
        st.compareMeans[d.key].forEach((v, i) => {
          const x = PAD + (i / (N - 1)) * (W - 2 * PAD);
          const y = d.yOf(v);
          if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
        });
      };
      ctx.lineWidth = 4.5;
      ctx.strokeStyle = 'rgba(255,255,255,0.28)';
      traceCmp(); ctx.stroke();
      ctx.setLineDash([7, 4]);
      ctx.strokeStyle = CMP_COLOR;
      ctx.lineWidth = 2.5;
      traceCmp(); ctx.stroke();
      ctx.setLineDash([]);
    }
  }
  // Click cursor: selected time point + a dot on each mean curve.
  if (st.selectedIdx != null && st.selectedIdx >= 0 && st.selectedIdx < N) {
    const x = xOfIdx(st.selectedIdx);
    ctx.strokeStyle = 'rgba(255,255,255,0.75)';
    ctx.lineWidth = 1;
    ctx.beginPath(); ctx.moveTo(x, plotTop); ctx.lineTo(x, plotTop + plotH); ctx.stroke();
    for (const d of drawList) {
      ctx.beginPath();
      ctx.fillStyle = '#fff';
      ctx.arc(x, d.yOf(d.mean[st.selectedIdx]), 3, 0, Math.PI * 2);
      ctx.fill();
      if (st.compareMeans && st.compareMeans[d.key]) {
        ctx.beginPath();
        ctx.strokeStyle = CMP_COLOR;
        ctx.lineWidth = 2;
        ctx.arc(x, d.yOf(st.compareMeans[d.key][st.selectedIdx]), 4.5, 0, Math.PI * 2);
        ctx.stroke();
      }
    }
  }
}

// Cross-rep statistics at the clicked time point, per visible metric.
function updateAnalyticsPoint() {
  const el = els.mlAnalyticsPoint;
  const st = mlAnalyticsState;
  if (!el || !st || !st.pairs.length) return;
  const idx = st.selectedIdx;
  if (idx == null) {
    el.textContent = 'Click anywhere on the chart to inspect mean / variance / p10–p90 per visible metric at that point.';
    return;
  }
  const frameOf = (p) => Number(p.rep.frames) || p.series.gyro.length;
  const sorted = st.pairs.map(frameOf).sort((a, b) => a - b);
  const medianDurSec = (sorted[Math.floor(sorted.length / 2)] || 0) * 0.01;
  const tSec = (idx / (ANALYTICS_N - 1)) * medianDurSec;
  const lines = [`t = ${tSec.toFixed(2)}s (${Math.round((idx / (ANALYTICS_N - 1)) * 100)}% through the gesture, median-duration scale) · n=${st.pairs.length} reps`];
  for (const group of ANALYTICS_GROUPS) {
    if (!st.enabled.has(group.id)) continue;
    for (const [key] of group.metrics) {
      if (st.enabledMetrics && !st.enabledMetrics.has(key)) continue;
      const vals = st.pairs.map((p) => resampleSeries(p.series[key] || [], ANALYTICS_N)[idx]);
      const s = pointStats(vals);
      if (!s) continue;
      const u = ANALYTICS_UNITS[key] || '';
      const fmt = (v) => `${v.toFixed(1)}${u}`;
      const fmtVar = (v) => `${v.toFixed(1)}${u ? u + '²' : ''}`;
      const cmp = st.compareMeans && st.compareMeans[key] ? ` · cmp mean ${fmt(st.compareMeans[key][idx])}` : '';
      lines.push(`${key}: mean ${fmt(s.mean)} · var ${fmtVar(s.variance)} · sd ${fmt(s.std)} · p10–p90 ${fmt(s.p10)}–${fmt(s.p90)} · range ${fmt(s.min)}–${fmt(s.max)}${cmp}`);
    }
  }
  el.textContent = lines.length > 1 ? lines.join('\n') : 'No visible metrics at this point — enable a group/metric above.';
}

function renderAnalyticsChips() {
  const st = mlAnalyticsState;
  if (!st) return;
  // Group chips reflect whether all of the group's metrics are enabled.
  const host = els.mlAnalyticsGroups;
  if (host) {
    host.innerHTML = '';
    for (const group of ANALYTICS_GROUPS) {
      const allOn = group.metrics.every(([k]) => !st.enabledMetrics || st.enabledMetrics.has(k));
      const chip = mlEl('button', allOn ? 'ml-mini-btn active' : 'ml-mini-btn', group.label);
      chip.type = 'button';
      chip.title = `Toggle all ${group.label} metrics`;
      chip.addEventListener('click', () => {
        if (allOn) group.metrics.forEach(([k]) => st.enabledMetrics.delete(k));
        else group.metrics.forEach(([k]) => st.enabledMetrics.add(k));
        st.enabled = new Set(ANALYTICS_GROUPS.filter((g2) => g2.metrics.some(([k]) => st.enabledMetrics.has(k))).map((g2) => g2.id));
        renderAnalyticsChips();
        drawMlAnalytics();
        updateAnalyticsPoint();
      });
      host.appendChild(chip);
    }
  }
  // Per-metric chips: click toggles, double-click solos.
  const mhost = els.mlAnalyticsMetrics;
  if (mhost) {
    mhost.innerHTML = '';
    for (const group of ANALYTICS_GROUPS) {
      for (const [key, color] of group.metrics) {
        const on = !st.enabledMetrics || st.enabledMetrics.has(key);
        const chip = mlEl('button', on ? 'ml-mini-btn active' : 'ml-mini-btn', key);
        chip.type = 'button';
        chip.style.color = color;
        chip.title = 'Click: toggle · Double-click: solo this metric';
        chip.addEventListener('click', () => {
          if (on) st.enabledMetrics.delete(key); else st.enabledMetrics.add(key);
          st.enabled = new Set(ANALYTICS_GROUPS.filter((g2) => g2.metrics.some(([k]) => st.enabledMetrics.has(k))).map((g2) => g2.id));
          renderAnalyticsChips();
          drawMlAnalytics();
          updateAnalyticsPoint();
        });
        chip.addEventListener('dblclick', () => {
          const solo = st.enabledMetrics.size === 1 && st.enabledMetrics.has(key);
          st.enabledMetrics = solo ? new Set(ANALYTICS_GROUPS.flatMap((g2) => g2.metrics.map(([k]) => k))) : new Set([key]);
          st.enabled = new Set(ANALYTICS_GROUPS.filter((g2) => g2.metrics.some(([k]) => st.enabledMetrics.has(k))).map((g2) => g2.id));
          renderAnalyticsChips();
          drawMlAnalytics();
          updateAnalyticsPoint();
        });
        mhost.appendChild(chip);
      }
    }
  }
}

// ---- Compare-with-another-gesture (dashed mean overlay + diff ranking) ----
function analyticsResampled(pairs, key) {
  return pairs.map(({ series }) => resampleSeries(series[key] || [], ANALYTICS_N));
}

function analyticsMeanOf(resampledArr) {
  const mean = new Array(ANALYTICS_N).fill(0);
  if (!resampledArr.length) return mean;
  for (const rs of resampledArr) for (let i = 0; i < ANALYTICS_N; i++) mean[i] += (rs[i] || 0) / resampledArr.length;
  return mean;
}

// Rank every metric (incl. body + world linear accel) by separation between
// this gesture's mean curve and the compared gesture's: RMS(mean diff)
// standardized by pooled within-gesture spread (curveDiff in util.js).
function computeAnalyticsDiff(st) {
  const ranking = [];
  if (!st.compareResampled) return ranking;
  for (const group of ANALYTICS_GROUPS) {
    for (const [key, color] of group.metrics) {
      const resA = analyticsResampled(st.pairs, key);
      const resB = st.compareResampled[key] || [];
      if (!resA.length || !resB.length) continue;
      const meanA = analyticsMeanOf(resA), meanB = analyticsMeanOf(resB);
      const pooled = [];
      for (let t = 0; t < ANALYTICS_N; t++) {
        const sA = pointStats(resA.map((rs) => rs[t]));
        const sB = pointStats(resB.map((rs) => rs[t]));
        pooled.push(Math.sqrt(((sA?.variance || 0) + (sB?.variance || 0)) / 2));
      }
      const d = curveDiff(meanA, meanB, pooled);
      ranking.push({ key, group: group.label, color, score: d.score, rms: d.rms, unit: ANALYTICS_UNITS[key] || '' });
    }
  }
  ranking.sort((a, b) => b.score - a.score);
  return ranking;
}

function renderAnalyticsDiff() {
  const host = els.mlAnalyticsDiff;
  const st = mlAnalyticsState;
  if (!host) return;
  host.innerHTML = '';
  if (!st || !st.compareSlug || !st.diffRanking?.length) {
    host.textContent = st?.compareLoading
      ? 'Loading compared gesture…'
      : 'Pick a gesture above to rank metrics by how differently the two gestures behave (dashed chart lines = compared gesture’s mean).';
    return;
  }
  const gName = (mlGestures.find((x) => x.slug === st.compareSlug) || {}).name || st.compareSlug;
  host.appendChild(mlEl('p', 'gesture-meta', `Greatest differences — ${st.name} vs ${gName} (click a row to solo that metric):`));
  const max = Math.max(...st.diffRanking.map((r) => r.score), 1e-9);
  st.diffRanking.forEach((r, i) => {
    const soloed = st.enabledMetrics && st.enabledMetrics.size === 1 && st.enabledMetrics.has(r.key);
    const row = mlEl('button', 'ml-diff-row' + (i === 0 ? ' is-top' : '') + (soloed ? ' is-top' : ''));
    row.type = 'button';
    row.title = `Solo ${r.key} (${r.group})`;
    const rank = mlEl('span', 'ml-diff-rank', String(i + 1));
    const keyEl = mlEl('span', 'ml-diff-key', r.key);
    keyEl.style.color = r.color;
    const bar = mlEl('span', 'ml-diff-bar');
    const fill = document.createElement('i');
    fill.style.width = `${Math.max(2, Math.min(100, (isFinite(r.score) ? r.score : max) / max * 100)).toFixed(1)}%`;
    fill.style.background = r.color;
    bar.appendChild(fill);
    const score = isFinite(r.score) ? r.score.toFixed(2) : '∞';
    const detail = mlEl('span', 'gesture-meta', `d=${score} · RMS ${r.rms.toFixed(1)}${r.unit} · ${r.group}`);
    row.append(rank, keyEl, bar, detail);
    row.addEventListener('click', () => {
      st.enabledMetrics = new Set([r.key]);
      st.enabled = new Set(ANALYTICS_GROUPS.filter((g2) => g2.metrics.some(([k]) => st.enabledMetrics.has(k))).map((g2) => g2.id));
      renderAnalyticsChips();
      renderAnalyticsDiff();
      drawMlAnalytics();
      updateAnalyticsPoint();
    });
    host.appendChild(row);
  });
}

async function loadAnalyticsCompare(slug) {
  const st = mlAnalyticsState;
  if (!st) return;
  const token = (st.compareToken = (st.compareToken || 0) + 1);
  st.compareSlug = slug || '';
  if (!slug) {
    st.comparePairs = [];
    st.compareMeans = null;
    st.compareResampled = null;
    st.diffRanking = [];
    if (els.mlAnalyticsCompareNote) els.mlAnalyticsCompareNote.textContent = '';
    renderAnalyticsDiff();
    drawMlAnalytics();
    return;
  }
  const g = mlGestures.find((x) => x.slug === slug);
  st.compareLoading = true;
  if (els.mlAnalyticsCompareNote) els.mlAnalyticsCompareNote.textContent = `Loading ${g ? g.name : slug} reps…`;
  renderAnalyticsDiff();
  const datas = await Promise.all(((g && g.reps) || []).map((r) =>
    mlApi(`/api/ml/reps/data?slug=${encodeURIComponent(slug)}&id=${encodeURIComponent(r.id)}`)
      .then((b) => b.data).catch(() => null)));
  if (token !== st.compareToken || mlAnalyticsState !== st) return;
  st.compareLoading = false;
  const pairs = [];
  ((g && g.reps) || []).forEach((rep, idx) => {
    const d = datas[idx];
    if (Array.isArray(d) && d.length) pairs.push({ rep, series: sparkSeriesForRep(d) });
  });
  st.comparePairs = pairs;
  st.compareResampled = {};
  st.compareMeans = {};
  for (const group of ANALYTICS_GROUPS) {
    for (const [key] of group.metrics) {
      st.compareResampled[key] = analyticsResampled(pairs, key);
      st.compareMeans[key] = analyticsMeanOf(st.compareResampled[key]);
    }
  }
  st.diffRanking = computeAnalyticsDiff(st);
  if (els.mlAnalyticsCompareNote) {
    els.mlAnalyticsCompareNote.textContent = pairs.length
      ? `Rose = “${g ? g.name : slug}” (dashed mean, faint reps, wash = envelope, n=${pairs.length}) vs metric-coloured “${st.name}”.`
      : `“${g ? g.name : slug}” has no readable reps.`;
  }
  renderAnalyticsDiff();
  drawMlAnalytics();
}

function populateAnalyticsCompare(currentSlug) {
  const sel = els.mlAnalyticsCompare;
  if (!sel) return;
  sel.innerHTML = '';
  const none = document.createElement('option');
  none.value = '';
  none.textContent = '— none —';
  sel.appendChild(none);
  for (const g of mlGestures) {
    if (g.slug === currentSlug || !(g.reps || []).length) continue;
    const opt = document.createElement('option');
    opt.value = g.slug;
    opt.textContent = `${g.name} (${g.reps.length})`;
    sel.appendChild(opt);
  }
  sel.value = '';
  if (els.mlAnalyticsCompareNote) els.mlAnalyticsCompareNote.textContent = '';
}

async function openMlAnalytics(g) {
  if (!els.mlAnalyticsModal) return;
  els.mlAnalyticsModal.hidden = false;
  if (els.mlAnalyticsTitle) els.mlAnalyticsTitle.textContent = `Inspect — ${g.name}`;
  const enabled = new Set(ANALYTICS_GROUPS.map((x) => x.id));
  const enabledMetrics = new Set(ANALYTICS_GROUPS.flatMap((x) => x.metrics.map(([k]) => k)));
  mlAnalyticsState = { slug: g.slug, name: g.name, pairs: [], enabled, enabledMetrics, selectedIdx: null, compareSlug: '', comparePairs: [], compareMeans: null, compareResampled: null, diffRanking: [], compareToken: 0 };
  populateAnalyticsCompare(g.slug);
  renderAnalyticsDiff();
  renderAnalyticsChips();
  updateAnalyticsPoint();
  if (els.mlAnalyticsStats) els.mlAnalyticsStats.textContent = 'Loading reps…';
  const datas = await Promise.all((g.reps || []).map((r) =>
    mlApi(`/api/ml/reps/data?slug=${encodeURIComponent(g.slug)}&id=${encodeURIComponent(r.id)}`)
      .then((b) => b.data).catch(() => null)));
  const pairs = [];
  (g.reps || []).forEach((rep, idx) => {
    const d = datas[idx];
    if (Array.isArray(d) && d.length) pairs.push({ rep, series: sparkSeriesForRep(d) });
  });
  mlAnalyticsState.pairs = pairs;
  mlAnalyticsState.selectedIdx = null;
  if (els.mlAnalyticsPoint) els.mlAnalyticsPoint.textContent = 'Click anywhere on the chart to inspect mean / variance / p10–p90 per visible metric at that point.';
  drawMlAnalytics();
  if (els.mlAnalyticsStats) {
    const frames = pairs.map((p) => Number(p.rep.frames) || p.series.gyro.length);
    const sorted = [...frames].sort((a, b) => a - b);
    const median = sorted.length ? sorted[Math.floor(sorted.length / 2)] : 0;
    const peaks = pairs.map((p) => Math.max(...p.series.gyro, 0)).sort((a, b) => a - b);
    const medPeak = peaks.length ? peaks[Math.floor(peaks.length / 2)] : 0;
    const outliers = pairs.filter((p) => median > 0 && Math.abs((Number(p.rep.frames) || p.series.gyro.length) - median) / median > 0.4).map((p) => `#${p.rep.id}`);
    els.mlAnalyticsStats.textContent =
      `${pairs.length} reps · median duration ${(median * 0.01).toFixed(1)}s · median gyro peak ${Math.round(medPeak)}°/s` +
      (outliers.length ? ` · duration outliers: ${outliers.join(' ')}` : '');
  }
}

function closeMlAnalytics() {
  if (els.mlAnalyticsModal) els.mlAnalyticsModal.hidden = true;
}

function paintGestureSpark(canvas, slug, reps, color, barsEl) {
  if (!reps.length) { drawFlatSpark(canvas); return; }
  const sig = reps.slice(0, 5).map((r) => r.id).join(',');
  const render = (s, attempt = 0) => {
    // Cache-hit renders run synchronously while the card is still being
    // built (not yet appended): defer a frame instead of dropping the
    // draw, otherwise sparks vanish after every training re-render and
    // only reappear on page refresh (cold cache = async fetch path).
    if (!canvas.isConnected) {
      if (attempt < 30) requestAnimationFrame(() => render(s, attempt + 1));
      return;
    }
    drawGestureSpark(canvas, s, color);
    paintStreamBars(barsEl, s && s.shares);
  };
  const hit = mlSparkCache.get(slug);
  if (hit && hit.sig === sig) {
    if (hit.series) render(hit.series);
    else if (hit.promise) hit.promise.then(render);
    return;
  }
  const entry = { sig, series: null, promise: null };
  entry.promise = fetchGestureSparkSeries(slug, reps)
    .then((series) => { entry.series = series; entry.promise = null; return series; })
    .catch(() => { entry.series = null; entry.promise = null; return null; });
  mlSparkCache.set(slug, entry);
  entry.promise.then(render);
}

// Per-gesture fit from the model's own report (repAnalysis + silhouette).
// repAnalysis rows are in dataset order (classes in order, reps ascending id
// within each class); alignment is verified via trueClass before trusting a row.
function mlFitBySlug() {
  const bySlug = new Map();
  const report = mlModelReport;
  if (!report || !Array.isArray(report.repAnalysis) || !Array.isArray(report.class)) return bySlug;
  let idx = 0;
  for (const slug of report.class) {
    const g = mlGestures.find((x) => x.slug === slug);
    const repsAsc = g ? (g.reps || []).slice().sort((a, b) => a.id - b.id) : [];
    const rows = [];
    for (const rep of repsAsc) {
      const a = report.repAnalysis[idx++];
      if (a && a.trueClass === slug) rows.push({ repId: rep.id, ...a });
    }
    bySlug.set(slug, rows);
  }
  return bySlug;
}

function renderMlGestureCards() {
  const host = els.mlGestureCards;
  if (!host) return;
  // Preserve sidebar + per-card samples scroll across the full re-render
  // (every captured rep/model update rebuilds the cards) so training the
  // last gesture in a long list doesn't bounce you back to the top.
  const sidebar = host.closest('.gesture-sidebar');
  const savedScroll = sidebar ? sidebar.scrollTop : 0;
  const savedRepScrolls = new Map();
  host.querySelectorAll('.ml-rep-scroll').forEach((el) => {
    const card = el.closest('[data-ml-slug]');
    if (card) savedRepScrolls.set(card.dataset.mlSlug, el.scrollTop);
  });
  host.innerHTML = '';
  if (mlGestures.length === 0) {
    host.appendChild(mlEl('p', 'gesture-meta', 'No gestures yet — create one, then Train and perform reps (keep still between reps).'));
    return;
  }
  const silhouette = (mlModelReport && mlModelReport.silhouette) || [];
  const classes = (mlModelReport && mlModelReport.class) || [];
  const fitBySlug = mlFitBySlug();
  let visibleGestures = mlSearchQuery
    ? mlGestures.filter((g) => fuzzyMatch(mlSearchQuery, `${g.name} ${g.slug}`) >= 0)
    : mlGestures;
  if (mlActiveFolder) {
    visibleGestures = visibleGestures.filter((g) => (g.folder || '') === mlActiveFolder);
  }
  // Group by folder (registry order, Ungrouped last). In the All view each
  // group gets a collapsible header; with a folder active the list is flat.
  const folderOrder = [...mlFolders.map((f) => f.name), ''];
  const groups = new Map();
  for (const g of visibleGestures) {
    const key = g.folder || '';
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(g);
  }
  const orderedGroups = folderOrder.filter((f) => groups.has(f)).map((f) => [f, groups.get(f)]);
  let adoptedTrainWindow = false; // recording visual moved into the active card
  for (const [groupFolder, groupGestures] of orderedGroups) {
    if (!mlActiveFolder) {
      const collapsed = !mlSearchQuery && mlCollapsedFolders.has(groupFolder);
      const head = mlEl('div', 'ml-folder-head');
      const toggle = mlEl('button', 'ml-mini-btn ml-folder-toggle', `${collapsed ? '▸' : '▾'} ${groupFolder || 'Ungrouped'} · ${groupGestures.length}`);
      toggle.type = 'button';
      toggle.title = collapsed ? 'Expand folder' : 'Collapse folder';
      toggle.addEventListener('click', () => {
        if (mlCollapsedFolders.has(groupFolder)) mlCollapsedFolders.delete(groupFolder);
        else mlCollapsedFolders.add(groupFolder);
        setUiState('mlCollapsedFolders', [...mlCollapsedFolders]);
        renderMlGestureCards();
      });
      head.appendChild(toggle);
      if (groupFolder) {
        const ren = mlEl('button', 'ml-mini-btn ml-icon-btn');
        setBtnIcon(ren, 'pencil', '');
        ren.type = 'button';
        ren.title = `Rename folder "${groupFolder}"`;
        ren.addEventListener('click', async () => {
          const name = prompt(`Rename folder "${groupFolder}":`, groupFolder);
          if (name == null || !name.trim() || name.trim() === groupFolder) return;
          try {
            const body = await mlApi('/api/ml/folders/rename', { method: 'POST', body: JSON.stringify({ name: groupFolder, newName: name.trim() }) });
            if (body.folders) mlFolders = body.folders;
            if (typeof body.activeFolder === 'string') mlActiveFolder = body.activeFolder;
            await loadMlGestures();
          } catch (err) { alert(err.message); }
        });
        head.appendChild(ren);
        const delF = mlEl('button', 'ml-mini-btn ml-icon-btn ml-gesture-delete');
        setBtnIcon(delF, 'trash', '');
        delF.type = 'button';
        delF.title = `Delete folder "${groupFolder}" (gestures become ungrouped; reps kept)`;
        delF.addEventListener('click', async () => {
          if (!confirm(`Delete folder "${groupFolder}"? Its gestures move to Ungrouped (reps kept).`)) return;
          try {
            const body = await mlApi('/api/ml/folders/delete', { method: 'POST', body: JSON.stringify({ name: groupFolder }) });
            if (body.folders) mlFolders = body.folders;
            if (typeof body.activeFolder === 'string') mlActiveFolder = body.activeFolder;
            await loadMlGestures();
          } catch (err) { alert(err.message); }
        });
        head.appendChild(delF);
      }
      host.appendChild(head);
      if (collapsed) continue;
    }
  for (const g of groupGestures) {
    const card = mlEl('div', 'ml-gesture-card');
    card.id = `ml-gesture-card-${g.slug}`;
    card.dataset.mlSlug = g.slug;

    // Line 1: gesture name (normal header text) + right-aligned actions:
    // rename / delete icon buttons, then the immutable capture-kind tag.
    const titleRow = mlEl('div', 'ml-title-row');
    titleRow.appendChild(mlEl('span', 'ml-card-title', g.name));
    const titleActions = mlEl('span', 'ml-title-actions');
    const folderSel = document.createElement('select');
    folderSel.className = 'ml-folder-select';
    folderSel.title = 'Folder grouping (selecting a folder as the active set trains/detects only its gestures)';
    folderSel.setAttribute('aria-label', 'Gesture folder');
    const ungroupedOpt = document.createElement('option');
    ungroupedOpt.value = '';
    ungroupedOpt.textContent = 'Ungrouped';
    folderSel.appendChild(ungroupedOpt);
    for (const f of mlFolders) {
      const opt = document.createElement('option');
      opt.value = f.name;
      opt.textContent = f.name;
      folderSel.appendChild(opt);
    }
    folderSel.value = g.folder || '';
    folderSel.addEventListener('change', () => setGestureFolder(g.slug, folderSel.value));
    titleActions.appendChild(folderSel);
    const inspectBtn = mlEl('button', 'ml-mini-btn ml-icon-btn ml-gesture-inspect');
    setBtnIcon(inspectBtn, 'chart', '');
    inspectBtn.type = 'button';
    inspectBtn.title = 'Inspect — per-rep signal distributions, outliers and trends';
    inspectBtn.setAttribute('aria-label', 'Inspect gesture analytics');
    inspectBtn.disabled = !(g.reps || []).length;
    inspectBtn.addEventListener('click', () => openMlAnalytics(g));
    titleActions.appendChild(inspectBtn);
    const renBtn = mlEl('button', 'ml-mini-btn ml-icon-btn ml-gesture-rename');
    setBtnIcon(renBtn, 'pencil', '');
    renBtn.type = 'button';
    renBtn.title = 'Rename gesture';
    renBtn.setAttribute('aria-label', 'Rename gesture');
    renBtn.addEventListener('click', async () => {
      const name = prompt(`Rename "${g.name}" (slug and samples unchanged):`, g.name);
      if (name == null) return;
      const trimmed = name.trim();
      if (!trimmed || trimmed === g.name) return;
      try {
        await mlApi(`/api/ml/gestures/${encodeURIComponent(g.slug)}/rename`, { method: 'POST', body: JSON.stringify({ name: trimmed }) });
        await loadMlGestures();
      } catch (err) { alert(err.message); }
    });
    titleActions.appendChild(renBtn);
    const del = mlEl('button', 'ml-mini-btn ml-icon-btn ml-gesture-delete');
    setBtnIcon(del, 'trash', '');
    del.type = 'button';
    del.title = 'Delete gesture + reps';
    del.setAttribute('aria-label', 'Delete gesture');
    del.addEventListener('click', async () => {
      if (!confirm(`Delete "${g.name}" and all its reps?`)) return;
      try { await mlApi(`/api/ml/gestures/${encodeURIComponent(g.slug)}`, { method: 'DELETE' }); await loadMlGestures(); }
      catch (err) { alert(err.message); }
    });
    titleActions.appendChild(del);
    const kindTag = mlEl('span', 'ml-kind-tag');
    kindTag.innerHTML = mlIcon(g.kind === 'action-reset' ? 'reset' : 'loop');
    kindTag.title = g.kind === 'action-reset'
      ? 'Action + reset capture: a rep is the action plus its inverse return (fixed at creation)'
      : 'Loop capture: each motion is a rep (fixed at creation)';
    titleActions.appendChild(kindTag);
    titleRow.appendChild(titleActions);
    card.appendChild(titleRow);

    // Line 2: signal icon · silhouette score · Record button.
    const line2 = mlEl('div', 'ml-card-line2');
    const spark = document.createElement('canvas');
    spark.className = 'ml-gesture-spark';
    spark.width = 360; spark.height = 104;
    spark.title = 'Best-fit signals (avg ax/ay/az / |gyro| / roll / pitch / yaw across reps)';
    line2.appendChild(spark);
    const ci = classes.indexOf(g.slug);
    const silVal = ci >= 0 ? Number(silhouette[ci]) : NaN;
    // Silhouette needs >=2 trained classes; single-class models show '-'.
    const hasSil = Number.isFinite(silVal) && classes.length >= 2;
    const silSpan = mlEl('span', 'ml-card-score' + (hasSil ? '' : ' is-empty'),
      hasSil ? String(clamp(Math.round(silVal * 100), -100, 100)) : '-');
    silSpan.title = 'Silhouette separability /100 (higher = more distinctive from other gestures; — = single-class model)';
    // Score span joins the Train row (with the reps subtext) below.
    // Signal-mix bars on the left of line 2, each with its metric icon;
    // colors match the sparkline traces (accel/gyro exact, gravity≈roll
    // violet, quaternion≈yaw blue).
    const streamBars = mlEl('span', 'ml-stream-bars');
    streamBars.title = 'Signal mix by stream (top→bottom: accel / gyro / gravity / quaternion activity)';
    const streamIcons = { acc: 'acc', gyro: 'cached', grav: 'grav', quat: 'quat' }; // MUI-style: ArrowRightAlt/Cached/DoubleArrowDown/GpsFixed
    for (const k of ['acc', 'gyro', 'grav', 'quat']) {
      const row = mlEl('span', 'ml-stream-bar-row');
      const icon = mlEl('span', 'ml-stream-bar-icon stream-' + k);
      icon.innerHTML = mlIcon(streamIcons[k]);
      const track = mlEl('span', 'ml-stream-bar-track');
      const fill = mlEl('i', 'ml-stream-bar-fill stream-' + k);
      fill.style.width = '25%';
      track.appendChild(fill);
      row.appendChild(icon);
      row.appendChild(track);
      streamBars.appendChild(row);
    }
    line2.insertBefore(streamBars, spark);
    paintGestureSpark(spark, g.slug, g.reps || [], g.color, streamBars);
    const trainRow = mlEl('div', 'ml-train-row');
    const recBtn = mlEl('button', 'ml-card-record');
    const isRecThis = Boolean(mlRecording && mlRecording.slug === g.slug);
    const bleOff = !mlBleConnected;
    setBtnIcon(recBtn, isRecThis ? 'stop' : 'record', isRecThis ? 'Stop' : 'Train');
    recBtn.title = isRecThis ? 'Stop recording this gesture' : bleOff ? mlBleErrorText : ((g.reps || []).length ? 'Append more reps to this gesture (model retrains automatically)' : 'Train reps for this gesture');
    recBtn.classList.toggle('is-recording', isRecThis);
    recBtn.classList.toggle('is-disabled', bleOff && !isRecThis);
    if (bleOff && !isRecThis) recBtn.setAttribute('aria-disabled', 'true'); else recBtn.removeAttribute('aria-disabled');
    recBtn.type = 'button';
    recBtn.disabled = Boolean(mlRecording) && !isRecThis;
    recBtn.addEventListener('click', () => {
      if (isRecThis) { stopMlRecord(); return; }
      if (bleOff) { alert(mlBleErrorText); return; }
      startMlRecord(g.slug);
    });
    trainRow.appendChild(recBtn);
    card.appendChild(line2);
    card.appendChild(trainRow);
    if (isRecThis && els.mlWindow) {
      // Full train interface lives inside the active card while recording.
      card.appendChild(els.mlWindow);
      adoptedTrainWindow = true;
    }

    const reps = g.reps || [];
    const totalSamples = reps.reduce((a, r) => a + (Number(r.rawSamples) || 0), 0);
    const fitRows = fitBySlug.get(g.slug) || [];
    let fitText = '';
    if (fitRows.length) {
      const correct = fitRows.filter((a) => a.predClass === a.trueClass).length;
      fitText = ` · fit ${Math.round((100 * correct) / fitRows.length)}%`;
    }
    trainRow.insertBefore(silSpan, recBtn);

    // Sample list starts collapsed; expand to play/delete individual reps.
    // No dropdown at all when the gesture has no samples yet.
    let details = null;
    let scrollWrap = null;
    const sumActions = mlEl('span', 'ml-samples-actions');
    if (reps.length) {
      details = document.createElement('details');
      details.className = 'ml-reps-list';
      if (mlExpandedSamples.has(g.slug)) details.open = true;
      details.addEventListener('toggle', () => {
        if (details.open) mlExpandedSamples.add(g.slug); else mlExpandedSamples.delete(g.slug);
      });
      const sum = document.createElement('summary');
      const sumTitle = mlEl('span', 'ml-samples-title',
        `Samples · ${reps.length} rep${reps.length === 1 ? '' : 's'}` + (totalSamples > 0 ? ` · ${totalSamples} samples` : '') + fitText);
      sumTitle.title = 'fit = % of this gesture\'s reps the trained model itself predicts correctly (train fit)';
      sum.appendChild(sumTitle);
      sum.appendChild(sumActions);
      details.appendChild(sum);

      // Quality filter chips + scroll-capped list (max-height, overflow auto).
      scrollWrap = mlEl('div', 'ml-rep-scroll');
      details.appendChild(scrollWrap);
      const counts = { all: reps.length, ok: 0, warn: 0, bad: 0 };
      for (const r of reps) counts[['ok', 'warn', 'bad'].includes(r.quality) ? r.quality : 'ok']++;
      const filterBar = mlEl('div', 'ml-rep-filter');
      filterBar.setAttribute('aria-label', 'Filter samples by quality');
      let activeFilter = 'all';
      const applyFilter = () => {
        for (const rowEl of scrollWrap.children) {
          rowEl.style.display = (activeFilter === 'all' || rowEl.dataset.quality === activeFilter) ? '' : 'none';
        }
      };
      for (const [value, label] of [['all', 'All'], ['ok', 'ok'], ['warn', 'warn'], ['bad', 'bad']]) {
        const chip = mlEl('button', 'ml-mini-btn' + (value === 'all' ? ' active' : ''));
        chip.appendChild(mlEl('span', value === 'all' ? '' : `ml-filter-kind is-${value}`, label));
        chip.appendChild(document.createTextNode(` ${counts[value]}`));
        chip.type = 'button';
        chip.addEventListener('click', () => {
          activeFilter = value;
          filterBar.querySelectorAll('button').forEach((b) => b.classList.toggle('active', b === chip));
          applyFilter();
        });
        filterBar.appendChild(chip);
      }
      const clearBtn = mlEl('button', 'ml-mini-btn ml-clear-samples', 'Clear all');
      clearBtn.type = 'button';
      clearBtn.title = 'Delete all samples (gesture is kept)';
      clearBtn.addEventListener('click', async () => {
        if (!confirm(`Delete all ${reps.length} samples of "${g.name}"? The gesture itself is kept.`)) return;
        try {
          await mlApi(`/api/ml/gestures/${encodeURIComponent(g.slug)}/clearSamples`, { method: 'POST', body: JSON.stringify({}) });
          mlExpandedSamples.delete(g.slug);
          await loadMlGestures();
        } catch (err) { alert(err.message); }
      });
      filterBar.appendChild(clearBtn);
      details.insertBefore(filterBar, scrollWrap);
    }

    for (const r of reps.slice().reverse()) {
      const row = mlEl('div', 'ml-rep-row' + (mlLastRep && mlLastRep.slug === g.slug && mlLastRep.id === r.id ? ' is-newest' : ''));
      row.appendChild(mlEl('span', 'ml-rep-id', `#${r.id}`));
      const quality = ['ok', 'warn', 'bad'].includes(r.quality) ? r.quality : 'ok';
      row.dataset.quality = quality;
      row.appendChild(mlEl('span', `gesture-meta ml-rep-quality is-${quality}`, r.quality || 'ok'));
      if (Number(r.rawSamples) > 0) row.appendChild(mlEl('span', 'gesture-meta ml-rep-samples', `${r.rawSamples} samples`));
      const ana = fitRows.find((a) => a.repId === r.id);
      if (ana && Number(ana.outlierScore) >= 0.4) {
        const warn = mlEl('span', 'gesture-meta', `outlier ${Math.round(Number(ana.outlierScore) * 100)}%`);
        warn.title = 'This rep differs from the others / is often mispredicted — consider deleting it';
        row.appendChild(warn);
      }
      const play = mlEl('button', 'ml-mini-btn'); play.type = 'button';
      setBtnIcon(play, 'play', '');
      play.title = 'Play';
      play.setAttribute('aria-label', 'Play');
      play.addEventListener('click', () => loadPlaybackRep(g.slug, r.id));
      const delRep = mlEl('button', 'ml-mini-btn'); delRep.type = 'button';
      setBtnIcon(delRep, 'trash', '');
      delRep.setAttribute('aria-label', 'Delete rep');
      delRep.title = 'Delete rep';
      delRep.addEventListener('click', async () => {
        try { await mlApi('/api/ml/reps/delete', { method: 'POST', body: JSON.stringify({ slug: g.slug, id: r.id }) }); await loadMlGestures(); }
        catch (err) { alert(err.message); }
      });
      const actions = mlEl('span', 'ml-rep-actions');
      actions.appendChild(play); actions.appendChild(delRep);
      row.appendChild(actions);
      scrollWrap.appendChild(row);
    }

    // Samples block spans the full card width (actions live in the title row).
    if (details) {
      const samplesRow = mlEl('div', 'ml-samples-row');
      samplesRow.appendChild(details);
      card.appendChild(samplesRow);
    }

    host.appendChild(card);
  }
  }
  if (mlGestures.length && !visibleGestures.length) {
    host.appendChild(mlEl('p', 'gesture-meta', `No gestures match “${mlSearchQuery}”.`));
  }
  renderMlNegatives();
  if (!adoptedTrainWindow && els.mlWindow && els.mlFolderBar) {
    const panel = els.mlFolderBar.parentElement;
    if (panel && els.mlWindow.parentElement !== panel) panel.insertBefore(els.mlWindow, els.mlFolderBar);
  }
  if (sidebar) sidebar.scrollTop = savedScroll;
  host.querySelectorAll('.ml-rep-scroll').forEach((el) => {
    const card = el.closest('[data-ml-slug]');
    if (card && savedRepScrolls.has(card.dataset.mlSlug)) el.scrollTop = savedRepScrolls.get(card.dataset.mlSlug);
  });
}

async function createMlGesture() {
  const name = (els.mlNewGestureName.value || '').trim();
  if (!name) return;
  try {
    await mlApi('/api/ml/gestures', { method: 'POST', body: JSON.stringify({ name, kind: mlNewKind, folder: mlActiveFolder || '' }) });
    els.mlNewGestureName.value = '';
    await loadMlGestures();
  } catch (err) { alert(err.message); }
}

async function startMlRecord(slug) {
  mlExpandedSamples.add(slug); // keep the live samples list open while training
  const target = ML_RECORD_TARGET;
  try {
    await mlApi('/api/ml/record/start', { method: 'POST', body: JSON.stringify({ slug, target }) });
    // The DO ACTION visual moves into this card on the next render; scroll
    // it fully into view once adopted there (bottom-of-list cards would
    // otherwise leave it below the fold).
    const tryScroll = (attempt = 0) => {
      const el = els.mlWindow;
      const card = document.getElementById(`ml-gesture-card-${slug}`);
      if (el && card && card.contains(el)) {
        el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
        return;
      }
      if (attempt < 30) setTimeout(() => tryScroll(attempt + 1), 100);
    };
    tryScroll();
  } catch (err) { alert(err.message); }
}

async function stopMlRecord() {
  try { await mlApi('/api/ml/record/stop', { method: 'POST', body: JSON.stringify({}) }); } catch { /* status poll resyncs */ }
}

// Live rep-window tracker (frontend mirror of the backend segmenter:
// gyro ≥20 °/s opens a segment, 300 ms below closes it, ≥120 ms minimum).
// The vertical bar is the 3 s analysis window: filled height = motion
// duration / 3 s (accent), amber extension on top = rest countdown toward
// capture (300 ms quiet + 400 ms pad), green flash = rep captured. This is a
// training aid only; the backend segmenter remains authoritative.
const ML_SEG_MOVE_DPS = 20;
const ML_SEG_QUIET_MS = 300;
const ML_SEG_CAPTURE_MS = 700; // 300 ms quiet + 400 ms window pad
const ML_SEG_MIN_MS = 120;
let mlSegTrack = { moving: false, startMs: 0, lastMoveMs: 0, capturedUntil: 0, capturedDurMs: 0 };

function resetMlSegTrack() {
  mlSegTrack = { moving: false, startMs: 0, lastMoveMs: 0, capturedUntil: 0, capturedDurMs: 0 };
  mlResetMove = false;
}

function trackMlSegment(sample) {
  const g = sample.gyroDps;
  if (!g) return;
  const mag = Math.hypot(Number(g.x) || 0, Number(g.y) || 0, Number(g.z) || 0);
  const now = performance.now();
  if (mag >= ML_SEG_MOVE_DPS) {
    if (!mlSegTrack.moving) {
      mlSegTrack.moving = true;
      mlSegTrack.startMs = now;
      if (mlAwaitingReset) mlResetMove = true;
    }
    mlSegTrack.lastMoveMs = now;
    mlSegTrack.capturedUntil = 0;
  } else if (mlSegTrack.moving && now - mlSegTrack.lastMoveMs >= ML_SEG_QUIET_MS) {
    const dur = mlSegTrack.lastMoveMs - mlSegTrack.startMs;
    mlSegTrack.moving = false;
    if (dur >= ML_SEG_MIN_MS) {
      mlSegTrack.capturedUntil = now + 1400;
      mlSegTrack.capturedDurMs = dur;
    }
  }
}

let mlWindowLastText = '';
let mlWindowTextAt = 0;
let mlWindowBannerKey = '';

function updateMlWindowVisual(now) {
  const fill = els.mlWindowFill, rest = els.mlWindowRestFill, state = els.mlWindowState, host = els.mlWindow, banner = els.mlWindowBanner;
  if (!fill || !rest || !state || !host) return;
  // Training aid only: invisible unless a capture is actually recording.
  host.hidden = !mlRecording;
  if (host.hidden) return;
  const isActionReset = mlRecordingKind() === 'action-reset';
  let motionPct = 0, restPct = 0, text = 'idle \u2014 move to start a rep', captured = false;
  let bannerState = 'state-action', bannerLabel = 'DO ACTION';
  if (mlSegTrack.capturedUntil > now && !mlSegTrack.moving) {
    motionPct = Math.min(100, (mlSegTrack.capturedDurMs / 3000) * 100);
    if (mlAwaitingReset && mlResetMove) {
      // Reset motion just finished here; wait for the backend rep verdict
      // instead of flashing RESET NOW again.
      bannerState = 'state-resetting'; bannerLabel = 'RESETTING\u2026';
      text = 'reset received \u2014 saving sample\u2026';
    } else if (mlAwaitingReset) {
      text = mlResetRejected ? 'that was another action \u2014 reset (inverse) now' : 'action done \u2014 reset now (inverse motion)';
      bannerState = 'state-awaiting'; bannerLabel = 'RESET NOW (INVERSE)';
      captured = true;
    } else {
      text = 'rep captured \u2014 rest, then move for the next rep';
      bannerState = 'state-captured'; bannerLabel = 'RECORDED \u2713' + (mlRecording ? ` ${mlRecording.done}/${mlRecording.target || '?'}` : '');
      captured = true;
    }
  } else if (mlSegTrack.moving) {
    const durMs = Math.max(0, mlSegTrack.lastMoveMs - mlSegTrack.startMs);
    const quietMs = Math.max(0, now - mlSegTrack.lastMoveMs);
    motionPct = Math.min(100, (durMs / 3000) * 100);
    restPct = Math.min(100 - motionPct, (quietMs / ML_SEG_CAPTURE_MS) * 100);
    if (mlAwaitingReset) {
      bannerState = 'state-resetting'; bannerLabel = 'RESETTING\u2026';
      text = quietMs > 30 ? 'reset ending \u2014 hold still\u2026' : `reset ${(durMs / 1000).toFixed(1)}s \u2014 inverse motion`;
    } else if (isActionReset) {
      bannerState = 'state-motion'; bannerLabel = 'ACTION\u2026';
      text = quietMs > 30 ? 'action ending \u2014 hold still\u2026' : `action ${(durMs / 1000).toFixed(1)}s \u2014 then hold still`;
    } else if (quietMs > 30) {
      bannerState = 'state-rest'; bannerLabel = 'HOLD STILL\u2026';
      text = `rest ${(quietMs / 1000).toFixed(2)}s \u2014 keep still\u2026`;
    } else {
      bannerState = 'state-motion'; bannerLabel = 'ACTION\u2026';
      text = `motion ${(durMs / 1000).toFixed(1)}s \u2014 then hold still to close the rep`;
    }
  } else if (mlAwaitingReset) {
    bannerState = 'state-awaiting';
    bannerLabel = 'RESET NOW (INVERSE)';
    text = mlResetRejected ? 'that was another action \u2014 reset (inverse) now' : 'action done \u2014 reset now (inverse motion)';
  }
  fill.style.height = motionPct.toFixed(1) + '%';
  rest.style.height = restPct.toFixed(1) + '%';
  rest.style.bottom = motionPct.toFixed(1) + '%';
  host.classList.toggle('captured', captured);
  host.classList.toggle('awaiting', mlAwaitingReset && !captured);
  if (banner) {
    const key = bannerState + '|' + bannerLabel;
    if (key !== mlWindowBannerKey) {
      mlWindowBannerKey = key;
      banner.className = 'ml-window-banner ' + bannerState;
      banner.textContent = bannerLabel;
    }
  }
  // Throttle text writes (~120 ms): the rest countdown changes every frame,
  // and rewriting it continuously makes the label flicker/jitter.
  if (text !== mlWindowLastText && now - mlWindowTextAt >= 120) {
    state.textContent = text;
    mlWindowLastText = text;
    mlWindowTextAt = now;
  }
}

function onMlRec(msg) {
  if (msg.status === 'recording') {
    mlRecording = { slug: msg.slug, done: msg.done || 0, target: msg.target || 0 };
    mlAwaitingReset = false;
    mlResetRejected = false;
    mlResetMove = false;
  } else if (msg.status === 'awaiting_reset') {
    mlAwaitingReset = true;
    mlResetRejected = false;
    // For fluid action->reset motion the backend may split at the reversal
    // while our local tracker is still in the same motion: that ongoing
    // motion is then the reset attempt.
    mlResetMove = mlSegTrack.moving;
  } else if (msg.status === 'reset_rejected') {
    mlAwaitingReset = true;
    mlResetRejected = true;
    mlResetMove = false;
  } else if (msg.status === 'done' || msg.status === 'stopped') {
    mlRecording = null;
    mlAwaitingReset = false;
    mlResetRejected = false;
    mlResetMove = false;
    loadMlGestures();
  } else if (msg.status === 'rep') {
    mlAwaitingReset = false;
    mlResetRejected = false;
    mlResetMove = false;
    if (mlRecording) mlRecording.done = msg.done;
    loadMlGestures();
  }
  renderMlRecordBanner();
  renderMlGestureCards();
}

function renderMlRecordBanner() {
  if (!els.mlRecordBanner) return;
  const on = Boolean(mlRecording);
  els.mlRecordBanner.hidden = !on;
  if (on && els.mlRecStatus) {
    const g = mlGestures.find((x) => x.slug === mlRecording.slug);
    els.mlRecStatus.textContent = `Training "${g ? g.name : mlRecording.slug}" · ${mlRecording.done}/${mlRecording.target || '?'} reps` +
      (mlResetRejected ? ' — that looked like another action; now reset (inverse)' : mlAwaitingReset ? ' — action done, reset (inverse) now' : ' — keep still between reps');
  }
}

function onMlRep(msg) {
  if (msg && msg.slug && msg.meta && Number.isFinite(Number(msg.meta.id))) {
    mlLastRep = { slug: msg.slug, id: Number(msg.meta.id) };
    if (mlRecording && mlRecording.slug === msg.slug) mlExpandedSamples.add(msg.slug);
  }
  loadMlGestures();
}

function applyMlModelReport(report) {
  if (!report) return;
  mlModelReport = report;
  if (els.mlCvAcc) els.mlCvAcc.textContent = mlPct(report.accuracy);
  if (els.mlTrainAcc) els.mlTrainAcc.textContent = mlPct(report.accTrain);
  if (report.tube) applyTubeSummary(report.tube);
  renderMlSilhouette(report);
  renderMlConfusion(report);
  renderMlGestureCards();
  renderMlCounters(mlCounts);
}

function onMlModel(msg) { applyMlModelReport(msg); }

function renderMlSilhouette(report) {
  const host = els.mlSilhouette;
  if (!host) return;
  host.innerHTML = '';
  const classes = report.class || [];
  const sils = report.silhouette || [];
  if (!classes.length) { host.appendChild(mlEl('p', 'gesture-meta', 'Train a model (record reps) to see recognizability.')); return; }
  classes.forEach((slug, i) => {
    const g = mlGestures.find((x) => x.slug === slug);
    const v = Number(sils[i]);
    const shown = classes.length >= 2 && Number.isFinite(v) ? `${clamp(Math.round(v * 100), -100, 100)}/100` : '—';
    host.appendChild(mlEl('div', 'ml-sil-row', `${g ? g.name : slug}: ${shown}`));
  });
}

function renderMlConfusion(report) {
  const host = els.mlConfusion;
  if (!host) return;
  host.innerHTML = '';
  const analyses = report.repAnalysis || [];
  if (!analyses.length) { host.appendChild(mlEl('p', 'gesture-meta', 'No train predictions yet.')); return; }
  const nameOf = (slug) => { const g = mlGestures.find((x) => x.slug === slug); return g ? g.name : slug; };
  const wrong = analyses.filter((a) => a.trueClass && a.predClass && a.trueClass !== a.predClass);
  if (!wrong.length) {
    host.appendChild(mlEl('div', 'ml-conf-row', `All ${analyses.length} reps predicted correctly on train.`));
    return;
  }
  const counts = new Map();
  for (const a of wrong) {
    const key = `${a.trueClass} → ${a.predClass}`;
    counts.set(key, (counts.get(key) || 0) + 1);
  }
  for (const [key, n] of [...counts.entries()].sort((a, b) => b[1] - a[1])) {
    const [t, p] = key.split(' → ');
    host.appendChild(mlEl('div', 'ml-conf-row', `${nameOf(t)} → ${nameOf(p)}: ${n}`));
  }
}

function renderMlTop3(top3) {
  const host = els.mlTop3;
  if (!host) return;
  host.innerHTML = '';
  if (!top3 || !top3.length) { host.appendChild(mlEl('p', 'gesture-meta', 'No classification yet.')); return; }
  const nameOf = (slug) => { const g = mlGestures.find((x) => x.slug === slug); return g ? g.name : slug; };
  for (const row of top3) {
    const [slug, prob] = row;
    const pct = mlPct(prob);
    const line = mlEl('div', 'ml-sil-row', `${nameOf(String(slug))} — ${pct}`);
    if (mlIsNegative(String(slug))) line.style.color = '#f87171';
    host.appendChild(line);
  }
}

function mlIsNegative(slug) {
  if (Object.prototype.hasOwnProperty.call(mlNegativeMarks, slug)) return !!mlNegativeMarks[slug];
  return isNegativeSlug(slug);
}

// History expansion state (persisted): collapsed shows last 3 entries.
let mlHistoryExpanded = persistedUiState.mlHistoryExpanded === true;
let mlDetectionRecords = [];

function renderMlCounters(counts) {
  const host = els.mlCounters;
  if (!host) return;
  mlCounts = counts || {};
  host.innerHTML = '';
  // Only the active model's gestures (negatives excluded — they never fire).
  const modelClasses = (mlModelReport && Array.isArray(mlModelReport.class) && mlModelReport.class.length)
    ? mlModelReport.class
    : mlGestures.filter((g) => !mlActiveFolder || (g.folder || '') === mlActiveFolder).map((g) => g.slug);
  const slugs = modelClasses.filter((slug) => !mlIsNegative(slug));
  if (!slugs.length) { host.appendChild(mlEl('p', 'gesture-meta', 'No gestures in the active set.')); return; }
  for (const slug of slugs) {
    const g = mlGestures.find((x) => x.slug === slug);
    const cell = mlEl('div', 'ml-counter');
    cell.appendChild(mlEl('strong', null, String(mlCounts[slug] || 0)));
    cell.appendChild(mlEl('span', null, g ? g.name : slug));
    host.appendChild(cell);
  }
}

// Persisted detection history (backend detections.jsonl): newest first,
// each row timestamp · gesture/reset · confidence · window range · delete.
async function loadMlDetections() {
  try {
    const body = await mlApi('/api/ml/detections');
    renderMlDetectionHistory(body.detections || []);
  } catch { /* history is best-effort; live feed still works */ }
}

function renderMlDetectionHistory(records) {
  const host = els.mlDetectionHistory;
  if (!host) return;
  mlDetectionRecords = records || [];
  host.innerHTML = '';
  // Reset (return-to-rest) entries stay in the backend log but are not
  // shown in the visual history.
  const visible = mlDetectionRecords.filter((r) => r.kind !== 'reset');
  const expandBtn = els.mlHistoryExpandBtn;
  if (expandBtn) {
    expandBtn.hidden = visible.length <= 3;
    expandBtn.textContent = mlHistoryExpanded ? 'collapse' : `expand (${visible.length - 3} more)`;
  }
  if (!visible.length) {
    host.appendChild(mlEl('p', 'gesture-meta', 'No detections yet. Turn detection on, then perform a gesture.'));
    return;
  }
  const nameOf = (slug) => { const g = mlGestures.find((x) => x.slug === slug); return g ? g.name : slug; };
  const newestFirst = visible.slice().reverse();
  const shown = mlHistoryExpanded ? newestFirst : newestFirst.slice(0, 3);
  for (const rec of shown) {
    const row = mlEl('div', 'ml-event');
    const when = rec.at ? new Date(rec.at).toLocaleTimeString([], { hour12: false }) : '';
    row.appendChild(mlEl('span', 'ml-history-time', when));
    const label = rec.kind === 'reset' ? `reset of ${nameOf(rec.of)}` : nameOf(rec.gesture);
    row.appendChild(mlEl('span', null, label));
    if (rec.kind !== 'reset' && Number.isFinite(Number(rec.confidence))) {
      row.appendChild(mlEl('span', 'gesture-meta', mlPct(rec.confidence)));
    }
    if (Number.isFinite(Number(rec.occupFrom)) && Number(rec.windowDur) > 0) {
      row.appendChild(mlEl('span', 'gesture-meta ml-history-range', `${Number(rec.occupFrom).toFixed(1)}–${Number(rec.occupTo).toFixed(1)}s of ${Number(rec.windowDur).toFixed(1)}s`));
    }
    const delBtn = mlEl('button', 'ml-mini-btn ml-history-del');
    setBtnIcon(delBtn, 'trash', '');
    delBtn.type = 'button';
    delBtn.title = 'Delete this history entry';
    delBtn.setAttribute('aria-label', 'Delete history entry');
    delBtn.addEventListener('click', async () => {
      try {
        await mlApi(`/api/ml/detections/${encodeURIComponent(rec.id)}`, { method: 'DELETE' });
        await loadMlDetections();
      } catch (err) { alert(err.message); }
    });
    row.appendChild(delBtn);
    host.appendChild(row);
  }
}

function onMlDetectSnapshot(snap) {
  if (!snap) return;
  renderMlTop3(snap.top3);
  if (snap.counts) renderMlCounters(snap.counts);
}

function onMlDetection(event) {
  if (!event) return;
  if (event.gesture) mlCounts[event.gesture] = event.count ?? ((mlCounts[event.gesture] || 0) + 1);
  renderMlCounters(mlCounts);
  renderMlTop3(event.top3);
  // Forward the fired gesture to the active center view (device-selection
  // moves its blinking dot on left/right/up/down-prefixed gestures).
  if (event.gesture) dispatchCenterGesture(event.gesture, event);
  loadMlDetections();
}

let mlLiveBannerKey = '';

function setLiveBanner(stateCls, label) {
  const banner = els.mlLiveBanner;
  if (!banner) return;
  const key = stateCls + '|' + label;
  if (key === mlLiveBannerKey) return;
  mlLiveBannerKey = key;
  banner.className = 'ml-live-banner ' + stateCls;
  // Off state doubles as the call-to-action: crosshair icon + DETECT ON.
  banner.innerHTML = stateCls === 'is-off' ? mlIcon('detect') + label : '';
  if (stateCls !== 'is-off') banner.textContent = label;
}

// Live interpretation stream (backend ml_live, ~5 Hz while armed): moving +
// confident top-1 at/above threshold shows the gesture; moving below it is
// UNKNOWN; no open segment is IDLE.
let mlResetBannerUntil = 0;

// Center-view gesture dispatch has two paths for the same physical gesture:
//   1. ml_live confident top-1 during the motion (below), and
//   2. the fired ml_detection when the segment closes (onMlDetection).
// Path 1 exists because Axis/tube gating often suppresses the fired event
// entirely (observable as "right/up sometimes doesn't move" while left
// usually fires). Path 2 covers gestures that only become confident on the
// completed window. The pending latch dedupes path 2 when path 1 already
// moved for this segment; the per-episode latch (cleared when idle) keeps
// path 1 to one move per motion.
let mlLiveMoveLatch = null;   // slug already moved for this moving episode
let mlPendingLiveMove = null; // {slug, at} moved via ml_live, awaiting ml_detection

function centerConfidenceOk(conf) {
  const n = Number(conf);
  return Number.isFinite(n) && n >= mlThreshold;
}

function dispatchCenterGesture(slug, event) {
  if (!slug || centerScoringMode) return;
  // Center moves use their own slider (persisted) so grid navigation can be
  // made stricter than the Detect-tab threshold without touching detection.
  if (event && event.confidence != null && event.confidence !== '' && !centerConfidenceOk(event.confidence)) return;
  const now = performance.now();
  if (mlPendingLiveMove && mlPendingLiveMove.slug === slug && now - mlPendingLiveMove.at < 2500) {
    mlPendingLiveMove = null; // same segment already moved via ml_live
    return;
  }
  centerViews.dispatchGesture(slug, event);
}

function maybeDispatchLiveCenterGesture(msg) {
  if (centerScoringMode) {
    if (!msg.moving) mlLiveMoveLatch = null;
    return;
  }
  if (!msg.moving) {
    mlLiveMoveLatch = null;
    return;
  }
  const slug = msg.gesture;
  if (!slug || msg.negativeTop) return;
  if (!centerConfidenceOk(msg.confidence)) return;
  if (!gestureDirection(slug)) return;
  if (mlLiveMoveLatch === slug) return;
  mlLiveMoveLatch = slug;
  mlPendingLiveMove = { slug, at: performance.now() };
  centerViews.dispatchGesture(slug, msg);
}

function onMlReset(msg) {
  if (!msg) return;
  const g = mlGestures.find((x) => x.slug === msg.of);
  mlResetBannerUntil = performance.now() + 2500;
  setLiveBanner('is-reset', `RESET OF ${g ? g.name : msg.of}`);
  loadMlDetections();
}

function onMlLive(msg) {
  if (!msg) return;
  onCenterScoringLive(msg);
  maybeDispatchLiveCenterGesture(msg);
  if (Array.isArray(msg.top3) && msg.top3.length) renderMlTop3(msg.top3);
  // Hold the RESET OF banner briefly over idle updates after a reset segment.
  if (performance.now() < mlResetBannerUntil && !msg.moving) return;
  if (msg.moving) mlResetBannerUntil = 0;
  if (msg.droppedReset) {
    // Per-folder drop-resets: return-to-rest segment is silently ignored.
    setLiveBanner('is-idle', 'IDLE');
  } else if (!msg.moving) {
    setLiveBanner('is-idle', 'IDLE');
  } else if (msg.negativeTop) {
    const g = mlGestures.find((x) => x.slug === msg.negativeTop);
    setLiveBanner('is-negative', `NEGATIVE · ${g ? g.name : msg.negativeTop}`);
  } else if (msg.tubeReject && msg.gesture && Number(msg.confidence) >= mlThreshold) {
    setLiveBanner('is-idle', 'IDLE');
  } else if (msg.tubeReject && msg.gesture && Number(msg.confidence) >= mlThreshold) {
    const g = mlGestures.find((x) => x.slug === msg.gesture);
    setLiveBanner('is-tube', `OUTSIDE TUBE · ${g ? g.name : msg.gesture}`);
  } else if (msg.gesture && Number(msg.confidence) >= mlThreshold) {
    const g = mlGestures.find((x) => x.slug === msg.gesture);
    setLiveBanner('is-gesture', `${g ? g.name : msg.gesture} · ${mlPct(msg.confidence)}`);
  } else {
    setLiveBanner('is-unknown', 'UNKNOWN');
  }
}

function syncMlDetectUI() {
  if (els.mlThresholdOut) els.mlThresholdOut.textContent = Math.round(mlThreshold * 100) + '%';
  if (els.mlLiveBanner) {
    els.mlLiveBanner.setAttribute('aria-pressed', String(mlDetectOn));
    els.mlLiveBanner.title = mlDetectOn ? 'Live detection on — click to stop' : 'Click to start live detection';
  }
  if (!mlDetectOn) setLiveBanner('is-off', 'DETECT ON');
}

function applyTubeSummary(tube) {
  if (!tube || typeof tube !== 'object') return;
  mlTubeSummary = tube;
  if (typeof tube.enabled === 'boolean') mlTubeEnabled = tube.enabled;
  if (Number.isFinite(Number(tube.tolerance))) mlTubeTolerance = Number(tube.tolerance);
  syncMlTubeUI();
}

function syncMlTubeUI() {
  // Detect-tab and Model-tab controls mirror the same settings.
  for (const t of [els.mlTubeToggle, els.mlTubeToggleM]) if (t) t.checked = mlTubeEnabled;
  for (const s of [els.mlTubeTol, els.mlTubeTolM]) if (s) s.value = String(mlTubeTolerance);
  for (const o of [els.mlTubeTolOut, els.mlTubeTolOutM]) if (o) o.textContent = `${mlTubeTolerance.toFixed(1)}×`;
  const gs = (mlTubeSummary && mlTubeSummary.gestures) || [];
  const statusText = !mlTubeEnabled
    ? 'Tube gate: OFF — confident softmax detections fire unchecked.'
    : gs.length
      ? `Tube gate: ON · ${gs.length} envelope${gs.length === 1 ? '' : 's'} fitted (reject if score > calibrated × ${mlTubeTolerance.toFixed(1)}/1.5).`
      : 'Tube gate: ON (no envelopes fitted yet — train a gesture with ≥3 reps).';
  for (const st of [els.mlTubeStatus, els.mlTubeStatusM]) if (st) st.textContent = statusText;
  if (els.mlTubeList) {
    els.mlTubeList.innerHTML = '';
    if (gs.length) {
      const rows = [...gs].sort((a, b) => String(a.slug).localeCompare(String(b.slug)))
        .map((g) => `${g.slug}: reject > ${Number(g.threshold).toFixed(3)} (${g.reps} reps)`);
      els.mlTubeList.append(mlEl('p', 'gesture-meta', 'Per-gesture effective thresholds: ' + rows.join(' · ')));
    }
  }
}

async function setMlTube(enabled, tolerance) {
  mlTubeEnabled = enabled;
  mlTubeTolerance = clamp(tolerance, 0.5, 3);
  setUiState('mlTubeEnabled', mlTubeEnabled);
  setUiState('mlTubeTolerance', mlTubeTolerance);
  syncMlTubeUI();
  try {
    const body = await mlApi('/api/ml/tube', { method: 'POST', body: JSON.stringify({ enabled, tolerance: mlTubeTolerance }) });
    applyTubeSummary(body.tube);
  } catch { /* backend predates tube route: local UI state only */ }
}

// Per-folder tunnel tunings (Model tab sliders). Values are for the
// ACTIVE folder; changing them refits that folder's tubes on release.
const ML_TUNNEL_DEFAULTS = { widen: 0.35, smooth: 2, turnWeight: 0.5, turnProminence: 0.12, calibMult: 1.5 };
let mlTunnelParams = { ...ML_TUNNEL_DEFAULTS };

function syncMlTunnelUI(p) {
  if (p && typeof p === 'object') mlTunnelParams = { ...ML_TUNNEL_DEFAULTS, ...p };
  const focused = (el) => el && document.activeElement === el;
  const set = (slider, out, val, fmt) => {
    if (slider && !focused(slider)) slider.value = String(val);
    if (out) out.textContent = fmt(val);
  };
  set(els.mlTunnelWiden, els.mlTunnelWidenOut, mlTunnelParams.widen, (v) => `${Math.round(v * 100)}%`);
  set(els.mlTunnelSmooth, els.mlTunnelSmoothOut, mlTunnelParams.smooth, (v) => `${Math.round(v)}`);
  set(els.mlTunnelTurnW, els.mlTunnelTurnWOut, mlTunnelParams.turnWeight, (v) => `${Math.round(v * 100)}%`);
  set(els.mlTunnelProm, els.mlTunnelPromOut, mlTunnelParams.turnProminence, (v) => `${Math.round(v * 100)}%`);
  set(els.mlTunnelCalib, els.mlTunnelCalibOut, mlTunnelParams.calibMult, (v) => `${Number(v).toFixed(1)}×`);
  if (els.mlTunnelNote) els.mlTunnelNote.textContent = mlActiveFolder ? `(folder “${mlActiveFolder}”)` : '(all gestures)';
}

async function setMlTunnelParams(params) {
  mlTunnelParams = { ...ML_TUNNEL_DEFAULTS, ...params };
  syncMlTunnelUI();
  try {
    const body = await mlApi('/api/ml/tunnelParams', { method: 'POST', body: JSON.stringify({ folder: mlActiveFolder, params: mlTunnelParams }) });
    if (body.params) { syncMlTunnelUI(body.params); }
  } catch { /* backend predates tunnelParams route */ }
}

function readMlTunnelSliders() {
  return {
    widen: clamp(parseFloat(els.mlTunnelWiden?.value) || 0, 0, 2),
    smooth: clamp(Math.round(parseFloat(els.mlTunnelSmooth?.value) || 0), 0, 5),
    turnWeight: clamp(parseFloat(els.mlTunnelTurnW?.value) || 0, 0, 2),
    turnProminence: clamp(parseFloat(els.mlTunnelProm?.value) || 0.12, 0.02, 0.4),
    calibMult: clamp(parseFloat(els.mlTunnelCalib?.value) || 1.5, 0.5, 4),
  };
}

function onMlTubeReject(msg) {
  const r = msg && msg.reject;
  if (!r) return;
  const g = mlGestures.find((x) => x.slug === r.gesture);
  const name = g ? g.name : r.gesture;
  const rejectText =
    `Tube rejected ${name}: score ${Number(r.score).toFixed(3)} > ${Number(r.threshold).toFixed(3)} ` +
    `(inside ${(Number(r.insideFrac) * 100).toFixed(0)}% of core samples).`;
  for (const st of [els.mlTubeStatus, els.mlTubeStatusM]) if (st) st.textContent = rejectText;
  mlResetBannerUntil = performance.now() + 2500;
  setLiveBanner('is-tube', `OUTSIDE TUBE · ${name}`);
  loadMlDetections();
}

async function setMlDetect(on, threshold) {
  try {
    const body = await mlApi('/api/ml/detect', { method: 'POST', body: JSON.stringify({ on, threshold }) });
    mlDetectOn = Boolean(body.on);
    if (Number.isFinite(Number(body.threshold))) mlThreshold = Number(body.threshold);
    mlThresholdDirty = false; // server acknowledged our value
    setUiState('detectOn', mlDetectOn);
    setUiState('mlThreshold', mlThreshold);
    syncMlDetectUI();
    syncCenterSessionWithDetect();
  } catch (err) { alert(err.message); }
}

async function retrainMl() {
  try { await mlApi('/api/ml/retrain', { method: 'POST', body: JSON.stringify({ fullCV: true }) }); }
  catch (err) { alert(err.message); }
}

async function loadPlaybackRep(slug, id) {
  try {
    const body = await mlApi(`/api/ml/reps/data?slug=${encodeURIComponent(slug)}&id=${encodeURIComponent(id)}`);
    playbackData = body.data || [];
    playbackMeta = body.meta || null;
    playbackSlug = slug; playbackId = id;
    const g = mlGestures.find((x) => x.slug === slug);
    if (els.playbackInfo) els.playbackInfo.textContent = `Rep #${id} of "${g ? g.name : slug}"`;
    switchMlTab('playback');
    resetPlaybackState();
    drawPlaybackCanvas();
  } catch (err) { alert(err.message); }
}

function resetPlaybackState() {
  playbackIdx = 0; playbackLastIdx = 0;
  playbackActive = false; playbackHold = false;
  playbackQuat = new THREE.Quaternion();
  playbackPos = new THREE.Vector3(0, 0, 0);
  playbackVel = new THREE.Vector3(0, 0, 0);
  playbackAccW = new THREE.Vector3(0, 0, 0);
  syncPlaybackGlobals();
  syncPlaybackBtn();
  updatePlaybackFrameUI();
}

// Publish playback pose into the globals the grid-mode readouts/render use,
// so Displacement/Velocity/Acceleration selection drives playback exactly
// like live streaming.
function syncPlaybackGlobals() {
  if (!playbackPos || !playbackVel || !playbackAccW) return;
  ringPosition.copy(playbackPos);
  ringVelocity.copy(playbackVel);
  renderedDisplacementPosition.copy(playbackPos);
  renderedAccelerationMs2.copy(playbackAccW);
}

function syncPlaybackBtn() {
  if (!els.playbackPlayBtn) return;
  setBtnIcon(els.playbackPlayBtn, playbackActive ? 'stop' : 'play', playbackActive ? 'Stop' : 'Play');
}

function updatePlaybackFrameUI() {
  if (!els.playbackFrame) return;
  const total = playbackData && playbackData.length ? playbackData.length : 0;
  els.playbackFrame.textContent = total ? `${Math.floor(playbackIdx) + 1} / ${total}` : '— / —';
}

function togglePlayback() {
  if (!playbackData || !playbackData.length) {
    if (els.playbackInfo) els.playbackInfo.textContent = 'Pick a rep Play button in Train first.';
    return;
  }
  if (playbackActive) {
    // Stop = pause and hold the current frame (scrub or Play to resume).
    playbackActive = false;
    playbackHold = true;
  } else {
    if (playbackIdx >= playbackData.length - 1) resetPlaybackState();
    playbackHold = false;
    playbackActive = true;
  }
  syncPlaybackBtn();
}

// Seek to a frame (graph drag/wheel): pauses playback and holds that frame's pose.
function seekPlayback(idx) {
  if (!playbackData || !playbackData.length) return;
  playbackIdx = Math.max(0, Math.min(playbackData.length - 1, idx));
  if (!playbackQuat) resetPlaybackState();
  playbackActive = false;
  playbackHold = true;
  stepPlaybackTo(playbackIdx);
  syncPlaybackGlobals();
  updatePlaybackFrameUI();
  syncPlaybackBtn();
  drawPlaybackCanvas();
}

function stopPlayback(restoreLive = true) {
  playbackActive = false;
  playbackHold = false;
  syncPlaybackBtn();
  if (restoreLive) {
    // Live samples resume driving pose on the next message.
    ringPosition.set(0, 0, 0); ringVelocity.set(0, 0, 0);
    renderedDisplacementPosition.set(0, 0, 0); renderedAccelerationMs2.set(0, 0, 0);
  }
}

const PLAYBACK_DT_S = 0.01; // 100 Hz ingest grid: 300 frames = 3 s window

function stepPlaybackTo(idxFloat) {
  if (!playbackData || !playbackQuat) return;
  const target = Math.max(0, Math.min(playbackData.length - 1, Math.floor(idxFloat)));
  const axis = new THREE.Vector3();
  const delta = new THREE.Quaternion();
  const accW = new THREE.Vector3();
  while (playbackLastIdx < target) {
    const row = playbackData[playbackLastIdx] || [0, 0, 0, 0, 0, 0];
    const [ax, ay, az, gx, gy, gz] = row.map(Number);
    axis.set(gx || 0, gy || 0, gz || 0);
    const rate = axis.length(); // dps
    if (rate > 1e-6) {
      axis.normalize();
      delta.setFromAxisAngle(axis, THREE.MathUtils.degToRad(rate) * PLAYBACK_DT_S);
      playbackQuat.multiply(delta).normalize();
    }
    accW.set((ax || 0) * 9.80665, (ay || 0) * 9.80665, (az || 0) * 9.80665).applyQuaternion(playbackQuat);
    accW.y -= 9.80665; // remove world gravity (Y-up scene convention)
    if (playbackAccW) playbackAccW.copy(accW);
    playbackVel.addScaledVector(accW, PLAYBACK_DT_S);
    playbackPos.addScaledVector(playbackVel, PLAYBACK_DT_S);
    if (playbackPos.length() > 0.5) playbackPos.setLength(0.5); // clamp drift blow-up
    playbackLastIdx++;
  }
  if (target < playbackLastIdx) { // scrubbed backwards: rebuild from origin
    playbackLastIdx = 0;
    playbackQuat.identity();
    playbackPos.set(0, 0, 0); playbackVel.set(0, 0, 0);
    if (playbackAccW) playbackAccW.set(0, 0, 0);
    playbackLastIdx = 0;
    stepPlaybackTo(idxFloat);
  }
}

function tickPlayback(dt) {
  if (!playbackData || !playbackData.length || !playbackQuat) return null;
  if (playbackHold && !playbackActive) {
    stepPlaybackTo(playbackIdx); // scrubbed frame: hold its pose
    syncPlaybackGlobals();
    return playbackPos;
  }
  if (!playbackActive) return null;
  const speed = parseFloat(els.playbackSpeed?.value) || 1;
  const framesPerS = 100 * speed;
  playbackIdx += dt * framesPerS;
  if (playbackIdx >= playbackData.length - 1) {
    // Loop: wrap to the first frame with integration state reset.
    resetPlaybackState();
    playbackActive = true;
    syncPlaybackBtn();
    syncPlaybackGlobals();
    updatePlaybackFrameUI();
    drawPlaybackCanvas();
    return playbackPos;
  }
  stepPlaybackTo(playbackIdx);
  syncPlaybackGlobals();
  updatePlaybackFrameUI();
  drawPlaybackCanvas();
  return playbackPos;
}

function drawPlaybackCanvas() {
  const canvas = els.playbackCanvas;
  if (!canvas || !playbackData || !playbackData.length) return;
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height;
  ctx.clearRect(0, 0, W, H);
  ctx.strokeStyle = 'rgba(255,255,255,0.12)';
  ctx.strokeRect(0.5, 0.5, W - 1, H - 1);
  // Same metrics + colors as the Train card signal icons: magnitudes
  // normalized to own max, accel axes zero-centered on a shared scale,
  // angles (roll/pitch/yaw) to own min-max range.
  const series = sparkSeriesForRep(playbackData);
  let accScale = 1e-6;
  for (const k of ['ax', 'ay', 'az']) if (series[k]) for (const v of series[k]) accScale = Math.max(accScale, Math.abs(v));
  const trace = (line, color, isAngle, isZero) => {
    if (!line || !line.length) return;
    const lo = isAngle ? Math.min(...line) : 0;
    const span = Math.max((isAngle ? Math.max(...line) - lo : Math.max(...line)), 1e-6);
    ctx.beginPath();
    ctx.strokeStyle = color;
    line.forEach((v, i) => {
      const x = (i / Math.max(1, line.length - 1)) * (W - 4) + 2;
      const y = isZero ? H / 2 - (v / accScale) * (H / 2 - 3) : H - 3 - ((v - lo) / span) * (H - 8);
      if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.stroke();
  };
  trace(series.ax, SPARK_COLORS.ax, false, true);
  trace(series.ay, SPARK_COLORS.ay, false, true);
  trace(series.az, SPARK_COLORS.az, false, true);
  trace(series.gyro, SPARK_COLORS.gyro, false);
  trace(series.roll, SPARK_COLORS.roll, true);
  trace(series.pitch, SPARK_COLORS.pitch, true);
  trace(series.yaw, SPARK_COLORS.yaw, true);
  if (playbackActive || playbackIdx > 0) {
    const x = (Math.min(playbackIdx, playbackData.length - 1) / Math.max(1, playbackData.length - 1)) * (W - 4) + 2;
    ctx.beginPath(); ctx.strokeStyle = '#fff'; ctx.moveTo(x, 2); ctx.lineTo(x, H - 2); ctx.stroke();
  }
  drawPlaybackTimeline();
}

// Small time ruler under the signal graph: ticks + second labels spanning the
// rep's actual (variable) duration at the 100 Hz grid.
function drawPlaybackTimeline() {
  const canvas = els.playbackTimeline;
  if (!canvas || !playbackData || !playbackData.length) return;
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height;
  ctx.clearRect(0, 0, W, H);
  const durS = Math.max(0.01, (playbackData.length - 1) * 0.01);
  const step = durS > 6 ? 1 : 0.5;
  ctx.strokeStyle = 'rgba(255,255,255,0.25)';
  ctx.fillStyle = 'rgba(255,255,255,0.55)';
  ctx.font = '8px sans-serif';
  ctx.beginPath();
  ctx.moveTo(2, 4); ctx.lineTo(W - 2, 4);
  ctx.stroke();
  for (let t = 0; t <= durS + 1e-9; t += step) {
    const x = 2 + (t / durS) * (W - 4);
    ctx.beginPath(); ctx.moveTo(x, 4); ctx.lineTo(x, 8); ctx.stroke();
    const label = t.toFixed(step < 1 ? 1 : 0) + 's';
    ctx.fillText(label, Math.min(Math.max(2, x - 8), W - 18), 17);
  }
  // Playhead tick on the ruler, aligned with the graph cursor.
  if (playbackActive || playbackIdx > 0) {
    const x = 2 + (Math.min(playbackIdx, playbackData.length - 1) / Math.max(1, playbackData.length - 1)) * (W - 4);
    ctx.beginPath(); ctx.strokeStyle = '#fff'; ctx.moveTo(x, 2); ctx.lineTo(x, 10); ctx.stroke();
  }
}

function bindGestureControls() {
  if (!els.gestureSidebarToggle) return;

  let collapsed = false;
  try { collapsed = safeLocalStorage()?.getItem(GESTURE_SIDEBAR_STATE_KEY) === '1'; } catch { /* ignore */ }
  setSidebarCollapsed(collapsed);

  els.gestureSidebarToggle.addEventListener('click', () => {
    setSidebarCollapsed(!els.gestureSidebar.classList.contains('collapsed'));
  });

  if (els.mlGestureSearchIcon) els.mlGestureSearchIcon.innerHTML = mlIcon('search');
  if (els.mlGestureSearchClear) {
    els.mlGestureSearchClear.innerHTML = mlIcon('close');
    els.mlGestureSearchClear.addEventListener('click', () => {
      els.mlGestureSearch.value = '';
      mlSearchQuery = '';
      els.mlGestureSearchClear.hidden = true;
      renderMlGestureCards();
      els.mlGestureSearch.focus();
    });
  }
  if (els.mlGestureSearch) {
    els.mlGestureSearch.addEventListener('input', () => {
      mlSearchQuery = els.mlGestureSearch.value.trim();
      setUiState('mlSearchQuery', els.mlGestureSearch.value);
      if (els.mlGestureSearchClear) els.mlGestureSearchClear.hidden = !els.mlGestureSearch.value;
      renderMlGestureCards();
    });
  }

  const tabIcons = { record: ['train', 'Train'], model: ['model', 'Model'], detect: ['detect', 'Detect'], playback: ['play', 'Playback'] };
  document.querySelectorAll('[data-ml-tab]').forEach((btn) => {
    const [icon, label] = tabIcons[btn.dataset.mlTab] || [];
    if (icon) btn.innerHTML = mlIcon(icon) + label;
    btn.addEventListener('click', () => switchMlTab(btn.dataset.mlTab));
  });

  if (els.mlCreateGestureBtn) { setBtnIcon(els.mlCreateGestureBtn, 'plus', 'Gesture'); els.mlCreateGestureBtn.addEventListener('click', createMlGesture); }
  if (els.mlNewKindBtn) {
    els.mlNewKindBtn.addEventListener('click', () => {
      mlNewKind = mlNewKind === 'action-reset' ? 'loop' : 'action-reset';
      setUiState('mlNewKind', mlNewKind);
      syncMlNewKindBtn();
    });
    syncMlNewKindBtn();
  }
  if (els.mlRecordStopBtn) setBtnIcon(els.mlRecordStopBtn, 'stop', 'Stop');
  syncPlaybackBtn();
  updatePlaybackFrameUI();
  if (els.mlNewGestureName) els.mlNewGestureName.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter') { ev.preventDefault(); createMlGesture(); }
  });
  if (els.mlRecordStopBtn) els.mlRecordStopBtn.addEventListener('click', stopMlRecord);
  if (els.mlWindowResetBtn) els.mlWindowResetBtn.addEventListener('click', () => { resetMlSegTrack(); updateMlWindowVisual(performance.now()); });
  if (els.mlWindowUndoBtn) els.mlWindowUndoBtn.addEventListener('click', async () => {
    const slug = mlRecording && mlRecording.slug;
    if (!slug) return;
    const g = mlGestures.find((x) => x.slug === slug);
    const reps = (g && g.reps) || [];
    if (!reps.length) return;
    const lastId = Math.max(...reps.map((r) => r.id));
    try {
      await mlApi('/api/ml/reps/delete', { method: 'POST', body: JSON.stringify({ slug, id: lastId }) });
      if (mlLastRep && mlLastRep.slug === slug && mlLastRep.id === lastId) mlLastRep = null;
      await loadMlGestures();
    } catch (err) { alert(err.message); }
  });
  if (els.mlRetrainBtn) els.mlRetrainBtn.addEventListener('click', retrainMl);
  if (els.mlValidateBtn) els.mlValidateBtn.addEventListener('click', retrainMl);

  if (els.mlLiveBanner) {
    const toggleFromBanner = () => setMlDetect(!mlDetectOn, mlThreshold);
    els.mlLiveBanner.addEventListener('click', toggleFromBanner);
    els.mlLiveBanner.addEventListener('keydown', (ev) => {
      if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); toggleFromBanner(); }
    });
  }
  if (els.mlThreshold) {
    els.mlThreshold.addEventListener('input', () => {
      mlThreshold = parseFloat(els.mlThreshold.value) || 0.9;
      mlThresholdDirty = true;
      setUiState('mlThreshold', mlThreshold);
      syncMlDetectUI();
    });
    // Always push to the backend on release (even when detection is off):
    // previously this was gated on mlDetectOn, so the poll reverted the
    // slider to the server's 82% default within a second.
    els.mlThreshold.addEventListener('change', () => { setMlDetect(mlDetectOn, mlThreshold); });
  }
  if (els.mlResetCountsBtn) els.mlResetCountsBtn.addEventListener('click', async () => {
    try { await mlApi('/api/ml/resetCounts', { method: 'POST', body: JSON.stringify({}) }); renderMlCounters({}); }
    catch (err) { alert(err.message); }
  });
  if (els.mlHistoryExpandBtn) els.mlHistoryExpandBtn.addEventListener('click', () => {
    mlHistoryExpanded = !mlHistoryExpanded;
    setUiState('mlHistoryExpanded', mlHistoryExpanded);
    renderMlDetectionHistory(mlDetectionRecords);
  });
  if (els.mlClearHistoryBtn) els.mlClearHistoryBtn.addEventListener('click', async () => {
    if (!confirm('Delete all detection history and reset the counters?')) return;
    try {
      await mlApi('/api/ml/detections/clear', { method: 'POST', body: JSON.stringify({}) });
      await mlApi('/api/ml/resetCounts', { method: 'POST', body: JSON.stringify({}) });
      renderMlCounters({});
      await loadMlDetections();
    }
    catch (err) { alert(err.message); }
  });

  if (els.mlActiveSetSelect) {
    els.mlActiveSetSelect.addEventListener('change', () => setMlActiveFolder(els.mlActiveSetSelect.value));
  }

  // Both the Detect-tab and Model-tab tube controls drive the same gate.
  for (const tgl of [els.mlTubeToggle, els.mlTubeToggleM]) {
    if (!tgl) continue;
    tgl.checked = mlTubeEnabled;
    tgl.addEventListener('change', () => setMlTube(tgl.checked, mlTubeTolerance));
  }
  for (const slider of [els.mlTubeTol, els.mlTubeTolM]) {
    if (!slider) continue;
    slider.value = String(mlTubeTolerance);
    slider.addEventListener('input', () => {
      mlTubeTolerance = clamp(parseFloat(slider.value) || 1.5, 0.5, 3);
      for (const o of [els.mlTubeTolOut, els.mlTubeTolOutM]) if (o) o.textContent = `${mlTubeTolerance.toFixed(1)}×`;
      for (const s2 of [els.mlTubeTol, els.mlTubeTolM]) if (s2 && s2 !== slider) s2.value = String(mlTubeTolerance);
    });
    slider.addEventListener('change', () => setMlTube(mlTubeEnabled, mlTubeTolerance));
  }
  syncMlTubeUI();
  mlApi('/api/ml/tube').then((b) => {
    if (b && b.tube) {
      // Persisted local choices win over the backend default after a restart
      // (same pattern as the detect threshold): capture, apply, re-push.
      const localEnabled = mlTubeEnabled, localTol = mlTubeTolerance;
      applyTubeSummary(b.tube);
      if (localEnabled !== mlTubeEnabled || Math.abs(localTol - mlTubeTolerance) > 1e-9) {
        setMlTube(localEnabled, localTol);
      }
    }
  }).catch(() => { /* backend predates tube route */ });

  // Tunnel tuning sliders (Model tab): input updates readouts live,
  // release persists for the active folder and refits its tubes.
  for (const key of ['mlTunnelWiden', 'mlTunnelSmooth', 'mlTunnelTurnW', 'mlTunnelProm', 'mlTunnelCalib']) {
    const slider = els[key];
    if (!slider) continue;
    slider.addEventListener('input', () => { mlTunnelParams = readMlTunnelSliders(); syncMlTunnelUI(); });
    slider.addEventListener('change', () => setMlTunnelParams(readMlTunnelSliders()));
  }
  if (els.mlTunnelReset) {
    els.mlTunnelReset.addEventListener('click', () => setMlTunnelParams({ ...ML_TUNNEL_DEFAULTS }));
  }
  syncMlTunnelUI();
  mlApi('/api/ml/tunnelParams').then((b) => {
    if (b && b.params) syncMlTunnelUI(b.params);
  }).catch(() => { /* backend predates tunnelParams route */ });
  mlApi('/api/ml/negatives').then((b) => {
    if (b && b.marks) { mlNegativeMarks = b.marks; mlNegativesSig = ''; renderMlNegatives(); }
  }).catch(() => { /* backend predates negatives route */ });

  if (els.mlAnalyticsClose) {
    setBtnIcon(els.mlAnalyticsClose, 'close', '');
    els.mlAnalyticsClose.addEventListener('click', closeMlAnalytics);
  }
  if (els.mlAnalyticsCompare) {
    els.mlAnalyticsCompare.addEventListener('change', () => loadAnalyticsCompare(els.mlAnalyticsCompare.value));
  }
  if (els.mlAnalyticsCanvas) {
    els.mlAnalyticsCanvas.addEventListener('pointerdown', (ev) => {
      const st = mlAnalyticsState;
      if (!st || !st.pairs.length) return;
      const rect = els.mlAnalyticsCanvas.getBoundingClientRect();
      const PAD = 10;
      const ratio = clamp((ev.clientX - rect.left) / rect.width, 0, 1);
      // Canvas backing store is 640 wide with PAD=10 on each side.
      const plotRatio = clamp(((ratio * els.mlAnalyticsCanvas.width) - PAD) / (els.mlAnalyticsCanvas.width - 2 * PAD), 0, 1);
      st.selectedIdx = Math.round(plotRatio * (ANALYTICS_N - 1));
      drawMlAnalytics();
      updateAnalyticsPoint();
    });
  }
  if (els.mlAnalyticsModal) {
    els.mlAnalyticsModal.addEventListener('click', (ev) => {
      if (ev.target === els.mlAnalyticsModal) closeMlAnalytics();
    });
    document.addEventListener('keydown', (ev) => {
      if (ev.key === 'Escape' && !els.mlAnalyticsModal.hidden) closeMlAnalytics();
    });
  }

  if (els.playbackPlayBtn) els.playbackPlayBtn.addEventListener('click', togglePlayback);
  if (els.playbackSpeed) els.playbackSpeed.addEventListener('change', () => setUiState('playbackSpeed', els.playbackSpeed.value));

  // Scrubbing directly on the signal graph: drag horizontally to seek,
  // mouse-wheel to step frames (Shift = ×10).
  if (els.playbackCanvas) {
    const canvas = els.playbackCanvas;
    let scrubbing = false;
    const frameAtX = (clientX) => {
      const rect = canvas.getBoundingClientRect();
      const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
      return Math.round(ratio * (playbackData.length - 1));
    };
    canvas.addEventListener('pointerdown', (ev) => {
      if (!playbackData || !playbackData.length) return;
      scrubbing = true;
      canvas.setPointerCapture(ev.pointerId);
      seekPlayback(frameAtX(ev.clientX));
    });
    canvas.addEventListener('pointermove', (ev) => {
      if (scrubbing) seekPlayback(frameAtX(ev.clientX));
    });
    const endScrub = () => { scrubbing = false; };
    canvas.addEventListener('pointerup', endScrub);
    canvas.addEventListener('pointercancel', endScrub);
    canvas.addEventListener('wheel', (ev) => {
      if (!playbackData || !playbackData.length) return;
      ev.preventDefault();
      const step = (ev.shiftKey ? 10 : 1) * (ev.deltaY > 0 ? 1 : -1);
      seekPlayback(Math.round(playbackIdx) + step);
    }, { passive: false });
  }

  syncMlDetectUI();
  renderMlCounters({});
  loadMlDetections();
  renderMlTop3([]);
  loadMlGestures();
  // Initial detect state (armed? threshold?) without forcing a toggle.
  mlApi('/api/ml/detectsnapshot').then((b) => {
    mlDetectOn = Boolean(b.enabled);
    if (Number.isFinite(Number(b.threshold))) {
      mlThreshold = Number(b.threshold);
      if (els.mlThreshold) els.mlThreshold.value = String(mlThreshold);
    }
    // Persisted threshold wins over the server default after a restart, and
    // a previously-armed detection session is re-armed automatically.
    // Defaults-v2 one-time reset: ignore pre-v2 persisted threshold/tube
    // so the new defaults (0.9 / tube off) take effect exactly once.
    if (!persistedUiState.defaultsV2) {
      mlThreshold = 0.9;
      mlTubeEnabled = false;
      setUiState('defaultsV2', true);
      setUiState('mlThreshold', mlThreshold);
      setUiState('mlTubeEnabled', mlTubeEnabled);
      if (els.mlThreshold) els.mlThreshold.value = String(mlThreshold);
    } else if (Number.isFinite(Number(persistedUiState.mlThreshold))) {
      mlThreshold = clamp(Number(persistedUiState.mlThreshold), 0.3, 1);
      if (els.mlThreshold) els.mlThreshold.value = String(mlThreshold);
    }
    syncMlDetectUI();
    if (persistedUiState.detectOn === true && !mlDetectOn) {
      setMlDetect(true, mlThreshold);
    } else if (mlThresholdDirty) {
      // Persisted threshold differs from backend default: push it (even off)
      // so the status poll stops reverting the slider to 82%.
      setMlDetect(mlDetectOn, mlThreshold);
    }
    if (b.counts) renderMlCounters(b.counts);
    syncCenterSessionWithDetect();
  }).catch(() => { /* backend may predate ML routes */ });
}

// ---------------------------------------------------------------------------
// Real world-frame 6DOF pose rendering (`sample.spatial`)
// ---------------------------------------------------------------------------
//
// If a producer supplies either `spatial.position` or `spatial.orientation`,
// render actual pose instead of acceleration-driven preview. `position` is
// metres in `spatial.frame` (world frame); `orientation` is a unit quaternion
// sensor->world; `velocity` is m/s. Built-in BLE accel-only source does not
// emit it. Synthetic backend `six_dof` scenario emits it to demonstrate.
// Acceleration-mode vector: prefer backend world-frame linear acceleration
// (gravity removed, calibration-corrected, smoothed — ~0 at rest, so the ring
// sits at the origin). Fallback without it: raw accel minus gravity vector
// (sensor frame, uncalibrated), which is also ~0 at rest unlike raw accelMs2
// (specific force, ~9.8 m/s² at rest).
function updateRenderedAcceleration(sample) {
  if (sample.linearAccelMs2) {
    const a = sample.linearAccelMs2;
    renderedAccelerationMs2.set(finiteNumber(a.x), finiteNumber(a.y), finiteNumber(a.z));
    return;
  }
  const src = sample.accelMs2 || (sample.accelG
    ? { x: finiteNumber(sample.accelG.x) * 9.80665, y: finiteNumber(sample.accelG.y) * 9.80665, z: finiteNumber(sample.accelG.z) * 9.80665 }
    : { x: 0, y: 0, z: 0 });
  const g = sample.gravity;
  renderedAccelerationMs2.set(
    finiteNumber(src.x) - (g ? finiteNumber(g.x) * 9.80665 : 0),
    finiteNumber(src.y) - (g ? finiteNumber(g.y) * 9.80665 : 0),
    finiteNumber(src.z) - (g ? finiteNumber(g.z) * 9.80665 : 0),
  );
}

function renderedScenePositionForGridMode() {
  if (gridMode === 'velocity') {
    return ringVelocity.clone().multiplyScalar(RENDERED_TRANSLATION_SCALE * 0.15);
  }
  if (gridMode === 'acceleration') {
    return renderedAccelerationMs2.clone().multiplyScalar(RENDERED_TRANSLATION_SCALE * 0.015);
  }
  return renderedDisplacementPosition.clone();
}

function applyRenderedRingOutput() {
  // Ring position itself is set from smoothedRenderedPosition in render();
  // after a sample this just re-applies the latest smoothed value.
  if (ring) ring.position.copy(smoothedRenderedPosition);
}

function pushRenderedModePoint() { pushTrailPoint(smoothedRenderedPosition.clone()); }

function renderSpatial(sample) {
  const spatial = sample.spatial;
  if (!spatial) return false;

  // Acceleration mode plots linear (gravity-removed) acceleration — see
  // updateRenderedAcceleration. Raw accelMs2 would park the ring ~6.6 units
  // from origin at rest due to gravity specific force.
  updateRenderedAcceleration(sample);

  const hasPosition = translationIntegrationEnabled && !!spatial.position;
  const hasOrientation = !!spatial.orientation;
  const hasVelocity = translationIntegrationEnabled && !!spatial.velocity;
  if (!hasPosition && !hasOrientation) return false;

  if (!translationIntegrationEnabled) {
    // Orientation-only mode: no acceleration integration + no XYZ rendering.
    ringPosition.set(0, 0, 0);
    ringVelocity.set(0, 0, 0);
    renderedDisplacementPosition.set(0, 0, 0);
  }

  if (hasPosition) {
    const p = spatial.position;
    ringPosition.set(finiteNumber(p.x), finiteNumber(p.y), finiteNumber(p.z));
    // Raw readouts are world-frame metres; rendered scene shares ring view scale.
    renderedDisplacementPosition.copy(ringPosition).multiplyScalar(RENDERED_TRANSLATION_SCALE);
    // Keep preview state synchronised for when acceleration rendering resumes.
    if (!hasVelocity) ringVelocity.set(0, 0, 0);
  }

  applyRenderedRingOutput();

  if (hasOrientation) {
    const q = spatial.orientation;
    const quaternion = new THREE.Quaternion(
      finiteNumber(q.x),
      finiteNumber(q.y),
      finiteNumber(q.z),
      finiteNumber(q.w, 1)
    );
    if (quaternion.lengthSq() > 1e-12) {
      quaternion.normalize();
      desiredOrientation.copy(quaternion); // render() slerps ring toward this (damped)
    }
  }

  if (hasVelocity) {
    const v = spatial.velocity;
    const velocity = new THREE.Vector3(finiteNumber(v.x), finiteNumber(v.y), finiteNumber(v.z));
    const speed = velocity.length();
    poseSpeedDisplay = num(speed) + ' m/s';
    ringVelocity.copy(velocity); // actual world-frame velocity when supplied
  } else {
    poseSpeedDisplay = null;
  }

  const frame = spatial.frame || 'world';
  const calibrationRemainingS = poseCalibrationRemainingS();
  if (!translationIntegrationEnabled) {
    poseSource = 'tilts · orientation only · 3DOF';
  } else if (calibrationRemainingS > 0) {
    poseSource = `calibrating · keep still · ${calibrationRemainingS}s`;
  } else if (sample.source === 'sample') {
    poseSource = `synthetic · ${sample.scenario || 'scenario'} · ${frame}`;
  } else {
    poseSource = `spatial · ${frame}`;
  }
  if (!paused) pushRenderedModePoint();
  return true;
}

// ---------------------------------------------------------------------------
// Six-DOF readout: translation XYZ + roll/pitch/yaw (+ total tilt + speed)
// ---------------------------------------------------------------------------

function updatePoseReadout() {
  if (!ring) return;
  const euler = new THREE.Euler().setFromQuaternion(ring.quaternion, 'XYZ');
  const roll = THREE.MathUtils.radToDeg(euler.x);
  const pitch = THREE.MathUtils.radToDeg(euler.y);
  const yaw = THREE.MathUtils.radToDeg(euler.z);
  const bodyZ = new THREE.Vector3(0, 0, 1).applyQuaternion(ring.quaternion);
  const tilt = THREE.MathUtils.radToDeg(bodyZ.angleTo(Z_AXIS));

  if (els.dofRoll) els.dofRoll.textContent = num(roll, 1) + '°';
  if (els.dofPitch) els.dofPitch.textContent = num(pitch, 1) + '°';
  if (els.dofYaw) els.dofYaw.textContent = num(yaw, 1) + '°';
  if (els.dofTilt) els.dofTilt.textContent = num(tilt, 1) + '°';
  if (els.dofX) els.dofX.textContent = num(ringPosition.x) + ' m';
  if (els.dofY) els.dofY.textContent = num(ringPosition.y) + ' m';
  if (els.dofZ) els.dofZ.textContent = num(ringPosition.z) + ' m';
  if (els.dofSpeed) {
    els.dofSpeed.textContent = poseSpeedDisplay || (num(ringVelocity.length()) + ' (preview)');
  }
  if (els.poseSource) els.poseSource.textContent = poseSource;
}

function handleAccel(sample) {
  sampleCount++;
  if (sample && sample.sensorTimeSet && Number.isFinite(Number(sample.sensorTimeMs))) {
    lastSensorSampleTms = Number(sample.sensorTimeMs);
  }
  trackMlSegment(sample); // training window visual (independent of view pause/playback)

  // Playback owns ring pose while active; live samples still update readouts.
  if (playbackActive || playbackHold) { updateReadout(sample, ...accelRaw(sample)); return; }

  if (paused) { updateReadout(sample, ...accelRaw(sample)); return; }

  // Prefer world-frame positional rendering when available; today always
  // falls through to acceleration.
  if (renderSpatial(sample)) {
    updateReadout(sample, ...accelRaw(sample));
    return;
  }
  renderAcceleration(sample);
}

function accelRaw(sample) {
  const a = sample.accelG || {};
  return [new THREE.Vector3(Number(a.x) || 0, Number(a.y) || 0, Number(a.z) || 0)];
}

// ---------------------------------------------------------------------------
// Scenario selection (sample source)
// ---------------------------------------------------------------------------

function populateScenarios(scenarios, current) {
  lastScenarioInfo = scenarios || [];
  els.scenarioCard.hidden = lastScenarioInfo.length === 0;
  els.scenarioSelect.innerHTML = '';
  for (const sc of lastScenarioInfo) {
    const opt = document.createElement('option');
    opt.value = sc.name;
    opt.textContent = sc.title || sc.name;
    if (sc.name === current) opt.selected = true;
    els.scenarioSelect.appendChild(opt);
  }
  updateScenarioDescription(current || (lastScenarioInfo[0] && lastScenarioInfo[0].name));
}

function updateScenarioDescription(name) {
  const sc = lastScenarioInfo.find((s) => s.name === name);
  els.scenarioDesc.textContent = sc ? sc.description || '' : '';
  // The "tour" meta-scenario cycles through sub-scenarios; hint which.
  els.scenarioTourTag.textContent = name === 'tour' ? 'cycling through all movements…' : '';
}

function updateScenarioPlaybackUI() {
  if (els.scenarioPauseBtn) {
    els.scenarioPauseBtn.textContent = scenarioPaused ? 'Resume scenario' : 'Pause scenario';
    els.scenarioPauseBtn.classList.toggle('active', scenarioPaused);
  }
  if (els.scenarioPlaybackStatus) {
    els.scenarioPlaybackStatus.textContent = scenarioPaused
      ? 'Scenario paused; resume keeps position; restart returns to start. Scenarios loop.'
      : 'Scenario playing; loops. Pause holds current phase.';
  }
}

// ---------------------------------------------------------------------------
// WebSocket
// ---------------------------------------------------------------------------

let ws = null;
let reconnectDelayMs = 500;

function setConnState(state, label) {
  els.connDot.className = 'dot ' + state;
  els.connStatus.textContent = label;
}

// MCU error row only appears when the error actually came via BT;
// synthetic-sample / status-fetch failures hide it.
function setBleError(text) {
  const hasError = Boolean(text && text !== '—');
  if (els.srcBleError) {
    els.srcBleError.hidden = !hasError;
    els.srcBleError.textContent = hasError ? text : '—';
  }
  if (els.srcBleErrorLabel) els.srcBleErrorLabel.hidden = !hasError;
}

// Calibration timer + results from /api/status `calibration`: live countdown
// while active, then learned per-axis offsets (m/s² removed from future
// accel) + samples + the damped-movement thresholds in effect.
function updateZuptRampOutput(perSec) {
  if (els.zuptRampOut) els.zuptRampOut.textContent = perSec === 0 ? 'instant' : `${perSec.toFixed(1)}/s`;
}

// Explicit yaw capture state from /api/status (armed by Calibrate):
// idle | capturing | done | failed (+ delta in degrees when done).
let yawCaptureUi = { state: '', deltaDeg: null };

function renderCalYawLine() {
  const el = els.calYawState;
  if (!el) return;
  const s = yawCaptureUi.state;
  if (s === 'capturing') {
    el.textContent = 'Yaw: capturing — hold still ~0.5s';
  } else if (s === 'done') {
    const d = Number(yawCaptureUi.deltaDeg);
    const sign = Number.isFinite(d) ? ` (${d >= 0 ? '+' : ''}${d.toFixed(1)}°)` : '';
    el.textContent = `Yaw: captured${sign}`;
  } else if (s === 'failed') {
    el.textContent = 'Yaw: capture failed — moved before hold; Calibrate again';
  } else {
    el.textContent = 'Yaw: —';
  }
}

function updateCalibrationUI(cal) {
  const panel = els.calibrationPanel;
  if (!panel) return;
  renderCalYawLine();
  if (!cal || (!cal.active && !cal.offsetSet && yawCaptureUi.state !== 'capturing')) { panel.hidden = true; return; }

  panel.hidden = false;
  calibrationDurationMs = Number(cal.durationMs) || calibrationDurationMs;

  if (cal.active) {
    poseCalibrationUntil = performance.now() + Math.max(0, Number(cal.remainingMs) || 0);
    if (els.calibrationState) els.calibrationState.textContent = 'Calibrating — keep BMI270 still';
  } else {
    poseCalibrationUntil = 0;
    if (els.calibrationState) els.calibrationState.textContent = 'Calibration complete — offsets applied';
    if (els.calibrationTimer) els.calibrationTimer.textContent = '0.0s';
    if (els.calibrationBarFill) els.calibrationBarFill.style.width = '100%';
  }

  const results = els.calibrationResults;
  if (results) {
    const showResults = Boolean(cal.offset && (cal.offsetSet || cal.active));
    results.hidden = !showResults;
    if (showResults) {
      if (els.calOffsetX) els.calOffsetX.textContent = num(cal.offset.x, 3) + ' m/s²';
      if (els.calOffsetY) els.calOffsetY.textContent = num(cal.offset.y, 3) + ' m/s²';
      if (els.calOffsetZ) els.calOffsetZ.textContent = num(cal.offset.z, 3) + ' m/s²';
      if (els.calSamples) els.calSamples.textContent = `${cal.samples ?? 0} (${cal.restSamples ?? 0} rest)`;
      if (els.calMeasuredG) {
        const measuredG = Number(cal.measuredG);
        const measuredMs2 = Number(cal.measuredMs2);
        els.calMeasuredG.textContent = measuredG > 0
          ? `${measuredG.toFixed(3)} g · ${measuredMs2.toFixed(2)} m/s²`
          : '—';
      }
    }
  }

  if (els.zuptRamp && document.activeElement !== els.zuptRamp && Number.isFinite(Number(cal.zuptRampPerS))) {
    els.zuptRamp.value = String(cal.zuptRampPerS);
    updateZuptRampOutput(Number(cal.zuptRampPerS));
  }

  if (els.calThresholds) {
    let text =
      `Remove XYZ offset above · rest ≤${num(cal.restLinearMs2, 2)} m/s² · ` +
      `accel deadband ${num(cal.accelNoiseFloorMs2, 2)} · vel deadband ${num(cal.velocityNoiseFloorMps, 2)} m/s · ` +
      `damping ${num(cal.velocityDampingPerS, 1)}/s · smoothing ${num(cal.accelSmoothingPerS, 0)}/s`;
    if (cal.steadyBandSet && cal.steadyBand) {
      const b = cal.steadyBand;
      text += ` · steady ±(${num(b.x, 2)}, ${num(b.y, 2)}, ${num(b.z, 2)}) m/s² — movement only beyond`;
    }
    els.calThresholds.textContent = text;
  }
}

function setBLEConnState(state, label) {
  if (els.bleDot) els.bleDot.className = 'dot ' + state;
  if (els.bleStatus) els.bleStatus.textContent = label;
}

let bleReconnectInFlight = false;

async function requestInstantBleReconnect() {
  if (bleReconnectInFlight) return;
  bleReconnectInFlight = true;
  const button = els.bleReconnectBtn;
  const previousLabel = button?.textContent;
  if (button) { button.disabled = true; button.textContent = 'Connecting…'; }

  try {
    const result = await fetch('/api/ble/reconnect', { method: 'POST' }).then(r => r.json());
    if (els.bleStatus) {
      els.bleStatus.textContent = result.supported
        ? 'MCU BLE · reconnect requested — scanning now'
        : 'MCU BLE · instant connect unsupported';
    }
  } catch (err) {
    if (els.bleStatus) els.bleStatus.textContent = 'MCU BLE · reconnect request failed';
  } finally {
    if (button) { button.disabled = false; button.textContent = previousLabel || 'Connect now'; }
    bleReconnectInFlight = false;
    updateSourceStatus();
  }
}

function formatAgeMs(ageMs) {
  if (!Number.isFinite(ageMs) || ageMs < 0) return 'none';
  if (ageMs < 1000) return `${Math.round(ageMs)} ms ago`;
  return `${(ageMs / 1000).toFixed(1)} s ago`;
}

let mlModelSig = '';

function syncMlStatus(ml) {
  if (!ml) return;
  const prevDone = mlRecording ? mlRecording.done : -1;
  if (ml.recording) {
    mlRecording = { slug: ml.recSlug || '', done: ml.recDone || 0, target: ml.recTarget || 0 };
    // Rep counts move via poll too, not only WS ml_rep (belt and braces).
    if (prevDone >= 0 && mlRecording.done > prevDone) loadMlGestures();
  } else if (mlRecording) {
    mlRecording = null;
    loadMlGestures();
  }
  renderMlRecordBanner();
  const prevMlDetectOn = mlDetectOn;
  mlDetectOn = Boolean(ml.detect);
  if (!mlThresholdDirty && Number.isFinite(Number(ml.threshold))) {
    mlThreshold = Number(ml.threshold);
    if (els.mlThreshold && document.activeElement !== els.mlThreshold) els.mlThreshold.value = String(mlThreshold);
  }
  syncMlDetectUI();
  if (prevMlDetectOn !== mlDetectOn) syncCenterSessionWithDetect();
  if (typeof ml.yawCaptureState === 'string') {
    const nextDelta = ml.yawCaptureDeltaDeg == null ? null : Number(ml.yawCaptureDeltaDeg);
    if (yawCaptureUi.state !== ml.yawCaptureState || yawCaptureUi.deltaDeg !== nextDelta) {
      yawCaptureUi = { state: ml.yawCaptureState, deltaDeg: nextDelta };
      renderCalYawLine();
    }
  }
  if (ml.tube && document.activeElement !== els.mlTubeTol && document.activeElement !== els.mlTubeTolM) applyTubeSummary(ml.tube);
  if (ml.tunnelParams && !(els.mlTunnelWiden && document.activeElement === els.mlTunnelWiden) && !(els.mlTunnelSmooth && document.activeElement === els.mlTunnelSmooth) && !(els.mlTunnelTurnW && document.activeElement === els.mlTunnelTurnW) && !(els.mlTunnelProm && document.activeElement === els.mlTunnelProm) && !(els.mlTunnelCalib && document.activeElement === els.mlTunnelCalib)) syncMlTunnelUI(ml.tunnelParams);
  if (Array.isArray(ml.folders)) mlFolders = ml.folders;
  if (typeof ml.allMode === 'string') mlAllMode = ml.allMode;
  if (typeof ml.allDropResets === 'boolean') mlAllDropResets = ml.allDropResets;
  if (ml.negativeMarks) mlNegativeMarks = ml.negativeMarks;
  renderMlNegatives();
  renderMlFolderModes();
  if (typeof ml.activeFolder === 'string' && ml.activeFolder !== mlActiveFolder) {
    mlActiveFolder = ml.activeFolder;
    renderMlFolderBar();
    renderMlGestureCards();
  }
  const model = ml.model;
  if (model && Array.isArray(model.class)) {
    const sig = JSON.stringify([model.class, model.accuracy, model.accTrain, model.silhouette]);
    if (sig !== mlModelSig) {
      mlModelSig = sig;
      applyMlModelReport(model);
    }
  }
}

async function updateSourceStatus() {
  try {
    const s = await fetch('/api/status', { cache: 'no-store' }).then(r => r.json());
    syncMlStatus(s.ml);

    if (s.source === 'sample' || s.source === 'synthetic' || s.source === 'demo') {
      setBLEConnState('connected', 'MCU sample · synthetic');
      if (els.bleReconnectBtn) els.bleReconnectBtn.hidden = true;
      if (els.srcBleState) els.srcBleState.textContent = 'synthetic MCU';
      if (els.srcLastSample) els.srcLastSample.textContent = '—';
      setBleError(''); // synthetic mode: no BT error to show
      setMlBleConnected(true, ''); // synthetic samples can always train
      updateCalibrationUI(s.calibration);
      if (els.srcBmi270State) els.srcBmi270State.textContent = 'synthetic sample';
      if (els.srcBmi270Error) els.srcBmi270Error.textContent = '—';
      return;
    }

    const ble = s.ble || {};
    const mcu = s.mcu || ble;
    const bmi = s.bmi270 || {};

    const mcuConnected = Boolean(mcu.connected ?? s.mcuConnected);
    const sessionActive = Boolean(mcu.sessionActive ?? ble.sessionActive);
    const scanning = Boolean(mcu.scanning ?? ble.scanning);
    const receivingSamples = Boolean(mcu.receivingSamples ?? ble.receivingSamples);
    const mcuName = mcu.name || 'BMI270-6DOF';
    const lastSampleAge = Number(mcu.lastSampleAgeMs ?? ble.lastSampleAgeMs ?? ble.lastSampleAge ?? -1);
    const mcuRetryInS = Math.max(0, Math.ceil((mcu.retryInMs || ble.retryInMs || 0) / 1000));
    const retryEveryS = Math.max(1, Math.ceil((ble.reconnectIntervalMs || 30000) / 1000));
    const retryText = mcuRetryInS > 0 ? `retry in ${mcuRetryInS}s` : `retry every ${retryEveryS}s`;
    const mcuLastError = mcu.lastError || ble.lastError || s.sourceError || '';

    let mcuState = 'disconnected';
    if (mcuConnected && sessionActive && receivingSamples) { mcuState = 'receiving'; }
    else if (mcuConnected && sessionActive) { mcuState = 'connected_no_samples'; }
    else if (mcuConnected) { mcuState = 'connected'; }
    else if (scanning) { mcuState = 'scanning'; }

    if (els.srcBleState) els.srcBleState.textContent = mcuState.replaceAll('_', ' ');
    if (els.srcLastSample) els.srcLastSample.textContent = formatAgeMs(lastSampleAge);
    setBleError(mcuLastError); // shown only when BT reported an error
    // Header status is set below once BMI270 readiness is folded in.

    const hasFirmwareStatus = Boolean(bmi.receivedUnixMs || bmi.bmi270State || bmi.bmi270Ready || bmi.bmi270Connected || bmi.bmi270Initialized);
    // No firmware mcu_status yet but six-dof samples flowing => BMI270 must be
    // ready (samples can't flow without it); don't surface a "status pending" state.
    const bmiReady = Boolean(bmi.bmi270Ready ?? bmi.ready ?? s.bmi270Connected) || (!hasFirmwareStatus && receivingSamples);
    const bmiInitialized = Boolean(bmi.bmi270Initialized ?? bmi.initialized ?? s.i2cConnected);
    const bmiConnected = Boolean(bmi.bmi270Connected ?? bmiReady ?? s.bmi270Connected);
    const bmiStateRaw = bmi.bmi270State || (bmiReady ? 'ready' : bmiInitialized ? 'i2c_detected_config_failed' : mcuConnected ? 'i2c_not_connected' : 'mcu_offline');
    const bmiErrorName = bmi.bmi270ErrorName || '';
    const bmiErrorCode = Number(bmi.bmi270ErrorCode ?? 0);
    const i2cAddress = Number(bmi.i2cAddress ?? bmi.bmi270Address ?? 0x68);
    const i2cSda = Number(bmi.i2cSdaGpio ?? 21);
    const i2cScl = Number(bmi.i2cSclGpio ?? 23);
    const addressHex = `0x${i2cAddress.toString(16)}`;

    let bmiState = 'mcu_offline';
    if (!mcuConnected) { bmiState = 'mcu_offline'; }
    else if (bmiReady && receivingSamples) { bmiState = 'ready_streaming'; }
    else if (bmiReady) { bmiState = 'ready_no_samples'; }
    else if (bmiInitialized) { bmiState = 'i2c_detected_config_failed'; }
    else { bmiState = 'i2c_not_connected'; }

    // Single merged header status: green only when BMI270 I2C is ready +
    // streaming; yellow (connecting) for incomplete MCU/I2C states; red offline.
    let headDot, headLabel;
    if (!mcuConnected) { headDot = 'disconnected'; headLabel = scanning ? `MCU BLE · ${mcuName} scanning · ${retryText}` : `MCU BLE · ${mcuName} disconnected · ${retryText}`; }
    else if (bmiReady && receivingSamples) { headDot = 'connected'; headLabel = `MCU BLE · ${mcuName} connected · BMI270 I2C ready + streaming`; }
    else if (bmiReady) { headDot = 'connecting'; headLabel = `MCU BLE · ${mcuName} connected · BMI270 I2C ready · no samples`; }
    else if (bmiInitialized) { headDot = 'connecting'; headLabel = `MCU BLE · ${mcuName} connected · BMI270 I2C config failed`; }
    else if (sessionActive) { headDot = 'connecting'; headLabel = `MCU BLE · ${mcuName} connected · BMI270 I2C not connected`; }
    else { headDot = 'connecting'; headLabel = `MCU BLE · ${mcuName} connected · GATT setup`; }
    setBLEConnState(headDot, headLabel);
    if (els.bleReconnectBtn) els.bleReconnectBtn.hidden = mcuConnected;
    setMlBleConnected(mcuConnected && bmiReady,
      !mcuConnected ? `MCU BLE disconnected${mcuLastError ? ` — ${mcuLastError}` : ''} · ${retryText}` : 'BMI270 I2C not ready — check wiring/power (SDA GPIO21 · SCL GPIO23, 3V3, shared GND)');

    updateCalibrationUI(s.calibration);
    if (els.srcBmi270State) els.srcBmi270State.textContent = `${bmiState.replaceAll('_',' ')} · ${addressHex} · SDA${i2cSda}/SCL${i2cScl}`;
    if (els.srcBmi270Error) els.srcBmi270Error.textContent = bmiErrorName || bmiErrorCode ? `${bmiErrorName || 'error'}${bmiErrorCode ? ' (' + bmiErrorCode + ')' : ''}` : (bmiStateRaw || '—');
  } catch (err) {
    setBLEConnState('disconnected', 'MCU BLE disconnected · backend server check');
    if (els.bleReconnectBtn) els.bleReconnectBtn.hidden = false;
    if (els.srcBleState) els.srcBleState.textContent = 'unavailable';
    if (els.srcLastSample) els.srcLastSample.textContent = '—';
    setBleError(''); // status-fetch failure is not a BT error
    setMlBleConnected(false, 'MCU BLE disconnected — backend status unavailable');
    updateCalibrationUI(undefined);
    if (els.srcBmi270State) els.srcBmi270State.textContent = 'unavailable';
    if (els.srcBmi270Error) els.srcBmi270Error.textContent = 'Could not read /api/status';
  }
}

function wsURL() {
  const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
  return scheme + '://' + location.host + '/ws';
}

function send(obj) {
  if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(obj));
}

function connect() {
  setConnState('connecting', 'backend · connecting…');
  ws = new WebSocket(wsURL());

  ws.onopen = () => {
    setConnState('connected', 'backend connected');
    reconnectDelayMs = 500;
    updateSourceStatus();
  };

  ws.onmessage = (ev) => {
    let msg;
    try { msg = JSON.parse(ev.data); } catch { return; }
    switch (msg.type) {
      case 'hello':
        currentScenario = msg.scenario || '';
        scenarioPaused = !!msg.scenarioPaused;
        spatialSupported = !!msg.spatialSupported;
        if (msg.scenarios) populateScenarios(msg.scenarios, currentScenario);
        updateScenarioPlaybackUI();
        break;
      case 'accel':
        handleAccel(msg);
        break;
      case 'status':
        // show transient status in footer
        if (msg.message) {
          els.scenarioIndicator.textContent = msg.message + (msg.scenario ? ' (' + msg.scenario + ')' : '');
        }
        if (msg.message === 'scenario paused') scenarioPaused = true;
        if (msg.message === 'scenario resumed') scenarioPaused = false;
        if (msg.message === 'scenario restarted') { resetTrail(); resetRingMotion(); }
        updateScenarioPlaybackUI();
        if (msg.level === 'error') console.error('[server]', msg.message);
        else console.log('[server]', msg.message);
        break;
      case 'scenarios':
        if (msg.scenarios) populateScenarios(msg.scenarios, msg.current);
        break;
      case 'ml_rec':
        onMlRec(msg);
        break;
      case 'ml_rep':
        onMlRep(msg);
        break;
      case 'ml_model':
        onMlModel(msg);
        break;
      case 'ml_detection':
        onMlDetection(msg.event);
        break;
      case 'ml_detect':
        onMlDetectSnapshot(msg.snap);
        break;
      case 'ml_live':
        onMlLive(msg);
        break;
      case 'ml_segment':
        onCenterScoringSegment(msg);
        break;
      case 'ml_reset':
        onMlReset(msg);
        break;
      case 'ml_tube_reject':
        onMlTubeReject(msg);
        break;
      case 'pong':
      default:
        break;
    }
  };

  ws.onclose = () => {
    setConnState('disconnected', 'backend disconnected · retrying…');
    setTimeout(connect, reconnectDelayMs);
    reconnectDelayMs = Math.min(reconnectDelayMs * 1.5, 5000);
  };

  ws.onerror = () => { /* onclose follows */ };
}

// ---------------------------------------------------------------------------
// Controls
// ---------------------------------------------------------------------------

function bindControls() {
  if (els.bleReconnectBtn) {
    els.bleReconnectBtn.addEventListener('click', requestInstantBleReconnect);
  }

  if (els.integrationToggle) {
    els.integrationToggle.addEventListener('change', () => { setTranslationIntegration(els.integrationToggle.checked); setUiState('integration', els.integrationToggle.checked); });
  }

  if (els.zuptRamp) {
    els.zuptRamp.addEventListener('input', () => updateZuptRampOutput(parseFloat(els.zuptRamp.value) || 0));
    els.zuptRamp.addEventListener('change', async () => {
      const perSec = parseFloat(els.zuptRamp.value) || 0;
      setUiState('zuptRampPerS', perSec);
      try {
        await fetch('/api/pose/zupt-ramp', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ perSec }),
        });
      } catch (err) { /* status poll resyncs slider from backend */ }
      updateSourceStatus();
    });
  }

  els.vectorScale.addEventListener('input', () => {
    vectorScale = parseFloat(els.vectorScale.value);
    els.vectorScaleOut.textContent = vectorScale.toFixed(1);
    setUiState('vectorScale', vectorScale);
  });
  els.trailLength.addEventListener('input', () => {
    maxTrail = parseInt(els.trailLength.value, 10);
    els.trailLengthOut.textContent = String(maxTrail);
    ghostTtlMs = ghostTtlForTrailLength(maxTrail); // trail length drives afterimage lifetime
    setUiState('trailLength', maxTrail);
    while (trail.length > maxTrail) trail.shift();
    updateTrailGeometry();
  });
  if (els.gridClarity) els.gridClarity.addEventListener('input', () => { setGridClarity(els.gridClarity.value); setUiState('gridClarity', parseFloat(els.gridClarity.value)); });
  if (els.gridPlaneXY) els.gridPlaneXY.addEventListener('change', () => { gridPlaneVisible.xy = els.gridPlaneXY.checked; setUiState('gridPlaneXY', els.gridPlaneXY.checked); });
  if (els.gridPlaneXZ) els.gridPlaneXZ.addEventListener('change', () => { gridPlaneVisible.xz = els.gridPlaneXZ.checked; setUiState('gridPlaneXZ', els.gridPlaneXZ.checked); });
  if (els.gridPlaneYZ) els.gridPlaneYZ.addEventListener('change', () => { gridPlaneVisible.yz = els.gridPlaneYZ.checked; setUiState('gridPlaneYZ', els.gridPlaneYZ.checked); });
  document.querySelectorAll('[data-grid-mode]').forEach((btn) => {
    btn.addEventListener('click', () => setGridMode(btn.dataset.gridMode));
  });
  els.smoothing.addEventListener('input', () => {
    smoothing = parseFloat(els.smoothing.value);
    els.smoothingOut.textContent = smoothing.toFixed(2);
    setUiState('smoothing', smoothing);
  });
  els.pauseBtn.addEventListener('click', () => {
    paused = !paused;
    els.pauseBtn.textContent = paused ? 'Resume view' : 'Pause view';
    els.pauseBtn.classList.toggle('active', paused);
  });
  els.resetTrailBtn.addEventListener('click', resetTrail);
  if (els.resetOriginBtn) els.resetOriginBtn.addEventListener('click', resetOrigin);

  // Camera presets live on the 3D compass (bottom-right): click an axis
  // arrow to cycle +axis -> -axis -> Auto. Presets apply once; manual
  // orbit/zoom stay free afterwards. Cycling a compass axis to Auto returns home.
  for (const axis of ['x', 'y', 'z']) {
    const group = document.getElementById(`axisCompass${axis.toUpperCase()}`);
    if (group) group.addEventListener('click', () => onCompassAxisClick(axis));
  }
  updateCompassSelection();
  els.scenarioSelect.addEventListener('change', () => {
    send({ type: 'setScenario', scenario: els.scenarioSelect.value });
    resetTrail();
    resetRingMotion();
  });

  if (els.scenarioPauseBtn) {
    els.scenarioPauseBtn.addEventListener('click', () => {
      scenarioPaused = !scenarioPaused;
      send({ type: 'setScenarioPaused', paused: scenarioPaused });
      updateScenarioPlaybackUI();
    });
  }
  if (els.scenarioRestartBtn) {
    els.scenarioRestartBtn.addEventListener('click', () => {
      send({ type: 'restartScenario' });
      resetTrail();
      resetRingMotion();
    });
  }
  updateScenarioPlaybackUI();
}

// ---------------------------------------------------------------------------
// Boot
// ---------------------------------------------------------------------------

// Apply persisted UI configuration (localStorage) captured at load. Slider
// restores dispatch 'input' to reuse existing handlers (which also re-save
// the same values harmlessly). Detect on/off is restored separately in the
// detectsnapshot handler, since the server resets it on restart.
function applyPersistedUiState() {
  const s = persistedUiState;
  const fireInput = (el) => { if (el) el.dispatchEvent(new Event('input')); };
  if (s.vectorScale !== undefined && els.vectorScale) { els.vectorScale.value = String(s.vectorScale); fireInput(els.vectorScale); }
  if (s.trailLength !== undefined && els.trailLength) { els.trailLength.value = String(s.trailLength); fireInput(els.trailLength); }
  if (s.gridClarity !== undefined && els.gridClarity) { els.gridClarity.value = String(s.gridClarity); fireInput(els.gridClarity); }
  if (s.smoothing !== undefined && els.smoothing) { els.smoothing.value = String(s.smoothing); fireInput(els.smoothing); }
  for (const [key, elKey] of [['gridPlaneXY', 'gridPlaneXY'], ['gridPlaneXZ', 'gridPlaneXZ'], ['gridPlaneYZ', 'gridPlaneYZ']]) {
    if (typeof s[key] === 'boolean' && els[elKey]) {
      els[elKey].checked = s[key];
      gridPlaneVisible[key.replace('gridPlane', '').toLowerCase()] = s[key];
    }
  }
  if (typeof s.gridMode === 'string') setGridMode(s.gridMode);
  if (typeof s.integration === 'boolean' && els.integrationToggle) {
    els.integrationToggle.checked = s.integration;
    setTranslationIntegration(s.integration);
  }
  if (Number.isFinite(Number(s.zuptRampPerS)) && els.zuptRamp) {
    const perSec = Number(s.zuptRampPerS);
    els.zuptRamp.value = String(perSec);
    updateZuptRampOutput(perSec);
    fetch('/api/pose/zupt-ramp', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ perSec }),
    }).catch(() => { /* status poll resyncs slider from backend */ });
  }
  if (Array.isArray(s.mlTab) === false && typeof s.mlTab === 'string') switchMlTab(s.mlTab);
  if (s.defaultsV2 && Number.isFinite(Number(s.mlThreshold)) && els.mlThreshold) {
    mlThreshold = clamp(Number(s.mlThreshold), 0.3, 1);
    els.mlThreshold.value = String(mlThreshold);
    syncMlDetectUI();
  }
  if (s.playbackSpeed !== undefined && els.playbackSpeed) els.playbackSpeed.value = String(s.playbackSpeed);
  if (typeof s.mlSearchQuery === 'string' && els.mlGestureSearch) {
    els.mlGestureSearch.value = s.mlSearchQuery;
    mlSearchQuery = s.mlSearchQuery.trim();
    if (els.mlGestureSearchClear) els.mlGestureSearchClear.hidden = !s.mlSearchQuery;
  }
  if (s.mlNewKind === 'loop' || s.mlNewKind === 'action-reset') {
    mlNewKind = s.mlNewKind;
    syncMlNewKindBtn();
  }
}

initScene();
initCenterViews();
bindControls();
bindGestureControls();
applyPersistedUiState();
setInterval(updateSourceStatus, 1000); // accurate BLE + sample status; BLE retry itself is server-side every 30s
updateSourceStatus();
connect();
