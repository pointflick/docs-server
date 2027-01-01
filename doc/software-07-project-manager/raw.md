# Project manager (launchpad)

The doc server doubles as the pilOt project manager: every
computer-runnable sub-project gets **one consistent launch interface**
from the home page *Projects — launchpad* section and `/api/projects`.

## The consistent interface

**Standard file per project: `pilOt.project.json`** in the project root
(`"schema": 1`). Dev-Board auto-discovers manifests anywhere in the
tree (`**/pilOt.project.json`, templates excluded); its own folder is
`code/dev-board/` and `projects[]` in its `config.json` is only for
inline overrides. Every project also gets a **dedicated page** at
`/project/<id>` (launchpad card title links there): published commands,
action buttons, custom-argument form, logs, preflight checklist,
toolchain notes, and linked swept docs. Each card/page also has
**⧉ Copy path** (absolute project path to clipboard) and
**Open folder** (file explorer) buttons.

| field | meaning |
|---|---|
| `command` | base argv (list, never a shell string); `{exe}` resolved from `exe_candidates` |
| `presets[]` | named, published argument sets shown as buttons, e.g. gesture `sample-demo`, `ble-bmi270` |
| `args[]` | typed schema mirroring the program's own flags: `flag`, `type` (`bool`/`string`/`number`/`enum`), `default`, `choices`, `min`/`max`, `positional`, `required`, `help` |
| `build_command` / `flash_command` | one-command build / flash (Build/Flash buttons); tokens may use `{root}`, `{dir}`, `{exe}`, `{arg:name}` |
| `exe_candidates` | resolution order for `{exe}`: `env:VAR`, absolute path, relative path, or bare name via PATH |
| `env` | extra environment for spawned processes (`{root}`/`{dir}` substituted) |
| `preflight[]` | checks shown ✓/✗ on the project page: `exe`, `file`, `env`, `port`, `http` (+ `hint`) |
| `toolchain[]` | `{name, note}` rows on the project page |
| `docs[]` | swept doc ids linked from the project page |
| `url` / `health_url` | where the UI lives / how external runs are detected |
| `kind` | `server`, `job`, `desktop`, or `firmware` |
| `app` | optional app type override: `app-be` (backend server with a UI, default for `server` + `url`), `app-fe` (frontend-only, no server), `app-desktop`, `job`, `firmware` |
| `port` | optional explicit port; otherwise resolved from `config.json` `ports` → `url`/`health_url` → `args` default (`port`/`serve`) |

Effective command = `command + preset.extra + validated custom args`
(bool flags only when true; non-default values only). The exact line
each preset runs is **published** in the UI (*Published commands*) and
in `/api/projects`, so what you click is what you can reproduce by hand.

## App types — app-be / app-fe

Every project exposes `app` in `/api/projects` and on its launchpad card
chip. Server control (play / stop / Open UI) is deliberately **separate
from desktop tools and jobs** — a project's type decides its controls:

- **`app-be` (server with backend + frontend UI — ring-viewer,
  gesture-visualiser, dev-board, the future control-plane):** the only
  type with the media-style toggle. While stopped it shows **play**
  buttons (one per preset, ▶ + name, tooltip "Play: …"); while running
  the play buttons hide and a **stop** button (■) appears instead
  (`.pm-run` / `.pm-stop`, updated by the 5 s status poll). **Open UI is
  greyed out (`aria-disabled`) while the server is not running** and
  becomes an active link only when the process is tracked or an
  external health check passes. The folder dropdown is titled
  *Server (app-be): play / stop / open UI*.
- **`app-desktop` (KiCad ring-pcb, FreeCAD shell)** and **`job`
  (rf-sim, ring-router)** and **`firmware` (ESP-IDF tests)**: plain
  launch / Build / Flash / Run buttons only — **no stop toggle and no
  play/stop status**, no server dropdown (the folder dropdown is just a
  *launch options* list). Their manifests never render `.pm-run` /
  `.pm-stop` / Open UI.
- **`app-fe`** is reserved for a frontend-only app (static UI, no
  server to start).

## Port registry (master project setting)

`config.json` holds `"ports": {"<project-id>": <port>}` — one master
place for app ports so apps never overlap:

| project | port |
|---|---:|
| dev-board | 8765 |
| gesture-visualiser | 8080 |
| ring-viewer | 8777 |

