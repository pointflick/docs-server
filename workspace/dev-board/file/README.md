# Dev-Board — pilOt documentation server & project manager

Dependency-free Python 3 (stdlib only) server that sweeps the folders in
`config.json`, compiles them into sections by source + directory tree, and
serves rendered pages with search. Re-sweep is automatic on file change.

## Run

```powershell
cd C:\Users\t11zw\OneDrive\Documents\projects\pilOt\code\dev-board
python server.py            # http://127.0.0.1:8765/
# or double-click run.cmd
python server.py --port 9000 --host 127.0.0.1
python server.py --open-browser   # also open the UI in a new browser tab once up
```

**Exe + Desktop shortcut (no Python needed at runtime):** double-click
`dev-board.exe` in this folder (or the **Dev-Board** shortcut on the
Desktop, which targets it with `--open-browser` and this folder as its
working directory, so it works from anywhere). The one-file PyInstaller
build bundles the interpreter + `server.py`/`manager.py`/`diagrams.py`/
`mdmini.py`; it reads the adjacent `config.json` and anchors everything
(exe location, not cwd) via pilOt-root auto-detection. **Relaunching
kills and replaces the running instance** (exe default `--restart`), so
double-clicking the shortcut/exe after a rebuild always runs the newest
build: the old listener is stopped, this instance takes the port, and a
new browser tab opens. `--no-restart` keeps the old instance instead
(just opens a tab); `python server.py` defaults to `--no-restart`, pass
`--restart` there too if wanted. Stop it by closing its console window.
Rebuild with `build-exe.cmd` (requires
`python -m pip install pyinstaller`); stop the running exe first, as
Windows locks a running .exe against overwrite.

## Workspaces (tabs)

Discovery is generic — no per-project bespoke paths. A **workspace** tab is
built for every folder that has a `pilOt.project.json` manifest, a swept doc
source (`config.json` `sources`), or a gallery source; sources whose root
lies inside a project folder (or vice versa) join that project's workspace.
Folders outside `code/` holding several sibling workspaces (e.g. `pcba/`)
become one collection tab with the workspaces as sub-tabs.

- Top tab strip + sidebar: **Overview** (major tab: all workspaces grouped
  by type — server/desktop/firmware/job/docs/collections), then one tab per
  workspace (Gesture Visualiser, Ring Viewer, Shell, …) and **PCBA** for the
  `pcba/` collection (sub-tabs Ring PCB · Fab — PCBWay · Batteries).
- Clicking a tab lands on its **Overview** sub-tab; **Docs / Files /
  Gallery / Models** are sub-tabs of the same workspace (`/workspace/<id>?tab=…`) —
  docs and gallery are no longer separate top-level concepts per project.
  Legacy `/project/<id>`, `/gallery`, `/structure`, `/doc/<id>` routes keep
  working.
- **Files** tab: live recursive scan of the workspace root, grouped by first
  folder (date-prefixed groups such as Fab's `2026-11-22` PCBWay uploads
  sort newest-first, with per-category counts — Gerber, BOM/data, quotes…),
  KiCad master files (`ring.kicad_pcb/.kicad_sch/.kicad_pro` + same-stem
  `.glb`) badged **MASTER**, and backups (`backup/` folders, `*.bak*`)
  collapsed into a *Backups / superseded* group at the end. Files serve
  generically at `/workspace/<id>/file/<rel>` (traversal-guarded).
- **Models** tab + in-browser **GLB viewer** (`/workspace/<id>/model/<rel>.glb`,
  dependency-free WebGL: drag orbit, wheel zoom, double-click reset).
- **⭥ Collapse all** button at the top collapses/expands every collapsible
  group on the page (sidebar, file groups, backups). Tab headings carry the
  colored-dot look (top strip, sidebar groups, collection sub-tabs).
- **Doc sort**: sidebar doc lists default to most-recently-changed first
  (newest `mtime` on top, grey `dd MMM` meta); the **Recent | Name**
  toggle at the top of the sidebar switches to alphabetical order,
  persisted in `localStorage` (`db.docsort.v1`).
- **Light / dark theme**: sun/moon button at the top right switches the
  whole shell to the light palette (`html.light` overrides in `CSS`); the
  choice is remembered in `localStorage` (`db.theme.v1`) and applied
  before `<style>` so pages do not flash dark.

### ORGANIZATION.yaml (per-folder metadata cache)

Every workspace folder carries an `ORGANIZATION.yaml` — a pointer cache, not
a second source of truth (canonical numbers stay in `pcb-v2.md`,
`battery-selector.md`, `const RING`). Fields (all optional):
`title`, `role`, `summary`, `key_files: [{path, role, label}]` (or
`{doc: <doc-id>}`), `compare: {...}` (sibling-folder comparison facts, e.g.
battery vendors — rendered as a table on the parent workspace Overview),
`files: {"<rel-or-name-or-*.ext>": {"open-options": [...]}}`, and
`prune: true` — ends org iteration at that folder: generation and server
discovery stop descending (nested `ORGANIZATION.yaml` files are removed /
ignored, nearest-ancestor lookup resolves to the pruned folder). Used by
`code/control-plane`, whose single curated org covers the whole tree.

