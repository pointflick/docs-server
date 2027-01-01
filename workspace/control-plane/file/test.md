# Tests & implementation status

Purpose: where every test lives, which flow each one covers, what is
implemented today, and what is left. Keep this file current in the same
change as the code/tests it describes. Conventions: `AGENTS.md` in this
folder; contract: [`docs/09-control-plane-api.md`](docs/09-control-plane-api.md).

Run everything:

```powershell
go test ./...            # unit + scenario + db + metrics
go test ./internal/ -run TestCoreFlow -v   # trace one flow with t.Logf steps
go vet ./... ; golangci-lint run ./...     # must stay 0 issues
```

All tests are in the external test package (`controlplane_test`, resp.
`db_test`): they drive the public API and the shared `client/` package,
assert errors with `errors.Is`/`errors.As`, and log flow steps with
`t.Logf` (visible under `-v`).

## Test map — where is what

| file | kind | covers |
|---|---|---|
| `internal/core_test.go` | unit (pure logic) | enrollment digest + session-tag determinism/binding; rate limiter buckets; `EnrollChallenge` whitelist rejection (`errors.Is(ErrDeviceNotWhitelisted)`, status via `errors.As`) |
| `internal/server_test.go` | core flow, fake transports | **the whole docs/09 scenario at logic level, no sockets** — see flow table below; fakes: `fakeEdgeTransport` (captures challenges), `fakeRxNotifier` (expiry events), `SimDevice` behind the `DeviceAdapter` interface (`RegisterAdapter`) |
| `internal/scenario_test.go` | end-to-end HTTP+WS | same scenario over real HTTP/WS via `client/`: whitelist phone → enroll device/rx/edge → link rx→device → ring lease via edge → signed handshakes → ir_select bind → bound command → duplicate replay → revoke mid-session (`session_expired`) → health; plus unwhitelisted-challenge and admin-auth negatives |
| `internal/sim_test.go` | simulator actors (not a test itself) | `Phone` (whitelisted enrollment device: challenge + proof signing), `Ring` (lease verify, rolling ids, challenge signing, command tags), `SimRx`/`SimEdge` (WS clients; edge relays BLE hop in-process), `SimDevice` (wiz adapter fake), `enrollNode` helper |
| `internal/db/store_test.go` | restart integration | whitelist + device enrollment survive a full restart: shutdown → reopen BoltDB → fresh core `AttachStore` → workloads/enroll-devices restored |
| `internal/db/db_test.go` | store unit | BoltDB round-trip (workloads incl. `id_pub`, enroll devices, leases + counter reserve, meta, command results), reopen persistence, `BackupTo` snapshot opens standalone |
| `internal/metrics/metrics_test.go` | observability | `/metrics` + `/debug/pprof/*` + `/debug/vars`: 401 unauthenticated, 200 with admin token; `pilot_http_*` and standard `go_*`/`process_*` series present |
| `cmd/control-plane/main_test.go` | startup config | issuer seed file: first start generates 0600 hex64, restart reloads identical seed, invalid file rejected, default seed path beside `--db-path` |
| `internal/ratelimit_http_test.go` | transport rate limits | gin middleware buckets: enroll challenge burst -> 429 + `Retry-After`, unknown device skips bucket (403), rx select burst shared per rx identity |
| `internal/utils/goroutine_test.go` | panic boundary | `utils.Go`/`utils.Recover` recover panics, log `panic recovered` at error level with goroutine name/panic value, and let normal work run |
| `internal/middleware/middleware_test.go` | middleware unit | `AdminRequired` X-Admin-Token/Bearer, `EnrollDeviceRequired` active vs unknown vs malformed, `WorkloadAuth` rx select identity, `RateLimit` 429 + `Retry-After` |
| `internal/model/helpers_test.go` | model helpers | kind validity/allowed lists, scope mask, action validation, workload and command keys |
| `internal/model/device_test.go` | device state | `StateValue` JSON round-trip (number/string/bool), schema validation (range/enum/kind/unknown), position finiteness |
| `internal/admin/device_types_test.go` | editable catalog | catalog integrity (unique props, valid kinds/ranges/enums, defaults validate + only advertised keys), `SpecFor` resolution, default-state merge immutability, default placement grid (rings unplaced) |
| `internal/adminui_sim_test.go` | admin UI simulator flow | `/ui-api/*` session login → sim phone → enroll light device (type/position/state asserted)/rx/edge/ring → link → edge lease activation → rx select bind (`on_select` toggles sim device) → bound command mirrored into advertised state; out-of-range state patch rejected |
| `internal/tlsconf/tlsconf_test.go` | TLS bundle | CA/server/admin-client generation is idempotent (stable fingerprint, 0600 keys), mTLS handshake verifies the presented client certificate |
| `internal/middleware/certauth_test.go` | cert auth | `AdminAuth` accepts a verified client-cert chain or the admin token, rejects neither-present |

## Flow coverage — docs/09 scenario, step by step

