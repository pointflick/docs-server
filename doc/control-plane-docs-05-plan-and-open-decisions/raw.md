# Plan & open decisions

Purpose: build order, settled design decisions (present tense), and the
open items that still need a choice.

## Build order

1. **Documentation server** (`../../dev-board/`) — sweep, compile, search. *(done, v1)*
2. **Control-plane skeleton** (Go) — registry, lease issuer/verifier,
   connect resolver, device adapters (Wiz/LIFX), simulation hooks.
   API: [09-control-plane-api.md](09-control-plane-api.md). Workspace
   placeholder `code/control-plane/` (README + ORGANIZATION.yaml) exists;
   Go is not on PATH yet, so the module is not started.
3. **Simulations** — fake ring / rx / edge / device actors exercising lease
   mint, connect challenge/response, rolling-ID window, replay and expiry
   rejection.
4. **Ring firmware** (C/C++) — BLE GATT, Ed25519 ephemeral pair, IR TX
   with rolling ID, BMI270 stream (contract from gesture-visualiser).
5. **rx firmware** (C/C++, ESP32) — IR receive → report over a persistent
   authenticated WSS stream to the control-plane.
6. **Edge firmware** (C/C++, MCU grid near the ring) — BLE GATT central to
   the ring, persistent WSS stream to the control-plane, relay of
   lease / challenge / signature blobs.
7. **Tests** — protocol vectors (sign/verify, HMAC truncation, window
   edges), enrollment failure cases, end-to-end simulated flow.

## Decisions

- **On-air IR = the rolling ID itself**: `ir_id (8 B) || CRC-8`, 72-bit
  pulse-distance frame ≈75–111 ms at pcb-v2 §6 timings, no hardware change.
  Details: [Rolling IR identity](02-rolling-ir-id.md).
- **`ir_key` delivered in the signed lease** (32 B, control-plane-minted);
  delivery requires a bonded LE Secure Connections link.
- **Wire encodings**: fixed 84-byte LE lease payload (`version, ring_id,
  scopes, epoch, exp, lease_id, eph_pub, ir_key`) + 64 B signature;
  `ring_id` 1–32 (cap: **32 rings/control-plane**), `lease_id` u64 random,
  `epoch` u32, `exp` u32 unix, challenge `nonce` 16 B. Layout table in
  [Protocol & trust chain](01-protocol-and-trust-chain.md).
- **`8byteID` = rolling `ir_id`**: one layer, no static alias; control-plane
  resolves by trial HMAC over ≤32 leases × window W=16.
- **Revocation**: bump per-ring `epoch` + drop cached lease; the epoch check
  on every challenge enforces it — no separate revocation broadcast.
- **Connection loop via an edge grid**: ring —IR→ rx —WSS→ control-plane
  —WSS→ edge —BLE→ ring. A grid of MCUs sits near the ring so the BLE hop
  (lease, challenges, signatures) stays stable; the control-plane holds no
  direct BLE link to the ring and reaches it only through an edge MCU.
  The return path mirrors it: ring —BLE→ edge —WSS→ control-plane.
- **Control-plane interaction is 100 % layer-7 over Wi-Fi/LAN** — HTTP/JSON
  for enrollment and operator calls, **WSS streams** for rx and edge
  (no raw sockets, no direct BLE to the ring); frames are JSON for v1.
- **Common flow = `connect`, authorized per connection**: IR only selects —
  `ir_select` (rolling id, no device/action fields) initiates a session with
  the rx's linked device; the first select runs the bind challenge and binds
  the stream to `(rx_id, ring_id, lease_id, device_id, session_id)`.
  Subsequent commands come from the ring over BLE (edge relays them, tagged
  with the session key) — not from further IR. The binding ends at `FIN`,
  stream close, lease expiry, epoch bump, a select for a different
  ring/device, or **60 s without an accepted frame** (transport ping does
  not count; pointing at an rx again re-binds). See
  [Protocol & trust chain](01-protocol-and-trust-chain.md) §2 and the API
  doc's security invariants. Transport authentication (signed stream
  `SYN` handshake) alone never authorizes an action.
