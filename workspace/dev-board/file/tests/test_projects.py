import json
import sys
import threading
import time
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
from manager import (AlreadyRunning, ProjectError, ProjectManager,  # noqa: E402
                     _downsample, _percentile, _summarize)
from server import Index, find_root, make_handler  # noqa: E402

ROOT = Path(__file__).resolve().parents[3]


def get(base, path, method="GET", body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(base + path, data=data, method=method,
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")


class ManagerUnitTest(unittest.TestCase):
    def setUp(self):
        import tempfile
        cfg = json.loads((ROOT / "code/dev-board/config.json").read_text(encoding="utf-8"))
        self._td = tempfile.TemporaryDirectory()
        self.addCleanup(self._td.cleanup)
        self._state = Path(self._td.name) / "run_state.json"
        self.mgr = ProjectManager(cfg["projects"], ROOT,
                                  cfg.get("project_manifest_globs", []),
                                  state_path=self._state)

    def test_stats_percentile_summarize_downsample(self):
        self.assertEqual(_percentile([10.0], 95), 10.0)
        self.assertAlmostEqual(_percentile([0.0, 10.0, 20.0, 30.0], 95), 28.5)
        s = _summarize([10.0, 20.0, 30.0])
        self.assertEqual(s["cur"], 30.0)
        self.assertEqual(s["avg"], 20.0)
        self.assertEqual(s["max"], 30.0)
        self.assertEqual(s["min"], 10.0)
        self.assertEqual(s["count"], 3)
        self.assertEqual(_summarize([])["count"], 0)
        samples = [(float(i), float(i % 7)) for i in range(720)]
        out = _downsample(samples, 360)
        self.assertLessEqual(len(out), 360)
        self.assertTrue(all(out[i][0] < out[i + 1][0] for i in range(len(out) - 1)))
        self.assertEqual(_downsample(samples, 1000)[0], [0.0, 0.0])

    def test_previous_session_snapshot_in_stats(self):
        now = time.time()
        fake_pid = 424242
        self.mgr._history[fake_pid] = {
            "cpu_pct": [(now - 20, 10.0), (now - 10, 30.0), (now, 20.0)],
            "mem_mb": [(now - 20, 100.0), (now, 120.0)],
        }
        self.mgr._hist_project[fake_pid] = "dev-board"
        self.mgr._snapshot_session("dev-board", fake_pid, now)
        prev = self.mgr._previous_payload("dev-board")
        self.assertIsNotNone(prev)
        self.assertEqual(prev["summary"]["cpu_pct"]["max"], 30.0)
        self.assertEqual(prev["summary"]["cpu_pct"]["cur"], 20.0)
        self.assertEqual(len(prev["series"]["mem_mb"]), 2)
        st = self.mgr.proc_stats("dev-board")
        self.assertEqual(st.get("session"), "previous")
        self.assertIn("cpu_pct", st["series"])
        self.assertEqual(st["window_s"], 3600)

    def test_registry_and_published_presets(self):
        ids = {p["id"] for p in self.mgr.all_public()}
        self.assertTrue({"gesture-visualiser", "ring-viewer", "rf-sim",
                         "ring-router", "dev-board"} <= ids)
        gv = self.mgr.get("gesture-visualiser")
        argv = self.mgr.build_argv(gv, "ble-bmi270")
        self.assertTrue(argv[0].endswith("gesture-server.exe"), argv)
        self.assertIn("-ble-bmi270", argv)
        self.assertIn(":8080", argv)

    def test_custom_args_validation(self):
        gv = self.mgr.get("gesture-visualiser")
        argv = self.mgr.build_argv(gv, None,
                                   {"addr": ":18099", "source": "ble",
                                    "ble-bmi270": True, "sample-rate": 50})
        for tok in ("-addr", ":18099", "-source", "ble", "-ble-bmi270",
                    "-sample-rate", "50"):
            self.assertIn(tok, argv)
        # bool false and defaults are omitted
        argv = self.mgr.build_argv(gv, None, {"ble-bmi270": False, "source": "sample"})
        self.assertNotIn("-ble-bmi270", argv)
        self.assertNotIn("-source", argv)
        with self.assertRaises(ProjectError):
            self.mgr.build_argv(gv, None, {"nope": 1})
        with self.assertRaises(ProjectError):
            self.mgr.build_argv(gv, None, {"source": "bogus"})
        with self.assertRaises(ProjectError):
            self.mgr.build_argv(gv, None, {"addr": "-evil"})
        with self.assertRaises(ProjectError):
            self.mgr.build_argv(gv, "no-such-preset")

    def test_positional_and_number(self):
        rt = self.mgr.get("ring-router")
        argv = self.mgr.build_argv(rt, "route-ring",
                                   {"board": "some/board.kicad_pcb", "max_seconds": 42})
        self.assertEqual(argv[2:], ["some/board.kicad_pcb", "42"])
        with self.assertRaises(ProjectError):
            self.mgr.build_argv(rt, None, {"board": ""})

    def test_manifest_discovery_and_kicad(self):
        ids = {p["id"] for p in self.mgr.all_public()}
        self.assertTrue({"gesture-visualiser", "ring-viewer", "rf-sim",
                         "test-bmi270", "test-mtch6102", "ring-pcb", "shell",
                         "dev-board"} <= ids, ids)
        shell = self.mgr.public(self.mgr.get("shell"))
        shell_presets = {pr["id"]: pr for pr in shell["presets"]}
        self.assertIn("mould.FCStd", shell_presets["open-mould"]["command"])
        self.assertIn("freecad", shell_presets["open-mould"]["command"].lower())
        self.assertEqual(shell["dir"], "shell")
        pcb = self.mgr.public(self.mgr.get("ring-pcb"))
        presets = {pr["id"]: pr for pr in pcb["presets"]}
        self.assertIn("sch erc", presets["erc"]["command"])
        self.assertIn("kicad-cli", presets["erc"]["command"].lower())
        self.assertIn("pcb drc", presets["drc"]["command"])
        self.assertEqual(pcb["page"], "/project/ring-pcb")
        checks = {c["label"]: c for c in pcb["preflight"]}
        self.assertTrue(checks["ring.kicad_pcb present"]["ok"], checks)
        bmi = self.mgr.public(self.mgr.get("test-bmi270"))
        self.assertIn("$IdfPy build", bmi["build_command"])
        self.assertIn("flash", bmi["flash_command"])
        self.assertIn("COM3", bmi["flash_command"])  # {arg:port} default substituted

    def test_exe_env_candidate(self):
        import os
        os.environ["PM_TEST_EXE"] = sys.executable
        mgr = ProjectManager([{
            "id": "envx", "dir": ".", "kind": "job",
            "exe_candidates": ["env:PM_TEST_EXE"], "command": ["{exe}", "--version"],
            "presets": [], "args": []}], ROOT, state_path=self._state)
        argv = mgr.build_argv(mgr.get("envx"), for_preview=True)
        self.assertEqual(argv[0], sys.executable)

    def test_flash_slot(self):
        mgr = ProjectManager([{
            "id": "fakefw", "dir": ".", "kind": "firmware",
            "command": [sys.executable, "-c", "pass"],
            "flash_command": [sys.executable, "-c", "print('flashed-ok', flush=True)"],
            "presets": [], "args": []}], ROOT, state_path=self._state)
        st = mgr.flash("fakefw")
        for _ in range(50):
            if "flashed-ok" in mgr.logs("fakefw", slot="flash"):
                break
            time.sleep(0.1)
        self.assertIn("flashed-ok", mgr.logs("fakefw", slot="flash"))
        self.assertEqual(mgr.status("fakefw")["flash_state"], "exited")

    def test_open_path_and_templates_excluded(self):
        ids = {p["id"] for p in self.mgr.all_public()}
        self.assertFalse(any(i.startswith("example-") for i in ids), ids)
        seen = []
        self.mgr._launch_file_manager = lambda path: seen.append(str(path))
        out = self.mgr.open_path("gesture-visualiser")
        self.assertTrue(out["path"].endswith("gesture-visualiser"), out)
        out = self.mgr.open_path("gesture-visualiser", "manifest")
        self.assertTrue(out["path"].endswith("pilOt.project.json"), out)
        self.assertEqual(len(seen), 2)
        with self.assertRaises(ProjectError):
            self.mgr.open_path("gesture-visualiser", "../dev-board/config.json")

    def test_find_root_location_agnostic(self):
        import tempfile
        with tempfile.TemporaryDirectory() as td:
            root = Path(td) / "pilOt"
            (root / "code").mkdir(parents=True)
            (root / "AGENTS.md").write_text("x", encoding="utf-8")
            deep = root / "code" / "some" / "deep" / "nest"
            deep.mkdir(parents=True)
            self.assertEqual(find_root(deep), root.resolve())

    def test_self_cannot_start(self):
        with self.assertRaises(PermissionError):
            self.mgr.start("dev-board")

    def test_lifecycle_fake_process(self):
        mgr = ProjectManager([{
            "id": "fake", "label": "fake", "dir": ".", "kind": "job",
            "command": [sys.executable, "-c",
                        "import time,sys; print('hello-fake', flush=True); time.sleep(30)"],
            "presets": [], "args": []}], ROOT, state_path=self._state)
        try:
            st = mgr.start("fake")
            self.assertEqual(st["state"], "running")
            # starting again auto-stops the previous run (supersede, no 409)
            pid1 = st["pid"]
            st = mgr.start("fake")
            self.assertEqual(st["state"], "running")
            self.assertNotEqual(st["pid"], pid1)
            for _ in range(50):
                if "hello-fake" in mgr.logs("fake"):
                    break
                time.sleep(0.1)
            self.assertIn("hello-fake", mgr.logs("fake"))
            st = mgr.stop("fake")
            self.assertEqual(st["state"], "exited")
        finally:
            try:
                mgr.stop("fake")
            except Exception:
                pass


    def _fake_sleeper(self):
        return [{
            "id": "fake2", "label": "fake2", "dir": ".", "kind": "job",
            "command": [sys.executable, "-c",
                        "import time; print('hello-fake2', flush=True); time.sleep(30)"],
            "presets": [{"id": "run1", "label": "run1"}], "args": []}]

    def test_state_persists_and_reattaches_after_restart(self):
        # A process spawned by one manager instance is adopted by a fresh
        # instance reading the same run_state.json (simulated restart):
        # status, file log and stop all keep working, and the previous
        # instance never had to kill it.
        mgr = ProjectManager(self._fake_sleeper(), ROOT,
                             state_path=self._state)
        mgr2 = None
        try:
            st = mgr.start("fake2", preset_id="run1")
            self.assertEqual(st["state"], "running")
            self.assertTrue(self._state.exists())
            pid = st["pid"]
            for _ in range(50):
                if "hello-fake2" in mgr.logs("fake2"):
                    break
                time.sleep(0.1)
            mgr2 = ProjectManager(self._fake_sleeper(), ROOT,
                                  state_path=self._state)
            st2 = mgr2.status("fake2")
            self.assertEqual(st2["state"], "running")
            self.assertEqual(st2["pid"], pid)
            self.assertTrue(st2.get("detached"), st2)
            self.assertIn("hello-fake2", mgr2.logs("fake2"))  # log file survives
            self.assertEqual(st2["presets"]["run1"]["state"], "running")
            st3 = mgr2.stop("fake2")  # stop works on the re-attached pid
            self.assertEqual(st3["state"], "exited")
            self.assertIn("=== process exited",
                          mgr2.logs("fake2"))  # exit line persisted in file
        finally:
            for m in (mgr2, mgr):
                if m is not None:
                    try:
                        m.stop("fake2")
                    except Exception:
                        pass
        # A third instance still sees the last result (preset) afterwards.
        mgr3 = ProjectManager(self._fake_sleeper(), ROOT,
                              state_path=self._state)
        st4 = mgr3.status("fake2")
        self.assertEqual(st4["state"], "exited")
        self.assertEqual(st4["presets"]["run1"]["state"], "exited")

    def test_restore_skips_recycled_pid(self):
        # A recorded slot whose PID now belongs to a different process
        # (creation-time mismatch) must not be adopted.
        import os
        from manager import _os_proc_metrics
        created = _os_proc_metrics(os.getpid()).get("created_epoch")
        self.assertIsNotNone(created)
        data = {"version": 1, "projects": {"fake2": {
            "slots": {"run": {"os_pid": os.getpid(), "preset": None,
                              "name": "", "started_at": None, "log": None,
                              "argv_preview": "", "url": None,
                              "created_epoch": created - 3600.0,
                              "state": "running", "exit_code": None}},
            "preset_results": {}}}}
        self._state.write_text(json.dumps(data), encoding="utf-8")
        mgr = ProjectManager(self._fake_sleeper(), ROOT,
                             state_path=self._state)
        self.assertEqual(mgr.status("fake2")["state"], "stopped")


class ManagerHttpTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cfg = json.loads((ROOT / "code/dev-board/config.json").read_text(encoding="utf-8"))
        import tempfile
        cls._td = tempfile.TemporaryDirectory()
        cls.index = Index(cfg, ROOT,
                          state_path=Path(cls._td.name) / "run_state.json")
        cls.httpd = ThreadingHTTPServer(("127.0.0.1", 0), make_handler(cls.index))
        cls.base = f"http://127.0.0.1:{cls.httpd.server_address[1]}"
        threading.Thread(target=cls.httpd.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        try:
            cls.index.manager.stop("gesture-visualiser")
        except Exception:
            pass
        cls.httpd.shutdown()
        cls._td.cleanup()

    def test_projects_api_and_launchpad_ui(self):
        status, body = get(self.base, "/api/projects")
        self.assertEqual(status, 200)
        projects = {p["id"]: p for p in json.loads(body)["projects"]}
        gv = projects["gesture-visualiser"]
        presets = {p["id"]: p for p in gv["presets"]}
        self.assertIn("-source sample", presets["sample-demo"]["command"])
        self.assertIn("-ble-bmi270", presets["ble-bmi270"]["command"])
        self.assertTrue(gv["args"])  # published argument schema
        status, body = get(self.base, "/")
        self.assertEqual(status, 200)
        self.assertIn("launchpad", body)
        # launchpad cards use the reference IDE runner (not the old pill rows)
        self.assertIn("runner-tabs-wrap", body)
        self.assertIn("data-runner-run", body)
        self.assertIn("Executable path", body)

    def test_project_pages(self):
        status, body = get(self.base, "/project/ring-pcb")
        self.assertEqual(status, 200)
        self.assertIn("KiCad", body)
        self.assertIn("Preflight", body)
        self.assertIn("ring.kicad_pcb present", body)
        status, body = get(self.base, "/project/ring-pcb")
        self.assertIn("sch erc", body)
        self.assertIn("Copy path", body)
        self.assertIn("Open folder", body)
        self.assertIn("data-copy=", body)
        status, body = get(self.base, "/project/test-bmi270")
        self.assertEqual(status, 200)
        self.assertIn("Flash", body)
        self.assertIn("idf-env.ps1", body)
        status, _ = get(self.base, "/project/nope")
        self.assertEqual(status, 404)

    def test_start_validation_and_unknown_project(self):
        status, _ = get(self.base, "/api/projects/nope/start", "POST", {})
        self.assertEqual(status, 404)
        status, body = get(self.base, "/api/projects/gesture-visualiser/start",
                           "POST", {"args": {"source": "bogus"}})
        self.assertEqual(status, 400)
        self.assertIn("error", json.loads(body))
        status, _ = get(self.base, "/api/projects/dev-board/start", "POST", {})
        self.assertEqual(status, 403)
        # path traversal through /open is rejected before anything launches
        status, body = get(self.base, "/api/projects/gesture-visualiser/open",
                           "POST", {"target": "../dev-board/config.json"})
        self.assertEqual(status, 400, body)
        status, _ = get(self.base, "/api/projects/nope/open", "POST", {"target": "dir"})
        self.assertEqual(status, 404)

    def test_gesture_start_stop_roundtrip(self):
        self.addCleanup(lambda: self.index.manager.stop("gesture-visualiser"))
        status, body = get(self.base, "/api/projects/gesture-visualiser/start",
                           "POST", {"preset": "sample-demo", "args": {"addr": ":18099"}})
        self.assertEqual(status, 200, body)
        st = json.loads(body)["status"]
        self.assertEqual(st["state"], "running", st)
        self.assertIn("18099", st.get("url") or "")
        status, body = get(self.base, "/api/projects/gesture-visualiser/logs?tail=20")
        self.assertEqual(status, 200)
        status, body = get(self.base, "/api/projects/gesture-visualiser/stop", "POST", {})
        self.assertEqual(status, 200, body)
        self.assertEqual(json.loads(body)["status"]["state"], "exited")


if __name__ == "__main__":
    unittest.main()
