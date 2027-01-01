# Edge routing

How the control-plane picks which edge MCU relays a lease or challenge to a
ring. This is an **operational routing policy, not a security mechanism**:
RSSI only says which edge hears the ring best. The edge itself is an
untrusted relay either way (see [Protocol & trust chain](01-protocol-and-trust-chain.md));
selection never grants authority.

Related concepts:
{% link 09-control-plane-api#websocket-streams "Edge stream in the API" %}
{% link 01-protocol-and-trust-chain "Lease & connect flow" %}
{% link 12-security-invariants#4-selection-binding "Security: selection & binding" %}
{% link 12-security-invariants#9-unguarded-threats-recommendations "Security: unguarded threats" %}

## Inputs

Each edge sends `link_stats` on its stream every 5 s and on change:

```json
{"type":"link_stats","links":[{"ring_id":7,"rssi_dbm":-58,"connected":true}]}
```

#### Req (`link_stats` frame, edge → control-plane)

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `links` | array | yes · — | one entry per visible ring; element schema below |

`links[]` object:

| Field | Type | Required/Default | Description |
|---|---|---|---|
| `ring_id` | int | yes · — | 1–32 |
| `rssi_dbm` | int | yes · — | BLE RSSI −127…0, e.g. `-58` |
| `connected` | bool | yes · — | ring is BLE-connected to this edge, e.g. `true` |

#### Response

| Frame | Field | Type | Description |
|---|---|---|---|
| — | — | — | none: reports are fire-and-forget; routing outcomes surface as `lease_ack` / `challenge` on the selected edge's stream (see the API doc) |

## Selection algorithm (defaults, tunable)

The control-plane keeps the latest report per `(edge_id, ring_id)` with a
**15 s TTL** (three missed reports drop the sample).

For a lease or challenge for ring `R`, among fresh candidates:

1. Prefer `connected=true` links, else any fresh scanned link.
2. Highest `rssi_dbm`; tie-break lowest `edge_id`.
3. **Hysteresis**: keep the current edge unless a challenger is ≥ **6 dB**
   stronger, or the current link is stale/disconnected.
4. No fresh candidate → lease rejected (`no_edge`); rx `select_result`
   `ring_offline`.

The edge that submitted a `lease_request` is selected at that moment (it
plainly hears the ring). Selection matters when several edges can hear it.

## Defaults (configurable)

| parameter | default | meaning |
|---|---|---|
| report interval | 5 s | edge → control-plane cadence |
| sample TTL | 15 s | stale samples are dropped |
| hysteresis | 6 dB | challenger must beat current edge by this margin |
| tie-break | lowest `edge_id` | deterministic choice on equal RSSI |

## Non-goals

- RSSI is **not** an authorization signal: any enrolled edge that relays a
  challenge correctly is interchangeable; at bind time the ring challenge
  signature authorizes the session (later ring commands ride the binding — see
  the API doc's connection authorization and
  {% link 12-security-invariants#4-selection-binding "Security §4 — Selection & binding" %}).
  A compromised edge sees lease plaintext:
  {% link 12-security-invariants#9-unguarded-threats-recommendations "Threat 9.4" %}.
- Selection does not move BLE connections; a `connected=true` link is
  reported by the edge itself. Handoff happens by the next lease/challenge
  going to the newly selected edge.
