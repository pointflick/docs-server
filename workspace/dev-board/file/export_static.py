#!/usr/bin/env python3
"""Export the dev-board's read-only side as a static site (GitLab Pages).

The live server needs Python + the repo on disk. This exporter renders the
same pages through the same server code into plain files:

  index.html                      home / launchpad / docs cards / diagrams
  doc/<id>/index.html (+raw.md)   every swept doc, minimap + nav intact
  workspace/<id>/[.../]index.html every workspace/collection tab
  project/<id>/index.html         project pages (runner UI is inert)
  diagram/<id>/index.html (+svg)  rendered diagrams
  gallery/[... ]/index.html       gallery (all + per source)
  structure/index.html, api/*.json, search-index.js
  asset/...  workspace/<id>/file/...  workspace/<id>/model/.../index.html

In the exported pages (window.DB_STATIC=1) search runs client-side over
search-index.js, doc navigation / minimap / copy-links / theme work as on
the live server, view history uses localStorage, and the IDE runner buttons
are inert (no backend). Workspace download links are only exported for
documentation-sized files (<= 1 MB, not backups/generated); larger ones
are shown inert in the Files tab.

Usage:
  python export_static.py --out public --base /dev-board/
  (--base is the public URL path prefix: '/' at a domain root or a
   <name>.gitlab.io repo, '/<project>/' for a GitLab project Pages site;
   the GitLab CI job derives it from $CI_PAGES_URL.)
"""
import argparse
import json
import os
import re
import shutil
import sys
import tempfile
import urllib.parse
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import server as S  # noqa: E402

MAX_FILE_BYTES = 1_000_000          # workspace download cap for the mirror
GLB_MAX_BYTES = 60_000_000          # 3D models referenced by the viewer
SKIP_EXTS = {".bin", ".raw", ".jsonl", ".fcbak", ".exe", ".dll", ".pyc",
             ".o", ".obj", ".a", ".map", ".log"}   # raw captures / build junk
TABS = ("overview", "docs", "files", "gallery", "models")

# Network-first service worker: keeps the public mirror observable right
# after a publish despite GitHub Pages' 10-minute HTML cache.
SW_JS = """/* pilOt docs mirror service worker: always prefer the network. */
self.addEventListener('install', function(){ self.skipWaiting(); });
self.addEventListener('activate', function(e){ e.waitUntil(self.clients.claim()); });
self.addEventListener('fetch', function(e){
  if(e.request.method !== 'GET') return;
  var u = new URL(e.request.url);
  if(u.origin !== self.location.origin) return;
  e.respondWith(fetch(e.request, {cache: 'no-store'}));
});
"""

REF_ASSET = re.compile(r"/asset/([A-Za-z0-9_.-]+)/([^'\"?#\s<>]+)")
REF_FILE = re.compile(r"/workspace/([^/'\"?#\s<>]+)/file/([^'\"?#\s<>]+)")
REF_MODEL = re.compile(r"/workspace/([^/'\"?#\s<>]+)/model/([^'\"?#\s<>]+)")

HREF_ATTR = re.compile(r"href='([^']+)'")


