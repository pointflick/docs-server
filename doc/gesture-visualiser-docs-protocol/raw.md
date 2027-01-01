# Streaming protocol

Transport: **WebSocket, JSON text frames**. Endpoint `GET /ws` on the server
address. `ws://` by default; `wss://` when the server is started with TLS
(`-tls-cert` + `-tls-key`). `protocolVersion: 1`.

Server also serves the web app at `GET /`, plus:

- `GET /api/status` — server/source status, client count, samples, scenario…
- `GET /api/scenarios` — synthetic scenario list + current scenario (sample source)
- `GET /api/protocol` — protocol summary incl. reserved fields

CORS: `Access-Control-Allow-Origin: *`. WebSocket origin checks are permissive;
restrict before exposing on an untrusted network.

## Connection flow

1. Client opens `/ws`.
2. Server sends `hello`.
3. Server streams `accel` messages at the source rate (~100 Hz for sample/BMI270
   typical; hardware-dependent for BLE).
4. Server may send `status` messages; responses to commands arrive interleaved.
5. Slow consumers have frames dropped; per-message order per client is FIFO
   otherwise.

## Server → client messages

### `hello`

```json
{
  "type": "hello",
  "protocolVersion": 1,
  "serverTimeMs": 1765372345000,
  "source": "sample",
  "deviceId": "sample-bmi270",
  "sampleRateHz": 100,
  "scenario": "tour",
  "scenarioPaused": false,
  "scenarios": [
    { "name": "tour", "title": "…", "description": "…", "durationS": 96, "category": "tour" }
  ],
  "units": { "accelG": "g", "accelMs2": "m/s^2", "time": "unix epoch ms" },
  "accelAxes": "sensor body frame X/Y/Z; +1 g on the axis pointing up at rest; no mounting remap applied",
  "spatialSupported": true,
  "spatialMeasured": false,
  "future": ["real measured sample.spatial producer; renderSpatial() accepts it; synthetic six_dof available"]
}
```

`scenarios`/`scenario` only for the sample source. `spatialSupported` means
protocol + rendering support; it is `true`. `spatialMeasured` is `false`:
real measured-pose hardware producer isn’t implemented. Synthetic sample
scenario `six_dof` emits `spatial`.

### `accel`

```json
{
  "type": "accel",
  "deviceId": "sample-bmi270",
  "source": "sample",
  "scenario": "shake",
  "seq": 1234,
  "timestampMs": 1765372345000,
  "sensorTimeMs": 45678,
  "sensorTimeSet": true,
  "sampleRateHz": 100,
  "accelG":   { "x": 0.51, "y": -0.01, "z": 0.99 },
  "accelMs2": { "x": 5.00, "y": -0.10, "z": 9.71 },
  "magnitudeG": 1.12,
  "magnitudeMs2": 10.98
}
```

| field | type | meaning |
|---|---|---|
| `deviceId` | string | peripheral id (BLE address, sample id, …) |
| `source` | string | producer: `sample`, `ble`, … |
| `scenario` | string? | sample-source movement name |
| `seq` | uint32 | per-device sequence number; wraps; gaps indicate drops |
| `timestampMs` | int64 | server emit time, Unix epoch ms |
| `sensorTimeMs` | uint64? | peripheral timestamp ms when the frame carries one |
| `sensorTimeSet` | bool? | `sensorTimeMs` is meaningful |
| `sampleRateHz` | number? | nominal rate when known |
| `accelG` | {x,y,z} | acceleration in **g**, sensor body axes X/Y/Z |
| `accelMs2` | {x,y,z} | acceleration in m/s² (= `accelG` × 9.80665) |
| `magnitudeG` | number | `|accelG|` |
| `magnitudeMs2` | number | `|accelMs2|` |
| `spatial` | object? | optional world-frame pose; synthetic `six_dof`; real producer pending; see below |

Axis convention: raw sensor body frame; no mounting remap. At rest, +1 g
appears on whichever axis points up. BMI270 raw int16 output is scaled to g;
nothing removes gravity. Acceleration ≠ velocity ≠ position.

### `status`

```json
{ "type": "status", "level": "info", "message": "scenario set", "scenario": "shake" }
```
`level`: `info` | `warn` | `error`. Also used for scenario confirmations,
malformed commands, unknown commands, source failures.

### `pong`
Response to `ping`: `{ "type": "pong", "serverTimeMs": 1765372345000 }`

### `scenarios`
Response to `getScenarios`: `{ "type": "scenarios", "scenarios": [...], "current": "tour" }`

## Client → server commands

```json
{ "type": "setScenario", "scenario": "shake" }
```
Only for `source=sample`. Unknown scenario names return `status` level `error`.
Scenario list comes from `hello.scenarios`. `setScenario` selects + restarts
the scenario phase; re-selecting the current scenario also restarts. Scenario
playback **loops** for every scenario; `tour` additionally cycles through all
movements.

Scenario playback pause/restart (sample source; rendering pause is a separate
client-side control):

```json
{ "type": "pauseScenario" }
{ "type": "resumeScenario" }
{ "type": "setScenarioPaused", "paused": true }
{ "type": "restartScenario" }
```

`pauseScenario` / `setScenarioPaused` holds scenario phase; acceleration
samples keep streaming at current value. `resumeScenario` /
`setScenarioPaused=false` resumes from current phase. `restartScenario` resets
phase to scenario start without changing paused state. Responses `status`
`scenario paused` / `scenario resumed` / `scenario restarted`. `hello` /
`/api/status` expose `scenarioPaused`.

```json
{ "type": "ping" }
{ "type": "getScenarios" }
```

Unknown `type` → `status` level `warn`. Malformed JSON → `status` level
`warn`. (Applies when scenario commands rejected for non-sample sources.)

