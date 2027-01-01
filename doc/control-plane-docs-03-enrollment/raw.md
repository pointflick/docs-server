# Enrollment

One purpose: how a workload becomes registered.

Related concepts:
{% link 09-control-plane-api "Control-plane API" %}
{% link 09-control-plane-api#post-v1-admin-enroll-devices "Whitelist an enrollment device" %}
{% link 09-control-plane-api#post-v1-enroll-challenge "POST /v1/enroll/challenge" %}
{% link 09-control-plane-api#post-v1-enroll "POST /v1/enroll" %}
{% link 01-protocol-and-trust-chain "Lease & mutual verification" %}
{% link 12-security-invariants#1-admission-enrollment "Security: admission & enrollment" %}
{% link 12-security-invariants#2-identity-credentials "Security: identity & credentials" %}

**Assumption:** the ring already holds the issuing public key (`iss_pub`)
(pre-provisioned). Enrollment never distributes it.

## Trust basis

Enrollment is authorized **per transaction by a whitelisted enrollment
device** (phone/PC enrollment app holding a passkey/device key registered
through the operator API,
[`POST /v1/admin/enroll-devices`](09-control-plane-api.md#post-v1-admin-enroll-devices)).
The device proves possession of its credential over the submission digest
and a single-use challenge nonce
([`POST /v1/enroll/challenge`](09-control-plane-api.md#post-v1-enroll-challenge));
that proof is the operator authorization. Device ownership — possession
of the registered passkey/device key, normally behind user verification
(biometric/PIN) — is the admission credential; no account sign-in and no
time-boxed window are involved. The workload's own signature separately
proves *possession of its key*, never legitimacy: legitimacy comes from
the operator physically holding the enrollment device next to the
workload being enrolled.

Security threats against this flow (unwhitelisted enrollment, passkey
theft/sync, ID squatting) and their status:
{% link 12-security-invariants#1-admission-enrollment "Threats 1.1–1.3 — Admission & enrollment" %}.

## Who enrolls what

| workload | submits | proves by | stream/token after |
|---|---|---|---|
| ring | [`lease_request`](09-control-plane-api.md#edge-stream) relayed by its edge, carrying the enrollment-device proof | [lease `proof_sig`](01-protocol-and-trust-chain.md#1-lease-creation-mutual-verification) (`01` §1) + enrollment-device passkey/device-key proof | none — lease is its credential |
| rx / edge | [`POST /v1/enroll`](09-control-plane-api.md#post-v1-enroll) (signed) | signature in the submission itself + enrollment-device proof | signed stream [handshake](09-control-plane-api.md#websocket-streams) (`SYN`/`SYN-ACK`/`ACK`) (`id_pub`) |
| device (keyless) | [`POST /v1/enroll`](09-control-plane-api.md#post-v1-enroll) | enrollment-device proof alone (no workload key) | none — actuated by the control-plane |

## State machine

```text
submitted ──signed submit + enroll-device proof──▶ pending ──proof ok──▶ registered
                                                  │  │
                                                  │  └─ proof bad ─▶ rejected (403)
                                                  └─ expires_at ────▶ expired
registered ──admin revoke──▶ revoked (epoch bump, streams closed thereafter)
```

1. Whitelist once, from the admin portal only (admin auth required;
   enrollment devices cannot self-whitelist): operator registers the
   enrollment phone's passkey/device-key credential
   ([`POST /v1/admin/enroll-devices`](09-control-plane-api.md#post-v1-admin-enroll-devices),
   device in hand). Revocation is
   [`DELETE /v1/admin/enroll-devices/{id}`](09-control-plane-api.md#delete-v1-admin-enroll-devices-id).
2. Workload enters pairing (physical presence; LED/serial confirms).
3. Enrollment app requests a proof nonce for the planned submission
   ([`POST /v1/enroll/challenge`](09-control-plane-api.md#post-v1-enroll-challenge))
   and signs `(nonce ‖ submission_digest)` with its passkey/device key.
4. Workload submits identity + metadata with that proof
   ([`POST /v1/enroll`](09-control-plane-api.md#post-v1-enroll), or the
   ring's [`lease_request`](09-control-plane-api.md#edge-stream) via its
   edge, proof relayed). Ring submissions double as lease mints.
5. Proof: ring returns the lease `proof_sig`; rx/edge have already proven
   possession by signing the submission. Bad proof → `403 proof_invalid`,
   no ID is consumed; unwhitelisted device → `403 device_not_whitelisted`.
6. Registered: ring is live with its first lease; rx/edge may open streams
   with their persistent `id_pub`; a device is actuated by the
   control-plane per its `adapter`.
7. Persist: enrollment devices stay whitelisted until revoked; keep the
   rx/edge streams and ring↔edge BLE warm in the background.