def _write(path: Path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    if isinstance(data, bytes):
        path.write_bytes(data)
    else:
        path.write_text(data, encoding="utf-8")


def _file_category(path: Path):
    try:
        return S._file_category(path)
    except Exception:
        return "Other"


class Exporter:
    def __init__(self, index, out: Path, base: str):
        self.index = index
        self.out = out
        self.base = base
        self.static = base != "/"
        self.prefix = "" if not self.static else base.rstrip("/")
        self.build = os.environ.get("PILOT_PAGES_BUILD", "")
        self.pages = {}          # out-relative posix path -> raw html
        self.extra_files = []    # (out_rel, bytes_or_text) raw files (md/svg/json)
        self.omitted = set()     # root-absolute workspace file URLs not exported
        self.copied = set()      # out-relative destination paths already written
        self.doc_ids = {d["id"] for d in index.all_docs()}
        self.diag_ids = {dg["id"] for dg in index.all_diagrams()}
        self.source_ids = {s["id"] for s in index.sources}
        self.ws_ids = {w["id"] for w in index.workspaces()}
        self.col_ids = set(index.ws_collections().keys())
        self.model_pages = {}    # (wsid, rel) -> html page (rendered on demand)

    # ---- page collection ------------------------------------------------
    def collect_pages(self):
        I = self.index
        home = S.page("Home", S.home_body(I, ""), I)
        self.pages["index.html"] = home
        self.pages["gallery/index.html"] = S.page("Gallery", S.gallery_body(I), I)
        for s in I.sources:
            self.pages[f"gallery/src-{s['id']}/index.html"] = S.page(
                "Gallery", S.gallery_body(I, s["id"]), I)
        self.pages["structure/index.html"] = S.page(
            "Repository structure", S.structure_body(I), I)
        for d in I.all_docs():
            body, toc = S.doc_body(I, d)
            self.pages[f"doc/{d['id']}/index.html"] = S.page(
                d["title"], body, I, toc_html=toc, doc_page=True)
            self.extra_files.append((f"doc/{d['id']}/raw.md", d["_text"]))
        for dg in I.all_diagrams():
            self.pages[f"diagram/{dg['id']}/index.html"] = S.page(
                dg["title"], S.diagram_body(I, dg), I)
            try:
                svg, _ = S.diagrams.render_diagram(dg["_source"], dg["hint"], dg["title"])
                self.extra_files.append((f"diagram/{dg['id']}/diagram.svg", svg))
            except Exception as e:
                print("WARN diagram svg", dg["id"], e, file=sys.stderr)
            self.extra_files.append((f"diagram/{dg['id']}/source.txt", dg["_source"]))
        for w in I.workspaces():
            self._collect_workspace(w["id"], w["label"])
        for cid in sorted(self.col_ids):
            body = S.workspace_body(I, cid, "overview")
            if body is not None:
                self.pages[f"workspace/{cid}/index.html"] = S.page(cid.upper(), body, I)
        for pid, raw in I.manager.projects.items():
            try:
                self.pages[f"project/{pid}/index.html"] = S.page(
                    raw.get("label", pid), S.project_body(I, raw), I)
            except Exception as e:
                print("WARN project page", pid, e, file=sys.stderr)

    def _collect_workspace(self, wsid, label):
        for tab in TABS:
            body = S.workspace_body(self.index, wsid, tab)
            if body is None:
                continue
            rel = f"workspace/{wsid}/" + ("" if tab == "overview" else tab + "/") + "index.html"
            self.pages[rel] = S.page(label, body, self.index, active_ws=wsid)

    # ---- link rewrites on the raw (server-generated) HTML ---------------
    def rewrite_links(self, h):
        for did in self.doc_ids:
            h = h.replace(f"/doc/{did}?raw=1", f"/doc/{did}/raw.md")
        for dgid in self.diag_ids:
            h = h.replace(f"/diagram/{dgid}?svg=1", f"/diagram/{dgid}/diagram.svg")
            h = h.replace(f"/diagram/{dgid}?raw=1", f"/diagram/{dgid}/source.txt")
        for sid in self.source_ids:
            h = h.replace(f"/gallery?src={sid}", f"/gallery/src-{sid}/")
        for wid in (self.ws_ids | self.col_ids):
            for tab in TABS:
                dest = f"/workspace/{wid}/" if (tab == "overview" or wid in self.col_ids) \
                    else f"/workspace/{wid}/{tab}/"
                h = h.replace(f"/workspace/{wid}?tab={tab}", dest)
        h = h.replace("href='/api/health'", "href='/api/health.json'")
        return h

    # ---- assets / downloads / models ------------------------------------
    def _asset_pool(self):
        return getattr(self.index, "_gallery_sources", None) or self.index.sources

    def _copy_asset(self, src_id, rel_quoted):
        rel = urllib.parse.unquote(rel_quoted)
        src = next((s for s in self._asset_pool() if s["id"] == src_id), None)
        if not src:
            return
        target = (Path(src["root"]) / rel).resolve()
        try:
            if not target.is_relative_to(Path(src["root"]).resolve()) or not target.is_file():
                return
        except OSError:
            return
        dest = self.out / "asset" / src_id / rel
        key = dest.relative_to(self.out).as_posix()
        if key in self.copied:
            return
        self.copied.add(key)
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(target, dest)

    def _want_file(self, ws, rel, force=False):
        root = Path(ws["root"]).resolve()
        target = (root / rel).resolve()
        try:
            if not target.is_relative_to(root) or not target.is_file():
                return False
            size = target.stat().st_size
        except OSError:
            return False
        parts = rel.split("/")
        if any(seg in ("backup", "backups") or ".bak" in seg for seg in parts):
            return force
        if force:
            return True
        if target.suffix.lower() in (".glb", ".gltf", ".stl", ".step", ".stp", ".fcstd") \
                and size <= GLB_MAX_BYTES:
            return True      # 3D viewer models (GLB viewer) + model downloads
        if size > MAX_FILE_BYTES:
            return False
        if target.suffix.lower() in SKIP_EXTS or target.name.endswith(".exe~"):
            return False
        return True

    def _copy_ws_file(self, ws, rel_quoted, force=False):
        rel = urllib.parse.unquote(rel_quoted)
        root = Path(ws["root"]).resolve()
        target = (root / rel).resolve()
        ok = self._want_file(ws, rel, force=force)
        url = f"/workspace/{ws['id']}/file/{urllib.parse.quote(rel)}"
        if not ok:
            self.omitted.add(url)
            return
        dest = self.out / "workspace" / ws["id"] / "file" / rel
        key = dest.relative_to(self.out).as_posix()
        if key not in self.copied:
            self.copied.add(key)
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(target, dest)

    def render_assets(self):
        """Scan every page for /asset, /file and /model references; copy
        assets/files, render GLB viewer pages, repeat until stable (model
        pages reference their .glb file)."""
        seen = set()
        changed = True
        while changed:
            changed = False
            for html in list(self.pages.values()):
                for m in REF_ASSET.finditer(html):
                    key = ("a", m.group(1), m.group(2))
                    if key not in seen:
                        seen.add(key)
                        self._copy_asset(m.group(1), m.group(2))
                for m in REF_MODEL.finditer(html):
                    wsid, rel_q = m.group(1), m.group(2)
                    key = (wsid, urllib.parse.unquote(rel_q))
                    if key in seen:
                        continue
                    seen.add(key)
                    ws = self.index.get_workspace(wsid)
                    if not ws:
                        continue
                    rel = key[1]
                    target = (Path(ws["root"]) / rel).resolve()
                    if target.suffix.lower() != ".glb" or not target.is_file():
                        continue
                    rel_posix = target.relative_to(Path(ws["root"]).resolve()).as_posix()
                    page_html = S.page(target.stem, S.model_body(self.index, ws, rel_posix),
                                       self.index, active_ws=wsid)
                    self.pages[f"workspace/{wsid}/model/{rel_posix}/index.html"] = page_html
                    # the viewer's GLB (data-src) must exist regardless of size
                    self._copy_ws_file(ws, urllib.parse.quote(rel_posix), force=True)
                    changed = True
                for m in REF_FILE.finditer(html):
                    wsid, rel_q = m.group(1), m.group(2)
                    ws = self.index.get_workspace(wsid)
                    if ws:
                        self._copy_ws_file(ws, rel_q)
        # URLs inside the raw files (e.g. anchors with ?download=1) are
        # covered because only the base URL is matched above.

    # ---- final HTML post-processing -------------------------------------
    def static_inject(self, h):
        build_js = f"window.DB_BUILD=\"{self.build}\";" if self.build else ""
        head = (f"<script>window.DB_STATIC=1;window.DB_BASE=\"{self.prefix}\";"
                f"{build_js}"
                "document.documentElement.classList.add('static-mirror');</script>")
        if "<head>" in h:
            h = h.replace("<head>", "<head>" + head, 1)
        src = f"{self.prefix}/search-index.js"
        sw = f"{self.prefix}/sw.js"
        tail = (f"<script src='{src}'></script>"
                "<script>if('serviceWorker' in navigator){"
                "addEventListener('load',function(){"
                f"navigator.serviceWorker.register('{sw}',{{updateViaCache:'none'}}).catch(function(){{}});"
                "});}</script>")
        if "</body>" in h:
            h = h.replace("</body>", tail + "</body>", 1)
        return h

    def inert_omitted(self, h):
        if not self.omitted:
            return h
        attr = ("href='#' data-omitted='1' title='Not mirrored in the static docs "
                "export (large or generated file)'")

        def repl(m):
            u = m.group(1)
            base = u[:-len("?download=1")] if u.endswith("?download=1") else u
            return attr if base in self.omitted else m.group(0)

        return HREF_ATTR.sub(repl, h)

    def apply_prefix(self, h):
        if not self.prefix:
            return h
        h = re.sub(r"(\b(?:href|src|action|data-src)=[\"'])/(?!/)",
                   lambda m: m.group(1) + self.prefix + "/", h)
        h = re.sub(r"(['\"])/(api|doc|workspace|project|gallery|structure|diagram|asset)(?=[/?#]|['\"])",
                   lambda m: m.group(1) + self.prefix + "/" + m.group(2), h)
        return h

    # ---- JSON snapshots + search index ----------------------------------
    def extra_data(self):
        I = self.index
        extra = {}
        extra["api/index.json"] = json.dumps({
            "generated": S.datetime.now().astimezone().isoformat(timespec="seconds"),
            "docs": [I.public(d) for d in I.all_docs()],
            "diagrams": [I.public(d) for d in I.all_diagrams()],
            "projects": I.manager.all_public(),
            "workspaces": [
                {"id": w["id"], "label": w["label"], "kind": w["kind"],
                 "root": w["root_rel"], "collection": w["collection"],
                 "project_id": w["project_id"], "page": f"/workspace/{w['id']}"}
                for w in I.workspaces()],
            "gallery": I.all_gallery(),
            "structure": I.structure_data}, indent=1)
        extra["api/gallery.json"] = json.dumps({"images": I.all_gallery()}, indent=1)
        extra["api/structure.json"] = json.dumps(
            {"root": str(I.root), "tree": I.structure_data}, indent=1)
        extra["api/health.json"] = json.dumps({
            "ok": True, "docs": len(I.all_docs()), "diagrams": len(I.all_diagrams()),
            "projects": len(I.manager.projects), "workspaces": len(I.workspaces()),
            "ports_ok": not I.manager.port_conflicts, "images": len(I.all_gallery()),
            "sources": [s["id"] for s in I.sources], "static": True}, indent=1)
        entries = []
        for d in I.all_docs():
            text = d.get("_text") or ""
            headings = " ".join(h.get("text", "") for h in d.get("headings", []))
            plain = re.sub(r"```.*?```", " ", text, flags=re.S)
            plain = re.sub(r"[#>*_`\[\]()|!]+", " ", plain)
            plain = re.sub(r"\s+", " ", plain).strip()[:6000]
            entries.append({"u": f"{self.prefix}/doc/{d['id']}/", "t": d["title"],
                            "w": d["mtime"][:10], "h": headings[:500], "b": plain})
        for w in I.workspaces():
            entries.append({"u": f"{self.prefix}/workspace/{w['id']}/", "t": w["label"],
                            "w": "", "h": w.get("kind", ""),
                            "b": (w.get("description") or "") + " " + w.get("root_rel", "")})
        for pid, raw in I.manager.projects.items():
            entries.append({"u": f"{self.prefix}/project/{pid}/",
                            "t": raw.get("label", pid), "w": "",
                            "h": raw.get("kind", ""), "b": raw.get("description", "")})
        js = "window.DB_SEARCH_INDEX=" + json.dumps(entries, ensure_ascii=False) + ";\n"
        extra["search-index.js"] = js
        extra["sw.js"] = SW_JS
        return extra

    # ---- run ------------------------------------------------------------
    def run(self):
        import time as _time
        t0 = _time.time()
        print("[export] start", flush=True)
        if self.out.exists():
            shutil.rmtree(self.out)
        self.out.mkdir(parents=True)
        self.collect_pages()
        print(f"[export] rendered {len(self.pages)} pages ({_time.time() - t0:.0f}s)", flush=True)
        self.render_assets()
        print(f"[export] assets/files: {len(self.copied)} copied, {len(self.omitted)} inert ({_time.time() - t0:.0f}s)", flush=True)
        extra = self.extra_data()
        for rel, html in self.pages.items():
            html = self.rewrite_links(html)
            html = self.inert_omitted(html)   # before prefixing: keys are unprefixed URLs
            html = self.apply_prefix(html)
            html = self.static_inject(html)
            _write(self.out / rel, html)
        for rel, data in self.extra_files:
            _write(self.out / rel, data)
        for rel, data in extra.items():
            _write(self.out / rel, data)
        print(f"static export: {len(self.pages)} pages, {len(self.extra_files)} data files, "
              f"{len(self.copied)} assets/files copied, {len(self.omitted)} links left inert; "
              f"base={self.base!r} out={self.out} ({_time.time() - t0:.0f}s)", flush=True)


def main():
    ap = argparse.ArgumentParser(description="Export the dev-board docs side as a static site")
    ap.add_argument("--out", default=str(HERE / "public"),
                    help="output directory (default: code/dev-board/public)")
    ap.add_argument("--base", default="/",
                    help="public URL path prefix ('/' root, '/<project>/' for GitLab project Pages)")
    ap.add_argument("--config", default=None, help="config.json (default: next to this script)")
    ap.add_argument("--root", default=None, help="pilOt root (default: auto-detected)")
    args = ap.parse_args()
    cfg_path = Path(args.config) if args.config else HERE / "config.json"
    cfg = json.loads(cfg_path.read_text(encoding="utf-8"))
    root = Path(args.root).resolve() if args.root else S.find_root(cfg_path.resolve().parent)
    base = "/" + args.base.strip("/") + "/" if args.base.strip("/") else "/"
    # no live history/welcome-back in the mirror
    S.load_history = lambda: []
    td = tempfile.mkdtemp(prefix="pilOt_export_")
    index = S.Index(cfg, root, state_path=Path(td) / "run_state.json")
    Exporter(index, Path(args.out).resolve(), base).run()


if __name__ == "__main__":
    main()
