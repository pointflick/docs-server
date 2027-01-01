# Rolling IR identity

The on-air `8byteID` **is** the rolling `ir_id` (one layer): a per-lease
rolling code, so a captured IR frame cannot be replayed later. No static
alias anywhere.

Threats and status:
{% link 12-security-invariants#4-selection-binding "Threat 4.3 — IR blaster / flooding" %},
{% link 12-security-invariants#6-replay-exactly-once-execution "Threats 6.1–6.2 — replay & withheld select" %}.
Frames: {% link 09-control-plane-api#rx-stream "ir_select" %};
lease format: {% link 01-protocol-and-trust-chain#wire-format "lease wire format" %}.

## Design

1. **`ir_key` delivered in the signed lease**: 32 random bytes minted by
   the control-plane inside the signed payload (layout in
   [Protocol & trust chain](01-protocol-and-trust-chain.md)), delivered
   only over a bonded LE Secure Connections link.
2. **Compute the rolling ID per transmission**:
   - ring keeps a u64 monotonic counter, starting at 0 per lease, never
     reused: persist reserve blocks to NVRAM (write ahead in blocks of 16,
     use from RAM) so reboots/wear don't roll back or wear the flash;
   - `ir_id = Truncate64(HMAC-SHA256(ir_key, counter_u64_LE))` — first 8 bytes.
3. **Verify by trial + sliding window**:
   - control-plane can't look `ir_id` up as a key, so for each active lease
     (≤32 rings) it computes expected ids for counters in the window and
     compares: ≤32 × W HMACs per frame, trivial for the Go control-plane;
   - accept only `counter ∈ (last_counter, last_counter + W]`, **W = 16**
     to absorb dropped IR bursts; on accept set `last_counter = counter`
     (skipped values become replay-dead), evict older values.

```mermaid
flowchart TD
  A[IR frame: ir_id] --> B{match active lease<br/>ir_key?}
  B -->|no| D[drop frame]
  B -->|yes| C{counter in<br/>(last, last+W]?}
  C -->|no| D
  C -->|yes| E[advance last_counter]
  E --> F[challenge ring via edge<br/>WSS → BLE]
```

## Interaction with the trust chain

On a valid windowed hit, control-plane resolves `ir_id` → active lease and
continues at step 3 of the connect flow: the frame is an `ir_select` that
*selects* this rx's linked device. The frame has to carry the rolling id —
with several rings in one space, it is how the control-plane knows *which*
ring is interfacing with *this* device (and can check that this ring is
allowed to actuate it) before anything binds. On an unbound rx stream that means
challenging the ring via the edge (control-plane —WSS stream→ edge —BLE→
ring) and binding the stream on success; on a bound stream a further
`ir_select` for the same ring/device is a no-op (commands then arrive from
the ring over BLE, not by IR). The rolling ID is a *selection + freshness
signal*, not authorization by itself — the bind challenge signature gates
binding (see [Control-plane API](09-control-plane-api.md) and
{% link 12-security-invariants#4-selection-binding "Security §4 — Selection & binding" %}).
It does not authenticate the rx stream: transport authentication is the
signed stream handshake (`SYN`/`SYN-ACK`/`ACK`), see
{% link 12-security-invariants#3-transport-establishment "Security §3 — Transport establishment" %}.

## On-air frame & hardware budget

Frame = `ir_id (8 B) || CRC-8 (1 B)` = 72 bits, pulse-distance at the
pcb-v2 §6 timings (500 µs mark; 500 µs space = 0, 1,000 µs space = 1;
2.5 ms start; 500 µs end mark):

- airtime ≈ 3 ms + 72 bits × 1.0 ms + 0.5 ms × (number of 1-bits)
  ≈ **75–111 ms** (~93 ms typical);
- every mark is still 500 µs / 20 carrier cycles at 40 kHz — inside the
  TSOP38240 AGC limits from pcb-v2 §6, no hardware change implied;
- mark time ≈ 37 ms/frame at 20 % carrier duty ⇒ effective LED duty ≈ 8 %,
  same order as the 32-bit estimate (~7.4 mA streaming, ~0.0002 mAh/frame —
  negligible next to system awake time). Still confirm LED current and
  receiver range on the assembled unit (pcb-v2 first-article checks).
- rx firmware needs a 72-bit capture buffer (was 32) — firmware only.

Receiver validates CRC-8 before reporting; control-plane never trusts a
frame on CRC alone — the windowed HMAC match (above) is the check.
