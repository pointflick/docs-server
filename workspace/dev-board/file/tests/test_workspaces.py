import json
import re
import sys
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
from server import Index, make_handler  # noqa: E402

ROOT = Path(__file__).resolve().parents[3]


def markup(body):
    """Page markup without inline <style>/<script> (CSS/JS mention pm-stop etc.)."""
    body = re.sub(r"<script>.*?</script>", "", body, flags=re.S)
    return re.sub(r"<style>.*?</style>", "", body, flags=re.S)


def get(base, path, raw=False):
    req = urllib.request.Request(base + path)
    with urllib.request.urlopen(req, timeout=20) as r:
        body = r.read()
        return r.status, (body if raw else body.decode("utf-8", "replace")), \
            r.headers.get_content_type()


class WorkspaceTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cfg = json.loads((ROOT / "code/dev-board/config.json")
                         .read_text(encoding="utf-8"))
        import tempfile
        cls._td = tempfile.TemporaryDirectory()
        cls.index = Index(cfg, ROOT,
                          state_path=Path(cls._td.name) / "run_state.json")
        cls.httpd = ThreadingHTTPServer(("127.0.0.1", 0), make_handler(cls.index))
        cls.port = cls.httpd.server_address[1]
        cls.base = f"http://127.0.0.1:{cls.port}"
        threading.Thread(target=cls.httpd.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        cls.httpd.shutdown()
        cls._td.cleanup()

    def test_workspace_discovery_generic(self):
        _, body, _ = get(self.base, "/api/workspaces")
        ws = {w["id"]: w for w in json.loads(body)["workspaces"]}
        gv = ws["gesture-visualiser"]
        self.assertEqual(gv["collection"], None)
        self.assertGreaterEqual(gv["docs"], 1)  # swept docs join the project tab
        for wid in ("ring-pcb", "pcba-fab", "pcba-batteries"):
            self.assertEqual(ws[wid]["collection"], "pcba", wid)
        # code/docs notes merged into the dev-board DOC-SERVER workspace
        self.assertNotIn("software", ws)
        dev = self.index.get_workspace("dev-board")
        self.assertIn("software", dev["source_ids"])
        self.assertGreaterEqual(ws["dev-board"]["docs"], 5)
        _, body, _ = get(self.base, "/api/index.json")
        self.assertIn("workspaces", json.loads(body))

    def test_gesture_single_tab_subtabs(self):
        status, body, _ = get(self.base, "/workspace/gesture-visualiser")
        self.assertEqual(status, 200)
        self.assertIn("?tab=docs", body)
        self.assertIn("?tab=files", body)
        self.assertIn("?tab=gallery", body)
        self.assertIn("runner-tabs-wrap", body)  # IDE runner on same tab
        status, body, _ = get(self.base, "/workspace/gesture-visualiser?tab=docs")
        self.assertEqual(status, 200)
        self.assertIn("Gesture Visualiser", body)
        status, body, _ = get(self.base, "/workspace/gesture-visualiser?tab=files")
        self.assertEqual(status, 200)
        self.assertIn("/workspace/gesture-visualiser/file/", body)

    def test_home_overview_and_collapse_all(self):
        status, body, _ = get(self.base, "/")
        self.assertEqual(status, 200)
        self.assertIn("Project overview", body)
        self.assertIn("id='collapse-all-btn'", body)
        self.assertIn("Collapse all", body)
        self.assertIn("/workspace/pcba", body)  # collection tab in strip

    def test_ring_master_files_glb_and_backups(self):
        status, body, _ = get(self.base, "/workspace/ring-pcb?tab=files")
        self.assertEqual(status, 200)
        self.assertIn("MASTER", body)
        self.assertIn("ring.kicad_pcb", body)
        self.assertIn("/workspace/ring-pcb/model/ring.glb", body)  # GLB viewer link
        self.assertIn("Backups / superseded", body)
        i = body.find("Backups / superseded")
        self.assertNotIn("ws-group' open", body[max(0, i - 80):i + 80])  # collapsed
        status, body, ct = get(self.base, "/workspace/ring-pcb/model/ring.glb")
        self.assertEqual(status, 200)
        self.assertIn("glb-canvas", body)
        self.assertIn("parseGLB", body)
        self.assertIn("background:#87ceeb", body)          # sky-blue stage
        self.assertIn("0.529,0.808,0.922", body)            # WebGL clear colour
        status, body, ct = get(self.base, "/workspace/ring-pcb/file/ring.glb", raw=True)
        self.assertEqual(status, 200)
        self.assertEqual(ct, "model/gltf-binary")
        self.assertEqual(body[:4], b"glTF")
        # ONE KiCad open preset (the .kicad_pro project); no per-file open presets
        pub = self.index.manager.public(self.index.manager.get("ring-pcb"))
        pr = {p["id"]: p for p in pub["presets"]}
        self.assertIn("ring.kicad_pro", pr["open-project"]["command"])
        self.assertNotIn("open-board", pr)
        self.assertNotIn("open-schematic", pr)

    def test_pcba_collection_and_fab_dates(self):
        status, body, _ = get(self.base, "/workspace/pcba")
        self.assertEqual(status, 200)
        self.assertIn("Fab — PCBWay", body)
        self.assertIn("Batteries", body)
        status, body, _ = get(self.base, "/workspace/pcba-fab?tab=files")
        self.assertEqual(status, 200)
        self.assertIn("2026-11-22", body)  # dated PCBWay upload groups
        self.assertIn("Gerber", body)
        self.assertIn("BOM / data", body)
        self.assertIn("Ring PCB", body)  # sibling sub-tabs

    def test_organization_yaml_parser_and_cache(self):
        from server import parse_yaml_subset
        d = parse_yaml_subset(
            'title: Test\nfiles:\n  "*.glb":\n    open-options: [glb-viewer, view]\n'
            'key_files:\n  - path: a.glb\n    role: model\n')
        self.assertEqual(d["files"]["*.glb"]["open-options"], ["glb-viewer", "view"])
        self.assertEqual(d["key_files"][0]["path"], "a.glb")
        # every workspace folder carries an ORGANIZATION.yaml metadata cache
        orgs = self.index.workspace_orgs(self.index.get_workspace("ring-pcb"))["orgs"]
        self.assertIn(".", orgs)
        self.assertEqual(orgs["."].get("role"), "kicad-project")
        bat = self.index.workspace_orgs(
            self.index.get_workspace("pcba-batteries"))["orgs"]
        vendors = [o for o in bat.values() if isinstance(o.get("compare"), dict)]
        self.assertGreaterEqual(len(vendors), 4)
        for org in list(orgs.values()) + list(bat.values()):
            desc = org.get("description") or ""
            self.assertTrue(desc, org)
            self.assertLess(len(desc.split()), 100)

    def test_batteries_comparison_and_org_refresh(self):
        status, body, _ = get(self.base, "/workspace/pcba-batteries")
        self.assertEqual(status, 200)
        self.assertIn("Comparison", body)
        self.assertIn("CT 150732", body)
        self.assertIn("data-org-refresh", body)  # per-folder refresh buttons
        self.assertIn("data-dir='.'", body)
        # refresh only the requested subfolder (+ itself), not the whole tree
        req = urllib.request.Request(
            self.base + "/api/workspace/pcba-batteries/org-refresh",
            data=json.dumps({"dir": "sz-mastang-tech-emily-peng (cap winner 22)"}).encode(),
            headers={"Content-Type": "application/json"}, method="POST")
        with urllib.request.urlopen(req, timeout=20) as r:
            j = json.loads(r.read().decode())
        self.assertEqual(j["refreshed"],
                         ["sz-mastang-tech-emily-peng (cap winner 22)"])
        # traversal rejected
        req = urllib.request.Request(
            self.base + "/api/workspace/pcba-batteries/org-refresh",
            data=json.dumps({"dir": "../../code"}).encode(),
            headers={"Content-Type": "application/json"}, method="POST")
        with self.assertRaises(urllib.error.HTTPError) as cm:
            urllib.request.urlopen(req, timeout=20)
        self.assertEqual(cm.exception.code, 400)

    def test_open_options_and_download(self):
        status, body, _ = get(self.base, "/workspace/ring-pcb?tab=files")
        self.assertEqual(status, 200)
        # KiCad files have [] open-options (opened via the single open-project preset)
        self.assertNotIn("title='Open in KiCad'", body)
        self.assertNotIn("title='KiCad", body)
        self.assertIn("View 3D", body)           # glb-viewer option
        self.assertIn("title='Download", body)
        req = urllib.request.Request(
            self.base + "/workspace/ring-pcb/file/ring.kicad_pcb?download=1")
        with urllib.request.urlopen(req, timeout=20) as r:
            self.assertIn("attachment", r.headers.get("Content-Disposition") or "")

    def test_tab_dots_restored(self):
        status, body, _ = get(self.base, "/")
        self.assertEqual(status, 200)
        self.assertIn("class='dot'", body)  # colored dot tab headings
        # the top chip strip was removed (sidebar tabs are the navigation)
        self.assertNotIn("ws-tabstrip", body)
        self.assertNotIn("<footer", body)
        self.assertNotIn("sources swept per", body)

    def test_folder_action_dropdowns_and_backend_option(self):
        status, body, _ = get(self.base, "/workspace/gesture-visualiser?tab=files")
        self.assertEqual(status, 200)
        self.assertIn("act-drop", body)          # shared open-option dropdowns
        self.assertIn("Server (app-be): play / stop / open UI", body)  # server controls
        self.assertIn("pm-run", markup(body))    # play buttons
        self.assertIn("pm-stop", markup(body))   # stop toggle (hidden until running)
        self.assertIn("data-open-for='gesture-visualiser'", body)  # Open UI
        self.assertIn("class='ic'", body)        # icon-first UI
        # desktop project (KiCad): IDE runner provides Run + Stop for every
        # project now (auto-stop on a new command); kicad presets stay
        status, body, _ = get(self.base, "/workspace/ring-pcb?tab=files")
        m = markup(body)
        self.assertIn("pm-stop", m)
        self.assertIn("pm-preset", m)
        self.assertIn("app-desktop launch options", m)
        self.assertIn("Open KiCad project", m)
        status, body, _ = get(self.base, "/workspace/pcba-fab?tab=files")
        self.assertIn("title='View 3D", body)  # annotated GLB under verification folder

    def test_gallery_spans_subfolders_and_frontend_memory(self):
        gal = self.index.workspace_gallery(
            self.index.get_workspace("pcba-batteries"))
        groups = {g["group"] for g in gal}
        self.assertGreaterEqual(len(gal), 5)
        self.assertTrue(any("keruilong" in g.lower() for g in groups))
        status, body, _ = get(self.base, "/workspace/pcba-batteries?tab=gallery")
        self.assertEqual(status, 200)
        self.assertIn("keruilong", body.lower())
        # sidebar: arrow toggles, text opens tab; no "open tab" button
        self.assertNotIn("open tab", body)
        self.assertIn("nav-arrow", body)
        self.assertIn("nav-tablink", body)
        # frontend memory: collapse state + scroll in localStorage
        self.assertIn("db.details.v1", body)
        self.assertIn("db.scroll.v1", body)
        self.assertIn("localStorage", body)

    def test_ports_registry_app_types_and_toggle_controls(self):
        _, body, _ = get(self.base, "/api/ports")
        ports = json.loads(body)
        self.assertTrue(ports["ok"], ports["conflicts"])
        self.assertEqual(ports["projects"]["dev-board"]["port"], 8765)
        self.assertEqual(ports["projects"]["gesture-visualiser"]["port"], 8080)
        self.assertEqual(ports["projects"]["ring-viewer"]["port"], 8777)
        # no two projects share a port
        vals = [v["port"] for v in ports["projects"].values()]
        self.assertEqual(len(vals), len(set(vals)))
        _, body, _ = get(self.base, "/api/projects")
        projs = {p["id"]: p for p in json.loads(body)["projects"]}
        self.assertEqual(projs["ring-viewer"]["app"], "app-be")
        self.assertEqual(projs["gesture-visualiser"]["app"], "app-be")
        # launchpad: Start controls visible, Stop hidden until running, Open UI greyed
        _, body, _ = get(self.base, "/")
        self.assertIn("pm-run", body)                     # IDE runner Run/Stop toggle
        self.assertIn("pm-stop", body)
        self.assertIn("ide-badge", body)
        self.assertIn("pm-open off", body)      # greyed out when not running
        self.assertIn("aria-disabled='true'", body)
        self.assertIn("app-be", body)
        # folder Backend/UI dropdown follows the same toggle rules
        _, body, _ = get(self.base, "/workspace/ring-viewer?tab=files")
        self.assertIn("class='pm-btn pm-run'", body)
        self.assertIn("pm-stop", body)
        self.assertIn("pm-open off", body)

    def test_only_servers_get_play_stop(self):
        import re

        def markup(html_body):
            html_body = re.sub(r"<script>.*?</script>", "", html_body, flags=re.S)
            return re.sub(r"<style>.*?</style>", "", html_body, flags=re.S)

        # app-be servers: Run/Stop + Open UI
        for pid in ("ring-viewer", "gesture-visualiser"):
            _, body, _ = get(self.base, "/project/" + pid)
            m = markup(body)
            self.assertIn("pm-run", m, pid)
            self.assertIn("pm-stop", m, pid)
            self.assertIn("pm-open", m, pid)
        # desktop / job / firmware: the IDE runner gives every project a
        # Run control and a (hidden-until-running) Stop control too
        for pid in ("ring-pcb", "shell", "rf-sim", "ring-router", "test-bmi270", "ring-fw"):
            _, body, _ = get(self.base, "/project/" + pid)
            m = markup(body)
            self.assertIn("pm-run", m, pid)
            self.assertIn("pm-stop", m, pid)
            self.assertIn("ide runner-tabs-wrap", m, pid)
        _, body, _ = get(self.base, "/project/ring-pcb")
        self.assertIn("Open KiCad project", body)
        self.assertNotIn("Open board in KiCad", body)
        # home launchpad: the same per-type split
        _, body, _ = get(self.base, "/")
        m = markup(body)
        cards = {}
        for chunk in m.split("class='proj'")[1:]:
            pm = re.search(r"data-project='([^']+)'", chunk)
            if pm:
                cards[pm.group(1)] = chunk.split("class='proj'")[0]
        for pid in ("ring-viewer", "gesture-visualiser", "ring-pcb", "shell", "rf-sim"):
            self.assertIn("pm-run", cards[pid], pid)       # IDE runner Run button
            self.assertIn("pm-stop", cards[pid], pid)      # IDE runner Stop (hidden until running)
            self.assertIn("runner-tabs-wrap", cards[pid], pid)
        self.assertIn("pm-open", cards["ring-viewer"])
        self.assertIn("pm-open", cards["gesture-visualiser"])
        for pid in ("ring-pcb", "shell", "rf-sim"):
            self.assertNotIn("pm-open", cards[pid], pid)

    def test_control_plane_workspace_and_sidebar_subsections(self):
        ws = {w["id"]: w for w in self.index.workspaces()}
        self.assertIn("control-plane", ws)
        self.assertTrue((ROOT / "code/control-plane/README.md").exists())
        self.assertTrue((ROOT / "code/control-plane/ORGANIZATION.yaml").exists())
        # prune: true at the control-plane root ends org iteration there:
        # no nested ORGANIZATION.yaml files, discovery sees only the root org
        cp_orgs = self.index.workspace_orgs(ws["control-plane"])["orgs"]
        self.assertTrue(cp_orgs["."].get("prune"))
        self.assertEqual(set(cp_orgs), {"."})
        self.assertFalse((ROOT / "code/control-plane/docs/ORGANIZATION.yaml").exists())
        self.assertFalse((ROOT / "code/control-plane/internal/cp/ORGANIZATION.yaml").exists())
        self.assertTrue((ROOT / "code/control-plane/docs/09-control-plane-api.md").exists())
        # operation docs moved to the control-plane source
        self.assertGreaterEqual(len(self.index.workspace_docs(ws["control-plane"])), 8)
        _, body, _ = get(self.base, "/workspace/control-plane")
        self.assertIn("Control plane", body)
        self.assertIn("README", body)
        # DOC-SERVER tab: dev-board project + code/docs notes merged (config binding)
        dev = ws["dev-board"]
        self.assertIn("software", dev["source_ids"])
        self.assertGreaterEqual(len(self.index.workspace_docs(dev)), 5)
        _, body, _ = get(self.base, "/")
        self.assertIn("DOC-SERVER", body)
        # sidebar: main project tabs carry colored dots; indented sub-sections
        # (collection members, doc folders) are plain text — no dots
        _, body, _ = get(self.base, "/doc/control-plane-docs-00-overview")
        self.assertIn("nav-subs", body)
        self.assertNotIn("dot sm", body)
        self.assertNotIn("dot xs", body)
        self.assertIn("nav-docs", body)
        nav = re.search(r"<nav>.*?</nav>", body, re.S).group(0)
        # only main project tabs have dots (one per <details> tab)
        self.assertEqual(nav.count("class='dot'"), nav.count("<details open>"))
        self.assertNotIn("dot", re.search(r"<div class='nav-sub'>.*?</div>", nav).group(0))
        # flat tree: tab → docs; no duplicate sub-heading, no "root"/folder groups
        self.assertNotIn("nav-sub2", nav)
        self.assertNotIn(">root<", nav)
        self.assertNotIn("Software</a></div>", nav)  # (old duplicate sub-heading)
        self.assertEqual(nav.count("class='nav-sub'"), 3)  # PCBA members: Ring PCB, Fab, Batteries
        self.assertIn("nav-doc-title", nav)               # single-line ellipsized titles
        self.assertIn("pcbway-turnkey-2026-11-22", nav)   # dated doc linked directly, no header
        # sidebar meta shows compact dd + month; full stamp + age in title=
        meta = re.search(r"<span class='meta' title='Last updated (\d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC) \(([^)]+)\)'>(\d{2} [A-Z][a-z]{2})</span>", nav)
        self.assertIsNotNone(meta)
        self.assertRegex(meta.group(2), r"^(just now|\d+[mhd] ago)$")
        self.assertNotRegex(nav, r"<span class='meta'>\d+w</span>")
        self.assertNotRegex(nav, r"<span class='meta'[^>]*>\d{4}-\d{2}-\d{2}</span>")
        # sidebar docs default to most-recently-changed first; Recent/Name
        # toggle (persisted) re-sorts client-side via data-mtime/data-title
        self.assertIn("data-sort='recent'", body)
        self.assertIn("data-sort='name'", body)
        self.assertIn("db.docsort.v1", body)
        for ul in re.findall(r"<ul class='nav-docs'>(.*?)</ul>", nav, flags=re.S):
            stamps = re.findall(r"data-mtime='([^']+)'", ul)
            self.assertEqual(stamps, sorted(stamps, reverse=True))
        # doc crumb floats the full timestamp + estimated age at the right
        self.assertIn("<span class='updated'><time datetime=", body)
        self.assertRegex(body, r"Updated \d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC · (just now|\d+[mhd] ago)</time>")
        # floating right "on this page" minimap TOC (h2/h3 anchors, scroll-spy)
        self.assertIn("toc-rail", body)
        self.assertIn("data-anchor=", body)
        self.assertIn("toc-l2", body)
        self.assertIn("toc-l3", body)
        self.assertNotIn("toc-l1", body)  # the H1 title is not a section entry
        # exact anchor offset under the sticky topbar + bottom-section spy rule
        # (padding only: padding+margin stack to 148px and the spy misses the
        # clicked heading, lighting the section above instead)
        self.assertIn("scroll-padding-top:74px", body)
        self.assertNotIn("scroll-margin-top", body)
        self.assertIn("sy+80", body)
        self.assertIn("maxY-2", body)  # at page bottom the last TOC entry lights up
        # hotkeys + sidebar toggle + memory
        self.assertIn("sidebar-toggle", body)
        self.assertIn("Ctrl+B", body)
        self.assertIn("db.sidebar.v1", body)
        self.assertIn("e.shiftKey", body)
        # scroll memory: immediate save, unload flush, manual restoration
        self.assertIn("db.navscroll.v1", body)
        self.assertIn("pagehide", body)
        self.assertIn("scrollRestoration", body)
        # a #fragment wins over the saved position, so cross-doc section links
        # land on the heading exactly like the same-page minimap anchors;
        # the target sits scroll-padding-top (74px) under the topbar
        self.assertIn("fragEl", body)
        self.assertIn("decodeURIComponent(location.hash.slice(1))", body)
        self.assertIn("fragEl?fragTop():sy", body)
        self.assertIn("(window.scrollY||window.pageYOffset||0)-74", body)

    def test_api_entry_structure_req_response_notes(self):
        # every API entry: title -> description -> Req -> Response (-> Notes);
        # nested objects get their own schema table below the referencing table
        _, body, _ = get(self.base, "/doc/control-plane-docs-09-control-plane-api")
        text = re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", body))
        for needle in ("Req", "Req frames (rx", "Response frames (control-plane → rx)",
                       "links[] object", "limits object"):
            self.assertIn(needle, text)
        # enrollment/workload endpoints are subsections of the main API doc
        self.assertIn("Whitelist an enrollment device", text)
        self.assertIn("single-use proof nonce", text)
        self.assertIn("Submit a workload", text)
        self.assertIn("adapter object", text)
        self.assertIn("POST /v1/enroll/challenge", text)
        self.assertIn("POST /v1/operator/enroll-devices", text)
        self.assertNotIn("POST /v1/enroll/window", text)
        self.assertIn("PATCH /v1/workloads/{kind}/{id}", text)
        # response tables never carry the Required/Default column
        heads = re.findall(r"<h[234][^>]*>(.*?)</h[234]>", body, re.S)
        segs = re.split(r"<h[234][^>]*>.*?</h[234]>", body, flags=re.S)
        for head, seg in zip(heads, segs[1:]):
            plain = re.sub(r"<[^>]+>", " ", head)
            if "Response" in plain:
                for tbl in re.findall(r"<table>.*?</table>", seg, re.S)[:1]:
                    self.assertNotIn("Required/Default", tbl, plain)

    def test_port_conflict_detection(self):
        from manager import ProjectManager
        import tempfile
        mgr = ProjectManager([], ROOT, [], {"a": 9000, "b": 9000},
                             state_path=Path(tempfile.mkdtemp()) / "run_state.json")
        mgr.projects = {"a": {"id": "a", "kind": "server"}, "b": {"id": "b", "kind": "server"}}
        mgr._recompute_ports()
        self.assertEqual(mgr.port_conflicts["a"], ["b"])
        self.assertEqual(mgr.port_conflicts["b"], ["a"])

    def test_traversal_and_unknown_workspace(self):
        with self.assertRaises(urllib.error.HTTPError) as cm:
            get(self.base, "/workspace/ring-pcb/file/..%2F..%2Fcode%2Fdev-board%2Fserver.py")
        self.assertEqual(cm.exception.code, 404)
        with self.assertRaises(urllib.error.HTTPError) as cm:
            get(self.base, "/workspace/nope")
        self.assertEqual(cm.exception.code, 404)


if __name__ == "__main__":
    unittest.main()
