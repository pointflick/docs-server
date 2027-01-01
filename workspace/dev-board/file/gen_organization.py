#!/usr/bin/env python3
"""Generate ORGANIZATION.yaml metadata caches in every workspace subfolder.

An ORGANIZATION.yaml in a folder is a *cache/pointer* file, never a second
source of truth: it pins key files, gives the folder a title/role, carries
`compare:` facts for sibling folders (e.g. battery vendors), and may
override per-file open-options. Engineering numbers stay canonical in
pcb-v2.md / battery-selector.md / const RING (link to them, don't restate).

Folders with curated entries (CURATED below) get rich metadata; every other
folder gets a generated stub whose `files:` block expands the folder's
extensions to their default open-options. Re-run any time (idempotent);
existing curated text is regenerated from CURATED, stubs refreshed.

Usage: python gen_organization.py [--dry-run] [--root PILOT_ROOT]
"""
import argparse
import json
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
SKIP = {".git", "__pycache__", "node_modules", "logs", ".history", "build",
        "dist", "vendor", ".vscode", "backup", "backups"}
WORKSPACES = ["code/dev-board", "code/docs", "code/control-plane",
              "code/gesture-visualiser",
              "code/rf-sim", "code/firmware", "code/ring-viewer", "code/router",
              "code/test BMI270", "code/test MTCH6102",
              "pcba/ring", "pcba/fab", "pcba/batteries", "shell"]