- **Lease is workload identity**: (ring) → BLE → edge → WSS stream →
  control-plane; payload/wire format as in `01`.
- **Enrollment**: the ring already holds `iss_pub`. Metadata is submitted
  to `POST /v1/enroll`; the workload proves possession by signing what the
  control-plane sends it (for a ring, the lease proof; keyless devices
  carry no workload signature). A whitelisted enrollment device
  (passkey/device key, registered via
  `POST /v1/admin/enroll-devices`) authorizes every submission with a
  proof over a challenge nonce (`POST /v1/enroll/challenge`).
  Fields/endpoints: [Control-plane API](09-control-plane-api.md).
- **Stream credentials**: rx/edge authenticate the `SYN` handshake by signing a
  control-plane nonce with their persistent identity key (`id_pub`);
  enrollment-device passkeys (scope `enroll`, `kinds`-restricted) and the
  admin token (scope `admin`) are the operator credentials.
- **Rate limiting per enrolled node / enrollment device** (token buckets,
  defaults in 09) isolates noisy or spoofed nodes from the ring budget.
- **State, scaling & HA: stateless pods, embedded BoltDB store,
  active-passive first.** Durable state lives in BoltDB
  (`go.etcd.io/bbolt`) on a PVC behind the `Store` seam; ephemeral
  session state stays per-pod memory and failover rides client
  reconnect/re-bind. Targets, RTO/RPO, capacity, failure modes, and the
  CR-storage comparison:
  [Non-functional requirements](13-non-functional-requirements.md).
- **Edge selection = strongest fresh connection**: edges report
  `link_stats` (RSSI, connected); the control-plane picks the strongest
  fresh link. Algorithm and knobs: [Edge routing](10-edge-routing.md).
- **Actions v0**: single u8 — `0x01 on`, `0x02 off`, `0x03 toggle`,
  `0x04 dim`, `0xFF end`; rest reserved.

## Open decisions

- **Durable-store sequencing**: BoltDB-on-PVC behind the `Store` seam is
  the v1 store; Postgres only if access patterns outgrow it. The counter
  block-reservation and the WS drain-on-shutdown land with the first store
  implementation, and only the leader opens the BoltDB file (two processes
  on one file corrupts it, same as any embedded store). Replication is
  asynchronous snapshots, not synchronous: the leader streams a consistent
  copy via BoltDB's online backup API (never a raw copy of the live mmap
  file) to object storage / a second volume on a timer and on lease events.
  Restoring an older snapshot rolls rolling counters back — the replay
  exposure is bounded by the snapshot interval, so counter high-water
  reserves sync more often than full snapshots; a restored instance also
  rejects selects whose counters are not ahead of the restored reserve.
- **Edge trust for lease delivery**: the edge terminates the ring's BLE
  link, so it sees the lease plaintext (incl. `ir_key`) in transit.
  Accept trusted edge MCUs, or add end-to-end protection (control-plane →
  ring) inside the relayed blob? Also: edge discovery/handoff specifics
  beyond strongest-RSSI selection.
- **Lease lifetime value** (field/format set; duration/topology of
  re-mint — e.g. mint at 50 % of lifetime — still to pick).
- **BLE bonding/reconnect specifics** (ring↔edge): who initiates, reconnect
  backoff, behaviour when link drops mid-challenge (control-plane must
  fail closed).
- **Enrollment-device credential form**: whitelisted credentials are
  passkeys (WebAuthn) or app device keys in the platform keystore; which
  form ships first, and whether synced passkeys are accepted for
  enrollment devices, stays open (see `12` Threat 1.2). Registration
  (operator API) happens in person; sensitive kinds may additionally
  require explicit operator approval per submission.
- **Gesture pipeline ownership**: does control-plane absorb the
  gesture-visualiser ML path, or stay a test bench feeding it?
- **First-article IR verification**: 72-bit frame range/current on the
  assembled ring + TSOP38240-class receiver (pcb-v2 §6 checks).

## Documentation plan

Grow `docs/` in place, one topic per file (see `AGENTS.md` → Docs style).
Anything hardware-geometry belongs in the viewer/pcb-v2, not here. When a
decision lands, update this file (present tense, no dates/history).