Scenario: *enroll a ring, then connect an rx*
([API doc](docs/09-control-plane-api.md#scenario-enroll-a-ring-then-connect-an-rx)).

| scenario step | core-level (`server_test.go`) | end-to-end (`scenario_test.go`) |
|---|---|---|
| 1. Whitelist enrollment phone (operator API) | `CreateEnrollDevice` direct | `POST /v1/admin/enroll-devices` via client |
| 2. `EnrollChallenge` + proof per submission | **called directly** (`cp.EnrollChallenge`), incl. unknown-device negative and digest-mismatch proof rejection | via `Phone.AuthorizeDigest` over HTTP |
| 3. Enroll device (keyless) / rx / edge (signed) | `SubmitEnroll` direct | `POST /v1/enroll` via client |
| 4. Link rx→device, `on_select` (PATCH) | `PatchWorkload` direct | `PATCH /v1/admin/workloads/…` via client |
| 5. Ring lease: request → BLE → proof | `LeaseRequest`/`LeaseProof` direct (proof via phone challenge) | edge WS `lease_request` → relay → `lease_proof` → `lease_ack` |
| 6. Stream handshakes (SYN/SYN-ACK/ACK) | n/a (transport; covered e2e) | rx + edge clients, signed ACK |
| 7. `ir_select` → bind challenge (edge→BLE→ring signs) | `BeginSelect` + fake `EdgeTransport` capture + `CompleteChallenge`; `on_select` executed | rx WS `ir_select` → edge pump relays → `select_result{bound}` |
| 8. Bound commands (ring→BLE→edge→device) | sequence over the bound session: power-on, up/down (`ActionDim` + arg), left/right (`ActionToggle`), select (`ActionEnd`) — each tag verified by core, device state/call-count logged per `STEP 7.x` | edge WS `command` → `command_result{authorized}` |
| 9. Duplicate seq replays, never re-executes | same frame twice, adapter call count frozen | same, over WS |
| 10. Revoke mid-session, command denied | `EndBinding` (FIN) + notifier event; post-FIN command `denied` | admin revoke → `session_expired` pushed to rx, next command `denied` |
| 11. Expired challenge discarded | `ExpiresAt` in past → `CompleteChallenge` returns `expired` | — (HTTP/WS timing; see gaps) |

Other flows covered wherever they naturally occur: health/admin-auth
negatives (scenario + metrics tests), whitelist rejection (core unit),
proof digest binding (server_test step 3), store restore (store_test),
backup snapshot open (db_test).

## Implemented today (and where)

| area | status | where |
|---|---|---|
| HTTP API (gin `/v1` + `/v1/enroll` + gated `/v1/admin`) | done | `internal/server.go` |
| WS streams (signed handshake, FIN/RST/PING, rate limits) | done | `internal/ws.go` |
| Enrollment whitelist + proof challenge/submit/poll | done | `internal/enroll.go` |
| Lease mint/proof, rolling-IR trial-HMAC (W=16) | done | `internal/lease.go`, `internal/session.go` |
| Bind sessions, tagged commands, exactly-once cache, revoke/epoch, idle expiry loop (cmd ticker) | done | `internal/session.go`, `cmd/control-plane/main.go` |
| Device adapters (interface + func registry) | seam done, drivers pending | `internal/adapters.go` |
| Persistence (BoltDB write-through + restore + counter reserves + command records) | done | `internal/db/`, `AttachStore` in `internal/core.go` |
| Observability (`slog`/log-path, Prometheus, pprof/expvar gated) | done | `internal/metrics/`, `internal/debug/` |
| Shared client (typed HTTP + WS handshake) | done | `client/client.go` |
| Simulator actors (phone/ring/rx/edge/device) | done | `internal/sim_test.go` |

## Left to do (known gaps, in rough order)

- **HA/leader election + deployment**: Lease-based election, readiness
  gating on leadership, WS drain on shutdown (hijacked conns are not yet
  registry-drained), k8s manifests/probes. Store seam is ready.
- **Snapshot shipping automation**: `db.BackupTo` exists; the timer/
  lease-event shipping loop and restore drill do not.
- **TLS termination**: workshop runs plaintext HTTP/WS on the bind
  address; production puts TLS in front (docs/12 §9.1, docs/13 NFR-SEC-05).
- **Passkey form factor**: enrollment proof is an Ed25519 device-key
  signature stand-in; WebAuthn assertion support is future work
  (docs/12 Threat 1.2).
- **Test gaps**: bind-idle expiry via ticker (only challenge expiry is
  asserted); forged-tag / bad-challenge-signature denials at core level;
  unknown `ir_id` and `no_device_linked` binds; lease expiry + re-mint
  end-to-end; multi-edge selection (two edges, strongest wins); rx
  reconnect + rebind after `session_expired`; HTTP ring enrollment via
  `POST /v1/enroll` (scenario uses the edge lease path); `pilot_binds/
  commands/leases` series assertions in metrics test.
- **Device drivers**: wiz/lifx/http adapters behind `DeviceAdapter`.
- **SLA/SLO targets**: latency/error-budget numbers marked TBC in
  `docs/13-non-functional-requirements.md` until measured in production.