Open-options resolve per file: exact `files:` entry → extension entry
(`*.glb`) → built-in defaults by extension (`.glb`→glb-viewer/view/download/
explorer, `.kicad_*`→kicad/download/explorer, docs/images→view/download…).
Allowed options: `view`, `glb-viewer`, `kicad`, `download`, `explorer`,
`open`. Invalid YAML never breaks a page — it is ignored with a warning.
Generate/refresh all of them with `python gen_organization.py` (curated
entries in that file win; everything else gets a stub expanded from the
folder's extensions). In the UI, each folder group's **↻ Refresh org**
button (and the workspace Overview) re-parses only that folder *and its
nested folders* (`POST /api/workspace/<id>/org-refresh {dir}`) — no full
rescan. Excluded from generation: `.git`, caches, `vendor/`, `backup/`,
`build/`.

## Add a source

Append an entry to `config.json` `sources` (`id`, `label`, `path` relative
to the pilOt root, optional `include` globs, `note`), then `POST /api/rescan`
or restart. No code change needed.

## Diagrams

Fenced `mermaid` (sequence / state / flowchart), `dot`/`graphviz`, and
`drawio` blocks — plus any swept `*.drawio` file (plain or compressed
mxfile), embeddable via `![](file.drawio)` — render server-side to SVG
(`diagrams.py`, no CDN). Layout is computed overlap-free: text-measured
node/label boxes, layered barycentre ordering for flow/state/DOT,
column/row sizing for sequences, collision-searched edge labels;
author-positioned draw.io overlaps are detected and flagged.
Every diagram is animated/navigable: step playback (⏮ ▶ ⏭), drag pan,
wheel/keyboard zoom, fit/reset, fullscreen, SVG/PNG download.
See `../docs/06-diagrams.md` for authoring rules.

## Static docs mirror (GitHub Pages)

`export_static.py` renders the read-only side of the dev-board through the
same page code into plain files: home, all docs (with minimap + nav +
copy-links), diagrams, workspace/project pages, gallery (all + per source),
the 3D GLB viewer, search index, `api/*.json` snapshots. In the mirror
(`window.DB_STATIC=1`) search runs client-side over `search-index.js`, view
history uses `localStorage`, the runner/IDE buttons are inert and the page
layout is mobile-friendly (topbar wraps with a full-width search field,
sidebar collapses, tables scroll sideways).

```powershell
python export_static.py --out public --base /docs-server/   # build only
python publish_pages.py                                     # export + push to pointflick/docs-server
```

The site is published to the public repo **`pointflick/docs-server`**
(Pages: `https://pointflick.github.io/docs-server/`, repo Settings → Pages
→ Deploy from a branch: `main` / `(root)`). Workspace file downloads are
exported for docs-sized files (≤ 1 MB, not backups) and model files
(≤ 60 MB); links to omitted files are shown inert in the Files tab.
`publish_pages.py` reads `pointflick-key.txt` at the pilOt root in-process
(never printed, never written to the repo or git config) and force-pushes
a fresh single commit of `main`. It then polls the live Pages URL with a
per-publish build token until the deployment is observable, and the
export writes a network-first `sw.js` plus no-cache meta tags so mobile
browsers pick up the new mirror instead of GitHub Pages' 10-minute HTML
cache. The Sync Pages button has a fixed width and uses a dedicated
progress spinner while exporting, deploying and waiting for Pages.

## Endpoints

| route | purpose |
|---|---|
| `/` | section index; `?q=` full-text search; diagram table |
| `/doc/<id>` | rendered page + heading TOC (`?raw=1` = raw markdown) |
| `/diagram/<id>` | standalone diagram (`?svg=1` SVG, `?raw=1` source) |
| `/api/index.json` | titles, sections, headings, words, mtime, hash, `diagrams[]` (type, nodes/edges, layout warnings) |
| `/api/search?q=` | JSON search results |
| `/api/health` | liveness + doc/diagram counts |
| `POST /api/rescan` | force re-sweep (docs + `.drawio` files) |
| `/api/projects` (+`POST .../<id>/start|stop|build|flash|open`, `GET .../<id>/logs`) | project-manager launchpad: published commands, presets, typed args, copy-path / open-in-explorer per sub-project (see `../docs/07-project-manager.md`) |
| `/project/<id>` | dedicated project page: actions, preflight, toolchain, logs |

Markdown is rendered by `mdmini.py` (headings, tables, code, lists, links,
expandable `{% details Title %}` ... `{% enddetails %}` sections whose body
renders recursively; embedded HTML in sources is escaped — use `?raw=1` for
originals). Diagram fences are dispatched to `diagrams.py` via a
`diagram_fn` callback.
Relative `.md` links between swept docs are rewritten to `/doc/<id>`;
images inside swept roots are served under `/asset/<source>/…` (guarded).

## Test

```powershell
python -m unittest discover -s tests -v
```

Note: the control-plane itself will be Go (see `../docs/00-overview.md`);
this server is Python stdlib because Go is not on this machine's PATH yet.
It can be replaced by a Go equivalent later against the same `config.json`
and `/api/index.json` contract.
