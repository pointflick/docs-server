# Control-plane API

Purpose: the normative contract between the control-plane and its clients —
enrollment device/tool, rx, edge, devices, test harness — covering HTTP
endpoints (enrollment, workloads, health) and WebSocket streams. Crypto
and lease rules live in [Protocol & trust chain](01-protocol-and-trust-chain.md);
selection policy in [Edge routing](10-edge-routing.md).

Related concepts:
{% link 01-protocol-and-trust-chain "Trust chain & leases" %}
{% link 02-rolling-ir-id "Rolling IR identity" %}
{% link 03-enrollment "Enrollment concepts" %}
{% link 10-edge-routing "Edge selection" %}
{% link 12-security-invariants "Security invariants" %}

## Purpose & scope

In scope (v1):

- workload enrollment (ring, rx, edge, device) and registry;
- rx action reports and their authorization;
- lease issuance/relay to rings via edges;
- action forwarding to registered devices.

Out of scope: gesture/IMU streaming, vendor device provisioning, BLE link
management (ring↔edge), TLS certificate distribution (pinned CA on LAN).

## Protocol conventions

- Base `https://<host>:<port>/v1`; streams `wss://<host>:<port>/v1/stream/{rx|edge}`,
  subprotocol `pilOt.v1.json`, one JSON object per text frame, UTF-8.
- Versioning is by path (`/v1/`); payloads carry no version field.
- Binary fields are lowercase hex: `ir_id` 16 hex (8 B), `nonce` 32 hex
  (16 B), `eph_pub` / `sig` 64 / 128 hex, `lease_blob` 296 hex (148 B).
  `lease_id` is a decimal string (u64).
- IDs: `enrollment_id` `enr_<16 hex>`, `request_id` `req_<16 hex>`,
  `challenge_id` `chk_<16 hex>`, `session_id` `ses_<16 hex>`,
  `enroll_device_id` `edv_<16 hex>`.
