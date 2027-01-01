import json
import re
import sys
import threading
import unittest
import urllib.request
from http.server import ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
from server import Index, make_handler  # noqa: E402

ROOT = Path(__file__).resolve().parents[3]  # pilOt root


def get(base, path, method="GET"):
    req = urllib.request.Request(base + path, method=method)
    with urllib.request.urlopen(req, timeout=10) as r:
        return r.status, r.read().decode("utf-8", "replace")


class DocServerTest(unittest.TestCase):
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

    def test_sweeps_all_sources(self):
        ids = {d["source_id"] for d in self.index.all_docs()}
        self.assertEqual(ids, {"software", "control-plane", "gesture-visualiser",
                               "ring-fw", "ring-viewer", "ring-pcb", "pcba-fab", "shell"})
        self.assertGreaterEqual(len(self.index.all_docs()), 8)
        # ring board docs now live under pcba/ring but keep their doc ids
        self.assertIsNotNone(self.index.get("ring-pcb-pcb-v2"))
        self.assertIsNotNone(self.index.get("shell-mould"))

    def test_gallery_and_structure(self):
        gal = self.index.all_gallery()
        self.assertGreaterEqual(len(gal), 20)
        self.assertTrue(any(g["url"].endswith(".avif") for g in gal), gal[:3])
        self.assertFalse(any("backup" in g["relpath"] for g in gal))
        status, body = get(self.base, "/gallery")
        self.assertEqual(status, 200)
        self.assertIn("Gallery", body)
        self.assertIn(".avif", body)
        status, body = get(self.base, "/api/gallery.json")
        self.assertGreater(len(json.loads(body)["images"]), 20)
        # an AVIF asset actually serves with the right content type
        avif = next(g for g in gal if g["url"].endswith(".avif"))
        req = urllib.request.Request(self.base + avif["url"])
        with urllib.request.urlopen(req, timeout=10) as r:
            self.assertIn("avif", r.headers.get_content_type())
        status, body = get(self.base, "/api/structure.json")
        tree = {e["name"]: e for e in json.loads(body)["tree"]}
        self.assertTrue({"code", "pcba", "shell"} <= set(tree), tree.keys())
        self.assertNotIn("software", tree)  # deprecated folder deleted 2026-12-20
        self.assertGreaterEqual(tree["pcba"]["images"], 20)
        self.assertGreaterEqual(tree["shell"]["fcstd"], 3)
        status, body = get(self.base, "/structure")
        self.assertEqual(status, 200)
        self.assertIn("Repository structure", body)

    def test_authored_docs_present(self):
        # doc-server notes stay in the software source (DOC-SERVER tab);
        # operation docs live in the control-plane source
        server_titles = " ".join(d["title"] for d in self.index.all_docs()
                                  if d["source_id"] == "software")
        for needle in ("doc server", "source map", "diagrams", "project manager"):
            self.assertIn(needle.lower(), server_titles.lower())
        self.assertNotIn("trust chain", server_titles.lower())
        cp_titles = " ".join(d["title"] for d in self.index.all_docs()
                              if d["source_id"] == "control-plane")
        for needle in ("overview", "trust chain", "Rolling IR", "Enrollment",
                       "control-plane api", "edge routing"):
            self.assertIn(needle.lower(), cp_titles.lower())

    def test_health_and_index_api(self):
        _, body = get(self.base, "/api/health")
        self.assertTrue(json.loads(body)["ok"])
        _, body = get(self.base, "/api/index.json")
        docs = json.loads(body)["docs"]
        self.assertTrue(all(d["sha256"] for d in docs))
        # heading-less swept docs exist in the wild (e.g. form-field replies);
        # authored doc-server + control-plane docs must always have headings
        self.assertTrue(all(d["headings"] for d in docs
                            if d["source_id"] in ("software", "control-plane")))

    def test_home_and_doc_pages(self):
        status, body = get(self.base, "/")
        self.assertEqual(status, 200)
        self.assertIn("pilOt software documentation", body)
        self.assertIn("DOC-SERVER", body)  # merged doc-server tab in nav
        doc = next(d for d in self.index.all_docs()
                   if d["id"] == "control-plane-docs-01-protocol-and-trust-chain")
        status, body = get(self.base, f"/doc/{doc['id']}")
        self.assertEqual(status, 200)
        self.assertIn("Ed25519", body)
        self.assertIn("On this page", body)
        status, body = get(self.base, f"/doc/{doc['id']}?raw=1")
        self.assertEqual(status, 200)
        self.assertTrue(body.startswith("# Protocol"))

    def test_search_and_rescan(self):
        _, body = get(self.base, "/api/search?q=Ed25519")
        self.assertIn("trust chain", body)
        _, body = get(self.base, "/?q=sliding+window")
        self.assertIn("Rolling IR", body)
        status, body = get(self.base, "/api/rescan", method="POST")
        self.assertEqual(status, 200)
        self.assertGreater(json.loads(body)["docs"], 0)

    def test_unknown_doc_404_and_no_path_traversal(self):
        with self.assertRaises(urllib.error.HTTPError) as cm:
            get(self.base, "/doc/nope")
        self.assertEqual(cm.exception.code, 404)
        with self.assertRaises(urllib.error.HTTPError) as cm:
            get(self.base, "/asset/software/../../dev-board/server.py")
        self.assertEqual(cm.exception.code, 404)

    def test_diagrams_indexed_and_served(self):
        diags = self.index.all_diagrams()
        types = {d["type"] for d in diags}
        self.assertTrue({"sequenceDiagram", "state", "flowchart", "drawio"} & types, types)
        self.assertTrue(any(d["hint"] == "drawio" and d["doc_id"] is None
                            for d in diags), diags)  # standalone .drawio file
        _, body = get(self.base, "/api/index.json")
        self.assertIn("diagrams", json.loads(body))
        # no layout warnings in the authored docs
        bad = [(d["title"], d["warnings"]) for d in diags if d["warnings"]]
        self.assertEqual(bad, [])
        # fenced diagram inside a doc renders as navigable figure
        status, body = get(self.base, "/doc/control-plane-docs-01-protocol-and-trust-chain")
        self.assertEqual(status, 200)
        self.assertIn('class="diagram-svg"', body)
        self.assertIn('data-act="play"', body)
        self.assertIn("diagram-viewport", body)
        # standalone diagram page + svg + raw
        dg = next(d for d in diags if d["hint"] == "drawio" and d["doc_id"] is None)
        status, body = get(self.base, f"/diagram/{dg['id']}")
        self.assertEqual(status, 200)
        self.assertIn("control-plane", body)
        status, body = get(self.base, f"/diagram/{dg['id']}?svg=1")
        self.assertTrue(body.startswith("<svg"))
        status, body = get(self.base, f"/diagram/{dg['id']}?raw=1")
        self.assertIn("<mxfile", body)
        # overview embeds the .drawio via image syntax -> /diagram/ link
        _, body = get(self.base, "/doc/control-plane-docs-00-overview")
        self.assertIn(f"/diagram/{dg['id']}", body)
        # home lists diagrams
        _, body = get(self.base, "/")
        self.assertIn("Diagrams (", body)

    def test_section_ring_directives_resolve(self):
        status, body = get(self.base, "/doc/control-plane-docs-09-control-plane-api")
        self.assertEqual(status, 200)
        self.assertIn('class="section-link"', body)
        self.assertIn('href="/doc/control-plane-docs-03-enrollment"', body)
        self.assertIn('href="/doc/control-plane-docs-10-edge-routing"', body)
        self.assertIn('href="/doc/control-plane-docs-01-protocol-and-trust-chain"', body)
        status, body = get(self.base, "/doc/control-plane-docs-01-protocol-and-trust-chain")
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#2-identity-credentials"', body)
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#4-selection-binding"', body)
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#5-session-execution"', body)
        # Example flows section links back to the API sections it exercises
        status, body = get(self.base, "/doc/control-plane-docs-09-control-plane-api")
        self.assertIn("Example flows", body)
        self.assertIn('href="/doc/control-plane-docs-09-control-plane-api#post-v1-operator-enroll-devices"', body)
        self.assertIn('href="/doc/control-plane-docs-09-control-plane-api#post-v1-enroll-challenge"', body)
        self.assertIn('href="/doc/control-plane-docs-09-control-plane-api#post-v1-enroll"', body)
        self.assertNotIn("/v1/enroll/window", body)
        self.assertIn('href="/doc/control-plane-docs-01-protocol-and-trust-chain#2-connect-active-lease"', body)
        # the API doc carries no Security invariants section of its own:
        # security threats live in 12 and are linked from the ref places
        self.assertNotIn('<h2 id="security-invariants">', body)
        # clarified connect narration names each hop explicitly
        text = re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", body))
        self.assertIn("User points the ring at the hallway rx", text)
        self.assertIn("the edge relays it over BLE to the ring", text)
        self.assertIn("The ring signs (nonce, device_id, on_select_action, lease_id)", text)
        # hypertext links: coloured underline + hover title preview,
        # scoped to rendered-doc pages only
        self.assertIn("<main class='doc-page'>", body)
        self.assertIn("main.doc-page a{text-decoration:underline;text-decoration-color:rgba(240,171,252,.65)", body)
        self.assertIn("a{color:#f0abfc;text-decoration:none}", body)  # launchpad default kept
        self.assertIn(".section-link{display:inline;", body)
        self.assertNotIn(".section-link{display:inline-flex;", body)
        # hover previews: rings carry "Doc § Heading", md links carry the URL
        self.assertIn("§ 2. Connect (active lease)", body)
        self.assertIn('title="/doc/control-plane-docs-01-protocol-and-trust-chain"', body)

    def test_status_pills_and_cross_links(self):
        # status directives render as pills on the security doc
        status, body = get(self.base, "/doc/control-plane-docs-12-security-invariants")
        self.assertEqual(status, 200)
        for cls in ("status-guarded", "status-caveats", "status-partial",
                    "status-accepted", "status-unguarded", "status-design"):
            self.assertIn(f'class="status {cls}"', body)
        self.assertNotIn('class="status status-unknown"', body)
        # only the literal syntax examples inside <code> keep the raw directive
        self.assertNotIn("{% status", re.sub(r"<code>.*?</code>", "", body, flags=re.S))
        # 12 -> enrollment API endpoints + concepts + design docs
        for href in (
                "/doc/control-plane-docs-09-control-plane-api#post-v1-operator-enroll-devices",
                "/doc/control-plane-docs-09-control-plane-api#post-v1-enroll-challenge",
                "/doc/control-plane-docs-09-control-plane-api#post-v1-enroll",
                "/doc/control-plane-docs-03-enrollment",
                "/doc/control-plane-docs-01-protocol-and-trust-chain#1-lease-creation-mutual-verification",
                "/doc/control-plane-docs-02-rolling-ir-id#design",
                "/doc/control-plane-docs-09-control-plane-api#websocket-streams"):
            self.assertIn(f'href="{href}"', body)
        # API doc (merged enroll/workloads + streams) links back to security stages
        self.assertIsNone(self.index.get("control-plane-docs-11-enroll-workloads-api"))
        _, body = get(self.base, "/doc/control-plane-docs-09-control-plane-api")
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#1-admission-enrollment"', body)
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#3-transport-establishment"', body)
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#7-revocation-expiry"', body)
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#8-availability-rate-limiting"', body)
        _, body = get(self.base, "/doc/control-plane-docs-01-protocol-and-trust-chain")
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#4-selection-binding"', body)
        # the status legend itself is documented on 12
        _, body = get(self.base, "/doc/control-plane-docs-12-security-invariants")
        self.assertIn("Status labels", body)
        self.assertIn("status-labels", body)
        # lifecycle flow diagram: stages 1-9 in order, each clickable to its section
        self.assertIn('data-diagram="drawio"', body)
        for anchor in ("1-admission-enrollment", "2-identity-credentials",
                       "3-transport-establishment", "4-selection-binding",
                       "5-session-execution", "6-replay-exactly-once-execution",
                       "7-revocation-expiry", "8-availability-rate-limiting",
                       "9-unguarded-threats-recommendations"):
            self.assertIn(
                f'href="/doc/control-plane-docs-12-security-invariants#{anchor}"', body)
        doc = self.index.get("control-plane-docs-12-security-invariants")
        self.assertTrue(any(d["doc_id"] == doc["id"] and d["hint"] == "drawio"
                            and not d["warnings"]
                            for d in self.index.all_diagrams()))

    def test_light_theme_toggle(self):
        status, body = get(self.base, "/")
        self.assertEqual(status, 200)
        # launchpad/overview is not a doc page: no doc-page hypertext scope
        self.assertNotIn("class='doc-page'", body)
        # sun/moon toggle in the top-right action group
        self.assertIn('class=\'top-actions\'', body)
        self.assertIn("id='theme-toggle'", body)
        self.assertIn('ic-theme-sun', body)
        self.assertIn('ic-theme-moon', body)
        self.assertIn("Switch to light mode", body)
        # early theme script (before <style>) reads the remembered preference
        self.assertLess(body.index("db.theme.v1"), body.index("<style>"))
        self.assertIn("classList.add('light')", body)
        # light palette and component overrides are shipped
        self.assertIn("html.light{color-scheme:light;", body)
        self.assertIn("html.light .status-unguarded{", body)
        # gradient surfaces keep white text in light mode
        self.assertIn("html.light .hero h1{color:#fff}", body)
        self.assertIn("html.light .hero p a{color:#fff}", body)
        self.assertIn("html.light .ws-tabs .chip.ws-active{", body)
        self.assertIn("html.light nav li a.active{background:linear-gradient(90deg,rgba(236,72,153,.16)", body)
        # diagram stage recolours in light mode (pale canvas, dark edges)
        self.assertIn("html.light .diag-bg{fill:#f8fafc}", body)
        self.assertIn("html.light .edge-line{stroke:#475569}", body)
        self.assertIn("html.light .edge-label-bg{fill:#ffffff", body)
        _, body12 = get(self.base, "/doc/control-plane-docs-01-protocol-and-trust-chain")
        self.assertIn('class="diag-bg"', body12)
        self.assertTrue("body.nav-collapsed nav" in body)  # shell intact

    def test_relative_md_links_rewritten(self):
        doc = self.index.get("control-plane-docs-00-overview")
        self.assertIsNotNone(doc)
        url = self.index.resolve("link", "01-protocol-and-trust-chain.md", doc)
        self.assertEqual(url, "/doc/control-plane-docs-01-protocol-and-trust-chain")


if __name__ == "__main__":
    unittest.main()
