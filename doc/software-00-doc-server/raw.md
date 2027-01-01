# Doc server — overview

Purpose: what the Dev-Board doc server is and how these notes are organized.
One tab, **DOC-SERVER**, holds the doc server itself (`../dev-board/`,
`dev-board.exe`) plus this note set; the running-system docs live with the
control-plane (`../control-plane/docs/`).

## What it is

A dependency-free Python server (stdlib only) that sweeps the
`code/dev-board/config.json` sources and serves rendered docs, diagrams,
a gallery, a structure map and the project launchpad. Workspace tabs,
`ORGANIZATION.yaml` caches and the project manager are documented below;
run it with `dev-board.exe` or `../dev-board/run.cmd`
(http://127.0.0.1:8765/).

## Reading order

1. [Source map](04-source-map.md) — what the server sweeps and why
2. [Diagrams](06-diagrams.md) — mermaid / DOT / draw.io rendering, theme, overlap policy
3. [Project manager](07-project-manager.md) — launchpad, app types, port registry
4. [Repository layout](08-repository-layout.md) — code/ · pcba/ · shell/ map, `ORGANIZATION.yaml` caches

## Appearance

Dark is the default; the sun/moon button at the top right toggles the
light palette (`html.light`, persisted in `localStorage` `db.theme.v1`).
Code, tables, pills, cards, navigation and the minimap switch with it;
diagram stages keep their dark canvas so SVG contrast is unchanged.

## Doc directives

- `{% link <doc>[#anchor] ["label"] %}` — section-ring chip between docs
  (see [Diagrams](06-diagrams.md) §Section rings).
- `{% status <level> %}` — fixed-vocabulary status pill (`guarded`,
  `caveats`, `partial`, `accepted`, `unguarded`, `design`); vocabulary
  and meanings in
  {% link 12-security-invariants#status-labels "Security invariants § Status labels" %}.
- `{% details <title> %}` ... `{% enddetails %}` — collapsible expandable
  section rendered as `<details class="md-expand">`; the body is rendered
  recursively and can contain paragraphs, headings, tables, images, code,
  diagrams, lists and nested expandable sections. Anchor links into a
  collapsed section open its ancestor `<details>` elements automatically.

## Related (control-plane operation)

{% link 00-overview "System overview" %}
{% link 01-protocol-and-trust-chain "Trust chain & leases" %}
{% link 09-control-plane-api "Control-plane API" %}
{% link 10-edge-routing "Edge selection" %}
{% link 12-security-invariants "Security invariants" %}

## Status

Sweeps, rendering, gallery, structure, launchpad, workspace tabs with
per-folder `ORGANIZATION.yaml` caches, floating section minimap and
doc-navigation hotkeys are implemented and tested
(`../dev-board/tests/`). The doc server itself is read-only from the
launchpad (`self` project) — it never starts/stops itself.
