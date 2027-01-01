# Diagrams

The doc server renders — server-side, no CDN — mermaid, Graphviz DOT,
and draw.io (diagrams.net) XML into animated, navigable SVG. Layout is
computed, not hand-tuned: **node and label boxes are sized from measured
text, edge labels sit inline on their own edge, and cycle/skip edges run
on outside lanes**, so arrows/labels do not overlap by construction.
Authoring rules live in the project skill
`code/.opencode/skills/diagrams/SKILL.md` (also referenced from
`AGENTS.md`).

## Authoring

````markdown
```mermaid
sequenceDiagram
  participant R as ring
  participant C as control-plane
  R->>C: eph_pub + ring_id
  C-->>R: (payload, iss_sig)
```
````

Supported:

| fence / file | types | notes |
|---|---|---|
| `` ```mermaid `` | `sequenceDiagram`, `stateDiagram-v2`, `flowchart`/`graph` (LR/RL/TD/BT) | participants/actors, `->>`/`-->>`/`-x`, `loop`/`alt`/`opt`/`rect`, notes, activations; states `[*]`, self-loops; flowchart shapes `[] {} () (()) [[]] >`, `:::` classes ignored, `click` links |
| `` ```dot `` / `` ```graphviz `` | digraph | `label=`, `shape=diamond/circle/box`, `rankdir=` |
| `` ```drawio `` or any swept `*.drawio` file | draw.io XML (`mxfile`/`mxGraphModel`, plain or base64+zlib compressed) | author geometry preserved; rounded/rectangle, ellipse, rhombus, cylinder-ish; `exitX/exitY`, edge points, fill/stroke/font colors, `link` |
| `![](path.drawio)` in markdown | embeds that file's diagram | standalone page at `/diagram/<id>` |

Unsupported mermaid types (gantt, gitGraph, …) render an error panel
with the source — the page never breaks. Everything is also listed on
the home page and in `/api/index.json` → `diagrams`.

## Section rings (`{% link %}`)

Jump from one concept page to a dedicated concept page with a clickable
ring chip (dotted pill + →), resolved server-side. Syntax (shown in a
fence so it stays literal here):

