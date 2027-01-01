# pilOt software — overview

One smart ring, an IR receiver, one control plane, a grid of edge MCUs near
the ring, and the devices they actuate. These docs live in `code/docs/`;
the implementations live alongside them under `code/`.

## System in one picture

```mermaid
flowchart LR
  ring["ring<br/>BMI270 · IR TX · Ed25519 ephemeral"] -->|"IR: rolling id<br/>(point at rx)"| rx["rx (ESP32)<br/>IR receiver"]
  rx -->|"WSS: ir_select<br/>(rolling id only)"| cp["control-plane (Go)<br/>registry · lease issuer<br/>challenge / verify / route"]
  cp -->|"WSS challenge (bind)<br/>(session, lease, nonce, device)"| edge["edge grid<br/>MCUs near the ring<br/>BLE relay for stability"]
  edge -->|"BLE"| ring
  ring -.->|"BLE sig · commands"| edge
  edge -.->|"WSS sig · commands"| cp
  cp -->|"authorized action only"| dev["device1…N<br/>Wiz / LIFX · peripherals"]
```

Connection loop:
**ring —IR→ rx —WSS→ control-plane —WSS→ edge —BLE→ ring.**
The edge grid is a set of MCUs deployed near the ring so the short BLE hop
stays stable; the control-plane never talks BLE to the ring directly.
All control-plane interactions are **layer-7 over Wi-Fi/LAN**: HTTP/JSON
for enrollment/operator calls, long-lived WSS streams for rx and edge.

Same picture as a draw.io file (edit in diagrams.net, edit by path):

![Trust chain (draw.io)](diagrams/trust-chain.drawio)

Flow (**connect**, authorized per connection): IR only *selects* — pointing
the ring at an `rx` means “interface with this rx's device” → `rx` sends
`ir_select` (rolling id only) over its WSS stream → control-plane resolves
the lease and the rx's linked device → bind challenge over the strongest
edge's WSS stream → edge relays it to the ring over BLE → ring signs →
signature returns → stream binds to that device (executing its optional
`on_select` action) → subsequent commands flow ring → BLE → edge → WSS →
control-plane → device.

Deep dives:
{% link 01-protocol-and-trust-chain "Trust chain & leases" %}
{% link 03-enrollment "Enrollment concepts" %}
{% link 09-control-plane-api "Control-plane API" %}
{% link 10-edge-routing "Edge selection" %}
{% link 12-security-invariants "Security invariants" %}

## Stack assignment

| component | language | notes |
|---|---|---|
| control-plane (registry, lease issuer, verifier, router) | **Go** | single binary, embedded web UI (pattern proven by gesture-visualiser) |
| ring firmware (EFR32-class SoC on the flex PCB) | C / C++ | BMI270 over I2C, BLE GATT, IR TX at 40 kHz carrier |
| rx (IR receiver) | C / C++ (ESP32) | TSOP38238/40-class receiver, reports frames upstream over a persistent WSS stream to the control-plane (signed handshake (`SYN`/`SYN-ACK`/`ACK`), see API doc) |
| edge grid (MCUs near the ring) | C / C++ | BLE GATT central to the ring (lease + challenge relay), persistent WSS stream to the control-plane (signed handshake (`SYN`/`SYN-ACK`/`ACK`)); relays blobs and writes lease/challenge to the ring over BLE — deployed near the ring for a stable BLE hop, the control-plane holds no direct BLE link |
| enrollment device (phone/PC, app-fe) | any (web/mobile) | whitelisted passkey/device key authorizes each enrollment (proof over a challenge nonce); ring/rx/edge enrollments are submitted by the workload itself and proven by signature; the ring already holds `iss_pub` |
| devices (Wiz / LIFX switches, peripherals) | C / C++ where custom; vendor API/LAN otherwise | receive only verified, control-plane-forwarded actions |
| gesture-visualiser | Go + vanilla JS (existing) | prototype / test bench, **not** the control plane — see Source map |

## Canonical sources (do not duplicate)

Geometry/placement numbers live in `const RING` in
`code/ring-viewer/index.html`; hardware decisions in
`pcba/ring/pcb-v2.md`. This doc set links to swept copies of
those instead of restating them.

## Reading order (control-plane operation)

1. [Protocol & trust chain](01-protocol-and-trust-chain.md) — leases, verification, connect flow
2. [Rolling IR identity](02-rolling-ir-id.md) — anti-replay IR signal
3. [Enrollment](03-enrollment.md) — how a workload becomes registered
4. [Plan & open decisions](05-plan-and-open-decisions.md) — build order, unresolved items
5. [Control-plane API](09-control-plane-api.md) — HTTP endpoints (enrollment, workloads, health), WSS frames, example flows
6. [Edge routing](10-edge-routing.md) — strongest-link edge selection policy
7. [Security invariants](12-security-invariants.md) — lifecycle threats, status labels, unguarded gaps and recommendations
8. [Non-functional requirements](13-non-functional-requirements.md) — HA/DR targets (RTO/RPO), capacity, deployment tiers

Doc-server notes (sweeps, diagrams, launchpad, layout):
{% link 04-source-map "Source map" %}
{% link 06-diagrams "Diagrams" %}
{% link 07-project-manager "Project manager" %}
{% link 08-repository-layout "Repository layout" %}

## Status

Documentation first. The control-plane workspace placeholder exists at
`../` (README + metadata cache; Go skeleton not yet written);
no firmware code yet. The doc server (`../../dev-board/`, `dev-board.exe`) is
the first runnable piece.
