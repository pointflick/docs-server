# Repository layout

Top-level organization (Dev-Board's `/structure` page recomputes this
live on every rescan):

| folder | role |
|---|---|
| `code/` | **all software** — Dev-Board itself (`code/dev-board/`), control-plane placeholder (`code/control-plane/`), gesture-visualiser, ring-viewer, rf-sim, router, ESP-IDF test firmwares |
| `pcba/` | **PCB + assembly** — ring board design, fab packages/BOMs, assembly process, battery sourcing |
| `shell/` | **casing & externals** — FreeCAD inner shell (printed prototype) + two-part mould for casting the ring in biocompatible epoxy |
| `code/docs/` | this concise documentation set (authored specs: protocol, trust chain, project manager) + manifest templates |
| `others/` | archived/previous locations (e.g. old `kicad/tx-ir/ring` tree) — not swept; live equivalents are under `pcba/` |

## `pcba/` in detail

- `ring/` — live KiCad project (`ring.kicad_pcb/.sch/.pro`), `pcb-v2.md`
  design file, audits, `battery-selector.md`, `pcbway-order.md`,
  `doc/` (manufacturer checklist, flex bend rules), `scripts/`,
  plus `backup/` snapshot folders.
- `fab/` — PCBWay turnkey packages (`2026-10-25`, `-11-14`, `-11-15`,
  `-11-22` + `.bak`), `pilOt_BOM.csv` + per-package BOMs (csv/xls),
  gerbers/drill sets, `assembly-sheets/` (polarity + top/bottom
  assembly PNGs), `assembly-docs-v2/` step images,
  `orientation-verification-pcbway/` (audit photos, checklist,
  annotated GLB), `quotes/`.
- `batteries/` — cell vendor shortlist, one folder per vendor:
  Mastang 150732 22 mAh (capacity winner), Lithotop 120732 17 mAh
  (thinnest), Keruilong (r=9 mm, best specs), Vats Power 150732
  20 mAh — spec PDFs, dimension/quote images (AVIF/PNG), quote texts.

## `shell/` in detail

FreeCAD 1.1 projects + their generator scripts (numbers always read
live from `const RING` + board via ring-viewer, never retyped):

- `inner_shell.FCStd` (+ rev5/rev6/pre-1mm snapshots, `.step`/`.stl`
  exports) — printed prototype housing, PCBWay SLA floor process,
  ≥1.02 mm walls. Built by `build_inner_shell.py`, re-exported by
  `export_step.py`, view-fixed by `refit_view.py`. See `README.md`.
- `mould.FCStd` (`Base` + `Cap` bodies) — **two-part mould for potting
  PCB + battery in biocompatible (medical-grade intent) epoxy** into a
  solid cast ring, with exclusion reliefs where epoxy must not enter.
  Built by `build_mould.py`; STEP/STL per half. See `mould.md`.
- `ring.FCStd` — assembly-level FreeCAD project.
- `plan.md` — shell/mould decision log; `PCBWay-reply.md` — fab order
  fields; `regression/` — rev6 reference STEP.
- Many `_probe_*`/`_sect_*` audit scripts + logs from wall/section
  verification — historical analysis artifacts, not swept as docs.

Dev-Board maps all of this automatically: `pcba` and `shell` are swept
sources, workspaces are discovered from manifests + sources (PCBA is a
collection tab with Ring PCB · Fab — PCBWay · Batteries sub-tabs), their
images appear in each workspace's **Gallery** tab (images from all
subfolders), and `/structure` shows this layout with live counts.

## `ORGANIZATION.yaml` (per-folder metadata cache)

Every workspace folder (except VCS/caches/`vendor`/`backup`/`build`)
carries an `ORGANIZATION.yaml` — a pointer cache, **not** a second source
of truth: canonical numbers stay in `pcb-v2.md`, `battery-selector.md`,
`const RING` and are linked from here. Fields (all optional):

| field | meaning |
|---|---|
| `title`, `role`, `summary` | folder heading, role chip (e.g. `kicad-project`, `battery-vendor`, `pcbway-upload`, `collection`) and short note |
| `description` | human summary kept **under 100 words** (enforced by the generator) — curated for PCBA/Ring/Fab/Batteries/vendors/docs/shell, content-derived for stubs |
| `key_files[]` | `{path, role, label}` (or `{doc: <doc-id>}`) entry points rendered as chips |
| `compare{...}` | sibling-folder comparison facts (e.g. battery vendors: `vendor`, `cell_model`, `capacity_mah`, `status`, `note`) — the parent workspace renders a generic **Comparison** table when ≥2 children have it |
| `docs[]` | swept doc ids to link (e.g. `ring-pcb-battery-selector`) |
| `files{ "<name>\|*.ext": {open-options: [...]} }` | per-file/extension open options; allowed: `view`, `glb-viewer`, `kicad`, `download`, `explorer`, `open`; falls back to `*.ext` entry then built-in extension defaults |

Trust chain pinned in this doc set: `code/docs/ORGANIZATION.yaml` lists
`01-protocol-and-trust-chain.md` and `diagrams/trust-chain.drawio`
(ring —IR→ rx —WSS→ control-plane —WSS→ edge grid —BLE→ ring; the
drawio renders through Dev-Board's diagram engine).

`gen_organization.py` in `code/dev-board/` regenerates all caches
(curated entries win; other folders get a stub expanded from their
extensions, with a content-derived `description`). In the UI each folder
group and each workspace Overview has **↻ Refresh org** — `POST
/api/workspace/<id>/org-refresh {dir}` re-parses only that folder *and
its nested folders* (no full rescan). Invalid YAML is ignored with a
warning chip. Images are special: a workspace's Gallery tab aggregates
images from every subfolder, not only the root.

## Workspace tabs, doc reader & frontend memory

Navigation lives in the left sidebar (the old top chip strip and the
footer are gone): **Overview** (major tab: every workspace grouped by
app/project type), then one collapsible tab per workspace or collection
(PCBA) — **only these main project tabs carry the colored dot**.
Collection members (Ring PCB · Fab — PCBWay · Batteries) are indented
sub-sections without dots. Doc links sit directly under the tab or
member as a flat, single-line, ellipsized list (full title in tooltip) —
no duplicate sub-heading, no "root" or per-folder/date sub-headers.
Sidebar arrows toggle collapse/expand, the tab text opens the tab, and
the **collapse-all** button collapses/expands every group. The GLB
viewer renders on a sky-blue stage.

Doc pages get a **floating “On this page” rail on the right** (sticky
minimap of H2/H3 sections with tick bars); a scroll-spy highlights the
section you are reading and keeps the active entry visible. Clicking a
tab opens its Overview; **Docs / Files / Gallery / Models** are
sub-tabs of the same workspace (legacy `/project/<id>`, `/gallery`,
`/structure`, `/doc/<id>` still work).

Keyboard shortcuts: **`/`** focus search · **`Tab`** next doc ·
**`Shift+Tab`** previous doc (sidebar order, wraps) · **`Ctrl+B`**
toggle the sidebar (VS Code style). Sidebar collapse state
(`db.sidebar.v1`), collapse/expand state of every group
(`db.details.v1`), page scroll (`db.scroll.v1:<path>`) and sidebar
scroll (`db.navscroll.v1`) survive clicks, reloads and back navigation
(saved immediately + flushed on unload). UI controls are icon-first
with words in tooltips.