- Scopes (lease bitmask): `sign_challenge`=1, `ir_report`=2,
  `verify_and_exec`=4, `edge_relay`=8, `enroll`=16, `admin`=32; rest = 0.
  Role separation:
  {% link 12-security-invariants#2-identity-credentials "Threats 2.2–2.3" %}.
- Actions are one byte in challenges: `0x00` none (select/bind only), `0x01` on, `0x02` off, `0x03` toggle,
  `0x04 dim`, `0xFF` end; rest reserved. The control-plane checks the byte
  against each device's allowed set; the adapter maps it to the vendor call.
- Keys: a ring's `eph_pub` is ephemeral (per lease). An rx/edge
  **`id_pub`** is persistent (generated at first boot, stored in NVRAM) —
  it is the node's identity for enrollment and stream handshake (`SYN`/`SYN-ACK`/`ACK`)
  ({% link 12-security-invariants#2-identity-credentials "Threat 2.1 — key extraction" %}).

## HTTP API

| method | path | auth | purpose |
|---|---|---|---|
| `POST` | `/v1/admin/enroll-devices` | admin | whitelist an enrollment device (passkey/device key) |
| `GET` | `/v1/admin/enroll-devices` | admin | list whitelisted enrollment devices |
| `PATCH` | `/v1/admin/enroll-devices/{id}` | admin | edit an enrollment device's label/authorized kinds |
| `DELETE` | `/v1/admin/enroll-devices/{id}` | admin | revoke an enrollment device |
| `POST` | `/v1/enroll/challenge` | whitelisted enrollment device | get a single-use enrollment-proof nonce |
| `POST` | `/v1/enroll` | workload signature + enrollment-device proof | submit identity + metadata |
| `GET` | `/v1/admin/enroll/{enrollment_id}` | enroll or admin | enrollment status |
| `GET` | `/v1/admin/workloads` | enroll or admin | list workloads (`?kind=`) |
| `GET` | `/v1/admin/workloads/{kind}/{id}` | enroll or admin | one workload |
| `PATCH` | `/v1/admin/workloads/{kind}/{id}` | admin | update label / allowed devices / allowed actions |
| `POST` | `/v1/admin/workloads/{kind}/{id}/revoke` | admin | bump `epoch`, drop lease, revoke identity |
| `POST` | `/v1/rx/select` | signed-handshake identity (REST fallback) | synchronous connect, for tests |
| `GET` | `/v1/health` | none | liveness + counts |
| `GET` | `/ui-info` | none | transport identity (TLS fingerprint, `iss_pub`) for pinning |
| `GET` | `/admin/` | session / admin cert / token | embedded admin UI (+ `/ui-api/*` simulators) |

"admin" auth accepts the admin token **or** a verified mTLS client
certificate where presented (see
[Admin UI & TLS](14-admin-ui.md)).

Enroll/workload endpoint threats:
{% link 12-security-invariants#1-admission-enrollment "§1 Admission & enrollment" %},
{% link 12-security-invariants#2-identity-credentials "§2 Identity & credentials" %} and
{% link 12-security-invariants#7-revocation-expiry "§7 Revocation & expiry" %}.
`POST /v1/rx/select` is the test fallback for
{% link 12-security-invariants#4-selection-binding "§4 Selection & binding" %};
`GET /v1/health` is reachable before auth
({% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.1" %}).

Enrollment and workload-registry endpoints — enrollment-device
whitelist, proof challenge, submit, status, and workload management;
concepts in {% link 03-enrollment "Enrollment concepts & state machine" %}.
Sections:
{% link 09-control-plane-api#post-v1-admin-enroll-devices "POST /v1/admin/enroll-devices" %}
{% link 09-control-plane-api#post-v1-enroll-challenge "POST /v1/enroll/challenge" %}
{% link 09-control-plane-api#post-v1-enroll "POST /v1/enroll" %}
{% link 09-control-plane-api#get-v1-admin-enroll-enrollment-id "GET /v1/enroll/{id}" %}
{% link 09-control-plane-api#get-v1-admin-workloads "GET /v1/admin/workloads" %}
{% link 09-control-plane-api#patch-v1-admin-workloads-kind-id "PATCH …/workloads/{kind}/{id}" %}
{% link 09-control-plane-api#post-v1-admin-workloads-kind-id-revoke "POST …/revoke" %}

### `POST /v1/admin/enroll-devices`

Whitelist an enrollment device (phone/PC enrollment app): register its
passkey/device-key credential so its proofs authorize enrollments.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `label` | string | yes · — | operator-facing name, 1–64 chars, e.g. `"Alice phone"` |
| `credential_id` | string | yes · — | passkey credential id (base64url) or device-key id, e.g. `"AAE…"` |
| `public_key` | string | yes · — | credential public key verifying enrollment proofs (COSE for a WebAuthn passkey; hex64 Ed25519 for an app device key), e.g. `"<64 hex>"` |
| `kinds` | enum[] | no · all | workload kinds this device may authorize: `ring` \| `rx` \| `edge` \| `device` |
| `device` | DeviceInfo | no · — | self-reported device metadata (model/OS/browser/locale/timezone) when known; schema below |

#### Response

`201` on success.

| Field | Type | Description |
|---|---|---|
| `enroll_device_id` | string | `edv_<16 hex>`, e.g. `"edv_9a…"` |
| `label` | string | echoed operator-facing name |
| `credential_id` | string | echoed credential id |
| `kinds` | enum[] | authorized workload kinds (`null` = all when unset on the device record) |
| `source` | string | `manual` for this endpoint (`simulator`/`paired` for simulator-created and phone-paired records) |
| `device` | DeviceInfo | self-reported device metadata, when set |
| `created_at` | int | unix seconds |

`DeviceInfo` object:

| Field | Type | Description |
|---|---|---|
| `model` | string | device model when reported, e.g. `"SM-S918B"`, `"iPhone15,2"` |
| `os` | string | operating system and major version, e.g. `"Android 15"`, `"iOS 18"` |
| `browser` | string | browser/app and major version, e.g. `"Chrome 131"` |
| `locale` | string | browser language tag, e.g. `"en-SG"` |
| `timezone` | string | IANA timezone, e.g. `"Asia/Singapore"` |

#### Notes

Reachable only from the admin portal with admin auth; an
enrollment-device credential cannot call it (no self-whitelisting), and
registration happens while the operator holds the device. A
device-bound (non-synced) passkey or a hardware-backed app key is the
enrollment credential to register. Security:
{% link 12-security-invariants#1-admission-enrollment "Threats 1.1–1.2" %}.

### `GET /v1/admin/enroll-devices`

List whitelisted enrollment devices (admin).

#### Req

None.

#### Response

`200`:

| Field | Type | Description |
|---|---|---|
| `devices` | EnrollDevice[] | whitelisted enrollment devices; element schema below |

`EnrollDevice` object:

| Field | Type | Description |
|---|---|---|
| `enroll_device_id` | string | `edv_<16 hex>` |
| `label` | string | operator-facing name |
| `credential_id` | string | passkey/device-key credential id |
| `kinds` | enum[] | authorized workload kinds |
| `source` | string | `simulator` \| `paired` \| `manual` (absent on records created before source tracking) |
| `device` | DeviceInfo | self-reported device metadata, when set (schema under `POST /v1/admin/enroll-devices`) |
| `created_at` | int | unix seconds |
| `last_used_at` | int | unix seconds, present once a proof verifies |

### `PATCH /v1/admin/enroll-devices/{id}`

Edit an active enrollment device's label and/or authorized kinds (admin).
Revoked devices cannot be edited.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `label` | string | no · — | new operator-facing name (non-empty after trim) |
| `kinds` | enum[] | no · — | new authorized workload kinds; empty array = all kinds |
| `admin_ui` | bool | no · — | allow this phone to sign in to the Admin UI with its key (`POST /ui-api/phone-login`, docs/14) |

#### Response

`200`: the updated enrollment device (`EnrollDevice` schema above).

#### Notes

Kind changes take effect for subsequent enrollment proofs immediately.

### `DELETE /v1/admin/enroll-devices/{id}`

Revoke an enrollment device (admin): its proofs stop authorizing
enrollments immediately. Already-registered workloads it enrolled stay
registered as orphans traced by their `enroll_device_id`, unless cascade
revocation is requested.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `id` | string | yes · — | enrollment device id (path) |
| `revoke_workloads` | bool | no · `false` | query parameter; when `true`, also revoke every not-yet-revoked workload whose `enroll_device_id` traces to this device |

#### Response

`200`:

| Field | Type | Description |
|---|---|---|
| `ok` | bool | always `true` on success |
| `enroll_device_id` | string | revoked device id |
| `status` | enum | `"revoked"` |
| `revoked_workloads` | int | workloads revoked by cascade, when `revoke_workloads=true` |

### `POST /v1/enroll/challenge`

Get a single-use proof nonce for one enrollment submission, bound to
the canonical submission digest and the whitelisted enrollment device.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `enroll_device_id` | string | yes · — | whitelisted enrollment device, e.g. `"edv_9a…"` |
| `kind` | enum | yes · — | workload kind being submitted, e.g. `"ring"` |
| `submission_digest` | hex64 | yes · — | `SHA256("pilOt/enroll/v1" ‖ kind ‖ id ‖ label ‖ scopes ‖ id_pub)` over the planned submission, 32 B hex |

#### Response

`200`:

| Field | Type | Description |
|---|---|---|
| `nonce` | hex32 | single-use proof nonce, 16 B hex |
| `expires_at` | int | unix seconds; proof nonces live ≤ 120 s |

#### Notes

Unknown/revoked `enroll_device_id`, or a `kind` outside the device's
authorized kinds → `403 device_not_whitelisted` / `403 kind_not_authorized`.
The device proves possession of its passkey/device key over
`(nonce ‖ submission_digest)` — a WebAuthn assertion carrying this
challenge, or an Ed25519 device-key signature over the same bytes — and
presents that proof in `POST /v1/enroll` (ring: relayed in `lease_request`).

### `POST /v1/enroll`

Submit a workload's identity + metadata, authorized by a whitelisted
enrollment device's proof; the workload's own signature proves key
possession.

{% details Full breakdown: what `POST /v1/enroll` validates and does %}
##### 1. Transport and middleware gates

1. The gin recovery and metrics middleware wrap the request; the HTTP
   rate limiter applies the `enroll:<enroll_device_id>:<source-ip>`
   token bucket (burst 10, refill 10/min). Over-limit returns
   `429 rate_limited` with `Retry-After`; malformed bodies pass through
   to the handler for `400`.
2. `EnrollDeviceRequired` reads and restores the JSON body, then checks
   the payload's `enroll_device_id` against active whitelisted
   enrollment devices. Unknown or revoked devices stop at
   `403 device_not_whitelisted` before the handler runs.
3. The handler decodes the JSON body with a 64 KiB cap via `bindJSON`.
   Invalid or oversized JSON returns `400 bad_request`. `id_pub` falls
   back to `eph_pub` for ring submissions, then `SubmitEnroll` runs.

##### 2. Payload validation and canonical digest

- `kind` must be one of `ring`, `rx`, `edge`, `device`.
- `label` must be 1-64 characters.
- `scopes` defaults to `model.DefaultScopes[kind]` when omitted; the
  supplied/default list is the effective scope list.
- `id_pub`/`eph_pub`, when present, is decoded from hex and must be a
  32-byte Ed25519 public key. Non-device kinds require `id_pub`;
  devices are keyless and may omit it.
- `id` defaults to `0` in the digest when omitted (auto-allocation).
- The server computes
  `submission_digest = SHA256("pilOt/enroll/v1" || kind || id_u16LE || label || scopes.join(",") || id_pub_bytes)`
  over the canonical enrollment bytes.

##### 3. Enrollment-device proof consumption

While holding the control-plane mutex (so proof consumption and
registration are one transaction):

| Stage | Check | Failure |
|---|---|---|
| Nonce lookup | `proof_nonce` exists in the in-memory nonce table | `403 proof_invalid` (`unknown or reused proof nonce`) |
| Single-use burn | nonce is deleted on first presentation, before later checks pass | a failed attempt also burns it |
| TTL | entry has not passed `expires_at` (120 s lifetime) | `403 proof_invalid` (`proof nonce expired`) |
| Binding | nonce `enroll_device_id` matches the submission and stored digest matches the recomputed digest | `403 proof_invalid` (`proof not bound to this submission/device`) |
| Device status | enrollment device is still active (not revoked after challenge) | `403 device_not_whitelisted` |
| Proof signature | decode `enroll_proof`, verify Ed25519 over `proof_nonce || submission_digest` with the device's registered public key | `403 proof_invalid` |
| Device audit | on success only, set `last_used_at = now` and persist the enrollment device | — |

The proof nonce table is ephemeral in memory: a restart forgets unused
nonces and clients must request a fresh challenge.

##### 4. Workload possession proof

For `ring`, `rx`, and `edge`:

- Recompute the same canonical enrollment bytes.
- Decode `sig` (lowercase hex); it must be 64 bytes.
- Verify the Ed25519 signature with the submitted `id_pub` key.
- Failure returns `403 proof_invalid` (`workload signature invalid`);
  the enrollment-device nonce has already been consumed at this point.

For `device`, this stage is skipped: the device has no workload key and
the enrollment-device proof is its authorization.

##### 5. Registration, collision checks, and ID allocation

1. Reject a public key already registered on any workload with
   `409 id_taken` (`public key already registered`).
2. Allocate the workload id: ring ids are `1-32`, rx/edge/device ids are
   `1-255`. A requested id outside the range returns `400 bad_request`;
   a taken requested id or exhausted auto-allocation returns
   `409 id_taken`. Revoked workloads remain tombstoned, so their ids are
   never recycled ({% link 12-security-invariants#threat-7-4-revoked-ring-resurrected-by-a-recycled-ring-id "Threat 7.4" %}).
3. Create the workload record: kind, id, label, copied scopes, epoch 0,
   active status, lowercase `id_pub`, optional device adapter, and
   `created_at`/`last_seen_at` timestamps. Register the `kind/id_pub`
   ownership entry when the workload has a key.
4. Create the enrollment record `enr_<16 hex>` with `created_at = now`
   and default enrollment TTL (3600 s), then branch by kind.
5. Write the workload and enrollment through the BoltDB store (when
   attached); writes are write-through and errors are logged without
   rolling back memory state.

##### 6. Ring branch: pending enrollment and first lease mint

Ring submissions also mint a lease:

- Scope names are converted to the lease scope bitmask.
- Generate random `lease_id` (u64), `ir_key` (32 B), and `nonce_0` (16 B);
  `exp = now + LeaseTTLS` (default 3600 s).
- Build the 84-byte little-endian payload: version `1`, ring id (u8),
  scope mask (u16), epoch (u32), expiry (u32), lease id (u64), raw
  `eph_pub` (32 B), raw `ir_key` (32 B).
- Sign the payload with the control-plane issuer Ed25519 key
  (`iss_priv`); `lease_blob` is the 84-byte payload plus the 64-byte
  signature (148 bytes, hex296).
- Store the pending mint in memory keyed by `request_id` and mark the
  enrollment `pending` with a 600 s expiry. The workload record is
  persisted; the response includes `lease_blob`, `nonce_0`, `lease_id`,
  and `request_id` for the edge/BLE lease exchange. The ring activates
  when its `lease_proof` verifies.

##### 7. Non-ring branch: directly registered

For `rx`, `edge`, and `device`:

- Set `registered_at = now` on the enrollment.
- Persist the workload and enrollment; increment the enrollment metric
  for `registered`.
- Log `workload registered` with kind, id, and label.
- Return `201` with status `registered` and no lease fields. An rx or
  edge may now open its WSS stream and prove the `id_pub` key in the
  `SYN`/`SYN-ACK`/`ACK` handshake.

##### 8. Response and failure outcomes

`201` returns `enrollment_id`, `status`, `kind`, `workload_id`, `label`,
effective `scopes`, timestamps, and for ring the lease fields above.

| Status / code | Cause |
|---|---|
| `400 bad_request` | malformed/oversized JSON, unknown kind, bad label, invalid `id_pub`/`eph_pub`, missing key for non-device, out-of-range requested id |
| `403 device_not_whitelisted` | middleware saw an inactive unknown device, or the device was revoked after the challenge |
| `403 proof_invalid` | unknown/reused/expired/mismatched nonce, bad enrollment-device proof, or bad workload signature |
| `409 id_taken` | public key already registered on any workload, requested id taken, or no free ids |
| `429 rate_limited` | per enrollment-device + source-IP bucket exhausted (`Retry-After` supplied) |

Security context: {% link 12-security-invariants#1-admission-enrollment "Threats 1.1-1.3" %}
and {% link 12-security-invariants#2-identity-credentials "Threat 2.1" %}.
{% enddetails %}

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `kind` | enum | yes · — | workload kind: `ring` \| `rx` \| `edge` \| `device` |
| `id` | int | no · auto | ring 1–32, others 1–255, e.g. `7` |
| `label` | string | yes · — | operator-facing name, 1–64 chars, e.g. `"Alice ring 1"` |
| `scopes` | string[] | no · per kind (`sign_challenge`/`ir_select`/`edge_relay`/`verify_and_exec`) | only scopes valid for `kind`, e.g. `["sign_challenge"]` |
| `id_pub` | hex64 | ring/rx/edge yes · device no | Ed25519 public key (64 hex); ring: ephemeral lease key, rx/edge: persistent identity key |
| `eph_pub` | hex64 | ring only (via edge `lease_request`) | same key as `id_pub` under its edge-stream name |
| `sig` | hex128 | ring/rx/edge yes · device no | workload signature over the fields above (device: no workload key — the enrollment-device proof below is its authorization) |
| `enroll_device_id` | string | yes · — | whitelisted enrollment device that authorized this submission, e.g. `"edv_9a…"` |
| `proof_nonce` | hex32 | yes · — | single-use nonce from `POST /v1/enroll/challenge` |
| `enroll_proof` | string | yes · — | enrollment-device proof (passkey assertion or device-key signature, hex) over `(proof_nonce ‖ submission_digest)` |
| `adapter` | object | no · `null` | device only; schema below |
| `device_type` | string | no · — | archetype advertised by the device (`light`/`fan`/`aircon`/`tv`/`speaker`/`monitor`/…) |
| `position` | object | no · — | `{x,y,z}` room metres (X east · Y north · Z up) |
| `state` | object | no · — | advertised property values: number, string or bool per property |
| `state_schema` | array | no · — | advertised properties (`name`/`kind`/`unit`/`min`/`max`/`enum`/`writable`) |

`adapter` object:

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `driver` | enum | yes · — | `wiz` \| `lifx` \| `http`, e.g. `"wiz"` |
| `address` | string | yes · — | device address, ≤128 chars, e.g. `"192.168.1.50"` |

#### Response

`201` on success.

| Field | Type | Description |
|---|---|---|
| `enrollment_id` | string | `enr_<16 hex>`, e.g. `"enr_4f1c…"` |
| `status` | enum | `"pending"` (ring, awaiting lease proof) \| `"registered"` (rx/edge workload signature verifies; device directly, authorization is the enrollment-device proof) |
| `kind` | enum | `ring` \| `rx` \| `edge` \| `device` |
| `workload_id` | int | allocated id (ring 1–32, others 1–255), e.g. `7` |
| `label` | string | echoed operator-facing name |
| `scopes` | string[] | effective scopes, e.g. `["sign_challenge"]` |
| `lease_blob` | hex296 | ring only: signed lease (84 B payload ‖ 64 B signature) to write over BLE |
| `nonce_0` | hex32 | ring only: lease-proof nonce, 16 B hex |
| `created_at` / `expires_at` | int | unix seconds; enrollment expires at `expires_at` if unproven |
| `registered_at` | int | unix seconds, set once registered (rx/edge/device immediately) |

#### Notes

The workload signature is over the canonical bytes
`"pilOt/enroll/v1" ‖ kind(utf8) ‖ id(u16 LE, 0 when auto) ‖ label(utf8) ‖ scopes(utf8, comma-joined) ‖ id_pub(raw)`
with the private key for `id_pub`; the enrollment-device proof is a
passkey assertion or device-key signature over
`(proof_nonce ‖ submission_digest)` with
`submission_digest = SHA256(same canonical bytes)`, verified against
the whitelisted credential named by `enroll_device_id`. Errors:
`400 bad_request`, `403 device_not_whitelisted`, `403 proof_invalid`,
`409 id_taken`, `410 enrollment_expired` (pending proof TTL),
`429 rate_limited`. Security:
{% link 12-security-invariants#1-admission-enrollment "Threats 1.1–1.3" %}
(unwhitelisted enrollment, passkey theft/sync, ID squatting) and
{% link 12-security-invariants#2-identity-credentials "Threat 2.1" %} for
the `id_pub` key.

### `GET /v1/admin/enroll/{enrollment_id}`

Poll an enrollment created by `POST /v1/enroll`.

#### Req

None (path parameter only).

#### Response

`200` on success.

| Field | Type | Description |
|---|---|---|
| `enrollment_id` | string | `enr_<16 hex>` |
| `status` | enum | `pending` (ring awaiting its lease proof) \| `registered` \| `expired` \| `rejected` |
| `kind` | enum | `ring` \| `rx` \| `edge` \| `device` |
| `workload_id` | int | allocated id, e.g. `7` |
| `label` | string | operator-facing name |
| `scopes` | string[] | effective scopes |
| `created_at` / `expires_at` | int | unix seconds |
| `registered_at` | int | unix seconds, present once registered |

### `GET /v1/admin/workloads`

List registered workloads, optionally filtered by kind.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `kind` | enum (query) | no · any | `ring` \| `rx` \| `edge` \| `device`, e.g. `?kind=ring` |

#### Response

`200`:

| Field | Type | Description |
|---|---|---|
| `workloads` | Workload[] | registered (and pending) workloads; element schema below |

`epoch`/`status` drive revocation
({% link 12-security-invariants#7-revocation-expiry "Threats 7.1–7.2" %});
`scopes` are split per role
({% link 12-security-invariants#2-identity-credentials "Threat 2.2" %}).

`Workload` object:

| Field | Type | Description |
|---|---|---|
| `kind` | enum | `ring` \| `rx` \| `edge` \| `device` |
| `id` | int | ring 1–32, others 1–255 |
| `label` | string | operator-facing name |
| `scopes` | string[] | e.g. `["sign_challenge"]` |
| `epoch` | int | u32, bumped on revoke |
| `status` | enum | `pending` \| `active` \| `revoked` |
| `allowed_devices` / `allowed_actions` | int[] | when set — restrictions from `PATCH`, e.g. `[1,2]` |
| `device_id` | int | rx only, when linked — the device this rx selects (set via `PATCH`), e.g. `1` |
| `enroll_device_id` | string | enrollment device id that authorized this workload's enrollment (trace; retained after that device is revoked, leaving the workload orphaned) |
| `on_select_action` | int | device only, when set — action byte executed at bind (`0x00` = none) |
| `adapter` | object | device only; schema below |
| `device_type` | string | when advertised/set (see Enrollment concepts) |
| `position` | object | `{x,y,z}` metres, when placed |
| `state` | object | advertised property values (number/string/bool), when present |
| `state_schema` | array | advertised property schema, when present |
| `lease_expires_at` / `lease_id` | int/string | ring only, when a lease is active (transient, not stored) |
| `created_at` / `last_seen_at` | int | unix seconds (`last_seen_at` once seen) |

`adapter` object:

| Field | Type | Description |
|---|---|---|
| `driver` | enum | `wiz` \| `lifx` \| `http` |
| `address` | string | device address, e.g. `"192.168.1.50"` |

### `GET /v1/admin/workloads/{kind}/{id}`

Fetch one workload record.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `kind` | enum (path) | yes · — | `ring` \| `rx` \| `edge` \| `device` |
| `id` | int (path) | yes · — | workload id in that kind |

#### Response

`200`: a single `Workload` object (schema under `GET /v1/admin/workloads` above).

### `PATCH /v1/admin/workloads/{kind}/{id}`

Update a workload's label and authorization sets (admin).

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `kind` | enum (path) | yes · — | `ring` \| `rx` \| `edge` \| `device` |
| `id` | int (path) | yes · — | workload id in that kind |
| `label` | string | no · unchanged | operator-facing name, 1–64 chars |
| `allowed_devices` | int[] | no · all registered devices | ring only: device ids it may actuate, e.g. `[1,2]`; `null` clears the restriction |
| `allowed_actions` | int[] | no · all v0 actions | device only: action bytes it accepts, e.g. `[1,2,3]` |
| `device_id` | int | no · unchanged | rx only: linked device this rx selects, 0–255, e.g. `1`; `null` unlinks |
| `on_select_action` | int | no · `0` (none) | device only: action byte executed at bind, 0-255, e.g. `1` (on); `0` = selection only |
| `position` | object | no · unchanged | `{x,y,z}` room metres |
| `device_type` | string | no · unchanged | archetype label |
| `state` | object | no · unchanged | merged property values, validated against the effective schema |
| `state_schema` | array | no · unchanged | replaces the advertised schema |

#### Response

`200`: the updated `Workload` object (schema under `GET /v1/admin/workloads`).

#### Notes

`allowed_devices` and `allowed_actions` are the authorization sets checked
before a bind and on every bound command — see
{% link 12-security-invariants#4-selection-binding "Threat 4.1" %} and
{% link 12-security-invariants#5-session-execution "Threat 5.2" %}.

### `POST /v1/admin/workloads/{kind}/{id}/revoke`

Revoke a workload (admin): bump `epoch`, drop its lease, reject its identity.

#### Req

None.

#### Response

`200`, with the revocation effects of
{% link 12-security-invariants#7-revocation-expiry "Threats 7.1–7.2 — Revocation & expiry" %}:

| Field | Type | Description |
|---|---|---|
| `ok` | bool | always `true` on success |
| `kind` | enum | `ring` \| `rx` \| `edge` \| `device` |
| `id` | int | revoked workload id |
| `epoch` | int | new epoch (ring; unchanged for other kinds) |
| `status` | enum | `"revoked"` |

### `POST /v1/rx/select` (test fallback)

Synchronous form of the rx `ir_select` bind cycle, for tests/harness.

#### Req

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `ir_id` | hex16 | yes · — | rolling IR id, 16 hex chars, e.g. `"9f2c…"` (8 B) |
| `rx_id` | int | no · from handshake identity | reporting rx; must match the caller if given |

#### Response

Waits ≤ 5 s, then `200`:

| Field | Type | Description |
|---|---|---|
| `status` | enum | `bound` \| `denied` \| `expired` \| `timeout` \| `busy` |
| `device_id` | int | the bound (linked) device, e.g. `1` |
| `session_id` | string | set when bound, e.g. `"ses_…"` |
| `challenge_id` | string | set when a bind challenge was issued, e.g. `"chk_…"` |

#### Notes

Identical authorization to the rx stream (bind on first report, then
rolling-IR validity); the rx identity comes from the caller, not the body.
Security:
{% link 12-security-invariants#4-selection-binding "Threats 4.1–4.2" %},
{% link 12-security-invariants#6-replay-exactly-once-execution "Threats 6.1–6.2" %}.

### `GET /v1/health`

Liveness + counts (also the `health_url` for launchpad status).

#### Req

None.

#### Response

`200`:

| Field | Type | Description |
|---|---|---|
| `ok` | bool | always `true` when answered |
| `version` | string | server version, e.g. `"0.1.0"` |
| `uptime_s` | int | seconds since start |
| `workloads` | object | registered counts; schema below |
| `streams` | object | open stream counts; schema below |

`workloads` object:

| Field | Type | Description |
|---|---|---|
| `rings` / `rx` / `edges` / `devices` | int | registered counts per kind, e.g. `1` |

`streams` object:

| Field | Type | Description |
|---|---|---|
| `rx` / `edge` | int | currently open stream counts, e.g. `1` |

Liveness only, no auth: keep it cheap and cached
({% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.1 — unauthorized DoS" %}).

## WebSocket streams

Long-lived authenticated streams for rx and edge nodes; the common flow
is **connect** (see the rx stream below).

Handshake for both streams — TCP/TLS-shaped (`SYN` → `SYN-ACK` → `ACK` →
`ESTABLISHED`):

#### Req frames (→ control-plane)

| Frame | Field | Type | Required/Default | Description |
|---|---|---|---|---|
| `SYN` | `node_id` | int | yes · — | enrolled node id, e.g. `2` |
| `SYN` | `kind` | enum | yes · — | `"rx"` \| `"edge"` |
| `SYN` | `fw` | string | no · `""` | firmware version, e.g. `"1.2.0"` |
| `ACK` | `sig` | hex128 | yes · — | signature over `"pilOt/ack/v1" ‖ session_id ‖ nonce` with the enrolled `id_pub` key |

#### Response frames (← control-plane)

| Frame | Field | Type | Description |
|---|---|---|---|
| `SYN-ACK` | `session_id` | string | `ses_<16 hex>`, e.g. `"ses_9a…"` |
| `SYN-ACK` | `nonce` | hex32 | single-use, 30 s, 16 B hex |
| `ESTABLISHED` | `session_id` | string | echoes the `SYN-ACK` session |
| `ESTABLISHED` | `node_id` | int | authenticated node id |
| `ESTABLISHED` | `limits` | object | rx only; schema below |

`limits` object:

| Field | Type | Description |
|---|---|---|
| `reports_per_s` | int | rx report rate-limit hint, e.g. `20` |

Gates: no application frame is accepted before `ESTABLISHED`, and every
failure is fail-closed. `RST {code, message}` (then WS close) instead of
any other frame on: `unauthorized` → 4401, revoked workload → 4403,
no `ACK` within 30 s → 4408. Either side may send `PING {t:int}` →
`PONG {t}` (keepalive only; does not reset the bound-session inactivity
timer). Transport idle: server pings after 20 s of silence and closes
after 60 s without any traffic; clients reconnect with 1 s→60 s backoff
+jitter and re-run the handshake from `SYN`. (Separately, a *bound rx
session* times out after 60 s without an accepted report — see
{% link 12-security-invariants#5-session-execution "Threat 5.1 — bound-session idle" %} —
even though the transport stream stays open.) Handshake and idle threats:
{% link 12-security-invariants#3-transport-establishment "Threats 3.1–3.3" %}.

**Close** (either side, after `ESTABLISHED`): initiator sends
`FIN {reason?:string}` and stops sending application frames; the peer
flushes pending results, replies `FIN-ACK`, and both sides close the
socket. A peer that never `FIN-ACK`s is closed after 5 s. `FIN` on an rx
stream also ends its binding; action `0xFF` (`end`) is reported as an
`ir_select` first, then the rx sends `FIN`. Fatal errors at any point use
`RST` instead of `FIN`.

### rx stream

Selection reports from an IR receiver: `ir_select` only initiates/binds a
session (the device comes from the rx→device link in the registry);
commands after binding arrive from the ring over BLE via an edge.
Security contract:
{% link 12-security-invariants#4-selection-binding "§4 Selection & binding" %} and
{% link 12-security-invariants#5-session-execution "§5 Session execution" %}.

#### Req frames (rx → control-plane)

| Frame | Field | Type | Required/Default | Description |
|---|---|---|---|---|
| `SYN` / `ACK` | *(handshake above)* | — | — | node authentication (transport) |
| `ir_select` | `ir_id` | hex16 | yes · — | rolling IR id, 8 B hex, e.g. `"9f2c…"`; selects this rx's linked device — no device/action fields |
| `ir_select` | `seq` | int | yes · — | strictly increasing per stream from 1; duplicates replay the recorded result |
| `FIN` | `reason` | enum | no · `"user"` | `"user"` \| `"timeout"` \| …; graceful close, ends the binding too; peer replies `FIN-ACK` |
| `PING` | `t` | int | yes · — | keepalive timestamp; does **not** reset the inactivity timer |

#### Response frames (control-plane → rx)

| Frame | Field | Type | Description |
| --- | --- | --- | --- |
| `ESTABLISHED` | *(handshake above)* | — | stream is node-authenticated |
| `select_result` | `seq` | int | echoes the `ir_select` seq |
| `select_result` | `status` | enum | `bound` (bind challenge ok; `on_select` executed if configured) \| `denied` \| `expired` \| `timeout` \| `busy` \| `rate_limited`, e.g. `"bound"` |
| `select_result` | `device_id` | int | the bound device (this rx's linked device), e.g. `1` |
| `select_result` | `session_id` | string | set when bound, e.g. `"ses_…"` |
| `select_result` | `challenge_id` | string | set when a bind challenge was issued, e.g. `"chk_…"` |
| `select_result` | `reason` | string | e.g. `"ring_mismatch"` when bound to another ring, `"no_device_linked"` when this rx has no device |
| `session_expired` | `reason` | string | binding ended (lease expired/revoked, or 60 s inactivity); stream stays open and unbound — the next `ir_select` re-binds via a fresh challenge |
| `PONG` | `t` | int | echoes the `PING` timestamp |
| `FIN-ACK` | — | — | graceful-close acknowledgement, then the socket closes |
| `error` | `code` | string | non-fatal error code, e.g. `"rate_limited"` (schema below) |
| `error` | `message` | string | human-readable detail |
| `error` | `ref` | int\|string | echoes the offending frame's `seq`/`request_id`/`challenge_id` when set |
| `error` | `retry_after_ms` | int | set on `rate_limited`, e.g. `250` |

**connect** = selection + bind: signed handshake (`SYN`/`SYN-ACK`/`ACK`,
node-authenticated) → `ir_select` (pointing the ring at this rx expresses
“I want to interface with this rx's device”) → trial-HMAC lease lookup →
control-plane derives the device from the rx→device link →
`challenge {session_id, nonce, device_id, on_select_action}` on the selected
edge stream → edge BLE→ring → ring signs → `challenge_result` →
control-plane verifies, optionally executes the device's `on_select`
action, binds the stream to `(rx_id, ring_id, lease_id, device_id,
session_id)` → `select_result{status:"bound", device_id, session_id}`.
After binding, commands come from the **ring over BLE** (edge `command`
frames below), not from more IR reports; further `ir_select`s on the bound
stream are no-ops while the rolling id still verifies for the bound ring.
The binding ends at `FIN`, stream close, lease expiry, epoch bump/revoke,
an `ir_select` resolving to a different ring/device, or **60 s without an
accepted frame** (inactivity timeout; `PING`/`PONG` keepalive does not
count as activity). Re-interfacing means pointing at an rx again: the next
`ir_select` re-runs the challenge and rebinds.

### edge stream

Lease and challenge relay plus bound-session commands between the
control-plane and an edge MCU; the ring is reached over BLE. Security
contract: {% link 12-security-invariants#4-selection-binding "§4 Selection & binding" %},
{% link 12-security-invariants#5-session-execution "§5 Session execution" %},
{% link 12-security-invariants#6-replay-exactly-once-execution "§6 Replay & exactly-once" %};
edge plaintext: {% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.4" %}.

#### Req frames (edge → control-plane)

| Frame | Field | Type | Required/Default | Description |
|---|---|---|---|---|
| `SYN` / `ACK` | *(handshake above)* | — | — | node authentication |
| `link_stats` | `links` | array | yes · — | per-ring BLE visibility every 5 s + on change; element schema below; policy in [Edge routing](10-edge-routing.md) |
| `lease_request` | `ring_id` | int | no · auto | 1–32, e.g. `7` |
| `lease_request` | `label` | string | no · `""` | ring-supplied label, ≤64 chars |
| `lease_request` | `eph_pub` | hex64 | yes · — | ring ephemeral key, 32 B hex |
| `lease_request` | `enroll_device_id` | string | yes · — | whitelisted enrollment device authorizing this ring enrollment, e.g. `"edv_9a…"` |
| `lease_request` | `proof_nonce` | hex32 | yes · — | single-use nonce from `POST /v1/enroll/challenge` |
| `lease_request` | `enroll_proof` | string | yes · — | enrollment-device passkey/device-key proof over `(proof_nonce ‖ submission_digest)`, relayed from the enrollment app |
| `lease_request` | `request_id` | string | no · server-generated (`req_…`) | correlation id, echoed in `lease_response`/`lease_ack` |
| `lease_proof` | `request_id` | string | yes · — | echoes the `lease_request` |
| `lease_proof` | `proof_sig` | hex128 | yes · — | ring signature over `lease_id‖nonce_0` |
| `challenge_result` | `challenge_id` | string | yes · — | echoes the `challenge`, e.g. `"chk_…"` |
| `challenge_result` | `status` | enum | yes · — | `"ok"` \| `"timeout"` \| `"ble_error"` |
| `challenge_result` | `sig` | hex128 | when `status="ok"` | ring signature over `nonce‖device_id‖action‖lease_id` |
| `command` | `session_id` | string | yes · — | bound session the ring command belongs to, e.g. `"ses_…"` |
| `command` | `seq` | int | yes · — | strictly increasing per session from 1; duplicates replay the recorded result |
| `command` | `action` | int | yes · — | action byte for the bound device, e.g. `3` (toggle) |
| `command` | `arg` | hex | no · `""` | opaque per-action argument, ≤64 B hex, interpreted by the device adapter |
| `command` | `tag` | hex32 | yes · — | session tag (see {% link 12-security-invariants#5-session-execution "§5 Session execution" %}): `Truncate16(HMAC-SHA256(session_key, session_id‖seq_u64LE‖action‖arg))` |

`links[]` object:

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `ring_id` | int | yes · — | 1–32 |
| `rssi_dbm` | int | yes · — | BLE RSSI −127…0, e.g. `-58` |
| `connected` | bool | yes · — | ring is BLE-connected to this edge, e.g. `true` |

#### Response frames (control-plane → edge)

| Frame | Field | Type | Description |
| --- | --- | --- | --- |
| `ESTABLISHED` | *(handshake above)* | — | stream is node-authenticated |
| `lease_response` | `request_id` | string | echoes the `lease_request` |
| `lease_response` | `lease_blob` | hex296 | signed lease (84 B payload ‖ 64 B signature) to write to the ring over BLE |
| `lease_response` | `nonce_0` | hex32 | proof nonce, 16 B hex |
| `lease_ack` | `request_id` | string | echoes the request |
| `lease_ack` | `status` | enum | `"active"` (enrollment completed) \| `"rejected"` |
| `lease_ack` | `lease_id` / `exp` / `reason` | string / int / string | set on `active` (e.g. `"1827364552210785169"`, `1770003600`) / `reason:"no_edge"` on reject |
| `challenge` | `challenge_id` | string | `chk_<16 hex>`, echoed in `challenge_result` |
| `challenge` | `session_id` | string | `ses_<16 hex>`; the session being bound |
| `challenge` | `lease_id` | string | u64 decimal string |
| `challenge` | `ring_id` | int | 1–32 |
| `challenge` | `nonce` | hex32 | 16 B hex, single-use |
| `challenge` | `device_id` | int | bound device (the rx's linked device), e.g. `1` |
| `challenge` | `action` | int | on-select action byte (`0x00` = none), e.g. `3` (toggle); relay to the ring over BLE for signing |
| `challenge` | `expires_at` | int | unix seconds; late results are discarded |
| `command_result` | `session_id` | string | echoes the `command` session |
| `command_result` | `seq` | int | echoes the `command` seq |
| `command_result` | `status` | enum | `authorized` \| `denied` \| `expired` \| `rate_limited`, e.g. `"authorized"` |
| `command_result` | `reason` | string | e.g. `"seq_replay"`, `"tag_invalid"`, `"device_mismatch"` when set |
| `FIN` / `FIN-ACK`, `PING` / `PONG`, `error` | *(frames as in rx stream)* | — | graceful close / keepalive / non-fatal error |

### State machines

Enrollment & workloads: `(enroll-device proof + signed submit) pending → (workload proof) registered`;
`pending → expired (proof TTL) | rejected (bad proof / not whitelisted)`;
`registered → revoked (admin; epoch bump and identity rejection)`.
Revocation effects and guarantees:
{% link 12-security-invariants#7-revocation-expiry "Threats 7.1–7.3 — Revocation & expiry" %}.

Lease (per ring): `none → minted (lease_response) → proof pending →
active → expired | revoked(epoch bump)`; a new mint replaces the cached
lease after its proof verifies (atomic swap, `01` §1).

Stream session: `SYN → SYN-ACK → ACK → ESTABLISHED (node-authenticated)
→ bound → (idle 60 s | FIN | expired) → ESTABLISHED-unbound → FIN-ACK → closed`.
Binding is per stream and per ring; rebind always re-runs the challenge.
Binding end rules and revocation:
{% link 12-security-invariants#5-session-execution "Threat 5.3" %},
{% link 12-security-invariants#7-revocation-expiry "Threats 7.1–7.2" %}.

## Example flows

End-to-end scenarios built from the endpoints and frames above. Each step
links back to its contract section.

### Scenario: enroll a ring, then connect an rx

1. Whitelisted enrollment phone authorizes this ring:
   {% link 09-control-plane-api#post-v1-enroll-challenge "POST /v1/enroll/challenge" %}
   `{enroll_device_id, kind:"ring", submission_digest}` → `{nonce}`; the
   phone signs `(nonce ‖ submission_digest)` with its passkey/device key.
   (Whitelisting itself is one-time:
   {% link 09-control-plane-api#post-v1-admin-enroll-devices "POST /v1/admin/enroll-devices" %}.)
2. Ring (via its edge) submits its lease request with that proof relayed:
   {% link 09-control-plane-api#post-v1-enroll "POST /v1/enroll" %} /
   {% link 09-control-plane-api#edge-stream "edge lease_request" %}
   `{kind:"ring", label:"Alice ring 1", eph_pub:"<64 hex>", enroll_device_id, proof_nonce, enroll_proof}` →
   `201 {status:"pending", lease_blob, nonce_0}`
3. Edge writes the lease over BLE; ring returns `proof_sig` →
   `status:"registered"` (lease flow:
   {% link 01-protocol-and-trust-chain#1-lease-creation-mutual-verification "lease creation" %},
   {% link 03-enrollment "enrollment state machine" %})
4. Rx connects: `SYN` → `SYN-ACK` → `ACK` → `ESTABLISHED`
   ({% link 09-control-plane-api#websocket-streams "stream handshake" %})
5. User points the ring at the hallway rx, which is linked to device 1.
   The rx forwards the rolling id as `ir_select`; the control-plane
   resolves the lease and the linked device (device 1), checks the ring
   may actuate it, sends a bind challenge to the selected edge, and the
   edge relays it over BLE to the ring. The ring signs
   `(nonce, device_id, on_select_action, lease_id)`; the signature returns
   via the edge, the control-plane verifies it, executes device 1's
   `on_select` action if set, binds the stream, and replies
   `select_result{status:"bound", device_id:1, session_id}`. From here,
   commands flow ring → BLE → edge → control-plane → device 1 with no
   further IR; 60 s without an accepted frame unbinds it
   (`session_expired`), and pointing at an rx again re-binds
   ({% link 01-protocol-and-trust-chain#2-connect-active-lease "connect flow" %}).

### Scenario: enroll an rx (signed submit, no proof round-trip)

1. Whitelisted enrollment phone obtains a proof nonce and signs the
   submission digest
   ({% link 09-control-plane-api#post-v1-enroll-challenge "POST /v1/enroll/challenge" %}).
2. Rx submits its persistent identity, signed by its own key and
   authorized by the phone's proof:
   {% link 09-control-plane-api#post-v1-enroll "POST /v1/enroll" %}
   `{"kind":"rx","label":"Hallway rx","id_pub":"<64 hex>","sig":"<128 hex>", enroll_device_id, proof_nonce, enroll_proof}` →
   `201 {status:"registered", workload_id:2}`
3. Rx opens its stream and signs the `SYN-ACK` nonce (`ACK` frame,
   {% link 09-control-plane-api#websocket-streams "stream handshake" %});
   `ir_select`s then bind per the connect cycle above.

### Scenario: challenge routed to the strongest edge

1. Two edges report the same ring:
   {% link 09-control-plane-api#edge-stream "edge link_stats" %} /
   {% link 10-edge-routing "edge routing policy" %}
   `{"links":[{"ring_id":7,"rssi_dbm":-52,"connected":true}]}` vs
   `{"links":[{"ring_id":7,"rssi_dbm":-74,"connected":true}]}`
2. A bind `challenge` goes only to the −52 dBm edge (connected, strongest,
   fresh); the other edge never sees the nonce
   ({% link 09-control-plane-api#edge-stream "challenge frame" %}).

### Scenario: revoke a ring mid-session

1. Admin revokes it:
   {% link 09-control-plane-api#post-v1-admin-workloads-kind-id-revoke "POST …/revoke" %}
   → `200 {status:"revoked", epoch:2}`
2. The bound rx stream gets `session_expired`, pending challenges are
   discarded, and further commands resolve `denied` (epoch check) — see
   the revocation rules in {% link 12-security-invariants#7-revocation-expiry "Security invariants §7 — Revocation & expiry" %}.

## Errors & limits

Error precedence (first match wins): `400` malformed → `401/403`
authentication/authorization → `429` rate-limited (per identity) →
`404` unknown id → `409/410` state (taken id, expired pending proof) →
`403 proof_invalid`. Stream errors reuse the same codes; transport closes use
4401/4403/4408 as above.

Rate limits are **requirements** (per-node isolation; drop excess work
before the challenge path) with these **configurable defaults**:

| bucket | key | rate | burst | applies to |
|---|---|---|---|---|
| ir_select | rx identity | 20/s | 40 | rx `ir_select`, `POST /v1/rx/select` |
| challenge | ring id | 10/s | 20 | bind challenges created for one ring |
| command | edge identity + ring id | 100/s | 200 | bound-session `command` frames relayed by an edge |
| stream handshake (`SYN`) | node identity + IP | 60/min | 10 | stream handshakes |
| lease_request | edge identity | 30/min | 10 | `lease_request` frames |
| enroll submit | enrollment-device id + source IP | 10/min | 5 | `POST /v1/enroll` |
| enroll challenge | enrollment-device id + source IP | 20/min | 5 | `POST /v1/enroll/challenge` |

Over-limit: HTTP `429` + `Retry-After`; streams `error{rate_limited,
retry_after_ms}` / `select_result{status:"rate_limited"}`.

Isolation guarantees and gaps:
{% link 12-security-invariants#8-availability-rate-limiting "Threats 8.1–8.3 — Availability & rate limiting" %}
(buckets are keyed per enrolled identity; unauthenticated floods are
unbucketed — {% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.1" %}).
Enrollment endpoint rate limits/threats:
{% link 12-security-invariants#1-admission-enrollment "Threats 1.1–1.3" %}.
