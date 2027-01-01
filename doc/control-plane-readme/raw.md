# Control plane

The pilOt control-plane: the single backend that owns the ring registry,
mints signed leases, verifies ring signatures and routes authorized
actions to devices. The normative contract (endpoints, frames, crypto
rules) lives in [`docs/`](docs/00-overview.md).

**Implementation:** Go (`crypto/ed25519` stdlib; third-party deps are
`gin-gonic/gin` for HTTP routing, `gorilla/websocket` for streams,
`prometheus/client_golang` for metrics, `go.etcd.io/bbolt` for the
store). Serves HTTPS/WSS by default with a local PKI bundle
(auto-generated CA/server/admin-client certs, `--tls`), plus the embedded
admin UI at `/admin/`; `--tls=false` is plaintext for trusted
LAN/localhost only ([Admin UI & TLS](docs/14-admin-ui.md)).

## Run / test

```powershell
cd code\control-plane
go build -o control-plane.exe ./cmd/control-plane
.\control-plane.exe --port 8766 --log-level debug --db-path .\data\controlplane.db --log-path .\logs\controlplane.log   # BoltDB on PVC path; issuer seed in .\data\issuer.seed; TLS bundle in .\data\tls; slog to file (default stderr)
# Admin UI: https://localhost:8766/admin/  (compare cert fingerprint with the startup log)
go test ./...                     # unit + scenario integration (httptest + WS sim)
golangci-lint run ./...           # config: .golangci.yml (v2)
```

Issuer seed: `--iss-seed`/`CP_ISS_SEED` takes precedence; otherwise
`--iss-seed-file`/`CP_ISS_SEED_FILE` (default `<db-dir>/issuer.seed`,
else `./issuer.seed`) is loaded, or generated once and persisted as
mode-0600 hex64 on first start so restarts keep the same pinned
`iss_pub`. It never enters BoltDB (docs/13 NFR-SEC-02).

Logging is `log/slog` throughout (`--log-level debug|info|warn|error`,
default info): info = enrollments/leases/binds/revocations/stream
established, warn = denials/handshake rejects/revokes, error =
internal faults/adapter panics, debug = executed actions/link-stats.
No `fmt.Print*` anywhere in non-test code.

Observability endpoints (admin bearer token required, trusted LAN only):
`GET /metrics` (Prometheus — `pilot_http_*`, `pilot_ws_*`,
`pilot_enrollments_total`, `pilot_leases_total`, `pilot_binds_total`,
`pilot_commands_total`, `pilot_bindings_active`, plus standard
`go_*`/`process_*` collectors) and the standard Go debug suite under
`/debug/pprof/*` (goroutine/heap/block/mutex profiles, CPU profile,
trace) and `/debug/vars` (expvar). See `internal/debug/debug.go`.

Simulator actors (whitelisted enrollment phone, ring, rx, edge, device
adapter) live in `internal/sim_test.go` — test code only; core and
transport never import it.

## Responsibilities

- **Registry** — ring, rx, edge and device records; `ring_id` 1–32 (max
  32 rings per control-plane), per-ring `epoch`.
- **Lease issuer / verifier** — Ed25519 issuer keypair pinned on every
  node; fixed 84-byte LE lease payload (`version, ring_id, scopes, epoch,
  exp, lease_id, eph_pub, ir_key`) + 64-byte signature; challenge nonce
  16 bytes. See [`01-protocol-and-trust-chain.md`](./docs/01-protocol-and-trust-chain.md).
- **Rolling IR lookup** — `ir_id = Truncate64(HMAC-SHA256(ir_key, counter_u64_LE))`,
  trial HMAC over active leases × sliding window W=16. See
  [`02-rolling-ir-id.md`](./docs/02-rolling-ir-id.md).
- **Connection loop** — ring —IR→ rx —WSS→ control-plane —WSS→ edge
  grid (MCUs near the ring) —BLE→ ring. All control-plane interaction is
  layer-7 over Wi-Fi/LAN — HTTP/JSON for enrollment/operator calls,
  long-lived WSS streams for rx and edge. The control-plane has no direct
  BLE link; rx and edge are untrusted relays.
- **Device adapters** — Wiz / LIFX and other peripherals; only verified,
  control-plane-forwarded actions reach devices. Adapters are callables
  injected by the host (`Adapters{driver: fn}`); executed actions are
  recorded in `ControlPlane.ActionLog`.
- **Simulation hooks** — fake ring / rx / edge / device actors for lease
  mint, challenge/response, replay and expiry tests (`sim_test.go`).

## API

The contract (endpoints, frames, field tables, security invariants) lives
in **[`docs/09-control-plane-api.md`](./docs/09-control-plane-api.md)**;
edge selection in [`10-edge-routing.md`](./docs/10-edge-routing.md);
security contract in [`12-security-invariants.md`](./docs/12-security-invariants.md).
Summary:

- **HTTP/JSON** (`/v1/...`): operator enrollment-device whitelist,
  enroll challenge + submit/poll, workloads list/get/patch/revoke,
  `POST /v1/rx/select` test fallback, health.
