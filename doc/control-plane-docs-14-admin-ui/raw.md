# Admin UI & TLS

Purpose: the embedded operator console and the transport identity the
control-plane presents to browsers and agents.

## Admin UI

The control-plane serves the UI itself at `GET /admin/` over the same
listener as the HTTP API and WS streams (embedded assets in
`internal/adminui/`). The browser holds only an httpOnly session cookie;
admin credentials, TLS keys and simulator private keys stay in the
control-plane process.

Navigation is a hierarchical collapsible left sidebar (groups Monitor /
Registry / Enrollment / Simulation / System; group heads fold their
items, the topbar toggle collapses it to an icon rail on desktop and
opens a drawer on small screens). Pages:

| page | does |
|---|---|
| Dashboard | health counts, stream counts, uptime, fuel gauges (`GET /ui-api/monitor`), issuer fingerprint, activity log |
| Process | self-monitoring of the control-plane process that serves this UI (`GET /ui-api/monitor`): last-hour time-series panel (every headline metric, p95/max per chart), expandable goroutine flame graph, process/runtime panels — there is no separate Admin UI process to monitor |
| Workloads | search/filter registry, revoke workloads |
| 3D Playground | room view of positioned workloads (rings listed unplotted): orbit/walk/top/front cameras, drag-to-place; the inspector is a collapsible scrollable sidebar beside the canvas — configurable controls (position, device type, advertised state) on top, read-only registry metadata below (configurable fields editable via one Edit → Save-all PATCH), lease countdown |
| Simulator phones | create a simulator phone (server-side keypair, whitelisted) |
| Enroll real phone | own page: pair a phone by QR/link — the phone signs a server nonce with its on-device key and is whitelisted automatically (admin-chosen kinds and optional Admin UI permission are set before the QR exists) |
| Enrollment devices | manage every whitelisted phone (simulator, paired, and manual) in one table with source column, search/source filter, inline label/kinds/Admin-UI-permission editing (`PATCH /v1/admin/enroll-devices/{id}`), and revoke; backing records carry a durable `source` persisted in BoltDB under the `enroll_sources` bucket keyed by enroll-device ID |
| Simulation lab | enroll sim device/rx/edge/ring through a phone proof, link rx→device, connect sim edge/rx streams, complete the ring lease proof, run `ir_select` bind, send bound commands |
| Security / TLS | server certificate fingerprint, mTLS status, SANs, `iss_pub` |

Simulator actors (phones, nodes, rx/edge streams, ring leases and rolling
IR counters) are in-memory in `internal/sim.go`; restarting the process
forgets actor private keys while registered workloads persist in BoltDB.
Editable simulation defaults (device-type catalog: schemas, default state
values, placement heights) live in `internal/admin/device_types.go` and
are served at `GET /ui-api/device-types` (`ListDeviceTypesResponse`) so the
UI selects have a single source of truth; UI assets are hierarchical
(`ui/js/util.js` shared helpers, `ui/js/icons.js` shared icons,
`ui/js/app.js`, `ui/js/monitor.js` dashboard self-monitoring,
`ui/js/playground.js`, `ui/css/app.css`). Every workload kind
(`ring`/`rx`/`edge`/`device`), phone, catalog device type and chrome
action has one shared SVG icon in `ui/js/icons.js`, rendered on the
sidebar, headings, stat tiles, tables, chips, kind checkboxes and
select labels (static `[data-icon]` spans decorated at load; dynamic
rows via `Icons.iconSpan`/`forWorkload`). Where a row's icon carries
the kind/type the kind word is omitted (icon-only cells/chips; the
name remains in the tooltip).

Launch from the dev-board: the project manifest
`pilOt.project.json` (id `control-plane`, port 8766) declares build/run
presets (`Admin UI (TLS)`, `Plain HTTP`) so the IDE project view can
build, start/stop, health-check (`https://127.0.0.1:8766/v1/health`) and
open the UI like the other pilOt projects.

## Placement & advertised state

Workloads may carry `position` (`{x,y,z}` metres, X east · Y north · Z up),
`device_type` (e.g. `light`, `fan`, `aircon`, `tv`, `speaker`, `monitor`,
`rx`, `edge`) and a state map `state` (`property -> number|string|bool`)
with its advertised `state_schema` — real devices advertise schema +
initial values at enrollment (`POST /v1/enroll`); simulator enrollments
inherits catalog defaults per device type. `PATCH /v1/admin/workloads/
{kind}/{id}` merges `position`/`device_type`/`state`/`state_schema`
(state validated against the effective schema). Simulator bound commands
mirror their effect into the target device's state; the playground
renders state (lamp glow, fan spin, screen on/off) and edits it through
the same PATCH.

