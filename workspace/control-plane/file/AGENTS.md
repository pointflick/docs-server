# Control-plane — agent & engineering conventions

Scope: everything under `code/control-plane/`. This file supplements the
root `AGENTS.md` (docs style, ring numbers) with the Go implementation
conventions for this module. Contract docs live in `docs/` (`09` API,
`01` crypto, `12` security, `13` NFRs) — code follows them, present tense.

## Stack & dependencies

- Go (version in `go.mod`), stdlib-first. Third-party deps are exactly:
  `gin-gonic/gin` (HTTP routing), `gorilla/websocket` (streams),
  `prometheus/client_golang` (metrics), `go.etcd.io/bbolt` (store),
  `github.com/pkg/errors` (error wrapping). No other deps without a
  stated reason; no cgo.
- Run/format/lint: `gofmt`, `go vet ./...`, `golangci-lint run ./...`
  (config `.golangci.yml`, v2, reasonable-not-strict — must stay at
  0 issues), `go test ./...`.
- GoLand/corner installs: standard SDK at `C:\Program Files\Go` on PATH;
  `go.work` at the pilOt root (`use ./code/control-plane`) so opening
  either root resolves module `github.com/pointflick/control-plane`. No pinned
  toolchains in `.idea` workspace files.

## Layout & hierarchy

```
cmd/control-plane/   entry point only: flags/env, slog setup, listener,
                     graceful shutdown, expiry ticker. No logic.
client/              shared typed HTTP/WS client (simulators, tooling)
internal/
  model/       types.go records; constants.go kinds/statuses/scopes/caps/TTLs;
               helpers.go kind/action/scope/key helpers; wss.go frames;
               http.go request/response schemas
  utils/       common.go (rand/time/itoa/limits), goroutine.go panic boundary,
               errors.go (sentinels + Error)
  crypto/      canonical enrollment bytes, digests, signing messages, session tags
  admin/       editable device-type catalog + simulation defaults (schemas/default state/placement)
  adminui/     embedded admin UI assets (ui/js/util+icons+app+playground, ui/css; served at /admin/)
  tlsconf/     local PKI: CA + server/admin-client cert generation and loading
  middleware/  gin middleware: admin token/mTLS-cert, enroll-device/workload auth + HTTP rate limits
  ratelimit/   token buckets
  debug/       /debug/pprof + expvar mux (gated by caller)
  metrics/     Prometheus registry + pilot_* collectors
  db/          BoltDB Store (PVC file; leader opens, standby on promotion)
  *.go         package controlplane: stateful composition + transport —
               core (state/execute/health), registry, enroll, lease,
               session (select/bind/commands), server (HTTP/gin + /ui-info),
               server_sim (UI session/simulator handlers), sim (in-process
               simulator actors), ws (streams), adapters (DeviceAdapter seam), state
```

Future seams (skeletons in place, implement when needed):
`adapters_wiz.go`/`adapters_lifx.go`/`adapters_http.go` implement
`DeviceAdapter`; `db` gains backup shipping; splitting the root
`internal` files into sub-packages only when a second consumer appears.

## Formatting & comments

- `gofmt` always. Struct literals: **one field per line** (no
  `Foo{A: 1, B: 2, C: 3}` packed rows).
- Exported identifiers get doc comments starting with the name.
- Non-trivial flows get numbered `Steps:` comment blocks (1. … 2. …)
  at the top of the function/block — readability for reviewers beats
  brevity. File headers state purpose + doc refs.
- No `fmt.Print*` anywhere in non-test code. Output goes through
  `slog` or return values.

## Errors