## BLE input contract (server side)

`-source=ble`. The peripheral exposes a GATT characteristic that sends
accelerometer notifications. Select it with `-ble-service`, `-ble-characteristic`,
and peripheral `-ble-address` or `-ble-name`. Payload format `-ble-format`:

| format | payload |
|---|---|
| `auto` (default) | sniff JSON / `S,` / verbose `ACC x=…` / CSV / binary |
| `bmi270-int16` | 6 bytes: ax,ay,az int16 LE raw BMI270 accel; scaled by `-ble-lsb-per-g` or `-ble-range` (2/4/8/16) |
| `accel-gyro-int16` | 12 bytes: accel int16 XYZ + gyro int16 XYZ (accel first; gyro ignored); accel scaled as `bmi270-int16` |
| `float32-ms2` | 12 bytes: ax,ay,az float32 LE in m/s² → converted to g |
| `float32-g` | 12 bytes: ax,ay,az float32 LE in g |
| `json` | `{"x","y","z"}` / `{"accel"\|"accelG"\|"a"...}`; `"units":"m/s2"`; `"accelMs2"`; object or array vector; in g unless units say m/s² |
| `csv` | `x,y,z` in g (or m/s² with `-ble-units=m/s2`); optional header line; optional trailing columns ignored only if first 3 numeric |
| `s-frame` | `S,seq,t_ms,ax,ay,az,gx,gy,gz,temp` text; accel in g; `seq`,`t_ms` mapped; gyro/temp ignored |
| `verbose` | `ACC x= +0.94 y= -0.34 z= +0.04 g …` (BMI270 verbose log style); accel in g |
| `six-dof` | **JSON six-DOF frame**; acceleration + gyroscope + gravity + orientation + temperature; see below |

**`six-dof` JSON contract** (one notification per object; acceleration required):

```json
{
  "seq": 42,
  "t": 123456,
  "acc": [0.01, -0.02, 0.99],
  "gyro": [1.5, -2.5, 3.5],
  "gravity": [0.01, -0.02, 0.99],
  "quat": [1.0, 0.0, 0.0, 0.0],
  "temp": 27.8
}
```

- `acc` (or `accelG`, `accel`, `acceleration`, `a`, bare `x/y/z`): acceleration in **g**.
- `gyro` (or `gyroDps`, `gyroscope`, `gyr`): body X/Y/Z angular rate **degrees/second**.
- `gravity`: unit vector in sensor body frame; resting specific-force direction.
- `quat` (or `orientation`, `q`): `[w,x,y,z]` unit quaternion sensor→world, normalized.
- `temp` (or `temperature`, `temperatureC`): Celsius.
- `seq`, `t`/`t_ms`/`sensorTimeMs`, `timestampMs`: sequence + sensor timestamp.
- Output `sample.gyroDps`, `sample.gravity`, `sample.temperatureC`,
  `sample.spatial.orientation`, `sample.spatial.frame="world"`.
- **No `sample.spatial.position` is invented.** Accel+gyro + gravity + orientation
  is six-axis inertial data; world XYZ translation requires separate odometry /
  external references + drift filtering.

Raw int16 scaling (Bosch BMI270): sensitivity LSB/g = 16384 at ±2g, halving per
doubling — 8192 at ±4g, 4096 at ±8g, 2048 at ±16g. `-ble-range` must match the
range configured in peripheral firmware; `-ble-lsb-per-g` overrides. One BLE
notification = one accelerometer frame; **chunk reassembly / fragmentation is
the peripheral's responsibility** in this version.

## Six-DOF `spatial` pose + real-producer status

The `accel` message has an optional `spatial` block. **Rendering + protocol are
implemented**; `spatialSupported=true`. Built-in accelerometer sources emit no
measured pose; `spatialMeasured=false`. Sample scenario `six_dof` emits
synthetic `spatial` for verification. Shape:

```json
{
  "spatial": {
    "position":    { "x": 0, "y": 0, "z": 0 },
    "velocity":    { "x": 0, "y": 0, "z": 0 },
    "orientation": { "w": 1, "x": 0, "y": 0, "z": 0 },
    "frame":       "world"
  }
}
```

Semantics: `position` metres in a world frame; `velocity` m/s;
`orientation` unit quaternion sensor→world; `frame` frame name. Both
`position` + `orientation` produce full six-DOF ring pose; `velocity`
supplies speed; orientation-only / position-only partial pose is accepted.
Consumers must treat absence as acceleration-driven preview / positional data
unavailable, not measured world tracking.

Ring outputs **roll X, pitch Y, yaw Z, total tilt, translation XYZ**; solid
ring ID 20 mm / OD 27 mm / thickness 8 mm; raw pose readouts + `spatial`
positions in metres; rendered ring + translation share uniform view scale; surface perimeter loops + marked BMI270 chip;
faint orthogonal 3D grid; ghost home + current; ring-centre 3D trail + points;
speed. Camera quick views **Auto / X / Y / Z**, target = ring centre, no pan,
zoom + unrestricted drag. With no `spatial`, rendering uses a clearly labeled
acceleration-driven preview; it does NOT claim measured position.
`renderSpatial()` in `web/app.js` renders `sample.spatial`.

**Real measured producer (not implemented):** on-device BMI270 accel+gyro(+
magnetometer) sensor fusion, GNSS, optical/VIO, motion-capture, odometry,
calibration + coordinate-frame alignment. BMI270 accelerometer alone cannot
recover full world pose. No acceleration-only source can recover world position
without integration + filtering; dead reckoning from accelerometer alone
drifts. Acceleration + spatial-pose views coexist. Synthetic `six_dof` is not
hardware tracking.
