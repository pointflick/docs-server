# Source map

The doc server (`../dev-board/`, run via `dev-board.exe` or `run.cmd`) sweeps the
folders listed in its `config.json` and compiles them into sections / workspace
tabs by source + directory tree. Edit that file to add/remove sources — no server
code change needed.

## Currently swept

| section | path (relative to pilOt root) | role |
|---|---|---|
| Software — authored | `code/docs/` | this concise doc set (canonical for software) |
| Control plane (Go) | `code/control-plane/` (`README.md`, `docs/*.md`) | planned Go control-plane: responsibilities, API sketch, layout, status |
| Gesture visualiser | `code/gesture-visualiser/README.md`, `code/gesture-visualiser/docs/` | existing Go/BLE/Three.js prototype; IMU contract, scenarios, ML pipeline |
| Ring viewer | `code/ring-viewer/README.md` | written copy of `const RING` geometry + change log |
| Ring PCB v2 | `pcba/ring/` (`pcb-v2.md`, audits, battery selector, order notes) | hardware decisions, RF, power, fab status |
| PCBA — fab & assembly | `pcba/fab/` (assembly sheets, orientation checklist, turnkey-package READMEs) | BOM/fab packages, assembly process, polarity |
| Shell — casing & moulds | `shell/` (`README.md`, `mould.md`, `plan.md`, PCBWay reply) | printed inner shell + biocompatible-epoxy mould (FreeCAD) |

Layout summary: `code/` = all software · `pcba/` = PCB/assembly/BOM/batteries ·
`shell/` = casing/epoxy/moulds — full map in [Repository layout](08-repository-layout.md),
live at `/structure`; all swept images (incl. AVIF battery specs) at `/gallery`.

Canonical-source rule (from `AGENTS.md`): geometry numbers live in
`code/ring-viewer/index.html` `const RING` and are mirrored in its README;
`pcb-v2.md` links to the viewer instead of repeating the table. Swept docs
are rendered as-is; authored docs here link rather than duplicate.

## Server endpoints

| route | purpose |
|---|---|
| `/` | section index (grouped by source + directory tree) |
| `/doc/<id>` | rendered page with heading TOC |
| `/doc/<id>?raw=1` | raw markdown source |
| `/?q=<text>` or `/api/search?q=` | full-text search (title + headings + body) |
| `/api/index.json` | machine-readable index: title, section, headings, size, mtime, hash |
| `/api/health` | liveness + swept-file count |
| `POST /api/rescan` | force re-sweep (also auto: mtime change detected per request) |
| `/api/projects`, `POST /api/projects/<id>/start|stop|build`, `GET .../logs` | project-manager launchpad (see [Project manager](07-project-manager.md)) |
| `/gallery`, `/api/gallery.json` | all swept images (pcba/shell/code), grouped by source + folder |
| `/structure`, `/api/structure.json` | live repository layout map (top-level folders, subdirs, category counts) |