## TLS & mutual validation

By default the listener serves HTTPS/WSS (`--tls`, on). When no
`--tls-cert`/`--tls-key` is supplied, a local PKI bundle is generated once
in `--tls-dir` (default `<db-dir>/tls`, else `./tls`) and reused:

| file | purpose |
|---|---|
| `ca.pem` / `ca-key.pem` | local CA signing server and admin client certs |
| `server.pem` / `server-key.pem` | control-plane server certificate (SANs from `--tls-hosts`) |
| `admin-client.pem` / `admin-client-key.pem` | mTLS client certificate for agents presenting this identity |

Mutual validation:

- The **browser/agent validates the control-plane** against
  `ca.pem`; the SHA-256 certificate fingerprint is printed at startup and
  returned by `GET /ui-info` for pinning/comparison.
- The **control-plane validates the caller** when a client certificate is
  presented (`VerifyClientCertIfGiven`): a verified chain satisfies admin
  auth. Token auth (`Authorization: Bearer` / `X-Admin-Token`) remains
  accepted on the same routes, and stream nodes still authenticate with
  their Ed25519 identity keys (`SYN`/`SYN-ACK`/`ACK`).
- `--tls-ca` replaces the client CA for externally issued client certs.
  `--tls=false` (`CP_TLS=false`) serves plaintext for trusted
  LAN/localhost workshop use only.

Run:

```powershell
go build -o control-plane.exe ./cmd/control-plane
.\control-plane.exe --port 8765 --db-path .\data\controlplane.db
# open https://127.0.0.1:8765/admin/ (compare fingerprint with the startup log)
```

## UI session & simulator API

### `POST /ui-api/login`

Exchange the admin token for an httpOnly session cookie (rate-limited). The cookie is a signed stateless token (`<expiry>.<nonce>.<hmac>`, HMAC key derived from the persisted issuer seed) with a sliding 7-day expiry (renewed on activity past the halfway point), so sessions survive process restarts with the same seed; logout revokes the token’s nonce in-process.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `token` | string | yes · — | admin token (`CP_ADMIN_TOKEN`) |

#### Response

`200`: `authenticated` (bool), `info` (`UIInfoResponse`).

### `GET /ui-api/session`

#### Response

`200`: `authenticated` (true for session cookie, verified client cert,
or admin token) and `info` when present.

### `POST /ui-api/logout`

#### Response

`200`: `authenticated: false`; clears the session cookie.

### `GET /ui-api/monitor`

Live self-monitoring snapshot of this control-plane process (the single
binary is the monitored instance; there is no separate agent or pod
sidecar). A process-global 1 s sampler keeps the last-hour sample ring.
Requires the same admin auth as the other `/ui-api/*` routes.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `flame` | string | no · — | goroutine-stack flame tree: `1` = instantaneous snapshot; `60`–`900` = aggregate the 5 s stack samples over that window in seconds (dashboard selector Now/1m/5m/15m, 5m shown by default) |

#### Response

`200` (`MonitorResponse`): `version`, `pid`, `ppid`, `started_at`,
`uptime_s`, `goos`, `goarch`, `go_version`, `num_cpu`, `gomaxprocs`;
runtime: `goroutines`, `threads`, `heap_alloc_mb`, `heap_sys_mb`,
`heap_idle_mb`, `heap_inuse_mb`, `heap_released_mb`, `heap_objects`,
`stack_mb`, `total_alloc_mb`, `next_gc_mb`, `last_gc_ago_s`, `num_gc`,
`pause_total_s`, `gc_cpu_pct`; process (Prometheus process collector):
`cpu_pct` (delta vs previous sample), `process_cpu_seconds`,
`resident_mb`, `virtual_mb`, `open_fds`, `max_fds`; `workloads`,
`streams`; `series` (`MonitorSample[]`, last-hour 1 s ring: `t`,
`cpu_pct`, `heap_alloc_mb`, `heap_sys_mb`, `resident_mb`, `goroutines`,
`threads`, `gc_cpu_pct`, `num_gc`, `heap_objects`, `open_fds`); `flame`
(`FlameNode` tree when requested: `name`, `value` = goroutine-samples
through the frame over the window, `children`), `flame_samples` and
`flame_window_s` (samples aggregated and seconds covered; both absent
for an instantaneous flame). The Process page shows every headline
metric charted at once in its own time-series panel (CPU, RSS, heap
alloc/sys, goroutines, threads, GC CPU; p95 line + max marker per
chart) and the flame graph in an expandable panel; the Dashboard shows
the fuel gauges.

