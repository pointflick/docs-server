# Gesture Visualiser

3D accelerometer visualiser + gesture recorder/recogniser for a **Bosch
BMI270** on a BLE-connected MCU. Central view is a clean **solid annular ring**
(20 mm ID · 27 mm OD · 8 mm thickness); **roll/pitch/yaw + translation XYZ
(six DOF)**, infinite 3D grid, ghost-ring trail, surface detail,
acceleration readouts, gesture recognition.

```
BMI270 ── BLE ──► MCU peripheral ──► gesture-server (Go) ──► WebSocket JSON ──► web app (Three.js)
                                       │                                           │
                                 internal/imu.ParseAccelFrame          ring pose + six-DOF readout
                                 (simple BLE payload parsing)           acceleration + spatial rendering
                                                                        (collapsible gesture sidebar, DTW)
```

- **Backend:** Go (`cmd/gesture-server`, `internal/imu`, `internal/source`, `internal/server`)
- **Frontend:** no-build vanilla JS + **Three.js r187** (vendored, MIT), ES modules; served embedded from the Go binary
- **Transport:** WebSocket JSON stream at `/ws`; `ws://`, or **WSS** with TLS. Protocol: [docs/PROTOCOL.md](docs/PROTOCOL.md)
- **Data today:** BMI270 acceleration (g) + gyroscope (°/s) + gravity + orientation + temperature over BLE `six-dof` JSON (see sibling `test BMI270` firmware). Sample source streams synthetic movements; scenario `six_dof` adds synthetic `spatial.position` / `orientation` / `velocity`.
- **Experimental translation:** with `-ble-bmi270` the Go backend integrates body acceleration (gravity removed via firmware orientation) into relative `spatial.position` / `spatial.velocity`. Uncalibrated, drifts — reset + 5s stationary calibration from the webapp (resets XYZ/velocity only; orientation stays faithful to detection). `spatialSupported=true`; the legacy `spatialMeasured=false` flag means *no calibrated absolute pose*, not "no data".
- **Calibrate also resets yaw for directional gestures:** clicking **Calibrate** arms `POST /api/ml/resetYaw`; the first ~0.5s clean hold-still after the click captures the current heading as the gesture yaw reference (`yawCaptureState` / `yawCaptureDeltaDeg` in `/api/status`, shown in the calibration panel; available in Free mode too since it lives on the shared Calibrate button). The heading then freezes at the next gesture onset, anchoring flowing sequences with no stillness between gestures.
- **Six DOF rendering:** `renderSpatial()` uses `sample.spatial.orientation` + `position`; roll/pitch/yaw + XYZ + speed. The **Grid represents** selector (Displacement / **Velocity** default / Acceleration) switches what the ring + trail render; camera pan always follows the displayed output.
- **Acceleration-only preview:** plain `-source ble` (without `-ble-bmi270`) streams acceleration only; ring motion is a spring-damped preview and is **not measured tracking**.
- **Not implemented:** calibrated absolute pose (sensor fusion / VIO / GNSS), gravity-only absolute yaw, measured world XYZ translation.

---

## Quick start

Requires Go 1.27+. No Node/npm needed at runtime; no build step for the web app.

```sh
go build ./cmd/gesture-server
./gesture-server -source sample        # or gesture-server.exe on Windows
```

Open **http://localhost:8080**.

### Windows (this is the normal way to run it)

From this directory (`code\gesture-visualiser`) in PowerShell:

```powershell
# 1. Build (required after any Go/web change; web assets are embedded)
go build -o bin\gesture-server.exe ./cmd/gesture-server

# 2a. Real BMI270 over BLE — normal mode
.\bin\gesture-server.exe -ble-bmi270 -addr :8080
#    or double-click: run-ble-bmi270.cmd

# 2b. Synthetic demo (no hardware)
.\bin\gesture-server.exe -source sample -sample-scenario tour -addr :8080
#    or double-click: run-server.cmd
```