- Sentinels live in `internal/utils/errors.go` (`ErrBadRequest`,
  `ErrProofInvalid`, … — wire code is the sentinel's `Error()` string).
  Build failures with `utils.Newf(http.StatusX, utils.ErrY, format, …)`;
  it wraps the sentinel so `errors.Is(err, utils.ErrY)` works.
- Compare with `errors.Is` / extract with `errors.AsType[*utils.Error](err)`.
  **Never** `err.(*utils.Error)` type assertions, never compare
  `err.Error()` strings.
- Context at layer boundaries with `github.com/pkg/errors`:
  `pkgerrors.Wrap(err, "load workloads")` (aliased import where std
  `errors` is also needed). Do not hand-roll wrap helpers.
- HTTP statuses are `net/http` constants (`http.StatusBadRequest`, …),
  never numeric literals. Other magic numbers become named consts
  (`model.MaxRingID`, `model.CounterReserveBlock`, TTL consts in
  `model/constants.go`, `utils.MaxBodyBytes`).
- Magic strings are constants: kinds/statuses/scopes in
  `internal/model/constants.go`, frame types as `model.Frame*`,
  error codes as the utils sentinels above. Tests use the same
  constants (wire literals only where asserting the wire format itself).

## Typed models (no `any` sprawl)

- All wire shapes are structs in `internal/model` (`wss.go` frames,
  `http.go` schemas, `types.go` records). Core methods return/accept
  typed structs, never `map[string]any` responses.
- `any` is allowed only at generic codec seams: `SendJSON`, `bindJSON`,
  client `do`/`Send`/`Recv`, `ErrorFrame.Ref` (int|string union), and
  the explicit `device_id: null` unlink body. Everything else is typed.
- Responses omit via `omitempty` pointers/slices; JSON tags are the
  contract — `IDPub` stays `json:"-"` on the wire type (storage uses a
  shadow struct in `internal/db`).

## HTTP routing (gin)

- Engine built in `Server.routes()`; groups mirror the trust boundary:
  - `v1 := r.Group("/v1")` — health, rx/select fallback, streams.
  - `enroll := v1.Group("/enroll")` — device-proof authenticated
    (`POST /challenge`, `POST ""`).
  - `admin := v1.Group("/admin", adminRequired)` — **all** privileged
    routes live here: enroll-device whitelist CRUD, enrollment status,
    workload list/get/patch/revoke. Admin routes never hang off the
    public groups.
- `/metrics` and `/debug/*` are top-level but admin-gated the same way.
- Middleware order: recovery (slog + JSON 500) → metrics observer →
  HTTP rate limit (`internal/middleware/ratelimit.go`, bucket chosen by
  route path, key taken from the payload/header identity) → route.
  Route auth lives in `internal/middleware`: `AdminRequired` (admin
  token), `EnrollDeviceRequired` (approved whitelisted enrollment
  device id from the payload), `WorkloadAuth` (workload identity via
  extractor, e.g. rx select). Handlers bind typed request models via
  `bindJSON` (64 KiB cap, `utils.MaxBodyBytes`), and every error exits
  through `writeErr` (single `errors.As` translation to
  `model.ErrorResponse`). Stream frame buckets stay in `ws.go`.
- Every spawned goroutine goes through `utils.Go` (and long-lived loops
  wrap each iteration with `utils.Recover`); panics log as error with a
  stack instead of terminating the process.
- Shared checks/keys live in `internal/model/helpers.go`
  (`IsValidKind`, `KindsValid`, `KindAllowed`, `IsValidAction`,
  `ScopeMask`, `HasScope`, `WorkloadKey`, `CommandKey`); don't
  hand-roll those loops or key strings.

## Logging (slog)

- One logger, configured in `cmd` (`--log-level`, `[--log-path]` file
  append or stderr default), shared into the core as `ControlPlane.Log`.
- Levels: **info** = enrollments, leases, binds, revocations, stream
  established, store attach; **warn** = denials, handshake rejects,
  rate limits; **error** = internal faults, persist failures, adapter
  panics; **debug** = executed actions, link-stats, hot-path detail.
- Structured attrs (`"kind", …`), no string-built log lines.

## Interfaces, mocks & tests

- External test package only: `package controlplane_test`
  (`{mod}_test` convention) in `internal/`; package-local tests live
  with their package (`internal/db/*_test.go`, `internal/metrics/*_test.go`).
  Tests assert with `errors.Is`/`errors.As`, never string matching on
  errors, and trace flows with `t.Logf` step lines.
- Core seams swapped in tests (fakes in `server_test.go` / `sim_test.go`):
  - `DeviceAdapter` interface (adapters.go) — `RegisterAdapter`;
    `AdapterFunc` map remains for simple funcs. Fakes: `SimDevice`.
  - `EdgeTransport` — captures `ChallengeFrame`s (fakeEdgeTransport).
  - `RxNotifier` — records binding expirations (fakeRxNotifier).
  - `db.Store` — nil = in-memory; BoltDB temp file in tests.
- The docs/09 scenario (`enroll a ring, then connect an rx`) is covered
  twice: over real HTTP+WS via `client/` (`scenario_test.go`) and at
  core level with the fakes above (`server_test.go`, incl. direct
  `EnrollChallenge` calls, proof-binding and expiry negatives).
  Simulator actors (phone/ring/rx/edge) live in `sim_test.go` and only
  ever talk through `client/`; the ring has no network stack (edge
  relays in-process), matching the real topology.

## Persistence & observability

- Durable state goes through `db.Store` on every mutation (write-through
  helpers in `core.go`); `AttachStore` at startup restores it. Anything
  not in the durable list in `core.go` (proof nonces, pending mints,
  link stats, bindings, rate buckets) is ephemeral by design and
  fails closed on restart. Rolling counters persist via block reserves.
- `iss_priv` never enters the store (env/seed in cmd, or the 0600
  `--iss-seed-file` default `<db-dir>/issuer.seed` generated once and
  reused across restarts; KMS later);
  `ir_key` inside stored leases relies on volume encryption (docs/13).
- Metrics names/labels: see `internal/metrics` header. Debug/metrics
  endpoints are admin-gated — never mount them unauthenticated.
