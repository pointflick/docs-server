# Protocol & trust chain

Purpose: identity, leases and action authorization — the crypto contract.

Related concepts:
{% link 12-security-invariants#2-identity-credentials "Security: identity & credentials" %}
{% link 12-security-invariants#4-selection-binding "Security: selection & binding" %}
{% link 12-security-invariants#5-session-execution "Security: session execution" %}
{% link 09-control-plane-api "Control-plane API" %}
{% link 03-enrollment "Enrollment concepts" %}
{% link 02-rolling-ir-id "Rolling IR identity" %}

Identity is **Ed25519** over an already-warm BLE link to the nearest edge
MCU, relayed to the control-plane over a layer-7 stream. The
control-plane holds the issuer keypair (`iss_priv` / `iss_pub`); the ring
mints a fresh ephemeral keypair (`eph_priv` / `eph_pub`) per lease.

```mermaid
sequenceDiagram
  participant R as ring
  participant E as edge (nearby MCU)
  participant C as control-plane
  R->>E: eph_pub + ring_id (over warm BLE)
  E->>C: lease_request (over edge stream)
  C->>C: build lease payload, sign with iss_priv
  C-->>E: lease_response (payload, iss_sig, nonce_0)
  E-->>R: (payload, iss_sig, nonce_0) (over BLE)
  R->>R: verify iss_sig vs pinned iss_pub
  R-->>E: proof_sig = sign(lease_id || nonce_0) (over BLE)
  E-->>C: lease_proof (over edge stream)
  C->>C: verify proof_sig with bound eph_pub
  Note over R,C: atomic swap — both cache lease, drop prior key
```

## 1. Lease creation & mutual verification

1. **Ring mints ephemeral keys** in volatile/secure memory; sends
   `eph_pub` + `ring_id` (+ label) over the warm BLE link; the edge relays
   a `lease_request` over its stream.
2. **Control-plane builds the lease**: payload (`version`, `ring_id`,
   `scopes`, `epoch`, `exp`, `lease_id`, `eph_pub`, `ir_key`), signed with
   `iss_priv` → `iss_sig`. `ir_key` travels inside the signed payload; there
   is no X25519 step. Link encryption (below) provides confidentiality.
3. **Control-plane delivers the lease** `(payload, iss_sig, nonce_0)` to the
   edge over its stream; the edge writes it to the ring over BLE. The
   ring↔edge link must be bonded LE Secure Connections: link encryption
   protects `ir_key` on that hop. Never deliver a lease over an unencrypted
   link — re-pair first. The edge terminates that link and therefore sees
   the plaintext —
   {% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.4 — edge plaintext" %}.
   Lease minting and proof: {% link 12-security-invariants#2-identity-credentials "Threat 2.1 — key extraction" %}.
   Enrollment trust: {% link 12-security-invariants#1-admission-enrollment "Threats 1.1–1.3" %}.
4. **Ring verifies control-plane**: `iss_sig` against pinned `iss_pub`,
   `eph_pub` matches what it just generated, `exp` / `epoch` sane.
   Valid ⇒ control-plane is authenticated.
5. **Ring proves possession**: ring signs `lease_id || nonce_0` with
   `eph_priv` → `proof_sig` (`nonce_0` is 16 random bytes sent with step 3,
   outside the signed payload); control-plane verifies with the bound
   `eph_pub`. Valid ⇒ ring is authenticated.
6. **Atomic swap**: both sides cache `(ring_id, lease_id, epoch, exp,
   eph_pub, ir_key)` and drop the prior lease/key. The on-air `8byteID`
   *is* the rolling `ir_id` — no alias layer
   ([Rolling IR identity](02-rolling-ir-id.md)).

## Wire format

Cap: **32 rings per control-plane** (`ring_id` 1–32; 0 = unassigned, rejected).
Fixed little-endian layout; the 84-byte payload is exactly the Ed25519
signing input.

| offset | size | field | notes |
|---:|---:|---|---|
| 0 | 1 | `version` | `1` |
| 1 | 1 | `ring_id` | 1–32 |
| 2 | 2 | `scopes` | bitmask: `1`=sign_challenge, `2`=ir_select, `4`=verify_and_exec, `8`=edge_relay, `16`=enroll, `32`=admin; rest reserved = 0 |
| 4 | 4 | `epoch` | u32, bumped on revocation / forced re-mint |
| 8 | 4 | `exp` | u32 unix seconds |
| 12 | 8 | `lease_id` | u64 random, unique per mint |
| 20 | 32 | `eph_pub` | Ed25519 public key |
| 52 | 32 | `ir_key` | per-lease HMAC key for the rolling IR id |

Lease blob = `payload (84 B) || iss_sig (64 B)` = 148 B as one GATT write
(needs negotiated MTU ≥ 151; chunk if a peer negotiates less).
Challenge `nonce`: 16 random bytes. Challenge signature input:
`nonce(16) || device_id(u8) || action(u8) || lease_id(u64 LE)`.

## 2. Connect (active lease)

Precondition: rx and edge streams are open (signed handshake
(`SYN`/`SYN-ACK`/`ACK`)), ring↔edge BLE is warm, lease unexpired and
unrevoked. Authorization is **per connection**: IR only selects — pointing
the ring at an rx expresses “interface with this rx's device” — and the
first `ir_select` on a stream runs the bind challenge, binding the stream
to `(rx_id, ring_id, lease_id, device_id, session_id)`. Commands after
binding originate from the ring over BLE (edge → control-plane → device),
never from further IR reports. The binding ends at `FIN`, stream close,
lease expiry, epoch bump, a select resolving to a different ring/device,
or **60 s without an accepted frame** — after which pointing at an rx
again re-binds. Like mTLS, the handshake (signed `SYN`/`ACK` + first
challenge) establishes the authorized session; traffic on the established
session is then trusted for that session's lifetime.

1. **IR select (initiation only)**: user points ring at `rx`; `rx` receives
   the rolling 8-byte ID and forwards `ir_select (8byteID)` on its stream.
   The selected device is this rx's linked device from the registry — the
   rx chooses neither device nor action.
2. **Lease lookup**: trial-verify the `ir_id` against each active lease
   (≤32 rings × window 16 = ≤512 HMACs) to resolve
   `(lease_id, exp, eph_pub, epoch)`; check `now < exp`, epoch current,
   `sign_challenge` scope, and that the linked device may be actuated by
   this ring (allowed sets live in the registry — see the API doc's
   authorization invariant).
3. **Challenge (bind)**: control-plane → selected edge (strongest fresh BLE
   link; [Edge routing](10-edge-routing.md)) → ring:
   `(session_id, lease_id, nonce, device_id, on_select_action)`.
4. **Ring signs (bind)**: verify `lease_id` active; sign
   `nonce || device_id || on_select_action || lease_id` with `eph_priv`
   → `sig`; return over BLE to the edge, forwarded on the edge stream.
5. **Verify & bind**: replay-check `nonce` (unseen for `lease_id`), verify
   `sig` with `eph_pub`, execute the device's `on_select` action if set,
   bind the stream, answer `select_result{bound, device_id, session_id}`.
   Ring and control-plane derive the session key as
   `session_key = HMAC-SHA256(ir_key, "pilOt/session/v1" ‖ session_id_raw)`
   where `session_id_raw` is the 8 raw bytes behind `ses_<16 hex>`
   (API doc). Command tags use the first 16 bytes of
   `HMAC-SHA256(session_key, session_id ‖ seq_u64LE ‖ action ‖ arg)`.
6. **Commands (bound)**: ring sends commands over BLE; the edge relays each
   as a `command {session_id, seq, action, arg, tag}`; control-plane
   verifies the session tag + strictly increasing `seq` + device/action
   allowed sets, executes on the bound device, answers `command_result`.
   Further `ir_select`s on the bound stream no-op while the rolling id
   still verifies for the bound ring.

Replay/exactly-once rules, authorization checks and stream authentication
are normative in {% link 12-security-invariants#3-transport-establishment "Security invariants §3 — Transport establishment" %},
{% link 12-security-invariants#4-selection-binding "§4 — Selection & binding" %},
{% link 12-security-invariants#5-session-execution "§5 — Session execution" %} and
{% link 12-security-invariants#6-replay-exactly-once-execution "§6 — Replay & exactly-once" %} —
they are not restated here. Wire frames: {% link 09-control-plane-api#websocket-streams "streams & handshake" %},
{% link 09-control-plane-api#edge-stream "edge stream" %}.

```mermaid
sequenceDiagram
  participant X as rx
  participant C as control-plane
  participant E as edge (nearby MCU)
  participant R as ring
  participant D as device1
  X->>C: ir_select (8byteID)
  C->>C: resolve lease, device = rx-linked device, check exp + epoch
  C->>E: challenge (session_id, lease_id, nonce, device1, on_select)
  E->>R: challenge (BLE)
  R-->>E: sig = sign(nonce||device||on_select||lease_id) (BLE)
  E-->>C: challenge_result (edge stream)
  C->>C: consume nonce, verify sig, bind session
  C->>D: on_select action (if configured)
  C-->>X: select_result bound (device1, session)
  R->>E: command seq+action+tag (BLE, bound session)
  E->>C: command (edge stream)
  C->>C: verify session tag + seq + allowed sets
  C->>D: action
  C-->>E: command_result authorized
```

Lease lifecycle on the ring:

```mermaid
stateDiagram-v2
  [*] --> NoLease
  NoLease --> LeaseMinted: iss_sig valid
  LeaseMinted --> Active: proof_sig accepted
  Active --> Active: sign challenge
  Active --> Expired: exp reached
  Expired --> NoLease: re-mint (Section 1)
  Active --> [*]: revoked
```

## Failure handling

| case | response |
|---|---|
| lease expired / `sig` invalid | reject immediately, never forward; re-run §1 in background |
| replayed / duplicate `nonce`, `ir_select`, or command | drop; the recorded result is replayed, never re-executed |
| select/command for a different ring or device on a bound session | `denied` (`ring_mismatch` / `device_mismatch`); binding unchanged |
| bound session idle ≥ 60 s | binding ends; pointing at an rx again re-binds |
| `iss_sig` invalid at ring | reject lease, keep prior lease, do not sign challenges |
| revoked (`epoch` bump) | cached leases stop verifying; pending challenges discarded |

## Trust boundaries

- **Pinned**: `iss_pub` on every node. Compromise of `iss_priv` compromises
  all leases — it never leaves control-plane
  ({% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.3 — root on control-plane" %}).
- **Ephemeral**: `eph_priv` per lease, ring-side only, destroyed on
  swap/expiry. rx/edge `id_pub` keys are persistent node identities
  ({% link 12-security-invariants#2-identity-credentials "Threat 2.1" %}).
- **rx / edge are untrusted relays**: they can report IDs, drop or delay
  blobs, but cannot authorize anything on their own — execution needs a
  bound stream (ring challenge verified at bind time) plus a valid
  rolling-IR report under that binding
  ({% link 12-security-invariants#4-selection-binding "Threats 4.1–4.2" %};
  edge plaintext: {% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.4" %}).
- **Devices trust only control-plane** forwarding, never raw IR/BLE frames.
- **Enrollment is authorized by a whitelisted enrollment device**
  (passkey/device key registered via the operator API) — a workload
  signature proves key possession, not legitimacy (see
  {% link 03-enrollment "Enrollment" %},
  {% link 09-control-plane-api#post-v1-enroll-challenge "POST /v1/enroll/challenge" %},
  {% link 09-control-plane-api#post-v1-enroll "POST /v1/enroll" %} and
  {% link 12-security-invariants#1-admission-enrollment "Threats 1.1–1.3" %}).