Then open **http://localhost:8080** (Ctrl+Shift+R after rebuilding/reflashing).

`-ble-bmi270` is the shortcut for the `test BMI270` firmware contract — it forces
`-source ble -ble-name BMI270 -ble-service FFE0 -ble-characteristic FFE1
-ble-format six-dof -ble-range 4 -ble-units g` and enables the experimental
acceleration integration + damping defaults below. No MAC address is needed;
add `-ble-address 94:B9:7E:C4:CD:86` to pin a specific ESP32.

Prerequisites for real hardware: ESP32 flashed with the sibling `test BMI270`
firmware (advertises `BMI270-6DOF`, service `FFE0`, notify `FFE1`, one
`six-dof` JSON frame per sample) and BMI270 wired `SDA=D21/GPIO21`,
`SCL=D23/GPIO23`, 3V3, shared GND (see `../test BMI270/README.md`). COM3 is only
needed for flashing, not for BLE streaming. **No reflash is needed for backend
or webapp changes** — rebuild the Go binary and restart.

The launcher finds `bin\gesture-server.exe` or `gesture-server.exe`, prints
the exact `FATAL` / `PANIC` error, and **pauses on non-zero exit** so a
double-clicked console doesn’t close before you can read it. Arguments are
forwarded. `Press any key` appears only on error.

**If startup fails:**

- `listen tcp :8080: bind: Only one usage...` / address in use: an earlier
  server is still running. Close it (`Stop-Process -Name gesture-server -Force`
  in PowerShell) or start this one with `-addr :8081`.
- `gesture-server.exe not found`: build first; run from this directory.
- Anything else: run the exe directly in PowerShell to capture output, or check
  `FATAL:` / `PANIC:` + stack above the launcher message. `PANIC` includes a
  stack trace. Ctrl+C stops a running server.

- `-addr` listen address (default `:8080`)
- `-source sample|ble`
- `-ble-bmi270` BMI270 shortcut (see above) + experimental integration/damping
- `-sample-rate` Hz (default 100), `-sample-scenario` (default `tour`; see below)
- Full flag list: `.\bin\gesture-server.exe -h`

### What you see

- **Ring object** — solid annular cylinder / rectangular-section revolved ring + `MeshPhysicalMaterial`; **inner diameter 20 mm**, **outer diameter 27 mm**, **thickness 8 mm**; uniform render magnification. **24 white perimeter loops** snapped exactly to the ring's inner/outer/axial edges + marked **BMI270 chip rectangle** on the circumference (white outline); ghost home pose; clean dark stage; shadows + lighting.
- **Infinite 3D grid** — faint lines on the XY / XZ / YZ planes, fixed **5cm × 5cm cells** (Blender-style treadmill: snapped recentring, no finite extent, no zoom rescaling); **Grid clarity** slider; planes auto-fade when edge-on/near-camera (no streaks) and can be selectively hidden via the **Show grid planes** XY/XZ/YZ toggles; no fog/zoom-out fade. **Grid represents** 3-step selector (Displacement / **Velocity** default / Acceleration) switches what the ring + trail render, with X/Y/Z + magnitude readouts.
- **Six-DOF pose** — roll X / pitch Y / yaw Z / total tilt; translation XYZ; speed; pose source. **Ghost trail** — faint ring afterimages, newest bright cyan → oldest magenta (hue + opacity = age); every ghost (including the origin home ghost) expires after the **Trail length / ghost life** timer (slider minimum = ghosts vanish in ~150ms). Synthetic `six_dof`; real `sample.spatial` accepted.
- **Camera views on the compass** — click an axis arrow on the bottom-right **XYZ compass** to cycle **+axis → −axis → Auto** (selected axis highlighted, label shows sign); presets apply once and manual orbit/zoom stay free afterwards in every view; target + camera auto-pan follows the **displayed** variable with damped smoothing; **Reset view** returns to Auto home.
- **Connection status** — separate indicators: webapp WS, **MCU BLE** (with retry countdown + **Connect now** instant-reconnect button), and **BMI270 I2C** (firmware-reported `ready` / `i2c_not_connected` / error code).
- **Acceleration readout** ax/ay/az, |a| in g + m/s², source, device, scenario, rate, seq.
- **Smoothing**, **motion scale**, **trail length**, **pause view**, **clear trail**, **reset view**.
- **Scenario picker** (sample source) — switch synthetic movements; `setScenario` over WebSocket.
- **Scenario playback** — pause/resume scenario phase; restart scenario; scenarios loop.
- **Gesture sidebar** (collapsible, left; remembered in localStorage):
  - **Record template**: name + duration; record acceleration; saved templates list (persisted in browser localStorage); replace-by-name; per-template delete; clear all.
  - **Recognition**: record a query of same duration; ranked top-5 match list with DTW distance + score; verdict (`Match:` / `Closest: … not confident`); no calibration claims.
  - Pure matcher in `web/gesture.js`; templates stay on your machine.