### `POST /ui-api/pair/start`

Starts a phone-pairing session (5 min, single-use). The Admin UI shows
the returned URL as a QR code (`ui/js/qr.js`) plus the short code; the
operator scans it with the phone, which opens `GET /pair`. When the
Admin UI was opened via loopback the URL host is rewritten to the
server’s first LAN IPv4 address; the phone can only reach it when the
server listens beyond loopback (`--host 0.0.0.0`).

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `kinds` | enum[] | no · — | authorized kinds for the phone being paired, chosen by the admin in the Admin UI before the QR code is generated; stored on the session and applied at enrollment (the phone cannot widen them) |
| `admin_ui` | bool | no · `false` | allow this phone to sign in to the Admin UI with its key (see `POST /ui-api/phone-login`); chosen by the admin at pairing time and editable later via `PATCH /v1/admin/enroll-devices/{id}` |

#### Response

`200` (`PairStartResponse`): `session_id`, `code`, `url`, `expires_at` (unix s).

### `GET /ui-api/pair/status?session=<id>`

Admin-UI poll for a pairing session outcome.

#### Response

`200` (`PairStatusResponse`): `state` (`pending` | `consumed` | `expired`),
`enroll_device_id` (when consumed), `label` (when consumed).

### `POST /ui-api/pair/cancel`

Abandons a pairing session.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `session_id` | string | yes · — | session from `POST /ui-api/pair/start` |

#### Response

`200` (`PairStatusResponse` with `state: "expired"`).

### `GET /ui-api/pair/challenge?code=<code>`

Phone-facing (no admin credential; the single-use code is the gate,
rate-limited per IP). Returns the nonce the phone must sign.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `code` | string | yes · — | 8-char pairing code from `POST /ui-api/pair/start` (query) |

#### Response

`200` (`PairChallengeResponse`): `session_id`, `nonce`, `expires_at`. `401` for an unknown, consumed, or expired code.

### `POST /ui-api/pair/enroll`

Phone-facing: submits the phone's public key with an Ed25519 signature
over `pilOt-phone-pair:v1:<nonce>:<session_id>` (the phone page at
`GET /pair` generates its key on-device via WebCrypto and stores the
private key in its own IndexedDB; it never leaves the phone). The server
verifies the signature (proof of possession), then whitelists the key via
the same path as `POST /v1/admin/enroll-devices` and consumes the session.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `session_id` | string | yes · — | from `GET /ui-api/pair/challenge` |
| `code` | string | yes · — | pairing code (echoed; must match the session) |
| `label` | string | no · `paired phone` | operator-facing name |
| `credential_id` | string | yes · — | phone-generated credential identifier |
| `public_key` | string | yes · — | Ed25519 public key, hex64 |
| `kinds` | enum[] | no · — | ignored — authorized kinds come from the pairing session (set by the admin at `POST /ui-api/pair/start`); shown read-only on the phone page from the challenge response |
| `device` | DeviceInfo | no · — | self-reported device metadata collected on the phone (schema below) |
| `signature` | string | yes · — | Ed25519 signature over the domain-separated nonce (above), hex128 |

`DeviceInfo` object:

| Field | Type | Description |
|---|---|---|
| `model` | string | device model when reported, e.g. `"SM-S918B"`, `"Pixel 8"` |
| `os` | string | operating system and major version, e.g. `"Android 15"` |
| `browser` | string | browser and major version, e.g. `"Chrome 131"` |
| `locale` | string | browser language tag, e.g. `"en-SG"` |
| `timezone` | string | IANA timezone, e.g. `"Asia/Singapore"` |

#### Response