EXT_OPTIONS = [
    (".glb", ["glb-viewer", "view", "download", "explorer"]),
    (".kicad_pcb", ["kicad", "download", "explorer"]),
    (".kicad_sch", ["kicad", "download", "explorer"]),
    (".kicad_pro", ["kicad", "download", "explorer"]),
    (".md", ["view", "download"]),
    (".pdf", ["view", "download"]),
    (".txt", ["view", "download"]),
    (".csv", ["view", "download"]),
    (".drawio", ["view", "download"]),
]
IMG_EXTS = {".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".avif", ".bmp"}
MODEL_EXTS = {".stl", ".step", ".stp", ".fcstd", ".gltf"}


def default_options(ext):
    for suf, opts in EXT_OPTIONS:
        if ext == suf:
            return opts
    if ext in IMG_EXTS:
        return ["view", "download"]
    if ext in MODEL_EXTS:
        return ["explorer", "download"]
    return ["download", "explorer"]


def q(s):
    """YAML scalar: plain when safe, else JSON double-quoted (valid YAML)."""
    s = str(s)
    if re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 _\-/().,&+']*", s) and ": " not in s \
            and not s.startswith(("-", "*", "?", "[", "{")):
        return s
    return json.dumps(s, ensure_ascii=False)


def dump(obj, indent=0):
    pad = "  " * indent
    lines = []
    if isinstance(obj, dict):
        for k, v in obj.items():
            if isinstance(v, list) and not v:
                lines.append(f"{pad}{q(k) if ':' in str(k) or ' ' in str(k) else k}: []")
            elif isinstance(v, dict) and not v:
                lines.append(f"{pad}{q(k) if ':' in str(k) or ' ' in str(k) else k}: {{}}")
            elif isinstance(v, (dict, list)):
                lines.append(f"{pad}{q(k) if ':' in str(k) or ' ' in str(k) else k}:")
                lines.extend(dump(v, indent + 1))
            elif v is None:
                lines.append(f"{pad}{k}:")
            elif isinstance(v, bool):
                lines.append(f"{pad}{k}: {'true' if v else 'false'}")
            elif isinstance(v, (int, float)):
                lines.append(f"{pad}{k}: {v}")
            else:
                lines.append(f"{pad}{k}: {q(v)}")
    elif isinstance(obj, list):
        for item in obj:
            if isinstance(item, list) and not item:
                lines.append(f"{pad}- []")
            elif isinstance(item, dict):
                first = True
                for k, v in item.items():
                    pre = f"{pad}- " if first else f"{pad}  "
                    first = False
                    if isinstance(v, (dict, list)):
                        lines.append(f"{pre}{k}:")
                        lines.extend(dump(v, indent + 2))
                    elif isinstance(v, bool):
                        lines.append(f"{pre}{k}: {'true' if v else 'false'}")
                    elif isinstance(v, (int, float)):
                        lines.append(f"{pre}{k}: {v}")
                    else:
                        lines.append(f"{pre}{k}: {q(v)}")
            elif isinstance(item, (dict, list)):
                lines.append(f"{pad}-")
                lines.extend(dump(item, indent + 1))
            else:
                lines.append(f"{pad}- {q(item) if isinstance(item, str) else item}")
    return lines


def kf(path, role=None, label=None):
    d = {"path": path}
    if role:
        d["role"] = role
    if label:
        d["label"] = label
    return d


def glob1(folder, pattern):
    hits = sorted(folder.glob(pattern))
    return hits[0].name if hits else None


# Curated orgs keyed by path relative to pilOt root; functions receive the
# folder Path and return the org dict (key-file paths verified by caller).
def _fab_packages(root):
    out = {}
    fab = root / "pcba/fab"
    for d in sorted(p for p in fab.iterdir() if p.is_dir()):
        m = re.match(r"(pcbway-turnkey-)?(\d{4}-\d{2}-\d{2})", d.name)
        if not m:
            continue
        date = m.group(2)
        backup = ".bak" in d.name
        keys = []
        for pat, role, label in [("README.md", "upload-readme", "Upload README"),
                                 ("ring-bom.csv", "bom", "BOM"),
                                 ("ring-positions.csv", "positions", "Positions"),
                                 ("ring-assembly-front.pdf", "assembly", "Assembly front"),
                                 ("ring-assembly-back.pdf", "assembly", "Assembly back")]:
            name = glob1(d, pat)
            if name:
                keys.append(kf(name, role, label))
        out[f"pcba/fab/{d.name}"] = {
            "title": f"PCBWay turnkey package {date}" + (" (backup)" if backup else ""),
            "description": (f"PCBWay turnkey upload package dated {date}: gerbers, drill files, BOM and positions submitted for fabrication. README records the board SHA and generation settings; regenerate from pcba/ring rather than editing files here."
                            if not backup else
                            f"Backup snapshot of the {date} PCBWay turnkey package, taken before regeneration. Superseded by the non-backup {date} folder; retained only as history."),
            "role": "superseded-backup" if backup else "pcbway-upload",
            "summary": (f"Backup of the {date} submitted package." if backup else
                        f"Gerber/drill/BOM package submitted to PCBWay on {date} "
                        f"(see README for board SHA + generation notes)."),
            "date": date,
            "key_files": keys,
            "files": {"*.md": {"open-options": ["view", "download"]},
                      "*.csv": {"open-options": ["view", "download"]}},
        }
    return out


DESCRIPTIONS = {
    "pcba": "PCBA collection holding the ring board design, PCBWay fab history, and battery vendor data. Ring PCB owns the live KiCad design; Fab tracks every PCBWay submission by date; Batteries compares candidate cells. Start at Ring PCB, then Fab for order history.",
    "pcba/ring": "Live KiCad design workspace for the ring flex PCB. Master files are ring.kicad_pcb, ring.kicad_sch and ring.kicad_pro at the root; ring.glb exports the board body. pcb-v2.md is the canonical design record and battery-selector.md the canonical cell choice. Everything under backup/ or named *.bak* is superseded history.",
    "pcba/ring/doc": "Manufacturer checklist, flex bend rules, and PCB reference notes supporting the live ring board. pcb.md is the large reference dump; the checklist and bend rules are the working documents for fab review.",
    "pcba/fab": "PCBWay-facing history: dated turnkey upload packages (gerbers, drill, BOM), quote evidence, the master BOM, and the December 2026 verification thread. Each dated folder is one submission; the newest folder is the current package of record.",
    "pcba/fab/quotes": "Price and lead-time evidence: PCBWay quote sheets and images plus cell-vendor quotes. Files are dated or order-numbered where the source provided them; use alongside the dated packages to trace what was quoted versus submitted.",
    "pcba/fab/pcbway-gmail-verification": "December 2026 PCBWay mail verification for order T-1Y10W1183037A: assembly step images and the orientation audit comparing factory photos against the board-intent model, including the annotated GLB produced from it.",
    "pcba/fab/pcbway-gmail-verification/assembly-sheets": "Assembler references generated from ring.kicad_pcb on 2026-11-24: top and bottom assembly PNGs plus the polarity and pin-1 table. Treat the live board as truth if a sheet and KiCad disagree.",
    "pcba/fab/pcbway-gmail-verification/orientation-verification-pcbway": "Orientation audit for PCBWay order T-1Y10W1183037A: factory photos from 2026-12-16 checked against the annotated board model, with footprint audit output and the scripts used to annotate the GLB.",
    "pcba/fab/pcbway-gmail-verification/assembly-docs-v2": "PCBWay-supplied step-by-step assembly screenshots referenced by the verification checklist, including close-ups for modified resistor placements.",
    "pcba/batteries": "Vendor comparison folder for ring-shaped candidate cells. Each vendor subfolder holds its spec sheet, quote, and diagrams; the canonical selection is battery-selector.md in the Ring PCB workspace (Mastang CT 150732 selected). Compare blocks here summarize folder-local facts only.",
    "code/docs": "Doc-server documentation: overview, source map, diagrams, project manager and repository layout, served by the DOC-SERVER workspace tab. Running-system docs (protocol, rolling IR, enrollment, API, edge routing, plan) live in code/control-plane/docs/.",
    "code/control-plane/docs": "Control-plane operation docs: system overview, trust chain and leases, rolling IR identity, enrollment, plan, API (HTTP endpoints incl. enroll/workloads + streams), edge routing and security invariants. Read 00 first, then 01, 02, 03, 05, 09, 10, 12.",
    "code/gesture-visualiser": "Go and vanilla-JS prototype and test bench for the BMI270 gesture pipeline: BLE streaming, scenario playback, and ML evaluation. It proves the ring IMU contract but is not the control plane. Build and presets live in pilOt.project.json.",
    "code/ring-viewer": "Interactive ring geometry viewer and the project's single source for placement numbers: const RING in index.html drives plan, preview, wall section, and sync_pcb checks. README mirrors the numbers and changelog.",
    "code/dev-board": "This documentation server and project manager: sweeps sources, renders docs and diagrams, serves the gallery, and launches every registered project. Double-click dev-board.exe to run it; relaunching replaces the running instance.",
    "shell": "Physical housing work in FreeCAD: the printed inner shell prototype and the two-part mould for casting board plus battery in biocompatible epoxy. Generator scripts rebuild both models; exported STEP, STL and GLB files sit beside them.",
}


def curated(root):
    C = {}

    def put(rel, org):
        C[rel] = org

    put("pcba", {
        "title": "PCBA — PCB + assembly",
        "role": "collection",
        "summary": "Ring PCB, PCBWay fab communication, and battery vendor comparison. "
                   "Sub-workspaces: Ring PCB (KiCad master), Fab — PCBWay, Batteries."})
    put("pcba/ring", {
        "title": "Ring PCB v2 — KiCad master",
        "role": "kicad-project",
        "app": "app-desktop",
        "summary": "Master non-backup files are ring.kicad_pcb / ring.kicad_sch / "
                   "ring.kicad_pro (+ ring.glb export). Design decisions in pcb-v2.md; "
                   "battery choice in battery-selector.md. backup/ and *.bak* are superseded.",
        "key_files": [
            kf("ring.kicad_pcb", "master-board", "Master board"),
            kf("ring.kicad_sch", "master-schematic", "Master schematic"),
            kf("ring.kicad_pro", "master-project", "Master project"),
            kf("ring.glb", "model", "Board body (GLB)"),
            kf("ring-annotated.glb", "model", "Annotated board (GLB)"),
            kf("pcb-v2.md", "design-doc", "Design file (canonical)"),
            kf("battery-selector.md", "comparison-doc", "Battery selection (canonical)"),
            kf("pilOt.project.json", "manifest", "Project manifest")],
        "files": {
            # KiCad files open through the single "Open KiCad project" preset
            # (ring.kicad_pro) — no per-file open options on these rows.
            "*.kicad_pcb": {"open-options": []},
            "*.kicad_sch": {"open-options": []},
            "*.kicad_pro": {"open-options": []},
            "*.kicad_prl": {"open-options": []},
            "*.kicad_sym": {"open-options": []},
            "*.glb": {"open-options": ["glb-viewer", "view", "download", "explorer"]},
            "*.md": {"open-options": ["view", "download"]}}})
    put("pcba/ring/doc", {
        "title": "Ring — manufacturer & flex docs",
        "role": "documentation",
        "key_files": [
            kf("checklist-manufacturer.md", "checklist", "Manufacturer checklist"),
            kf("flex-bend-rules.md", "rules", "Flex bend rules"),
            kf("pcb.md", "reference", "PCB reference notes")]})
    put("pcba/fab", {
        "title": "Fab — PCBWay communication & uploads",
        "role": "fab-history",
        "summary": "Everything PCBWay-facing, by submission date: dated turnkey packages "
                   "(gerbers/drill/BOM uploads), quotes/, BOM spreadsheets, and the "
                   "Dec-2026 gmail verification (orientation + assembly docs).",
        "key_files": [kf("pilOt_BOM.csv", "bom", "Master BOM")]})
    put("pcba/fab/quotes", {
        "title": "Quotes & vendor submissions",
        "role": "quotes",
        "summary": "Quote sheets/images from PCBWay and cell vendors (price/lead-time evidence)."})
    put("pcba/fab/pcbway-gmail-verification", {
        "title": "PCBWay verification — order T-1Y10W1183037A",
        "role": "pcbway-verification",
        "summary": "December 2026 PCBWay mail-thread evidence: assembly docs v2 and the "
                   "orientation-verification photo audit against the board-intent model.",
        "key_files": [
            kf("assembly-sheets/README.md", "assembly", "Assembly sheets"),
            kf("orientation-verification-pcbway/CHECKLIST.md", "checklist", "Orientation checklist"),
            kf("orientation-verification-pcbway/ring-annotated.glb", "model", "Annotated GLB")]})
    put("pcba/fab/pcbway-gmail-verification/assembly-sheets", {
        "title": "Assembly sheets (refs, 2026-11-24)",
        "role": "assembly",
        "summary": "Two PNGs and a pin-1/polarity table for the assembler, generated from ring.kicad_pcb.",
        "key_files": [
            kf("README.md", "readme", "Assembly sheets README"),
            kf("polarity.md", "polarity", "Polarity reference"),
            kf("ring-assembly-top.png", "image", "Assembly top"),
            kf("ring-assembly-bottom.png", "image", "Assembly bottom")]})
    put("pcba/fab/pcbway-gmail-verification/orientation-verification-pcbway", {
        "title": "PCBWay orientation verification (order T-1Y10W1183037A)",
        "role": "verification",
        "summary": "PCBWay audit photos (2026-12-16) vs the board-intent model; "
                   "annotate_glb.py produced ring-annotated.glb.",
        "key_files": [
            kf("CHECKLIST.md", "checklist", "Orientation checklist"),
            kf("ring-annotated.glb", "model", "Annotated GLB"),
            kf("footprint-audit.txt", "audit", "Footprint audit")]})
    put("pcba/fab/pcbway-gmail-verification/assembly-docs-v2", {
        "title": "Assembly docs v2 (PCBWay step images)",
        "role": "assembly",
        "summary": "Step-by-step assembly screenshots supplied with the verification thread."})
    C.update(_fab_packages(root))

    # --- batteries: vendor comparison -------------------------------------
    bat = root / "pcba/batteries"
    vend = {}
    for d in sorted(p for p in bat.iterdir() if p.is_dir()):
        vend[d.name] = d
    put("pcba/batteries", {
        "title": "Ring batteries — vendor comparison",
        "role": "vendor-comparison",
        "summary": "Candidate ring-shaped cells per vendor folder (specs, quotes, CAD). "
                   "Canonical selection/comparison: pcba/ring/battery-selector.md "
                   "(Mastang CT 150732 selected 2026-11-06); numbers there win over "
                   "anything restated here.",
        "docs": ["ring-pcb-battery-selector"]})
    specs = [
        ("sz-mastang-tech-emily-peng", {
            "description": "Shenzhen Mastang Technology CT 150732 candidate folder: specification PDF (CT-FM-TE-314) and quote. This cell was selected 2026-11-06 as the stack anchor in battery-selector.md; capacity 22 mAh nominal. Treat the selector doc as canonical for dimensions and fit.",
            "compare": {"vendor": "Shenzhen Mastang Technology",
                        "cell_model": "CT 150732", "capacity_mah": 22,
                        "status": "SELECTED 2026-11-06",
                        "note": "Capacity winner; stack anchor (pcb-v2 s6.3.11)"}}),
        ("sz-lithotop-tech-chloe-xie", {
            "description": "Shenzhen Lithotop Technology 120732 folder: specification PDF, model table, and quote images. Folder name records it as the thinnest candidate at 17 mAh. Compare envelope and tabs against battery-selector.md before considering it.",
            "compare": {"vendor": "Shenzhen Lithotop Technology",
                        "cell_model": "120732", "capacity_mah": 17,
                        "status": "candidate", "note": "Thinnest (folder name)"}}),
        ("sz-vats-power-celly-xu", {
            "description": "Shenzhen Vats Power folder for the 150732 candidate (20 mAh, MOQ 20 per folder name): quote plus the HL156825 subfolder with CAD, test spreadsheets, and spec sheets. Superseded by the Mastang selection; retained as first-order candidate evidence.",
            "compare": {"vendor": "Shenzhen Vats Power Source",
                        "cell_model": "150732", "capacity_mah": 20,
                        "status": "superseded (HL156825 first candidate)",
                        "note": "MOQ 20 (folder name); HL156825 subfolder has data"}}),
        ("sz-keruilong-tech-jenner-luo", {
            "description": "Shenzhen Keruilong Technology folder for the r=9mm candidate: dimensional diagrams for 25mm and 32mm variants, spec images, and quote. Folder notes say best specs but only r=9mm available; no capacity is recorded here, so check the spec images.",
            "compare": {"vendor": "Shenzhen Keruilong Technology",
                        "cell_model": "r=9mm (see specs)",
                        "status": "candidate",
                        "note": "Only r=9mm; best specs (folder name)"}}),
    ]
    for prefix, spec in specs:
        name = next((n for n in vend if n.startswith(prefix)), None)
        if name is None:
            continue
        d = vend[name]
        keys = []
        for pat, role, label in [("*SPEC.pdf", "spec", "Specification PDF"),
                                 ("*Specification.pdf", "spec", "Specification PDF"),
                                 ("quote.txt", "quote", "Quote"),
                                 ("quote.avif", "quote-image", "Quote image"),
                                 ("model-table.png", "dimensions", "Model table"),
                                 ("specs-*.avif", "spec-images", "Spec images"),
                                 ("diagram*.avif", "diagram", "Diagram")]:
            for hit in sorted(d.glob(pat)):
                if hit.name not in {k["path"] for k in keys}:
                    keys.append(kf(hit.name, role, label))
        org = {"title": spec["compare"]["vendor"], "role": "battery-vendor",
               "description": spec["description"],
               "summary": "Vendor artifacts: spec sheet(s), quote, dimensional diagrams.",
               "compare": spec["compare"], "key_files": keys}
        put(f"pcba/batteries/{name}", org)
    hl = bat / "sz-vats-power-celly-xu (150732 cap 20, moq20)" / "HL156825"
    if hl.is_dir():
        keys = []
        for pat, role, label in [("*.stp", "model", "Cell CAD (STEP)"),
                                 ("*4.2V*.xlsx", "test-data", "Test data 4.2V"),
                                 ("*4.35V*.xlsx", "test-data", "Test data 4.35V"),
                                 ("*.docx", "spec", "Specification (DOCX)")]:
            for hit in sorted(hl.glob(pat)):
                if hit.name not in {k["path"] for k in keys}:
                    keys.append(kf(hit.name, role, label))
        put("pcba/batteries/sz-vats-power-celly-xu (150732 cap 20, moq20)/HL156825", {
            "title": "HL156825 — Vats first-order candidate data",
            "description": "HL156825 candidate data subfolder: STEP cell model, 4.2V and 4.35V test spreadsheets, specification documents, and a photo. This was the first-order candidate before Mastang CT 150732 replaced it; see battery-selector.md for the decision record.",
            "role": "battery-vendor-data",
            "summary": "HL156825 CAD, 4.2V/4.35V test spreadsheets and spec sheets. "
                       "Superseded by Mastang CT 150732 — see battery-selector.md.",
            "compare": {"vendor": "Shenzhen Vats Power Source",
                        "cell_model": "HL156825", "status": "superseded"},
            "key_files": keys})

    # --- code workspaces ----------------------------------------------------
    put("code/docs", {
        "title": "Doc server notes",
        "role": "documentation-set",
        "summary": "Doc-server documentation set: overview, source map, diagrams, "
                   "project manager and repository layout. Running-system docs "
                   "(protocol, rolling IR, enrollment, API, edge routing, plan) "
                   "live in code/control-plane/docs/.",
        "key_files": [
            kf("00-doc-server.md", "overview", "Doc server overview"),
            kf("04-source-map.md", "sourcemap", "Source map"),
            kf("06-diagrams.md", "diagrams", "Diagrams"),
            kf("07-project-manager.md", "project-manager", "Project manager"),
            kf("08-repository-layout.md", "layout", "Repository layout")]})
    put("code/control-plane", {
        "title": "Control plane",
        "prune": True,
        "role": "server-app", "app": "app-be",
        "description": "Control-plane implementation (Go; stdlib crypto/ed25519 + gorilla/websocket): ring/edge/rx/device registry, Ed25519 lease issuer and verifier, rolling-IR trial-HMAC lookup, connect router, HTTP enrollment/workloads API, WSS streams and simulator actors for tests. Operation docs live in code/control-plane/docs/ (00, 01, 02, 03, 05, 09, 10, 12).",
        "key_files": [kf("README.md", "readme", "Control-plane plan + layout"),
                      kf("cmd/control-plane/main.go", "server", "Entry point (flags, listener, shutdown)"),
                      kf("internal/server.go", "server-go", "HTTP + WSS transport"),
                      kf("internal/core.go", "core", "Registry / lease / bind logic"),
                      kf("internal/metrics/metrics.go", "metrics", "Prometheus metrics + debug endpoints"),
                      kf("internal/db/db.go", "store", "BoltDB persistence (PVC)"),
                      kf("client/client.go", "client", "Shared HTTP/WS client"),
                      kf("internal/sim_test.go", "sim", "Simulator actors (phone/ring/rx/edge)"),
                      kf("internal/scenario_test.go", "scenario-test", "Scenario integration test"),
                      kf("docs/00-overview.md", "overview", "System overview"),
                      kf("docs/01-protocol-and-trust-chain.md", "protocol", "Protocol & trust chain"),
                      kf("docs/09-control-plane-api.md", "api", "Control-plane API (HTTP + streams)"),
                      kf("docs/10-edge-routing.md", "routing", "Edge routing")],
        "docs": ["control-plane-docs-01-protocol-and-trust-chain", "control-plane-docs-02-rolling-ir-id"]})
    put("code/rf-sim", {
        "title": "RF feed impedance simulator", "role": "job", "app": "job",
        "description": "Compute job estimating the ring board's 2.4 GHz feed-line impedances from stackup and copper geometry. Run the quick preset for a fast pass or full for every case; each case runs in its own process with a timeout and overall budget."})
    put("code/router", {
        "title": "Ring flex router", "role": "job", "app": "job",
        "description": "Grid A* maze router for the ring flex, run with KiCad's bundled Python because it needs pcbnew. WARNING: it writes the routed board in place and saves a log beside it. Back up pcba/ring/ring.kicad_pcb before routing."})
    put("code/control-plane/docs/diagrams", {
        "title": "Diagrams",
        "role": "diagrams",
        "description": "Draw.io sources for the control-plane docs, starting with trust-chain.drawio, the editable version of the overview picture. Open in diagrams.net; Dev-Board renders swept drawio files server-side.",
        "key_files": [kf("trust-chain.drawio", "diagram", "Trust chain (draw.io — edit in diagrams.net)")]})
    put("code/gesture-visualiser", {
        "title": "Gesture Visualiser",
        "role": "server-app",
        "app": "app-be", "port": 8080,
        "summary": "Go + vanilla-JS BLE/IMU prototype & test bench (BMI270 contract, ML pipeline). "
                   "Its README + docs/ are swept into this workspace's Docs tab.",
        "key_files": [kf("README.md", "readme", "README"),
                      kf("pilOt.project.json", "manifest", "Project manifest"),
                      kf("bin/gesture-server.exe", "binary", "Prebuilt server")]})
    put("code/firmware", {
        "title": "Ring firmware (BG27 tests)",
        "description": "Bring-up firmware for the ring flex PCBA: EFR32BG27 hardware tests (RGB, battery, 40kHz IR, BLE echo/range, touch switch, BMI270-over-BLE) built in a generated Simplicity Studio project and flashed with the SI-DBG1015A over J2 SWD. Wiring, power (5V at J1, DBG sensing) and the full pin map are in README.md; board design facts are canonical in pcba/ring/pcb-v2.md.",
        "role": "firmware", "app": "app-be",
        "summary": "EFR32BG27C140F768IM40-B (U7) test firmware: one RING_TEST_ID-selected image per hardware feature, RTT logging over SWD, BMI270 six-dof JSON contract shared with code/test BMI270 and gesture-visualiser.",
        "key_files": [
            kf("README.md", "readme", "Wiring, power, pin map, test procedures"),
            kf("BLE_PRESET_FLOW.md", "runbook", "Dev-Board IDE click-by-click BLE preset flow (steps 1-6)"),
            kf("app/app.c", "graft", "Studio app.c dispatch (RING_TEST_ID)"),
            kf("app/ring_board.c", "board-layer", "Board layer (RGB/IR/button/ADC)"),
            kf("tests/test01_rgb.c", "test", "Test 1 RGB rainbow"),
            kf("tests/test02_battery.c", "test", "Test 2 battery/charger/NTC"),
            kf("tests/test03_ir40k.c", "test", "Test 3 IR 40kHz +8h epoch"),
            kf("tests/test04_ble_echo.c", "test", "Test 4 BLE echo/pairing"),
            kf("tests/test05_ble_range.c", "test", "Test 5 BLE range ping"),
            kf("tests/test06_touch.c", "test", "Test 6 touch switch"),
            kf("tests/test07_bmi_ble.c", "test", "Test 7 BMI270 over BLE"),
            kf("scripts/build-flash.ps1", "script", "Build/flash via Studio + Commander"),
            kf("pilOt.project.json", "manifest", "Project manifest")]})
    put("code/ring-viewer", {
        "title": "Ring Viewer",
        "role": "web-app",
        "app": "app-be", "port": 8777,
        "summary": "`const RING` in index.html is THE geometry source for the whole "
                   "project (see AGENTS.md); README.md mirrors the numbers + changelog.",
        "key_files": [kf("index.html", "app", "Viewer app"),
                      kf("README.md", "readme", "Numbers mirror + changelog"),
                      kf("pilOt.project.json", "manifest", "Project manifest")]})
    put("code/dev-board", {
        "title": "Dev-Board (this server)",
        "role": "server-app",
        "app": "app-be", "port": 8765,
        "summary": "Documentation server + project manager + workspace tabs. "
                   "Double-click dev-board.exe (or the Desktop shortcut) to run; "
                   "relaunching kills and replaces the running instance.",
        "key_files": [kf("server.py", "source", "Server"),
                      kf("config.json", "config", "Sweep config"),
                      kf("dev-board.exe", "binary", "Launcher exe"),
                      kf("README.md", "readme", "README")]})
    put("shell", {
        "title": "Shell — casing, epoxy mould & FreeCAD",
        "role": "freecad-project",
        "app": "app-desktop",
        "summary": "Printed SLA inner shell (inner_shell.FCStd, >=1.02mm walls) and the "
                   "two-part mould for casting PCB+battery in biocompatible epoxy "
                   "(mould.FCStd). Numbers come live from ring-viewer const RING + board.",
        "key_files": [
            kf("inner_shell.FCStd", "model", "Inner shell (printed prototype)"),
            kf("mould.FCStd", "model", "Epoxy mould Base+Cap"),
            kf("ring.FCStd", "model", "Ring assembly"),
            kf("README.md", "readme", "README"),
            kf("mould.md", "doc", "Mould notes"),
            kf("plan.md", "doc", "Decision log (plan)")],
        "files": {
            "*.FCStd": {"open-options": ["explorer", "download"]},
            "*.glb": {"open-options": ["glb-viewer", "view", "download", "explorer"]},
            "*.step": {"open-options": ["explorer", "download"]},
            "*.stl": {"open-options": ["explorer", "download"]}}})
    for rel, desc in DESCRIPTIONS.items():
        if rel in C and "description" not in C[rel]:
            C[rel] = {"description": desc, **C[rel]}
    return C


ROLE_HINTS = [
    (("docs", "doc"), "documentation"),
    (("template",), "templates"),
    (("test", "tests"), "tests"),
    (("data",), "data"),
    (("web",), "web-app"),
    (("cmd", "internal", "components", "main"), "source-code"),
    (("scripts", "tools"), "scripts"),
    (("regression",), "regression-reference"),
    (("drill",), "fab-drill"),
    (("stiffener",), "fab-stiffener"),
]


def stub_org(folder, ws_rel):
    name = folder.name
    parts = folder.parts
    role = "folder"
    for needles, r in ROLE_HINTS:
        if any(n in name.lower() for n in needles) or \
                any(n == p.lower() for p in parts for n in needles):
            role = r
            break
    direct = [p for p in folder.iterdir() if p.is_file()] if folder.is_dir() else []
    exts = sorted({p.suffix.lower() for p in direct if p.suffix})
    files = {f"*{e}": {"open-options": default_options(e)} for e in exts}
    title = name.replace("_", " ").replace("-", " ").strip() or name
    ext_txt = ", ".join(exts[:6]) or "no files directly inside"
    org = {
        "title": title,
        "description": f"{title} folder ({role}) inside {ws_rel}, holding {len(direct)} "
                       f"direct file(s): {ext_txt}. Auto-generated organization stub; "
                       f"add key_files when a file here becomes an entry point.",
        "role": role,
        "summary": f"Auto-generated stub for {ws_rel}/{name}. Curate key_files / "
                   f"compare / open-options here as this folder's contents settle.",
    }
    if files:
        org["files"] = files
    return org


def main():
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--root", default=None, help="pilOt root (default: from this file)")
    args = ap.parse_args()
    root = Path(args.root).resolve() if args.root else HERE.parents[1]
    C = curated(root)
    written, missing = [], []
    seen = set()

    def emit(folder, org, rel):
        seen.add(rel)
        desc = org.get("description") or ""
        if not desc:
            missing.append(f"{rel}: no description")
        elif len(desc.split()) >= 100:
            missing.append(f"{rel}: description >=100 words ({len(desc.split())})")
        if isinstance(org.get("key_files"), list):
            for e in org["key_files"]:
                if isinstance(e, dict) and e.get("path"):
                    target = folder / e["path"]
                    if not target.exists():
                        missing.append(f"{rel}: key_file missing: {e['path']}")
        if args.dry_run:
            print(f"would write {folder / 'ORGANIZATION.yaml'}")
            return
        text = "# ORGANIZATION.yaml — folder metadata cache (see code/dev-board/gen_organization.py)\n" \
               "# Pointers/roles/open-options only; canonical numbers live in the linked docs.\n" \
               + "\n".join(dump(org)) + "\n"
        (folder / "ORGANIZATION.yaml").write_text(text, encoding="utf-8")
        written.append(rel)

    def existing_prune(folder):
        """True when the folder's current ORGANIZATION.yaml sets prune: true
        (top-level), so a hand-set prune survives regeneration."""
        for fn in ("ORGANIZATION.yaml", "ORGANIZATION.yml"):
            f = folder / fn
            if f.is_file():
                try:
                    text = f.read_text(encoding="utf-8", errors="replace")
                except OSError:
                    return False
                return bool(re.search(r"^prune:\s*true\s*$", text, flags=re.M))
        return False

    def remove_nested_orgs(folder):
        for p in folder.rglob("ORGANIZATION.*"):
            if p.parent != folder and p.name in (
                    "ORGANIZATION.yaml", "ORGANIZATION.yml"):
                p.unlink()

    pruned = set()
    for ws_rel in WORKSPACES:
        base = root / ws_rel
        if not base.is_dir():
            print(f"WARN missing workspace {ws_rel}", file=sys.stderr)
            continue
        for dirpath in [base] + sorted(p for p in base.rglob("*") if p.is_dir()):
            rel = dirpath.relative_to(root).as_posix()
            if any(seg in SKIP for seg in dirpath.relative_to(base).parts):
                continue
            if rel in pruned or any(rel.startswith(p + "/") for p in pruned):
                continue  # prune: true above ends org iteration here
            org = C.get(rel) or stub_org(dirpath, ws_rel)
            emit(dirpath, org, rel)
            if org.get("prune") is True or existing_prune(dirpath):
                pruned.add(rel)
                if not args.dry_run:
                    remove_nested_orgs(dirpath)
    for rel, org in sorted(C.items()):
        if rel in pruned or any(rel.startswith(p + "/") for p in pruned):
            continue  # curated entries under a pruned folder stay pruned
        if rel not in seen:
            folder = root / rel
            if folder.is_dir():
                emit(folder, org, rel)
            else:
                missing.append(f"{rel}: curated folder missing")
    print(f"{'dry-run: ' if args.dry_run else ''}wrote {len(written) or sum(1 for _ in seen)} ORGANIZATION.yaml file(s)")
    for m in missing:
        print("MISSING", m, file=sys.stderr)
    return 1 if missing else 0


if __name__ == "__main__":
    raise SystemExit(main())