### Common finger-ring gesture samples (synthetic acceleration + rendering)

| name | what it shows |
|---|---|
| `tour` | cycles through all gestures ~6 s each (default) |
| `rest` | ring flat + stationary; gravity ~1g; tiny noise |
| `swipe_left_return` | finger swipe **left + back**; opposing acceleration pulses on X |
| `swipe_right_return` | finger swipe **right + back**; opposing acceleration pulses on X |
| `swipe_up` | finger swipe **up** + return; acceleration on Z / slight Y |
| `swipe_down` | finger swipe **down** + return; acceleration on Z / slight Y |
| `clench_fist` | **~90° arc, ~2 cm radius**; clench + release; matching inverse `open_hand`; synthetic, not intrinsic clench sensing |
| `open_hand` | matching reverse/inverse **~90° / 2 cm** arc; opens from clench; synthetic pose |
| `shake` | **mild** three-axis shake ~3 Hz; restrained translation + rotation + gravity |
| `wave` | **non-circular side-to-side** wave ~1.2 Hz; X + pitch/roll; gravity on Z |
| `push_open` | **push + open hand** acceleration; synthetic throwing action |
| `pull_catch` | **pull + clench** acceleration; synthetic catching action |
| `door_open` | knob rotation + pull; **open door knob** sequence |
| `door_close` | knob rotation + push; **close door knob** sequence |
| `tilt_roll` | static/slow **roll**; gravity X/Z changes; |a|~1 |
| `tilt_pitch` | static/slow **pitch**; gravity Y/Z changes; |a|~1; no gravity-only yaw |
| `six_dof` | synthetic world-frame pose: roll/pitch/yaw + XYZ + velocity; not measured odometry |

These are **synthetic rendering + recognition samples**, not proof of built-in
BMI270 gesture recognition. Real recognition needs calibrated recordings from
your finger ring + matcher (DTW / ML) trained + validated on those movements;
hardware-specific features listed below are separate.

Synthetic data is generated in Go (`internal/source/sample.go`); acceleration
matches what a BMI270 at rest would read (+1g on an up axis), including light
noise; magnitude stays plausible. No gravity removal. `six_dof` `spatial`
data is synthetic, not measured BMI270 odometry.

### Try gesture recognition

1. Pick gesture `shake`. In the gesture sidebar, name a template `shake`, duration 1–2 s, **Record template** (perform/let the scenario run).
2. **Record & recognize** with the same gesture; see ranked matches + score.
3. Record `rest`, `swipe_left_return`, `clench_fist`, `door_open`, … as separate templates; recognise which one is playing.
4. Collapse/expand with the `‹` button; state persists.