`201` (`PairEnrollResponse`): `enroll_device_id`, `label`. `401` for a bad/expired code or failed signature verification; a consumed session cannot enroll twice. Re-enrolling with an already-whitelisted active public key returns the existing record (idempotent) — the phone page shows this as its enrolled state with a Re-enroll action that reuses the same on-device key under a fresh pairing code. A paired phone is an **enrollment device, not a workload**: it has no workload kind, lease, epoch, or stream, so it is not added to the workload kinds (ring/rx/edge/device stay the wire kinds); it lives in the enrollment-devices registry (`/v1/admin/enroll-devices`), is listed on the Enrollment devices page (with its `device` metadata in the Device column) and counted in the Dashboard Phones tile, and is revocable there or from the pairing done banner (`DELETE /v1/admin/enroll-devices/<id>`) exactly like a workload revoke. The browser cannot report the user-set device name — the operator-facing `label` carries it (the pairing page suggests the detected model as the label placeholder). The Admin UI pairing card shows a live expiry countdown, auto-closes on expiry, and on success offers “View enrollment devices” (highlighting the phone’s row) and “Revoke phone”.

### `POST /ui-api/phone-login/challenge`

Phone-facing: issue a single-use Admin-UI sign-in nonce for a phone that
has the Admin UI permission (`admin_ui`). Rate-limited per IP.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `enroll_device_id` | string | yes · — | the phone's enrollment device id |

#### Response

`200` (`PhoneLoginChallengeResponse`): `nonce`, `expires_at` (unix s). `403` when the device is unknown, revoked, or lacks the Admin UI permission.

### `POST /ui-api/phone-login`

Phone-facing: verify the phone's Ed25519 signature over
`pilOt-phone-login:v1:<nonce>:<enroll_device_id>` and issue the signed UI
session cookie (same token as token login). Single-use nonce.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `enroll_device_id` | string | yes · — | the phone's enrollment device id |
| `signature` | string | yes · — | Ed25519 signature over the domain-separated challenge, hex128 |

#### Response

`200` (`UISessionResponse`): `authenticated: true`, `info` (`UIInfoResponse`), plus the session cookie. `401` for an unknown/expired challenge or failed signature verification.

### `GET /ui-api/phone-qr[?device=<id>]`

Admin-UI action (Enrollment devices page, header **Phone dashboard QR**
button): returns the scan-to-open URL for the phone webapp. Without
`device` it is the single shared dashboard link (`/pair`) — identity is
proven afterwards by signing, so the QR carries no identity or secret and
every enrolled phone can share it. With `?device=<id>` the link names
that phone (`/pair?device=<id>`, LAN-rewritten like the pairing URL) and
the webapp checks it against the browser’s enrolled identity.

#### Response

`200` (`PhoneQRResponse`): `url`, `device_id`, `label` (`device_id`/`label` empty for the shared link).

### `POST /ui-api/phone-data/challenge`

Phone-facing: issue a single-use nonce for reading the phone’s own record
(any active enrollment device). Rate-limited per IP.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `enroll_device_id` | string | yes · — | the phone's enrollment device id |

#### Response

`200` (`PhoneLoginChallengeResponse` shape): `nonce`, `expires_at`. `403` for an unknown or revoked device.

### `POST /ui-api/phone-data`

Phone-facing: verify the phone’s Ed25519 signature over
`pilOt-phone-data:v1:<nonce>:<enroll_device_id>` and return its own
enrollment record (`EnrollDevice`, docs/09 schema).

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `enroll_device_id` | string | yes · — | the phone's enrollment device id |
| `signature` | string | yes · — | Ed25519 signature over the domain-separated challenge, hex128 |

#### Response

`200`: the phone’s own `EnrollDevice` record. `401` for an unknown/expired challenge or failed signature verification.

### `GET /pair`

