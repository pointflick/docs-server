# Security invariants

Purpose: the normative security contract by product-lifecycle stage. Each
stage lists the concrete threats against it as numbered sub-sections
(`Threat N.k`), each with the same fields: **Vector** (which part of the
flow), **Status** (a `{% status <level> %}` pill — see
[Status labels](#status-labels)), **Invariant** and **On failure** where
a guard exists, and a **Recommendation** where one is missing or weak.
Section 9 collects the unguarded / partially guarded threats and what to
do about them.

Each lifecycle rule links to the contract that implements it and the
contracts link back here.

Endpoint/frame contracts: [Control-plane API](09-control-plane-api.md)
(includes enrollment & workload endpoints); crypto:
[Protocol & trust chain](01-protocol-and-trust-chain.md).

Related concepts:
{% link 09-control-plane-api "Control-plane API" %}
{% link 03-enrollment "Enrollment concepts" %}
{% link 01-protocol-and-trust-chain "Trust chain & leases" %}
{% link 02-rolling-ir-id "Rolling IR identity" %}
{% link 10-edge-routing "Edge selection" %}

## Lifecycle flow

Stages in order — each stage guards the next; click a stage to jump to
its threats. §9 collects the unguarded gaps that cut across all stages
(no sub-threat expansion here). The second row continues the chain
right-to-left.

```drawio
<mxfile host="doc-server"><diagram id="lifecycle" name="Lifecycle"><mxGraphModel><root>
<mxCell id="0"/><mxCell id="1" parent="0"/>
<mxCell id="s1" value="§1 Admission&#10;&amp; enrollment" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#1-admission-enrollment"><mxGeometry x="20" y="20" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s2" value="§2 Identity&#10;&amp; credentials" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#2-identity-credentials"><mxGeometry x="210" y="20" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s3" value="§3 Transport&#10;establishment" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#3-transport-establishment"><mxGeometry x="400" y="20" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s4" value="§4 Selection&#10;&amp; binding" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#4-selection-binding"><mxGeometry x="590" y="20" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s5" value="§5 Session&#10;execution" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#5-session-execution"><mxGeometry x="780" y="20" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s6" value="§6 Replay &amp;&#10;exactly-once" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#6-replay-exactly-once-execution"><mxGeometry x="780" y="112" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s7" value="§7 Revocation&#10;&amp; expiry" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#7-revocation-expiry"><mxGeometry x="590" y="112" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s8" value="§8 Availability&#10;&amp; rate limiting" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#8-availability-rate-limiting"><mxGeometry x="400" y="112" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="s9" value="§9 Unguarded&#10;threats" vertex="1" parent="1" link="/doc/control-plane-docs-12-security-invariants#9-unguarded-threats-recommendations"><mxGeometry x="210" y="112" width="156" height="58" as="geometry"/></mxCell>
<mxCell id="e1" edge="1" parent="1" source="s1" target="s2" style="exitX=1;exitY=0.5;entryX=0;entryY=0.5"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e2" edge="1" parent="1" source="s2" target="s3" style="exitX=1;exitY=0.5;entryX=0;entryY=0.5"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e3" edge="1" parent="1" source="s3" target="s4" style="exitX=1;exitY=0.5;entryX=0;entryY=0.5"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e4" edge="1" parent="1" source="s4" target="s5" style="exitX=1;exitY=0.5;entryX=0;entryY=0.5"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e5" edge="1" parent="1" source="s5" target="s6" style="exitX=0.5;exitY=1;entryX=0.5;entryY=0"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e6" edge="1" parent="1" source="s6" target="s7" style="exitX=0;exitY=0.5;entryX=1;entryY=0.5"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e7" edge="1" parent="1" source="s7" target="s8" style="exitX=0;exitY=0.5;entryX=1;entryY=0.5"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e8" edge="1" parent="1" source="s8" target="s9" style="exitX=0;exitY=0.5;entryX=1;entryY=0.5"><mxGeometry relative="1" as="geometry"/></mxCell>
</root></mxGraphModel></diagram></mxfile>
```

## Status labels

Threat status uses the doc-server directive `{% status <level> %}`
(rendered as a coloured pill; the vocabulary lives in `mdmini.STATUS_LEVELS`):

| status | syntax | meaning |
|---|---|---|
| {% status guarded %} | `{% status guarded %}` | a mechanism in the flow enforces the invariant |
| {% status caveats %} | `{% status caveats %}` | guarded by design, but relies on a stated deployment or operational condition |
| {% status partial %} | `{% status partial %}` | part is guarded; the rest is open or only bounded |
| {% status accepted %} | `{% status accepted %}` | not prevented, consciously accepted within a stated lifetime or blast radius |
| {% status unguarded %} | `{% status unguarded %}` | no mechanism in the current flow prevents it |
| {% status design %} | `{% status design %}` | outside the trust model — host/root or physical compromise |

The threat map's **overall** is the weakest threat in that stage, in the
order `guarded` > `caveats` > `partial` > `accepted` > `unguarded` >
`design`. The directive works in lists, paragraphs and table cells;
inside backticks/code fences it stays literal. An unknown level renders
as a dashed `⚠ status: <level>` warning pill.

## Threat map

| stage | threats | overall |
|---|---|---|
| 1. Admission & enrollment | 1.1 unwhitelisted enrollment · 1.2 passkey theft/sync · 1.3 ID squatting · 1.4 browser-profile compromise | {% status partial %} |
| 2. Identity & credentials | 2.1 key extraction · 2.2 credential scope abuse · 2.3 token handling | {% status caveats %} |
| 3. Transport establishment | 3.1 unauth stream use · 3.2 half-open handshakes · 3.3 handshake flood | {% status unguarded %} (3.3) |
| 4. Selection & binding | 4.1 wrong ring/device · 4.2 relay-invented intent · 4.3 IR blaster/flooding | {% status partial %} (4.3) |
| 5. Session execution | 5.1 stolen rx/edge stream · 5.2 replayed/re-targeted command · 5.3 session fixation | {% status accepted %} (5.1) |
| 6. Replay & exactly-once | 6.1 nonce/result replay · 6.2 withheld-window select · 6.3 delayed result / clock | {% status partial %} (6.2, 6.3) |
| 7. Revocation & expiry | 7.1 revoked lease still used · 7.2 stale binding · 7.3 clock skew · 7.4 recycled ring id resurrection | {% status partial %} (7.3) |
| 8. Availability & rate limiting | 8.1 single noisy node · 8.2 unauth API/stream flood · 8.3 LAN flood | {% status unguarded %} (8.2, 8.3) |
| 9. Host, physical, supply chain | 9.1 API/handshake DoS · 9.2 IR blaster · 9.3 root on host · 9.4 edge plaintext · 9.5 physical · 9.6 firmware · 9.7 operator device | {% status unguarded %} |

---

## 1. Admission & enrollment

**Lifecycle rule.** Registration is authorized per transaction by a
**whitelisted enrollment device**: the operator registers the enrollment
app's passkey/device-key credential once through the operator API
([`POST /v1/admin/enroll-devices`](09-control-plane-api.md#post-v1-admin-enroll-devices),
admin scope, device in hand), and each submission
([`POST /v1/enroll`](09-control-plane-api.md#post-v1-enroll) or the ring's
`lease_request`) carries that device's proof over a single-use challenge
nonce bound to the submission digest
([`POST /v1/enroll/challenge`](09-control-plane-api.md#post-v1-enroll-challenge)).
Device ownership — possession of the registered passkey/device key,
normally behind user verification — is the admission credential; there
is no time-boxed window and no account sign-in. The workload's own
signature proves possession of *its* key; the enrollment-device proof
proves operator authorization. The ring already holds `iss_pub`;
enrollment never distributes the issuing key.

Contracts:
{% link 09-control-plane-api#post-v1-admin-enroll-devices "POST /v1/admin/enroll-devices" %}
{% link 09-control-plane-api#post-v1-enroll-challenge "POST /v1/enroll/challenge" %}
{% link 09-control-plane-api#post-v1-enroll "POST /v1/enroll" %}
{% link 03-enrollment "Enrollment concepts & state machine" %}
{% link 09-control-plane-api#protocol-conventions "Scopes, ids & error codes" %}

### Threat 1.1 — Unwhitelisted device enrolls

- **Vector:** an attacker submits their own key + metadata from the LAN
  without operator involvement, hoping the workload signature alone is
  accepted.
- **Status:** {% status guarded %} — a workload signature proves
  possession of the submitted key, never legitimacy; admission requires
  a proof from a *whitelisted* enrollment-device credential, bound to
  this submission's digest and a single-use nonce.
- **Invariant:** the whitelist API is reachable only from the admin
  portal with admin auth, so enrollment-device credentials cannot
  self-whitelist. Unknown/revoked `enroll_device_id` →
  `403 device_not_whitelisted`; `kind` outside the device's authorized
  kinds → `403 kind_not_authorized`; expired/replayed nonce →
  `403 proof_invalid`
  ([challenge + submit](09-control-plane-api.md#post-v1-enroll-challenge)).
  The operator enrolls the device physically in pairing mode
  (LED/serial confirms).
- **On failure:** `403` above, or `409 id_taken` (see
  [`POST /v1/enroll`](09-control-plane-api.md#post-v1-enroll) errors);
  duplicate id is not overwritten while `registered`; nothing is
  registered by an unproven submission.
- **Recommendation:** register enrollment-device credentials only in
  person, with narrow `kinds`; log every submission with device id and
  source IP for audit; alert on `device_not_whitelisted` spikes.

### Threat 1.2 — Enrollment passkey/device key stolen, synced, or coerced

- **Vector:** the enrollment phone (or its synced passkey vault) is taken
  over, and the attacker generates valid enrollment proofs
  ([submit keyless devices](09-control-plane-api.md#post-v1-enroll),
  [list workloads](09-control-plane-api.md#get-v1-admin-workloads)).
- **Status:** {% status partial %} — proofs are sender-constrained (a
  copied proof is single-use and digest-bound), and whitelisting is
  revocable per device
  ([`DELETE …/enroll-devices/{id}`](09-control-plane-api.md#delete-v1-admin-enroll-devices-id));
  but whoever holds the device/credential *is* an authorized operator.
  Synced passkeys extend possession to every device signed into that
  account, which weakens the "this phone" property.
- **Invariant:** credential private keys never leave the platform
  authenticator/keystore; proofs are verified against the registered
  public key and are single-use; revocation takes effect on the next
  proof. Already-registered workloads keep their `enroll_device_id`
  trace and are unaffected by a device revocation unless the operator
  explicitly cascades the revocation to them (see 1.4).
- **On failure:** revoke the enrollment device (admin); rotate to a new
  credential; audit submissions under that device id.
- **Recommendation:** prefer device-bound (non-synced) passkeys or a
  hardware security key as the whitelisted credential; otherwise treat
  the sync account's device set as the operator set. Bind user
  verification (biometric/PIN) on every proof; per-device `kinds`
  restrictions; alert on proofs outside attended enrollment sessions.
  Source-IP allowlisting is only a second signal, never the identity
  (DHCP churn, shared NAT, VPN).

### Threat 1.3 — ID squatting / duplicate identity

- **Vector:** a previously registered `(kind,id)` is claimed again or
  two pending enrollments target the same id.
- **Status:** {% status guarded %} — registry uniqueness: one
  registration per `(kind,id)` key.
- **On failure:** `409 id_taken`; nothing is overwritten; revoke +
  re-enrollment (new whitelisted proof) is the only path to re-register
  (see [workload registry](09-control-plane-api.md#get-v1-admin-workloads)).

### Threat 1.4 — Webapp phone browser-profile compromise (masquerade)

- **Vector:** an attacker gains execution in the paired phone’s browser
  profile (unlocked device, synced/compromised profile, or script running
  in the phone webapp origin) and signs enrollment, own-record, or Admin
  UI sign-in challenges with the phone’s enrolled key
  ([pairing](14-admin-ui.md#post-ui-api-pair-enroll),
  [phone-data](14-admin-ui.md#post-ui-api-phone-data),
  [phone-login](14-admin-ui.md#post-ui-api-phone-login)).
- **Status:** {% status partial %} — the webapp key is a WebCrypto
  *software* key in IndexedDB, generated non-extractable so page script
  cannot export its bytes; but any code able to run in that profile can
  *use* it to sign, and there is no per-proof user verification. Profile
  possession is therefore signing possession: the mitigations are scope
  limits (admin-chosen `kinds`, `admin_ui` off by default), single-use
  nonces, and instant revocation — not hardware binding.
- **Invariant:** the private key never leaves the device (only signatures
  and the public key cross the wire); the server verifies every proof
  against the registered public key with single-use, digest-bound nonces;
  a phone enrolls only its authorized `kinds`, and can enter the Admin UI
  only when `admin_ui` was granted by the operator at pairing (or via
  `PATCH /v1/admin/enroll-devices/{id}`). Revoking the enrollment device
  kills its proof authority on the next proof; workloads it enrolled keep
  their `enroll_device_id` trace and stay registered as orphans unless
  the revocation explicitly cascades (`?revoke_workloads=true`).
- **On failure:** revoke the enrollment device (optionally cascading to
  its enrolled workloads), re-pair with a fresh key (clear the browser’s
  site data), and audit workloads by their `enroll_device_id` trace
  ([enrollments](09-control-plane-api.md#post-v1-enroll-challenge)).
- **Recommendation:** prefer a platform authenticator (WebAuthn passkey
  with user verification) as the whitelisted credential where available —
  it binds signing to biometric/PIN presence and hardware-backed storage;
  treat an unlocked browser profile as operator possession; grant
  `admin_ui` only to the operator’s daily phone; alert on proofs from
  unexpected source IPs as a secondary signal only (see 1.2).

---

## 2. Identity & credentials

**Lifecycle rule.** Keys and credentials stay separate by role:

| credential | holder | scope / purpose |
|---|---|---|
| `iss_priv` | control-plane only | signs leases; never leaves the server |
| `eph_priv` | ring, per lease | ephemeral; destroyed on swap/expiry |
| `id_pub` private key | each rx/edge, persistent in NVRAM | enrollment submit + stream handshake |
| enrollment-device passkey/device key | whitelisted enrollment device only | proves operator authorization per enrollment transaction (scope `enroll`, `kinds`-restricted) |
| admin token | operator only | scope `admin`: workload management, revocation, whitelisting enrollment devices |

Contracts:
{% link 09-control-plane-api#protocol-conventions "Lease scopes & keys" %}
{% link 01-protocol-and-trust-chain#trust-boundaries "Trust boundaries" %}
{% link 09-control-plane-api#get-v1-admin-workloads "Workload scopes in the registry" %}

### Threat 2.1 — Ring or node private key extracted

- **Vector:** physical/side-channel extraction of `eph_priv` (ring) or the
  persistent `id_pub` key (rx/edge) from flash/debug port.
- **Status:** {% status caveats %} — `eph_priv` is volatile per lease
  ([lease creation](01-protocol-and-trust-chain.md#1-lease-creation-mutual-verification),
  short exposure) and `id_pub` is persistent in NVRAM (long exposure); no
  secure element is assumed, so the guard relies on physical protection.
- **On failure:** revoke the workload
  ([`POST …/revoke`](09-control-plane-api.md#post-v1-admin-workloads-kind-id-revoke),
  epoch bump + identity rejection) and re-enroll with a fresh whitelisted
  proof; bindings end immediately ([§7](#7-revocation-expiry)).
- **Recommendation:** disable debug interfaces on production units; store
  `id_pub` keys read-protected; consider secure-element/key-slot storage
  when the EFR32 part allows it; monitor failed handshakes.

### Threat 2.2 — One credential carries too many powers

- **Vector:** an enrollment device is also given `admin` (whitelist and
  revocation powers), or one token covers both scopes.
- **Status:** {% status caveats %} — guarded by the separate
  [scopes](09-control-plane-api.md#protocol-conventions): whitelisted
  enrollment credentials authorize enrollments only (per-device `kinds`);
  whitelisting/revocation stays admin-only.
- **Recommendation:** one credential per person/device; never ship
  `admin` to the enrollment app; audit scope changes in
  [workload records](09-control-plane-api.md#get-v1-admin-workloads).

### Threat 2.3 — Weak credential storage / comparison

- **Vector:** timing attacks on token compare; enrollment private keys
  exported from the phone or logged.
- **Status:** {% status guarded %} — passkey/device private keys stay in
  the platform authenticator/keystore and never leave the device; admin
  tokens are stored hashed and compared in constant time, never logged;
  rotating an enrollment credential replaces the whitelist entry, not
  identity keys.

---

## 3. Transport establishment

**Lifecycle rule.** Both streams open with a signed three-way handshake
(`SYN` → `SYN-ACK` (session nonce) → `ACK` (signature) → `ESTABLISHED`).
No application frame before `ESTABLISHED`; failures are fail-closed
(`RST` + close: 4401 bad identity, 4403 revoked, 4408 no `ACK` in 30 s).

Contracts:
{% link 09-control-plane-api#websocket-streams "Stream handshake, PING/PONG & FIN" %}
{% link 01-protocol-and-trust-chain#2-connect-active-lease "Connect flow" %}
{% link 09-control-plane-api#errors-limits "Stream handshake rate limit" %}

### Threat 3.1 — Acting on an unauthenticated stream

- **Vector:** a client connects and sends `ir_select` / `command` before
  completing the handshake, or sends a forged `ACK`.
- **Status:** {% status guarded %}.
- **Invariant:** no application frame is accepted before `ESTABLISHED`
  ([stream handshake](09-control-plane-api.md#websocket-streams)).
- **On failure:** frame ignored before `ESTABLISHED`; bad/unknown key →
  `RST unauthorized`, close 4401; no state is created.

### Threat 3.2 — Half-open / dangling handshakes

- **Vector:** many sockets held between `SYN` and `ACK` (no nonce answer),
  or silent peers after establishment.
- **Status:** {% status partial %} — handshake gives 30 s to complete;
  transport pings after 20 s and closes after 60 s of silence; separate
  bound-session idle timeout 60 s (`PING` does not count); no pre-auth
  per-IP connection cap.
- **Invariant:** [close/idle rules](09-control-plane-api.md#websocket-streams)
  and [session inactivity](09-control-plane-api.md#rx-stream).
- **Recommendation:** cap concurrent pre-`ESTABLISHED` connections per
  source IP; lower the `SYN`→`ACK` window under load.

### Threat 3.3 — Handshake flood (unauth resource exhaustion)

- **Vector:** many `SYN`s from spoofed/unenrolled identities (each costs a
  nonce + lookup).
- **Status:** {% status unguarded %} against a distributed flood; the
  per-IP+identity `SYN` bucket (60/min burst 10, see
  [rate limits](09-control-plane-api.md#errors-limits)) only slows a
  single source (see [Threat 9.1](#9-unguarded-threats-recommendations)).

---

## 4. Selection & binding

**Lifecycle rule.** IR exists only to *select*: pointing a ring at an rx
expresses “interface with this rx's device”; the rolling id tells the
control-plane **which ring** is interfacing with **which device** (several
rings, ≤32, may share one space). Before anything binds it resolves the
lease by trial HMAC inside its window, checks expiry/epoch/scope, checks
the ring may actuate the rx's linked device, then runs the bind challenge
(ring signs `(nonce, device_id, on_select_action, lease_id)` via an edge).
On success the stream binds to `(rx_id, ring_id, lease_id, device_id,
session_id)`; both sides derive the session key from `ir_key`.

Contracts:
{% link 09-control-plane-api#rx-stream "rx stream: ir_select / select_result" %}
{% link 09-control-plane-api#edge-stream "edge stream: challenge / challenge_result" %}
{% link 02-rolling-ir-id "Rolling IR identity (window & multi-ring)" %}
{% link 01-protocol-and-trust-chain#2-connect-active-lease "Connect / bind flow" %}
{% link 10-edge-routing#non-goals "Edge routing non-goals" %}

### Threat 4.1 — Wrong ring or wrong device is actuated

- **Vector:** ring A points at rx B; or a select names a ring/device pair
  the ring isn't allowed to actuate.
- **Status:** {% status guarded %}.
- **Invariant:** before the challenge, ring `allowed_devices` and device
  `allowed_actions` are checked (set via
  [`PATCH /v1/admin/workloads/{kind}/{id}`](09-control-plane-api.md#patch-v1-admin-workloads-kind-id));
  the signed `device_id` is the bound device; an `ir_select` resolving to
  a different ring/device is denied (`ring_mismatch`) and never rebinds
  implicitly.
- **On failure:** no bind, no execution;
  `select_result{status:"denied", reason:"ring_mismatch"|"device_not_allowed"}`
  ([rx stream](09-control-plane-api.md#rx-stream)).

### Threat 4.2 — Relay invents ring intent

- **Vector:** a compromised rx or edge submits `ir_select`s or commands
  the ring never emitted.
- **Status:** {% status guarded %} — at bind by the ring signature
  relayed through the edge; after bind a command needs the session tag
  ([edge stream](09-control-plane-api.md#edge-stream)), which the rx
  cannot compute.
- **On failure:** bind challenge fails (no signature) ⇒ no bind; bad
  command tag ⇒ `denied` (`tag_invalid`).

### Threat 4.3 — IR blaster / IR flooding

- **Vector:** a third party blasts IR at an rx: (a) replaying captured
  rolling ids, (b) flooding random ids to cause trial-HMAC load, (c)
  jamming/blinding a legitimate ring's frame.
- **Status:** {% status partial %} — (a) guarded by the rolling window
  ([window algorithm](02-rolling-ir-id.md#design): counter > last,
  ≤ last+16, one bind per lease/counter); (b) partially — trial HMAC is
  ≤ 512 hashes/frame and rx buckets are per node, but the attacker needs
  only an rx (or its own rx creds) to trigger challenges; (c) unguarded
  (physical IR jam, see [§9.2](#9-unguarded-threats-recommendations)).
- **Recommendation:** per-rx rate limit on `ir_select` with drop before
  trial HMAC when over; challenge creation per ring capped at 10/s
  ([rate limits](09-control-plane-api.md#errors-limits)); for jamming,
  reliance on the ring's BLE command path (works without IR once bound)
  and longer binding idle if physical DoS is a concern.

---

## 5. Session execution

**Lifecycle rule.** After binding, commands originate from the ring over
BLE and are relayed by an edge as
[`command {session_id, seq, action, arg, tag}`](09-control-plane-api.md#edge-stream).
The control-plane executes only if: stream bound and live, `seq`
strictly greater than the last accepted, `tag` verifies under the session
key (`Truncate16(HMAC-SHA256(session_key, session_id‖seq_u64LE‖action‖arg))`;
the rx never sees this key), `device_id` is the bound device, and the
device's allowed set contains `action`. Authorization is per **connection**
(mTLS-like: the handshake establishes the authorized session; traffic on
it is then trusted for its lifetime). The binding ends at `FIN`, stream
close, lease expiry, epoch bump/revoke, ring/device mismatch, or **60 s
without an accepted frame** (`ir_select` or command; `PING` does not
count); re-interfacing re-runs the challenge. Accepted risk: until the
binding ends, its holder can actuate the one bound device within its
allowed actions.

Contracts:
{% link 09-control-plane-api#edge-stream "edge stream: command / command_result" %}
{% link 01-protocol-and-trust-chain#2-connect-active-lease "Bound session & session key" %}
{% link 09-control-plane-api#patch-v1-admin-workloads-kind-id "allowed_devices / allowed_actions" %}

### Threat 5.1 — Stolen / compromised rx or edge stream

- **Vector:** attacker takes over an rx (e.g. its `id_pub` key) and sends
  commands or selects on the established stream.
- **Status:** {% status accepted %} — command forging is guarded (no
  session key on the rx); for the bound session itself, whoever holds the
  bound stream can actuate the one bound device within its allowed
  actions until the binding ends (60 s idle, lease expiry or revoke).
- **Recommendation:** keep bindings short (60 s idle is the intended
  bound); require re-select after significant inactivity; alert on
  command bursts; revoke the identity
  ([`POST …/revoke`](09-control-plane-api.md#post-v1-admin-workloads-kind-id-revoke))
  if abuse is suspected.

### Threat 5.2 — Replayed, delayed or re-targeted command

- **Vector:** duplicate `command` frames (same `seq`) or a command for a
  different device/action than the bound one.
- **Status:** {% status guarded %} — strictly increasing `seq` per
  session, session tag over `(session_id, seq, action, arg)`, bound
  device, allowed sets.
- **On failure:** `denied` with `seq_replay` / `tag_invalid` /
  `device_mismatch`; duplicates replay the recorded `command_result` and
  never execute twice ([edge stream](09-control-plane-api.md#edge-stream)).

### Threat 5.3 — Session fixation / cross-ring command

- **Vector:** a command tagged for `(ring A, session X)` submitted on
  another edge or session, or after a rebind.
- **Status:** {% status guarded %} — tag is bound to `session_id` + `seq`,
  session belongs to one `(rx_id, ring_id, lease_id)`
  ([state machines](09-control-plane-api.md#state-machines)), and
  rebinding mints a new `session_id`/nonce; old session tags no longer
  verify.

---

## 6. Replay & exactly-once execution

**Lifecycle rule.** A challenge authorizes at most one execution: its
nonce is consumed at first evaluation (success or failure) or expiry;
late results (past `expires_at`) are discarded; duplicates never
re-execute (`challenge_id`s remembered until lease expiry, newest 1024
per lease). At most one bind challenge in flight per ring (concurrent
first selects answer `busy`). Each `(lease_id, counter)` IR selection and
each `(session_id, seq)` command executes at most once, across reconnects
while counters are remembered.

Contracts:
{% link 02-rolling-ir-id#design "Rolling counter window" %}
{% link 09-control-plane-api#edge-stream "challenge_result / command duplicates" %}
{% link 09-control-plane-api#state-machines "Session & lease states" %}

### Threat 6.1 — Replaying a captured IR frame or challenge result

- **Vector:** an earlier `ir_select` / `challenge_result` captured on the
  wire or from a log is re-sent later.
- **Status:** {% status guarded %} — rolling counter window
  ([design](02-rolling-ir-id.md#design)), single-use nonce, result cache
  keyed by `challenge_id`/`seq`.
- **On failure:** duplicate `challenge_result` ignored; known `seq`
  replays the recorded result; stale counter is `denied`.

### Threat 6.2 — Withheld `ir_select` binds later

- **Vector:** attacker captures a valid rolling id and submits it later
  while it is still in-window.
- **Status:** {% status partial %} — counter must be in `(last, last+16]`;
  binds at most once, only while the lease is live and inside the window.
- **Recommendation:** narrow `W` (16) for stricter freshness; time-box
  challenge `expires_at`; bindings still capped by 60 s idle.

### Threat 6.3 — Delayed result / clock rollback

- **Vector:** a `challenge_result` arriving after `expires_at`; or
  replaying after the server's wall clock is set back.
- **Status:** {% status partial %} — late results are discarded and the
  nonce already consumed; clock integrity is an assumption (NTP/monotonic
  clock on the control-plane, `exp` in
  [lease wire format](01-protocol-and-trust-chain.md#wire-format)).
- **Recommendation:** use monotonic time for expiry comparisons where
  available; alert on large clock jumps.

---

## 7. Revocation & expiry

**Lifecycle rule.** Revocation is immediate: an `epoch` bump (ring) or
workload
[revoke](09-control-plane-api.md#post-v1-admin-workloads-kind-id-revoke)
stops cached leases from verifying, ends bindings, cancels
pending challenges (results discarded), sends `session_expired` to bound
rx streams ([rx stream](09-control-plane-api.md#rx-stream)), and fails
the revoked identity's next `ACK` (open streams closed). Lease expiry and
the 60 s idle timeout end bindings the same way. Revocation is not
retroactive to already-executed actions.

Contracts:
{% link 09-control-plane-api#post-v1-admin-workloads-kind-id-revoke "POST /v1/admin/workloads/{kind}/{id}/revoke" %}
{% link 01-protocol-and-trust-chain#1-lease-creation-mutual-verification "Lease epoch & expiry" %}
{% link 09-control-plane-api#rx-stream "session_expired" %}

### Threat 7.1 — Revoked lease or identity still in use

- **Vector:** a stolen ring/laptop keeps using a cached lease, cached
  binding, or its identity key after the operator revokes it.
- **Status:** {% status guarded %} — every select/command/handshake
  consults current epoch/status and the live binding set.
- **On failure:** `session_expired`, `denied` (epoch/revoked), `RST 4403`
  at next handshake; pending challenge results discarded
  ([revoke effects](09-control-plane-api.md#post-v1-admin-workloads-kind-id-revoke)).

### Threat 7.2 — Stale binding survives expiry

- **Vector:** a bound rx stream stays open after its lease expires or is
  revoked.
- **Status:** {% status guarded %} — bindings are tied to `lease_id` +
  epoch ([state machines](09-control-plane-api.md#state-machines));
  expiry sweep and epoch bump end them.

### Threat 7.3 — Clock skew lets an expired lease look valid

- **Vector:** ring/control-plane clocks disagree, extending or shortening
  `exp`.
- **Status:** {% status partial %} — expiry is checked server-side
  against the control-plane clock (`exp` is u32 unix,
  [wire format](01-protocol-and-trust-chain.md#wire-format)); the ring's
  own check is a second opinion.
- **Recommendation:** NTP on the control-plane; pick lease TTL comfortably
  longer than expected skew.

### Threat 7.4 — Revoked ring resurrected by a recycled `ring_id`

- **Vector:** a revoked ring's `ring_id` is deleted/purged and reassigned
  to a new ring workload, while any old ring-scoped state survives the
  recycle. Two concrete paths:
  - **Stale lease:** the old lease stays under `cp.leases[ring_id]` (or
    returns from a snapshot). The new workload record starts at
    `epoch = 0`, matching the revoked lease's epoch, so the rolling-IR
    lookup accepts the old `ir_key`/`ir_id`; the attacker's old ring
    still holds `eph_priv` and signs the bind challenge for the stale
    lease's `eph_pub`/`lease_id`/nonce, binding an rx and controlling its
    device.
  - **Stale binding:** the old binding survives with its `session_id` and
    session key derived from the old `ir_key`. The new ring record has a
    fresh lease at `epoch = 0`; the old ring still knows the old key and
    can emit valid session tags. Command execution verifies the binding's
    session key without comparing the binding's `lease_id` to the new
    lease, so the old ring's commands execute on the bound device.
- **Status:** {% status guarded %} — `RevokeWorkload` keeps the record as
  `revoked` with a bumped ring `epoch`; `allocID` treats every existing
  `(kind,id)` entry as taken, and there is no production delete/recycle
  path.
- **Invariant:** `ring_id` is never reassigned within a control-plane
  lifetime. Revocation is terminal; epoch values are monotonic per ring
  and never reset for a reused id.
- **On failure:** revocation effects are lost for the reused id; old
  leases/bindings become valid again under the new workload, and audit
  logs cannot distinguish the two rings.
- **Recommendation:** never recycle ring IDs; if a delete/re-provision
  path is added, atomically purge every ring-scoped structure (leases,
  pending binds, bindings, link stats, edge/BLE caches, enrollments,
  command results) and carry the old `epoch` high-water mark forward,
  or move to a protocol v2 with wider `ring_id` fields and immutable
  internal IDs. Do not reset `epoch` to 0 on a recycled WID.

---

## 8. Availability & rate limiting

**Lifecycle rule.** Work is isolated per enrolled node / enrollment
device with
[token buckets](09-control-plane-api.md#errors-limits) (defaults in the
API doc — a configurable policy, not a security guarantee). Excess work
is dropped before the challenge path; unauthenticated work gets the
cheapest rejection.

Contracts:
{% link 09-control-plane-api#errors-limits "Rate-limit buckets & error precedence" %}
{% link 09-control-plane-api#rx-stream "select_result rate_limited / error frame" %}

### Threat 8.1 — One noisy or spoofed node starves the ring or others

- **Vector:** a misbehaving rx sends `ir_select`s at line rate, burning the
  ring's challenge budget and other nodes' shares.
- **Status:** {% status guarded %} for a single node — per-rx `ir_select`
  bucket (20/s burst 40), per-ring challenge bucket (10/s burst 20),
  per-edge `lease_request` bucket (30/min), command bucket (100/s)
  ([rate limits](09-control-plane-api.md#errors-limits)).
- **On failure:** over-limit frames get `error{rate_limited,
  retry_after_ms}` / `select_result{rate_limited}` and never reach the
  challenge path.

### Threat 8.2 — Unauthorized DoS on the control-plane API

- **Vector:** anyone on the LAN (no credentials) hits plain HTTP
  endpoints ([HTTP API](09-control-plane-api.md#http-api):
  `GET /v1/health`, `POST /v1/enroll/challenge`, `POST /v1/enroll`) or
  opens many WSS connections before the handshake, exhausting CPU/TLS
  handshakes/sockets. The whitelisted enrollment-device proof stops them
  *acting*, but not *asking*.
- **Status:** {% status unguarded %} at the network/app edge — see
  [Threat 9.1](#9-unguarded-threats-recommendations).

### Threat 8.3 — LAN/Wi-Fi flood or shared bottleneck

- **Vector:** Wi-Fi deauth/flood, saturating the uplink to the
  control-plane, or blocking the edge↔control-plane path.
- **Status:** {% status unguarded %} — buckets cannot prevent global
  exhaustion; availability becomes a deployment concern (see
  [Threat 9.5](#9-unguarded-threats-recommendations)).

---

## 9. Unguarded threats & recommendations

Threats that the current invariants **do not** stop, ordered by how much
of the flow they expose. "Unguarded" means no mechanism in this document
prevents them; some have cheap mitigations worth adopting early. Partly
guarded gaps are included with their actual
{% link 12-security-invariants#status-labels "Status labels" %}.

### Threat 9.1 — Unauthorized DoS on the control-plane API / handshake flood

- **Affected flow:** every
  [HTTP endpoint](09-control-plane-api.md#http-api) and the `SYN` of both
  [streams](09-control-plane-api.md#websocket-streams) — reachable before
  any authentication.
- **Status:** {% status unguarded %}. Rate-limit buckets
  ([Errors & limits](09-control-plane-api.md#errors-limits)) are keyed per
  enrolled identity / enrollment device, so unauthenticated or
  invalid-token requests do not consume a bucket. TLS handshake + JSON
  parse + nonce generation happen before any credential is checked.
  Authenticated buckets already key on the *observed* peer address in
  places (enroll submit/challenge: enrollment-device id + source IP;
  stream handshake: node identity + IP — see
  [Errors & limits](09-control-plane-api.md#errors-limits));
  unknown sources have no bucket yet.
- **Recommendation:** (1) cheap edge guards before auth: connection cap
  per source IP, global `SYN` rate limit, reject oversized bodies (4 KB
  limit exists) and unparseable JSON at the socket level; (2) tiered
  buckets for unauthenticated sources keyed by the *observed* source IP
  (e.g. 30 req/min). Observed IP is a cost-raiser, not an identity: a
  completed TCP/TLS connection cannot be blindly IP-spoofed, but a LAN
  attacker can still rotate DHCP leases, hold several addresses, use
  IPv6 privacy addresses, or sit behind shared NAT — so pair IP buckets
  with per-IP connection caps and global load shedding. A MAC address is
  **not** a usable identifier here: it is visible only on the same L2
  segment (ARP/NDP cache), disappears across routers/VLANs/VPNs/a reverse
  proxy, is randomized by phone/Wi-Fi privacy modes and trivially
  spoofable, and any client-asserted MAC value is untrusted. Key on
  observed IP + connection behaviour, never on claimed local addresses
  or MACs; (3) enrollment-device identity: whitelist the enrollment
  device's passkey/device-key credential through the operator API and
  bind each enrollment proof to credential id + `kind` + single-use
  nonce, with rate limits keyed by enrollment-device id + source IP
  (see Threats 1.1–1.2) — device possession is the admission credential,
  no account sign-in is involved; (4) serve `GET /v1/health` from a cached
  value with no work; (5) keep the control-plane on a management VLAN /
  firewall so LAN guests cannot reach it; (6) put a reverse proxy
  (Caddy/nginx/Envoy) in front for TLS termination, connection limits and
  per-IP rate limits; (7) alarm on `SYN` rate and 4xx spikes.

### Threat 9.2 — IR blaster / flooding and jamming

- **Affected flow:** ring → IR → rx →
  [`ir_select`](09-control-plane-api.md#rx-stream) (air frame in
  [Rolling IR identity](02-rolling-ir-id.md#on-air-frame-hardware-budget)).
- **Status:** {% status partial %} — replay is guarded (rolling window,
  one bind per counter); IR *flooding* by a third party with an IR LED is
  not (40 kHz LEDs are cheap), and blinding a legitimate frame is not.
  Trial HMAC cost per frame is small (≤512 hashes) but a flood still
  reaches the challenge path through any rx it can hit.
- **Recommendation:** per-rx `ir_select` drop-before-HMAC (counters
  before trial HMAC), per-ring challenge cap already present (10/s,
  [rate limits](09-control-plane-api.md#errors-limits)), add rx-side edge
  detection (e.g. ignore frames with invalid CRC-8 / pulse shape before
  reporting), rely on BLE commands after bind (IR only needed to select,
  [routing non-goals](10-edge-routing.md#non-goals)), and optionally raise
  the bind idle window if jamming is likely.

### Threat 9.3 — Root / admin access to the control-plane host

- **Affected flow:** everything — the host holds `iss_priv`
  ([trust boundaries](01-protocol-and-trust-chain.md#trust-boundaries)),
  the [registry](09-control-plane-api.md#get-v1-admin-workloads), the session
  keys ([scopes & keys](09-control-plane-api.md#protocol-conventions)),
  tokens and all state.
- **Status:** {% status design %} — no HSM/remote signer assumed. An
  attacker with root can read `iss_priv` (forge any lease for any ring),
  derive session keys from `ir_key`, alter bound state, mint admin tokens,
  and erase logs.
- **Recommendation:** (1) keep `iss_priv` in an HSM / OS keystore / KMS
  or at minimum an encrypted key file unlocked at boot, so a disk copy is
  not enough; (2) short lease TTLs bound the value of a leaked ring key
  and force re-mint (still needs `iss_priv`); (3) ship logs/audit events
  off-box (append-only) so erasure is detectable; (4) pin ring `iss_pub`
  trust means an attacker-signed lease is accepted — an offline root of
  trust (another key, or the ring requiring an operator re-pair on
  suspicious epoch jumps) limits it only partially; (5) harden the host:
  no interactive shell in production, container/seccomp or minimal image,
  full-disk encryption, least-privilege service account, patched Go
  runtime, network egress restrictions; (6) have a documented incident
  path: rotate `iss_priv` → every ring re-pins `iss_pub` via a fresh
  whitelisted enrollment → bump epochs/revoke all.

### Threat 9.4 — Edge sees lease plaintext incl. `ir_key`

- **Affected flow:** control-plane → edge → ring lease delivery
  ([`lease_response` / `lease_blob`](09-control-plane-api.md#edge-stream),
  [wire format](01-protocol-and-trust-chain.md#wire-format)); the edge
  terminates the ring's BLE link.
- **Status:** {% status unguarded %} — a compromised edge can read
  `ir_key` (derive session keys for the lease's lifetime) and `eph_pub`,
  though not `eph_priv` or `iss_priv`. It can also drop/delay blobs.
- **Recommendation:** encrypt the lease payload to the ring end-to-end
  (e.g. X25519 with a ring-held static or ephemeral key, or HPKE) so only
  the ring can decrypt `ir_key`; until then treat edges as semi-trusted
  (physically secured, enrolled via whitelisted proof, revocable).

### Threat 9.5 — Physical layer: BLE jamming / relay, power cut

- **Affected flow:** ring ↔ edge BLE
  ([`link_stats`](10-edge-routing.md#inputs)), device ↔ control-plane
  network.
- **Status:** {% status unguarded %}. BLE jamming kills
  lease/challenge/commands; physical access to an edge or the host
  bypasses software entirely.
- **Recommendation:** physical tamper protection for edges/host; monitor
  `link_stats` gaps (missing reports ⇒ edge lost); buffer commands on the
  ring briefly if BLE drops; document the operating envelope (trusted
  local LAN).

### Threat 9.6 — Firmware / supply chain

- **Affected flow:** ring, rx, edge firmware and the control-plane binary
  ([stack assignment](00-overview.md#stack-assignment)).
- **Status:** {% status unguarded %} — no secure boot / signed firmware
  check is specified; a modified firmware can leak keys directly.
- **Recommendation:** secure boot + signed firmware where the SoC allows;
  reproducible builds and checksummed releases for the control-plane;
  verify build hashes before flashing.

### Threat 9.7 — Enrollment phone / operator terminal theft

- **Affected flow:** the whitelisted enrollment passkey/device key (and
  admin token) used with
  [`POST /v1/enroll/challenge`](09-control-plane-api.md#post-v1-enroll-challenge)
  and [`POST /v1/enroll`](09-control-plane-api.md#post-v1-enroll).
- **Status:** {% status partial %} — guarded at the protocol level
  (sender-constrained proofs, `kinds` restrictions, per-device
  revocation, rate limits) but the terminal holding the key is outside
  the model; possession of the device *is* enrollment authority.
- **Recommendation:** device-bound passkey/hardware-backed keys with
  user verification per proof; revoke the whitelist entry immediately
  on loss
  ([`DELETE …/enroll-devices/{id}`](09-control-plane-api.md#delete-v1-admin-enroll-devices-id));
  multiple named enrollment devices for audit.

---

## Mechanisms at a glance

| mechanism | guards against | relies on | if it fails |
|---|---|---|---|
| [enrollment-device whitelist + proof](09-control-plane-api.md#post-v1-admin-enroll-devices) | unwhitelisted/drive-by enrollment | passkey/device key stays with the whitelisted phone | `403 device_not_whitelisted`, nothing registered |
| [signed submit / lease proof](01-protocol-and-trust-chain.md#1-lease-creation-mutual-verification) | impersonating a workload key | private key stays with the workload | `403 proof_invalid`, nothing registered |
| [signed stream handshake](09-control-plane-api.md#websocket-streams) | acting on unauthenticated streams | `id_pub` key stays on the node | `RST unauthorized`, close 4401 |
| [bind challenge signature](09-control-plane-api.md#edge-stream) | relay-invented intent | `eph_priv` never leaves the ring | no bind, no execution |
| [rolling IR window](02-rolling-ir-id.md#design) | replayed/static identifiers | monotonic counter never reused (NVRAM reserve blocks) | out-of-window ⇒ `denied` |
| [session tag + `seq`](09-control-plane-api.md#edge-stream) | forged/replayed bound commands | session key known only to ring + control-plane | `denied` (`tag_invalid` / `seq_replay`) |
| [epoch bump](09-control-plane-api.md#post-v1-admin-workloads-kind-id-revoke) | continued use of a revoked lease | every check consults current `epoch` | cached leases stop verifying at once |
| [rate limiting](09-control-plane-api.md#errors-limits) | one node starving the ring or others | buckets keyed per enrolled node | excess dropped before the challenge path |
| [RSSI edge selection](10-edge-routing.md) | unreachable/stale BLE links | `link_stats` freshness (15 s TTL) | **not a security control** — any enrolled edge may relay |