**Matcher details.** Acceleration triples are resampled to 64 points; DTW 1-NN
with Sakoe-Chiba band vs. saved templates; per-point Euclidean distance;
length-normalised; `score = 1/(1+distance)`; `percent = score*100`. Distance
threshold ~0.55 for a *tentative* verdict (not a calibrated probability).
Speed differences are partly tolerated by DTW; orientation/gravity differences
are not removed. Record templates under conditions matching recognition.
Recognition output is relative (`Closest` vs `Match`); treat low scores as
"unknown", not as evidence for any class. 

---

## Live BLE: BMI270 MCU peripheral

Normal mode (recommended) — one flag sets the whole `test BMI270` contract
(name `BMI270`, service `FFE0`, characteristic `FFE1`, format `six-dof`, ±4g)
and enables experimental translation integration with damping defaults:

```powershell
.\bin\gesture-server.exe -ble-bmi270 -addr :8080
# double-clickable equivalent: run-ble-bmi270.cmd
# optional: pin one ESP32 by BLE MAC
.\bin\gesture-server.exe -ble-bmi270 -ble-address 94:B9:7E:C4:CD:86 -addr :8080
```

Generic BLE (any peripheral/format):

```sh
gesture-server -source ble \
  -ble-address "11:22:33:AA:BB:CC"      # or -ble-name BMI270 \
  -ble-service "FFE0" \
  -ble-characteristic "FFE1" \
  -ble-format six-dof \
  -ble-range 4                          # BMI270 ±4g; match peripheral config
```