The standalone phone webapp (no admin session required; installable via
`/pair.webmanifest` + `/phone-icon.svg`): a phone opens it via the pairing
QR/link, enrolls itself by signing the pairing nonce (see
`POST /ui-api/pair/enroll`), and is auto-detected on later visits from its
on-device IndexedDB identity. The webapp has a collapsible sidebar with
three pages — **My phone** (own server-verified dashboard via
`POST /ui-api/phone-data`: enrollment record, Admin UI sign-in when
permitted, entry to peripheral enrollment), **Enroll a peripheral** (the
phone’s key authorizes ring/rx/edge/device enrollments over
`POST /v1/enroll/challenge` + `POST /v1/enroll`, peripheral keypair
generated in the browser; the page also offers Web Bluetooth browse/fetch
(Chrome/Edge over HTTPS — scan/pick a nearby BLE device, read its
advertisements and readable GATT characteristics, and enroll it with
those values as advertised `state`/`state_schema`), and **Pair /
Re-enroll** (the pairing-code form). An already-enrolled phone lands on My phone automatically;
enrollment/peripheral outcomes surface as auto-dismissing toasts (max 7
stacked). Opened with `?device=<id>` (a per-device QR link), the page
checks the parameter against the browser’s enrolled identity: a match
shows its own dashboard, a mismatch warns that the link belongs to a
different phone, and a browser with no enrolled identity is told to pair
afresh — dashboard actions always require signing with the on-device
private key. Identity is origin-bound (scheme+host+port of the enrollment
URL): the same phone key validates from any network where the server is
reachable, but the browser only finds its IndexedDB identity when opened
via the same origin it enrolled through.

### `POST /ui-api/sim/phones`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `label` | string | no · `sim phone` | operator-facing name |
| `kinds` | enum[] | no · all | kinds the phone may authorize |

#### Response

`201`: the whitelisted `EnrollDevice`; the private key stays server-side.

### `GET /ui-api/sim/phones`

#### Response

`200`: `phones` (active enrollment devices).

### `POST /ui-api/sim/enroll`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `kind` | enum | yes · — | `ring` \| `rx` \| `edge` \| `device` |
| `label` | string | yes · — | workload label |
| `phone_id` | string | yes · — | simulator phone (`POST /ui-api/sim/phones`) |
| `ring_id` | int | no · auto | ring only, 1–32 |
| `adapter` | object | no · `null` | device only (`driver`/`address`) |
| `device_type` | string | no · per kind | archetype (`light`/`fan`/`aircon`/`tv`/`speaker`/`monitor`/`device`) |
| `position` | object | no · auto grid | `{x,y,z}` metres |
| `state` / `state_schema` | object/array | no · catalog | advertised state values + schema |

#### Response

`201`: `SimNodeResponse` (`kind`, `workload_id`, `label`, `public_key`,
`enrollment_id`, `status`, `lease_id`, `request_id`).

### `GET /ui-api/sim/nodes`

#### Response

`200`: `nodes` (`SimNodeResponse[]`).

### `POST /ui-api/sim/link`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `rx_id` | int | yes · — | simulator rx workload id |
| `device_id` | int | yes · — | simulator device workload id |
| `on_select_action` | int | no · unchanged | device on-select action byte |

#### Response

`200`: the updated rx `Workload`.

### `POST /ui-api/sim/edge/connect`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `workload_id` | int | yes · — | simulator edge workload id |
| `ring_id` | int | yes · — | simulator ring workload id |

#### Response

`200`: `{connected, workload_id, ring_id, lease_id}`; completes a pending
ring lease proof over the edge stream when present.

### `POST /ui-api/sim/rx/connect`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `workload_id` | int | yes · — | simulator rx workload id |

#### Response

`200`: `{connected, workload_id}`.

### `POST /ui-api/sim/ring/ir`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `ring_id` | int | yes · — | simulator ring workload id |

#### Response

`200`: `{ring_id, ir_id, counter}` (advances the ring counter).

### `POST /ui-api/sim/rx/select`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `rx_id` | int | yes · — | connected simulator rx id |
| `ring_id` | int | yes · — | simulator ring id |

#### Response

`200`: `RxSelectResponse`; a bound result stores the session for commands.

### `POST /ui-api/sim/ring/command`

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `ring_id` | int | yes · — | simulator ring id with a bound session |
| `action` | int | yes · — | v0 action byte |
| `arg_hex` | hex | no · empty | action argument bytes |

#### Response

`200`: `CommandResultFrame`.

### `GET /ui-info`

Unauthenticated transport identity for pinning (`UIInfoResponse` below);
also returned inside UI session responses.

| Field | Type | Description |
|---|---|---|
| `version` | string | server version |
| `iss_pub` | hex64 | issuer public key rings pin |
| `tls` | bool | TLS listener enabled |
| `mtls` | bool | client certificates verified where presented |
| `tls_fingerprint` | string | SHA-256 server certificate fingerprint, when TLS |
| `cert_not_after` | int | unix seconds, when TLS |
| `sans` | string[] | certificate SANs, when TLS |
