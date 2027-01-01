# Non-functional requirements

Purpose: every non-functional requirement for the control-plane —
availability/durability SLOs, capacity, performance, security,
observability, operability — in one register. Each row is
`ID | Requirement | Target | Measurement | Status`; unset targets are
`TBC` placeholders to fill before a production deployment promises them.
Settled decisions live in [Plan & open decisions](05-plan-and-open-decisions.md);
security threats in
{% link 12-security-invariants#9-unguarded-threats-recommendations "Security invariants §9" %};
endpoint contracts in [Control-plane API](09-control-plane-api.md) are
unchanged by anything here.

Terms: **SLI** = measured indicator (e.g. successful selects / total
selects), **SLO** = target on an SLI over a window, **SLA** = the
externally promised SLO (credits/remedies attached), **error budget** =
allowed bad events inside the window before the SLO is breached,
**RTO** = time to restore service, **RPO** = maximum data-loss age.
Targets marked *default* are configurable starting points, not promises.

## Reliability & availability (SLO)

| ID | Requirement | Target | Measurement | Status |
|---|---|---|---|---|
| NFR-AVL-01 | Service availability, HA tier (2 replicas, leader+standby) | ≥ 99.9 % monthly, excl. planned maintenance | `/v1/health` + WS established success, 30 d window | set |
| NFR-AVL-02 | Service availability, single-replica tier | best effort (pod restart is the recovery path) | — | set |
| NFR-AVL-03 | Error budget for NFR-AVL-01 | ≈ 43 min/month unavailability | derived from NFR-AVL-01 | set (derived) |
| NFR-AVL-04 | Select/bind success ratio (SLI candidate) | TBC | `select_result` bound / total, `pilot_binds_total` | TBC |
| NFR-AVL-05 | Command success ratio (SLI candidate) | TBC | `pilot_commands_total` authorized+denied | TBC |
| NFR-AVL-06 | SLA (external promise, remedies) | TBC — no SLA is offered until an SLO is measured in production | contract | TBC |

## Durability & disaster recovery

| ID | Requirement | Target | Measurement | Status |
|---|---|---|---|---|
| NFR-DUR-01 | RTO, pod crash, volume intact | < 2 min (Lease expiry + promotion + attach) | drills + deploy logs | set |
| NFR-DUR-02 | RTO, node loss, volume intact | < 10 min (volume reattach dominates) | drills | set |
| NFR-DUR-03 | RTO, corruption / volume loss | snapshot restore + client reconnect; drill-measured | restore drill log | TBC (drill) |
| NFR-DUR-04 | RPO, registry/leases snapshots | ≤ 1 h (*default* interval) | snapshot timestamps | set |
| NFR-DUR-05 | RPO, rolling-counter reserve | ≤ 5 min (*default*); counters never reuse | reserve high-water age | set |
| NFR-DUR-06 | Durability of acknowledged writes | enrollments/lease activations survive pod crash (fsynced commit before ack) | crash tests | set |
| NFR-DUR-07 | Consistency | single leader writer; registry reads leader-linearizable; rolling accepts serializable per lease | design + leader fencing | set |
| NFR-DUR-08 | Backups | online BoltDB snapshots to a separate failure domain; 7 daily + 4 weekly (*defaults*); quarterly restore drill (test-open + counts) | drill records | set |

## Performance

| ID | Requirement | Target | Measurement | Status |
|---|---|---|---|---|
| NFR-PRF-01 | HTTP API latency (p95) | TBC | `pilot_http_request_duration_seconds` | TBC |
| NFR-PRF-02 | `ir_select` → bound latency (p95, incl. edge/BLE relay) | TBC | bind timing logs / client timing | TBC |
| NFR-PRF-03 | Bound-command latency (p95) | TBC | `command` → `command_result` timing | TBC |
| NFR-PRF-04 | Throughput ceilings (enforced) | rate-limit defaults in [Errors & limits](09-control-plane-api.md#errors-limits) | `429` counts | set (configurable) |
| NFR-PRF-05 | Trial-HMAC select cost | ≤ 512 HMAC/select at protocol caps | code/docs/02 | set |

## Capacity & scalability

Protocol caps bind first (docs/09, docs/01): ≤ 32 rings, ring ids
1–32, ≤ 255 per other kind. The workload is human-rate (mints,
selects, toggles), so one small pod is ample headroom:

| ID | Requirement | Target (*defaults*) | Measurement | Status |
|---|---|---|---|---|
| NFR-CAP-01 | Rings per control-plane | ≤ 32 (protocol cap) | registry count | set |
| NFR-CAP-02 | Workloads per kind | ≤ 255 (ring excepted) | registry count | set |
| NFR-CAP-03 | CPU request/limit | 100m / 500m | k8s metrics | set (default) |
| NFR-CAP-04 | Memory request/limit | 128 Mi / 512 Mi | k8s metrics | set (default) |
| NFR-CAP-05 | Storage | 1 Gi PVC; BoltDB ≪ 10 MB at caps | PVC usage | set (default) |
| NFR-CAP-06 | Long-lived WS streams | dozens–hundreds (rx + edge per site) | `pilot_ws_connections_active` | TBC (load test) |
| NFR-CAP-07 | Horizontal scale-out | single leader by design; no HPA writes tier | topology review | set |

## Security

Normative threats and invariants live in
{% link 12-security-invariants "Security invariants" %} — this section
only registers the non-functional targets around them.

| ID | Requirement | Target | Measurement | Status |
|---|---|---|---|---|
| NFR-SEC-01 | Threat coverage | every lifecycle stage in docs/12 has ≥1 guarded/accepted threat or a tracked recommendation | docs/12 threat map | set |
| NFR-SEC-02 | Secret handling | `iss_priv` never in the database (0600 seed file, env seed, or KMS sign-only); `ir_key` encrypted at rest | review + config audit | set |
| NFR-SEC-03 | Debug/metrics exposure | `/metrics`, `/debug/*` admin-gated, trusted-LAN only | auth checks (tests) | set |
| NFR-SEC-04 | Dependency vulnerability SLA | TBC (e.g. critical CVE patch window) | `govulncheck` in CI | TBC |
| NFR-SEC-05 | TLS for API/streams in production | in-process TLS listener (auto-generated local PKI or operator certs); mTLS client certs verified where presented; admin UI served over the same listener (`14-admin-ui`) | startup fingerprint + TLS/mTLS handshake tests | set |

## Observability

| ID | Requirement | Target | Measurement | Status |
|---|---|---|---|---|
| NFR-OBS-01 | Structured logs | `slog` everywhere; levels per README (info/warn/error/debug) | log review | set |
| NFR-OBS-02 | Metrics endpoint | `/metrics` (Prometheus `pilot_*` + `go_*`/`process_*`) | scrape checks | set |
| NFR-OBS-03 | Debug endpoints | `/debug/pprof/*`, `/debug/vars` (admin-gated) | tests | set |
| NFR-OBS-04 | Alert thresholds (error budget burn, RTO breaches, backup staleness) | TBC | alert rules | TBC |
| NFR-OBS-05 | Dashboards | TBC | — | TBC |

## Deployability & operability

| ID | Requirement | Target | Measurement | Status |
|---|---|---|---|---|
| NFR-OPS-01 | Graceful shutdown | stop accepting, drain WS conns, exit; signal-bounded (5 s shutdown budget in cmd) | deploy logs | set |
| NFR-OPS-02 | Health/readiness | `/v1/health` liveness always; readiness gated on leadership (HA tier) | probes | set |
| NFR-OPS-03 | Config via flags/env | host/port, admin token, issuer seed / seed file, log level | docs/README runbook | set |
| NFR-OPS-04 | Rollback | TBC (previous image + snapshot restore) | release records | TBC |
| NFR-OPS-05 | Upgrade window (HA tier) | TBC (rolling, brief 2-pod overlap, streams drain) | upgrade rehearsal | TBC |

## Compatibility & maintainability

| ID | Requirement | Target | Measurement | Status |
|---|---|---|---|---|
| NFR-CMP-01 | Wire protocol version | `/v1/` path versioning; payloads carry no version field | docs/09 | set |
| NFR-CMP-02 | Go version support | TBC (current toolchain in go.mod) | CI matrix | TBC |
| NFR-MNT-01 | Tests green | `go test ./...` passes (unit + scenario) | CI | set |
| NFR-MNT-02 | Lint clean | `golangci-lint run ./...` 0 issues (`.golangci.yml`) | CI | set |
| NFR-MNT-03 | Test coverage floor | TBC | coverage report | TBC |

## Deployment tiers

| tier | replicas | store | writer | use |
|---|---|---|---|---|
| Development | 1 | BoltDB on ephemeral/emptyDir or PVC | the only pod | local tests, workshops |
| Single-node home | 1 | BoltDB on PVC (no server process) | the only pod | one-node k8s (k3s-class) |
| HA | 2 | BoltDB on one PVC, opened by the leader only | Lease-elected leader | production availability target |

The standby is warm but not serving: readiness fails until it wins the
k8s Lease, so service traffic reaches only the leader. Renewal lapse
triggers promotion; the standby then mounts/opens the same BoltDB file
(single writer preserved — two processes on one file corrupt it, and a
shared RWX mount does not make concurrent writes safe).

## Failure modes & recovery

| failure | detection | recovery | data impact |
|---|---|---|---|
| Pod crash / OOMKill | k8s restart; Lease lapse | standby promotes (above); clients reconnect+re-bind | none (same file) |
| Node loss | Lease lapse + volume reattach | as above, slower attach | none (same volume) |
| BoltDB corruption / volume loss | open failure, checksum drill | restore latest snapshot, restart; rings re-mint leases, devices may re-enroll | lose up to RPO window |
| Stale/corrupt backup | quarterly restore drill, snapshot checksums | fall back to previous snapshot; alert | larger RPO until next good snapshot |
| Split brain (two leaders) | Lease is the fence: only holder opens the store and passes readiness | stale leader fails readiness, drains WS, exits serving | none while fencing holds |
| Clock skew | `exp` checks server-side (docs/12 Threat 7.3) | NTP on nodes; monotonic timers inside the process | lease validity window shifts, never safety |
| API-server / etcd outage | — (store is local) | none needed; control-plane keeps enrolling/serving | none (Lease renewals stall; last leader keeps serving until its lease expires, then fails closed) |

Client-side recovery is already specified: reconnect with 1 s→60 s
backoff + jitter, re-run the signed handshake from `SYN`, re-select to
re-bind (docs/09). A bound command interrupted by failover is retried
by the user/ring after re-bind; exactly-once across the failover is
bounded by the command-result record retention (docs/12 §6).

## What is deliberately not required

- **Synchronous cross-volume replication.** Snapshot shipping bounds
  loss to the RPO above; synchronous log shipping is bespoke complexity
  reserved for a future requirement.
- **Active-active writes.** Cross-pod rx↔edge routing would need an
  internal bus and replicated session state for no user benefit.
- **Zero-downtime deploys at 1 replica.** Rolling updates briefly run
  old+new pods; existing streams drain on the old pod, new ones land on
  the new. Planned maintenance is excluded from the availability target.

Related concepts:
{% link 12-security-invariants "Security invariants" %}
{% link 05-plan-and-open-decisions "Plan & open decisions" %}
{% link 09-control-plane-api#errors-limits "Rate limits & error codes" %}