Uses [`tinygo.org/x/bluetooth`](https://pkg.go.dev/tinygo.org/x/bluetooth);
on Windows it uses WinRT BLE; Linux/macOS supported by the library (not tested
here). Scan matching: `-ble-address`, or `-ble-name` substring, or advertised
service, or first peripheral. Other flags: `-ble-scan-timeout` (default 30s),
`-ble-units`, `-ble-lsb-per-g`, `-ble-device-id`.

**Reconnect:** automatic. Scan/connect/GATT/notify failures, peripheral
disconnects, and stalled streams are retried every **30s** forever (scan
timeout 30s per attempt). The header **Connect now** button (next to the BLE
retry timer) forces an immediate rescan/reconnect via
`POST /api/ble/reconnect`, skipping the wait. Ctrl+Shift+R only reloads the
webapp — BLE polling continues server-side. Live state is in
`GET /api/status`: `mcu.*` (BLE link/GATT/samples) and `bmi270.*`
(firmware-reported I2C state/error) are reported separately, plus
`lastSampleAgeMs` / `retryInMs` / `lastError`.

### Translation integration + damping (`-ble-bmi270` only)

With `-ble-bmi270`, parsed `six-dof` samples are wrapped by an experimental
dead-reckoning stage (`internal/source/dead_reckoning.go`): body acceleration
is rotated to world via firmware orientation, gravity removed, then integrated
to relative `spatial.position` / `spatial.velocity`. Uncalibrated — expect
drift; use **Reset + calibrate 5s** in the webapp while holding the BMI270
completely still (resets XYZ/velocity/orientation, then learns the stationary
residual acceleration). `Integrate translation` toggle switches to
orientation-only 3DOF (position/velocity omitted, XYZ pinned at origin).

Defaults (override or pass `0` to disable a stage):

| flag | default | meaning |
|---|---|---|
| `-ble-pose-acceleration-smoothing` | `8` | linear-accel low-pass rate, 1/s |
| `-ble-pose-acceleration-noise` | `0.08` | acceleration deadband, m/s² |
| `-ble-pose-damping` | `1.2` | exponential velocity decay, 1/s |
| `-ble-pose-velocity-noise` | `0.02` | velocity deadband, m/s |
| `-ble-pose-max-velocity` | `4` | velocity clamp, m/s |
| `-ble-pose-rest-accel` / `-ble-pose-rest-linear` / `-ble-pose-rest-gyro` / `-ble-pose-rest-samples` | `0.05` g / `0.5` m/s² / `5` °/s / `10` | ZUPT (zero-velocity) rest detection |
| `-ble-pose-calibration-seconds` | `5` | reset-button stationary calibration (also learns a per-axis steady-state band: corrected accel inside ±band on all axes counts as no movement) |
| `-ble-pose-zupt-ramp` | `3` | ZUPT velocity decay rate once resting, 1/s (`0` = instant stop); adjustable live via the webapp **ZUPT ramp** slider |
| `-ble-pose-lever-arm-mm` | `12.5` | BMI270 chip offset from ring centre along body +X (mm); emitted XYZ/velocity corrected to ring centre — `0` disables (chip assumed at centre). Matches the marked chip rectangle in the viewer; adjust if your physical mounting differs |

REST endpoints used by the webapp: `POST /api/ble/reconnect`,
`POST /api/pose/reset`, `POST /api/pose/integration` (`{"enabled":bool}`),
`GET /api/status`.

### Gesture ML (embedded 6dof-trainer pipeline)

The `6dof-trainer` pipeline (gyro segmenter → 3 s windows → features →
linear-softmax model → detection) is embedded at `internal/ml/*` and driven
by the same sample stream as rendering (`internal/mlsvc`), so recording and
detection work on live BLE (and on synthetic samples, which now carry a
derived gyro). Dataset/model persist under `-ml-data` (default `data/`:
`gestures/<slug>/repNNNN.bin`, `model.json`).

- ML ingests everything streamed except temperature-as-feature and absolute
  initial pose: windows carry accel + gyro + firmware gravity + orientation
  quaternion (13 channels; legacy 6-channel reps load padded). Windows are
  variable-length segment bounds (start−200 ms … end+400 ms at 100 Hz), not
  a fixed 3 s span, so long gestures aren't truncated. Features add
  linear-accel channels (accel − gravity), derivative (jerk) stats, spectral
  band energies, and orientation deltas — net world-frame
  Δroll/Δpitch/Δyaw from quaternion endpoints (gyro-integral fallback for
  quat-less reps) plus per-axis excursion. Stored reps are raw, so
  retraining picks new features up; older saved models are auto-invalidated
  by feature dimension.
- Every ingested sample is also persisted to `data/raw/` (rotating 68-byte
  binary records: tms/seq/flags + 13 float channels), so resets, unknown
  motions, and idle streams are recoverable later. Live detection treats a
  segment that inversely completes the previous action+reset gesture as
  that gesture's reset (pink RESET OF banner, no parent-action event).
- Gesture capture kind: **loop** (each motion segment is a rep) or
  **action+reset** (a rep is only saved once the inverse/reset segment
  follows the action, so a pause at the apex can't split the gesture, but
  the training window contains the action segment alone — the reset is
  excluded, matching live detection). Chosen at creation or toggled on
  the card; detection/classify remain per-segment (phase alignment keeps
  windows comparable).
- Left sidebar tabs: **Train** (create gestures, capture reps — keep still
  between reps; the model auto-retrains after every rep), **Model**
  (CV/train accuracy, per-class silhouette, train confusion), **Detect**
  (arm detection, confidence threshold, live top-3, window occupancy,
  counters, persisted detection history in `detections.jsonl` — timestamped
  gesture/reset records with window ranges, deletable per-entry or cleared
  wholesale), **Playback** (replay a stored rep in 3D + trace).
- Tune controls sit at the top of the right bar; **BMI270 inertial + gravity**
  is collapsed by default; roll/pitch/yaw + XYZ readouts are inline in the
  footer.
- REST: `GET/POST /api/ml/gestures`, `DELETE /api/ml/gestures/{slug}`,
  `POST /api/ml/reps/delete`, `GET /api/ml/reps/data?slug=&id=`,
  `POST /api/ml/record/start|stop`, `POST /api/ml/retrain`,
  `POST /api/ml/detect`, `POST /api/ml/resetCounts`,
  `POST /api/ml/classify`, `GET /api/ml/detectsnapshot`, `GET /api/ml/status`.
  Live updates ride the WebSocket: `ml_rec`, `ml_rep`, `ml_model`,
  `ml_detection`, `ml_detect`.

### Required peripheral (MCU firmware) contract

You provide the MCU firmware; this repo does not flash it. The peripheral must:

1. Run a BMI270, configure accelerometer full-scale range + ODR, upload the
   Bosch config blob (see sibling `test BMI270` project; it uses ±4g), read
   accelerometer XYZ.
2. Expose a GATT service + characteristic with **notify** (or indicate).
3. Send accelerometer frames. **Simplest contract:** one notification = 6 bytes:
   `ax, ay, az` as **little-endian int16 raw BMI270** accel register values
   (BMI270 output registers / FIFO accel frames; body-frame axes). Set
   `-ble-range` to match `BMI2_ACC_RANGE_*`. Sensitivity: 16384 LSB/g at ±2g,
   halving per doubling (8192 @ ±4g, 4096 @ ±8g, 2048 @ ±16g).
4. Alternatives (`-ble-format`): `six-dof` (JSON accel+gyro+gravity+quat+temp;
   the `test BMI270` contract), `accel-gyro-int16` (accel + gyro 12-byte,
   accel first), `float32-g`, `float32-ms2`, `json`, `csv`, `s-frame`,
   `verbose`, `auto`. Text formats: `{"x":..,"y":..,"z":..}` /
   `{"accelG":..}` / `x,y,z` in g; `S,seq,t_ms,ax,ay,az,gx,gy,gz,temp`;
   `ACC x= .. y= .. z= ..`. See [docs/PROTOCOL.md](docs/PROTOCOL.md).
   `S,` / verbose sources that already scale to g need no range matching.

Generic `-source ble` applies no mounting remap or calibration; acceleration
remains sensor body frame. With `-ble-bmi270`, the backend additionally uses
firmware gravity/orientation for experimental integration (see above).
Sending already-scaled
floats (`float32-g`, JSON/CSV in g, `S,`, verbose) removes range-matching
concerns — recommended unless you want raw BMI270 counts.

### WSS

```sh
gesture-server -tls-cert server.crt -tls-key server.key -addr :8443
```
Frontend auto-selects `wss://` when served over HTTPS; the WS URL follows page
scheme. (You must also serve the page itself over HTTPS, e.g. a reverse proxy;
Go serves TLS for everything when certs are passed.)

---

## Gesture recognition backend note

Recording + recognition in this increment are **client-side** in the browser
(`web/gesture.js`); acceleration templates persist in `localStorage`. Backend
streams acceleration; synthetic `six_dof` adds pose. This gesture matcher is
not full 6DOF template recognition. A server-side recorder + DTW/ML matcher
(see sibling `code/6dof-trainer`, which has a full Go ML pipeline over BMI270
recordings) can reuse `imu.Sample`; protocol extensions in docs/PROTOCOL.md.

---

## 3D library research & choice

Criteria: mature, lightweight, good 3D transforms + meshes, orbit camera,
arbitrary geometry, no forced framework, no build toolchain (this environment
has no npm; serving embedded vanilla JS keeps the Go binary self-contained),
active maintenance, permissive license, easy ring pose + trail rendering.

| option | verdict |
|---|---|
| **Three.js** (chosen, r187, MIT) | Scene graph + `LatheGeometry`, `MeshPhysicalMaterial`, `BufferGeometry`, shadows; `TrackballControls`; ES-module builds; huge ecosystem; no framework. We vendor `three.module.js`, `three.core.js`, `TrackballControls.js`. |
| Babylon.js | Full game/render engine; more than needed; larger bundle; its inspector + physics are overkill for vector rendering. |
| PlayCanvas | Full game framework + editor; heavier; not needed. |
| A-Frame | Declarative web-component VR scene; simpler pages but less direct imperative control; VR extras unneeded. |
| react-three-fiber + React | Excellent but requires React + bundler; no build step here. |
| visx / recharts / Chart.js (+3D plugins) | Charting libs, not general 3D scene; acceleration vector needs real 3D. |
| regl / raw WebGL | Maximum control, much more code; no need. |
| model-viewer | For glTF display; can't render streaming vectors. |

Three.js revolved annular ring; `MeshPhysicalMaterial`; procedural infinite
shader grid (clarity slider); ghost-ring afterimage trail; `TrackballControls`.
`renderSpatial` accepts actual pose; acceleration-driven preview uses same ring
when `spatial` is absent.

---

## Six-DOF ring + real positional data

**Rendering + protocol + synthetic scenario implemented.** With `-ble-bmi270`
the backend also emits *experimental* integrated `spatial.position` /
`velocity` (uncalibrated, drifts; reset+calibrate from the webapp). A
calibrated absolute measured-pose producer remains future work. Keep
acceleration rendering; ring uses world-frame pose when `sample.spatial` is
present.

- **Ring DOF:** roll X / pitch Y / yaw Z / total tilt; translation X/Y/Z; speed;
  body + world axes; ghost home; ghost-ring trail.
- **Protocol:** optional `sample.spatial` `{position{x,y,z}, velocity{x,y,z},
  orientation{w,x,y,z}, frame}`; `spatialSupported=true`;
  `spatialMeasured=false`. Absence = acceleration-driven preview. Synthetic
  `six_dof` emits verification pose. `orientation` unit sensor→world; `position`
  metres; `velocity` m/s; `frame` coordinate frame.
- **Renderer:** `renderSpatial(sample)` uses `spatial.position` +
  `orientation`; speed `|velocity|`; ring trail; actual pose replaces preview;
  acceleration readouts coexist. Reset/clear scenario resets local preview.
- **Sources not implemented:** calibrated on-device BMI270 accel+gyro(+mag)
  sensor fusion; GNSS; optical/VIO; motion capture; UWB; odometry. Full
  calibration (6-face accel, gyro bias/scale, mounting alignment) and
  slow velocity/position reset beyond ZUPT remain future work. BMI270
  accelerometer + gyroscope *alone cannot* recover accurate absolute world
  position; naive integration drifts — treat `-ble-bmi270` XYZ as relative,
  experimental estimates.
- **Synthetic vs measured:** `six_dof` + acceleration-driven preview are demos,
  not claims of measured 6DOF tracking. `renderSpatial` consumers need no
  acceleration changes once producers emit valid `spatial`.

---

## Development

```sh
go test ./...                    # Go unit + WebSocket + scenario tests
node --test "tests/*.test.mjs"   # gesture matcher tests (no npm needed; `npm test` does the same if npm available)
```

Web app rebuild note: assets are `go:embed`ed; rebuild the Go binary after
editing `web/`. Single-binary release; no CDN; Three.js + app served locally.

Layout:

```
cmd/gesture-server/main.go      CLI + source wiring + TLS + embedded FS
internal/imu/imu.go             Sample model + Vector3 + reserved SpatialState
internal/imu/parse.go           BLE accelerometer payload parsing (BMI270 int16, +gyro, float, JSON, CSV, S,, verbose; units; LSB scaling)
internal/source/source.go       Source interface + ScenarioInfo
internal/source/sample.go       synthetic scenarios + generator
internal/source/ble.go          BLE scan/connect/notify + parsing wiring
internal/server/server.go       WebSocket hub + commands + REST + static; CORS
web/index.html                  layout + collapsible gesture sidebar + reserved future
web/app.js                      Three.js rendering + readouts + controls + gesture capture hook
web/gesture.js                  DTW templates + recognition + persistence
web/style.css
docs/PROTOCOL.md
```