````markdown
{% link 03-enrollment %}
{% link 09-control-plane-api#security-invariants "Security invariants" %}
{% link 10-edge-routing "Edge selection" %}
````

- Target: a doc id, id suffix, filename stem (`03-enrollment`), relative
  `.md` path, optionally with `#heading-anchor`. Default label = the
  target doc's H1 (or “Doc § Heading” for an anchor); trailing text after
  the target overrides it.
- Rendered as `.section-link`; an unresolved target renders a dashed
  ⚠ chip instead of breaking the page. Inside backticks/code fences the
  syntax stays literal.
- Syntax/limits live in `mdmini.py` (`section_fn`) and
  `Index.resolve_section` in `../dev-board/server.py`.

## Status pills (`{% status %}`)

Security/threat status uses a fixed-vocabulary pill directive instead of
bold prose (`guarded`, `caveats`, `partial`, `accepted`, `unguarded`,
`design`), resolved in `mdmini.STATUS_LEVELS`; it works in paragraphs,
lists and table cells and needs no resolver:

````markdown
- **Status:** {% status partial %} — one part guarded, one open
| overall | {% status unguarded %} |
````

Rendered as `.status.status-<level>`; an unknown level shows a dashed
`⚠ status: <level>` warning pill; inside backticks/code fences the syntax
stays literal. The meanings, weakest-link ordering and worked examples
live in {% link 12-security-invariants#status-labels "Security invariants § Status labels" %}.

## Expandable sections (`{% details %}`)

Collapsible verbose blocks use a block directive around any Markdown content
(shown in a fence so it stays literal here):

````markdown
{% details Full breakdown: what `POST /v1/enroll` validates and does %}
##### Steps

| stage | check |
|---|---|
| proof | nonce + signature |

```json
{"ok": true}
```
{% enddetails %}
````

- Title after `details` is rendered inline (inline code/bold allowed);
  missing title defaults to `Details`.
- Body renders recursively: headings, tables, images, lists, code fences,
  diagrams, status/link directives and nested `{% details %}` blocks.
- Rendered as `<details class="md-expand"><summary>...</summary><div class="md-expand-body">...</div></details>`;
  headings inside receive unique anchors and participate in search/index,
  and following an anchor link opens ancestor `<details>` blocks.
- Directives inside code spans/fences stay literal.

## Theme (ByteMonk-inspired)

Style borrowed from the ByteMonk (@ByteMonk) system-design videos:
near-black blueprint stage, pink→violet gradients, neon group outlines.

| token | value | used for |
|---|---|---|
| stage | `#05070f` + 48 px grid `#101d33` | diagram canvas background |
| node gradients | `#ec4899→#8b5cf6`, `#a855f7→#6366f1`, `#d946ef→#9333ea`, `#0891b2→#2563eb`, `#db2777→#7c3aed` | service boxes (cycled by node order) |
| neon stroke | `#f0abfc` | node outlines + drop-shadow glow |
| edges | `#dbeafe` thin orthogonal, labels on `#0a0f1e` pills with `#f5d0fe` text | arrows (dashed = async/return) |
| group neon | `#4ade80` / `#f472b6` / `#22d3ee` / `#a78bfa` | sequence group + eyebrow chip |
| pulse | `#f472b6` dashes | animated flow along the active edge |
| site accent | `linear-gradient(90deg,#be185d,#c026d3,#9333ea,#6d28d9)` | hero banner, active nav, logo ring |

Authored draw.io colours are preserved; only the old default fill is
remapped onto the gradient cycle.

## Interaction (every diagram)

- **Play / step** (⏮ ▶ ⏭): steps through messages/transitions in order,
  highlighting each edge in turn; play also animates flow dashes.
  Honours `prefers-reduced-motion` for continuous animation.
- **Pan/zoom**: drag to pan, mouse-wheel to zoom at cursor, `+`/`−`/`0`,
  arrow keys pan, double-click resets, **Fit**, fullscreen (⛶).
- **Download** SVG or PNG (2×). **Source** expander shows the original.
- Nodes are focusable (`Tab`); linked nodes (`click`, draw.io `link`) navigate.

## Overlap policy

- Layered diagrams: **cycle-safe layering** — DFS marks back edges of a
  cycle and layers come from the remaining forward edges only (longest
  path), so `[*] --> NoLease` stays one layer before `NoLease` and loops
  do not blow up the spacing; barycentre ordering reduces crossings.
- **Edge labels are inline**: each label is an opaque pill centred on
  its own edge — in the gap channel between layers (vertical for LR,
  horizontal for TD) or on the edge's outside lane. Labels wrap at
  150 px; `<br/>` splits lines; quotes are stripped. Gaps along a layer
  boundary are widened to fit the widest label (LR) or the fan of
  labels (TD). A label only shifts along its line if it would collide
  with another label, never floating away from the edge.
- **Lane routing beats U-turns**: any lane edge (cycle back edge or
  forward skip edge over a layer) is routed on the outside lane of the
  side that **faces its target** — top/bottom for LR, left/right for TD
  — so the wire takes the short way round instead of running across the
  whole diagram and back. Self-loops are a small loop on the node's
  top-right. Lane stubs travel in the label-free margins of each gap
  column/row, and a node that is outermost in its layer exits/enters
  straight from that side — no line passes through another node box.
  Several edges leaving one node share a short fork trunk, then split
  into separate slots.
- State pseudo-states (`[*]`) are small dots (start `●`, end `◉`).
- Sequence diagrams: columns sized to the widest message between
  neighbours; one row per message.
- draw.io: author coordinates are authoritative, so overlaps are
  *detected* (node↔node, label↔node, label↔label), flagged in the
  `⚠ layout warnings` banner, listed in `/api/index.json`, and the
  offending nodes get a red outline. Keep draw.io boxes ≥30 px apart
  and edge labels off nodes to stay warning-free.
- Geometry is covered by tests (`code/dev-board/tests/test_diagrams.py`):
  generated SVG is parsed and every box pair asserted non-overlapping.