On every manifest reload the manager computes the effective port of each
project (`manifest.port` → `config.ports` → parsed from `url`/`health_url`
→ integer default of a `port`/`serve` arg), stores it in
`/api/ports` (`registry`, `projects`, `conflicts`, `ok`) and `/api/health`
(`ports_ok`), and flags any port claimed by two projects (`port_conflict`
on the project, `⚠ port clash` chip on the card). A clash is a config
error: move the port in `config.json` (or the manifest's `url`).

## API

| route | purpose |
|---|---|
| `GET /api/projects` | registry with published commands, schemas, live status, `app`, `port`, `port_conflict` |
| `GET /api/ports` | master port map: `registry` (`config.json` `ports`), `projects` (resolved port + source), `conflicts`, `ok` |
| `POST /api/projects/<id>/start` | `{"preset": "..."}` or `{"args": {...}}` (validated; 400 bad arg, 409 already running) |
| `POST /api/projects/<id>/stop` | stop the tracked process tree |
| `POST /api/projects/<id>/build` | run `build_command` if defined |
| `POST /api/projects/<id>/flash` | run `flash_command` if defined (firmware) |
| `GET /project/<id>` | dedicated project page (preflight, toolchain, actions, logs) |
| `POST /api/projects/<id>/open` | `{"target": "dir"|"manifest"|"<relpath>"}` opens the file explorer (paths escaping the project dir are rejected) |
| `GET /api/projects/<id>/logs?tail=120&slot=build|flash` | captured output (`code/dev-board/logs/<id>[.build|.flash].log`) |
| `GET /api/projects/<id>/stats?mode=proc\|io\|net` | live process stats + last-hour (3600 s) sampled series/summary (`cur`/`avg`/`p50`/`p95`/`p99`/`max`/`min`); a finished run's snapshot persists per project (`stats_last.json`) and is returned as `previous`/`session:"previous"` so fresh runs show the prior session until samples accumulate |

Safety: argv lists only (no shell), values validated against the schema
(unknown/enum/range/flag-injection rejected), server binds localhost,
only config-declared projects can launch. The doc server itself is
listed read-only (`self: true`) — it never starts/stops itself.

## Registered projects

| project | published presets |
|---|---|
| gesture-visualiser | app-be :8080 — `sample-demo` (`-source sample`), `sample-shake`, `ble-bmi270` (`-ble-bmi270 -addr :8080`); Build: `go build -o bin/gesture-server.exe ./cmd/gesture-server`. Prebuilt `bin/gesture-server.exe` verified serving `/api/status` |
| ring-viewer | app-be :8777 — `serve-live` (`python sync_pcb.py --serve`); reads `pcba/ring/ring.kicad_pcb` by default; `--serve PORT` available |
| rf-sim | job — `quick` / `full` (`python run_impedance.py [--quick]`, numpy required) |
| ring-router | job — `route-ring`: positional board (`../../pcba/ring/ring.kicad_pcb` relative to `code/router`) + seconds; **writes the board in place**, runs via KiCad's bundled Python (`C:/Program Files/KiCad/10.0/bin/python.exe`, has `pcbnew`) |
| ring-pcb (KiCad) | app-desktop — ONE open preset `open-project` (`kicad ring.kicad_pro`, resolved via `KICAD_BIN`/PATH; covers board + schematic), plus `erc`, `drc` (`kicad-cli …`). No per-file open presets; `pcba/ring/ORGANIZATION.yaml` sets `open-options: []` for `*.kicad_pcb/.kicad_sch/.kicad_pro/.kicad_prl/.kicad_sym` so file rows show no KiCad buttons |
| control-plane | app-be :8766 (HTTPS, manifest `code/control-plane/pilOt.project.json`) — `admin-ui` (TLS + embedded admin UI), `plain-http`; Build: `go build -o bin/control-plane.exe ./cmd/control-plane` |
| test-bmi270 (ESP-IDF) | Build/Flash via `idf-env.ps1` + `idf.py` (`-p {arg:port} -b 115200 flash`, default COM3) |
| test-mtch6102 (ESP-IDF) | same ESP-IDF convention; set the port argument |
| shell (FreeCAD) | `open-inner-shell`, `open-mould`, `open-ring`, `build-inner-shell`, `build-mould` (`freecad.exe <file/script>`) |
| dev-board | this server — status/Open only |

## Firmware convention (ESP-IDF / Silicon Labs)

C/C++ firmware projects get a dedicated page with one-click
**Build** (and **Flash** where defined) — the button is the documented
command line, nothing more:

- **ESP-IDF**: `build_command`/`flash_command` source the project's
  env script then call `idf.py` (see `test-bmi270`: `idf-env.ps1` →
  `$IdfPython $IdfPy build`, flash `-p {arg:port} -b 115200`). Copy
  `code/docs/templates/esp-idf-firmware/pilOt.project.json`.
  Preflight checks `idf.py`/`sdkconfig` presence — a missing ESP-IDF
  install shows ✗ instead of failing mysteriously mid-build.
- **Silicon Labs (EFR32/Simplicity Studio)**: headless `make` in the
  generated GNU ARM build dir + `commander flash … --device {arg:device}`.
  Copy `code/docs/templates/silabs-firmware/pilOt.project.json` into the
  project root and adjust paths. No SL project exists in this workspace
  yet — the first one copies the template in and edits the two paths.
- **KiCad projects**: `exe_candidates` may point at `env:KICAD_BIN`, a
  versioned install path, or bare `kicad`; ERC/DRC presets use
  `kicad-cli` (see `ring-pcb` manifest beside `pcb-v2.md`).

## Moving things around (reorganization)

Dev-Board is location-agnostic by design, so reorganizing the pilOt
tree only needs a rescan:

- **Root auto-detection**: the pilOt root is the nearest ancestor
  containing `AGENTS.md` + `code/` (override with `--root` or
  `PILOT_ROOT`) — Dev-Board can be nested at any depth.
- **Manifests follow their projects**: `**/pilOt.project.json`
  discovery re-reads wherever projects were moved to.
- **Docs sources** are the one manual bit: `sources[].path` in
  `code/dev-board/config.json` must still point at the moved folders.
- After moving: restart Dev-Board (or `POST /api/rescan`, which reloads
  manifests + docs without dropping tracked processes) and fix any
  `sources` paths it reports missing.

## Adding a program

Drop a `pilOt.project.json` (`"schema": 1`) in the project root whose
`args` schema mirrors the program's `-h` output, add presets for its
documented run modes, and it appears in the launchpad and at
`/project/<id>` after the next rescan (`POST /api/rescan` reloads
manifests without dropping tracked processes).