- **WSS streams**: `/v1/stream/rx` and `/v1/stream/edge`; nodes authenticate
  by signing the `SYN-ACK` nonce with their enrolled identity key.
- **Connect** (authorized per connection): IR only selects — `ir_select`
  (rolling id) initiates a session with the rx's linked device; the first
  select runs trial-HMAC → bind `challenge` on the selected edge stream →
  edge BLE→ring → ring signs → stream binds to `(rx, ring, lease, device,
  session)`. Commands after binding come from the ring over BLE (edge
  relays them with a session tag); the binding ends at session end, lease
  expiry/revoke, ring/device change, or 60 s without an accepted frame.
- **Actions u8**: `0x00 none` (select only), `0x01 on`, `0x02 off`,
  `0x03 toggle`, `0x04 dim`, `0xFF end`; rest reserved.

## Layout

```
code/control-plane/
  go.mod / go.sum      module github.com/pointflick/control-plane (gin, gorilla/websocket, prometheus, bbolt)
  client/              shared typed HTTP/WS client (simulators + tooling)
  .golangci.yml        lint config (v2, reasonable-not-strict)
  cmd/control-plane/   entry point: flags, listener, graceful shutdown
  internal/
    model/             record types, constants, device placement/state catalog + validation helpers
  pilOt.project.json   dev-board project manifest (build/run/open the Admin UI from the IDE project view)
    metrics/           Prometheus registry + pilot_* collectors (own module)
    crypto/            canonical enrollment bytes, digests, signing messages, session tags
    admin/             editable device-type catalog + simulation defaults (schemas/state/placement)
    adminui/           embedded admin UI assets (ui/js/*, ui/css/*) served at /admin/
    tlsconf/           local PKI generation/loading (CA, server + admin client certs)
    middleware/        gin auth (admin token / mTLS cert / enroll-device / workload) + HTTP rate limiting
    ratelimit/         per-key token buckets
    utils/             common helpers (rand/time/MaxBodyBytes), panic-safe goroutines, typed API errors
    debug/             /debug/pprof/* + expvar mux (admin-gated by server)
    db/                BoltDB Store (PVC file; leader opens, standby after promotion)
    core.go            ControlPlane state, construction, execution, health
    registry.go        workload CRUD (deep copies), edge selection
    enroll.go          whitelist, proof challenge, submit, registration
    lease.go           lease mint + proof exchange (84B payload)
    session.go         rolling-IR select/bind, bound commands, expiry, revoke
    server.go          HTTP routing/handlers (docs/09) + /metrics, /debug gates, /ui-info
    server_sim.go      admin UI session + simulator handlers (/ui-api/*)
    sim.go             in-process simulator actors (phones/ring/rx/edge) for the admin UI
    ws.go              WS upgrade, signed handshake, frame dispatch
    adapters.go        DeviceAdapter seam (per-driver files land here)
    state.go           internal bookkeeping types (nonce/link records)
    sim_test.go        simulator actors: phone, ring, rx, edge, device
    core_test.go       unit tests (digest/tag, rate limiter, whitelist)
    server_test.go     core flow test with fake transports (verbose fingerprints)
    scenario_test.go   end-to-end enroll-ring/connect-rx integration test
    db/store_test.go   restart restore through AttachStore (see test.md)
    metrics/metrics_test.go  /metrics + /debug endpoints (auth gates, series)
  docs/                operation docs (00 overview, 01 trust chain, 02 rolling IR,
                       03 enrollment, 05 plan, 09 API, 10 routing, 12 security)
```

Future expansion seams (skeletons in place): `adapters_wiz.go` /
`adapters_lifx.go` / `adapters_http.go` implement `DeviceAdapter`;
splitting the root `internal` files into sub-packages waits until a
second consumer needs them (single mutex by design). Test map, flow
coverage, current status and known gaps: [`test.md`](./test.md) —
keep it current with the code/tests.

## Status

- [x] API + security documentation (`docs/09`, `docs/12`)
- [x] Go implementation: HTTP enrollment/workloads + operator whitelist,
  signed-handshake WSS streams, lease mint/proof, rolling-IR bind,
  tagged bound commands, revocation, rate buckets
- [x] Simulator actors + scenario integration test (`go test ./...`)
- [x] BoltDB persistence (`--db-path` on PVC; write-through + restore,
  counter reserves, online backup API) — see [`test.md`](./test.md)
- [x] TLS listener + mTLS-aware admin auth + embedded admin UI
  (`/admin/`, simulator lab) — [Admin UI & TLS](docs/14-admin-ui.md)
- [ ] HA leader election, snapshot shipping,
  WebAuthn passkeys, vendor device adapters (see `test.md` gaps)

## Related

- [Control-plane API (v1)](./docs/09-control-plane-api.md)
- [Protocol & trust chain](./docs/01-protocol-and-trust-chain.md)
- [Enrollment](./docs/03-enrollment.md)
- [Security invariants](./docs/12-security-invariants.md)
- [Non-functional requirements](./docs/13-non-functional-requirements.md)
- [Tests & implementation status](./test.md)
- [System overview](./docs/00-overview.md)
- [Plan & open decisions](./docs/05-plan-and-open-decisions.md)
- [Project manager](../docs/07-project-manager.md)
