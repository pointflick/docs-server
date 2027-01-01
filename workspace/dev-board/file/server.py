#!/usr/bin/env python3
"""pilOt documentation server (stdlib only, no dependencies).

Sweeps the source folders listed in config.json, compiles them into
sections (source label + directory tree), and serves rendered pages,
full-text search, and a machine-readable index. Re-sweeps automatically
when any swept file's mtime/size changes; POST /api/rescan forces it.

Usage: python server.py [--host 127.0.0.1] [--port 8765]
                        [--config config.json] [--root <pilOt root>]
"""
import argparse
import hashlib
import html
import json
import mimetypes
import os
import re
import subprocess
import sys
import threading
import time
import urllib.parse
import urllib.request
import webbrowser
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import diagrams  # noqa: E402
import mdmini  # noqa: E402
from manager import AlreadyRunning, NotFound, ProjectError, ProjectManager  # noqa: E402

ASSET_EXTS = {".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".pdf", ".avif", ".bmp"}
MODEL_EXTS = {".step", ".stp", ".stl", ".fcstd", ".glb", ".gltf"}
FILE_CATEGORIES = [
    ("KiCad board", {".kicad_pcb"}),
    ("KiCad schematic", {".kicad_sch"}),
    ("KiCad project", {".kicad_pro", ".kicad_sym", ".kicad_mod", ".kicad_prl"}),
    ("Gerber", {".gbl", ".gtl", ".gbs", ".gts", ".gbp", ".gtp", ".gbo", ".gto",
                ".gm1", ".g1", ".g2", ".gbr", ".gbrjob", ".gko", ".gts"}),
    ("Drill", {".drl"}),
    ("BOM / data", {".csv", ".xls", ".xlsx", ".tsv"}),
    ("Model", {".glb", ".gltf", ".stl", ".step", ".stp", ".fcstd"}),
    ("Image", {".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".avif", ".bmp"}),
    ("Document", {".md", ".markdown", ".pdf", ".txt", ".doc", ".docx"}),
    ("Metadata", {".yaml", ".yml"}),
    ("Archive", {".zip", ".7z", ".tar", ".gz"}),
    ("Code", {".py", ".go", ".js", ".html", ".css", ".c", ".cpp", ".h", ".hpp", ".ps1", ".cmd"}),
    ("Video", {".mp4", ".mov", ".webm"}),
]


def _yaml_scalar(s):
    s = s.strip()
    if s.startswith("[") and s.endswith("]"):
        inner = s[1:-1].strip()
        return [_yaml_scalar(x) for x in inner.split(",")] if inner else []
    if s.startswith("{") and s.endswith("}"):
        inner = s[1:-1].strip()
        out = {}
        if inner:
            for part in inner.split(","):
                if ":" in part:
                    k, v = part.split(":", 1)
                    out[_yaml_scalar(k)] = _yaml_scalar(v)
        return out
    if len(s) >= 2 and s[0] == '"' and s[-1] == '"':
        try:
            return json.loads(s)
        except Exception:
            return s[1:-1]
    if len(s) >= 2 and s[0] == "'" and s[-1] == "'":
        return s[1:-1].replace("''", "'")
    low = s.lower()
    if low in ("true", "yes"):
        return True
    if low in ("false", "no"):
        return False
    if low in ("null", "~", ""):
        return None
    try:
        return int(s)
    except ValueError:
        pass
    try:
        return float(s)
    except ValueError:
        return s


def _yaml_split_key(content):
    """(key, rest) for 'key: rest' / 'key:' lines, respecting quotes/brackets."""
    depth, quote = 0, None
    for i, ch in enumerate(content):
        if quote:
            if ch == quote:
                quote = None
        elif ch in "\"'":
            quote = ch
        elif ch in "[{":
            depth += 1
        elif ch in "]}":
            depth -= 1
        elif ch == ":" and depth == 0 and (i + 1 == len(content) or content[i + 1] == " "):
            return content[:i].strip(), content[i + 1:].strip()
    return None, content


def parse_yaml_subset(text):
    """Minimal YAML subset parser for ORGANIZATION.yaml metadata caches:
    nested maps, lists (incl. list-of-maps), flow lists/maps, scalars,
    comments. Raises ValueError on anything outside the subset."""
    lines = []
    for raw in text.splitlines():
        stripped = raw.strip()
        if not stripped or stripped.startswith("#") or stripped in ("---", "..."):
            continue
        # trailing comment outside quotes/brackets (conservative: ' #')
        if " #" in raw and '"' not in raw and "'" not in raw:
            raw = raw[:raw.index(" #")]
            stripped = raw.strip()
            if not stripped:
                continue
        indent = len(raw) - len(raw.lstrip(" "))
        lines.append((indent, raw.strip()))

    def parse_block(i, indent):
        if i >= len(lines):
            return None, i
        if lines[i][1].startswith("- ") or lines[i][1] == "-":
            arr = []
            while i < len(lines) and lines[i][0] == indent and \
                    (lines[i][1].startswith("- ") or lines[i][1] == "-"):
                content = lines[i][1][1:].strip()
                if not content:
                    item, i = parse_block(i + 1, lines[i + 1][0] if i + 1 < len(lines) else indent + 2)
                    arr.append(item)
                    continue
                key, rest = _yaml_split_key(content)
                if key is not None and not content.startswith(("[", "{", '"', "'")):
                    # list-of-maps: first key inline, rest indented deeper
                    sub = [(indent + 2, content)]
                    j = i + 1
                    while j < len(lines) and lines[j][0] > indent:
                        sub.append(lines[j])
                        j += 1
                    saved = lines
                    try:
                        # parse the synthetic sub-block by temporarily swapping lines
                        pass
                    finally:
                        pass
                    item = _parse_map_lines(sub)
                    arr.append(item)
                    i = j
                else:
                    arr.append(_yaml_scalar(content))
                    i += 1
            return arr, i
        return _parse_map_at(i, indent)

    def _parse_map_lines(sub):
        # sub: list of (indent, content) forming one map block
        out = {}
        k = 0
        base = sub[0][0]
        while k < len(sub):
            key, rest = _yaml_split_key(sub[k][1])
            if key is None:
                raise ValueError(f"bad yaml line: {sub[k][1]!r}")
            key = str(_yaml_scalar(key))
            if rest:
                out[key] = _yaml_scalar(rest)
                k += 1
            elif k + 1 < len(sub) and sub[k + 1][0] > base:
                # nested block (list of scalars or deeper map)
                nind = sub[k + 1][0]
                if sub[k + 1][1].startswith("- "):
                    arr = []
                    k += 1
                    while k < len(sub) and sub[k][0] == nind and sub[k][1].startswith("- "):
                        c = sub[k][1][2:].strip()
                        kk, rr = _yaml_split_key(c)
                        if kk is not None and not c.startswith(("[", "{", '"', "'")):
                            raise ValueError(f"nested list-of-maps unsupported here: {c!r}")
                        arr.append(_yaml_scalar(c))
                        k += 1
                    out[key] = arr
                else:
                    depth = nind
                    chunk = []
                    k += 1
                    while k < len(sub) and sub[k][0] >= depth:
                        chunk.append(sub[k])
                        k += 1
                    out[key] = _parse_map_lines(chunk)
            else:
                out[key] = None
                k += 1
        return out

    def _parse_map_at(i, indent):
        out = {}
        while i < len(lines) and lines[i][0] == indent and not lines[i][1].startswith("- "):
            key, rest = _yaml_split_key(lines[i][1])
            if key is None:
                raise ValueError(f"bad yaml line: {lines[i][1]!r}")
            key = str(_yaml_scalar(key))
            if rest:
                out[key] = _yaml_scalar(rest)
                i += 1
            elif i + 1 < len(lines) and lines[i + 1][0] > indent:
                val, i = parse_block(i + 1, lines[i + 1][0])
                out[key] = val
            else:
                out[key] = None
                i += 1
        return out, i

    if not lines:
        return {}
    val, _ = parse_block(0, lines[0][0])
    return val if isinstance(val, dict) else {"_value": val}


def _file_category(path):
    suf = path.suffix.lower()
    for label, exts in FILE_CATEGORIES:
        if suf in exts:
            return label
    return "Other"
GALLERY_EXTS = {".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".avif", ".bmp"}
CTYPES = {".avif": "image/avif", ".step": "model/step", ".stp": "model/step",
          ".stl": "model/stl", ".glb": "model/gltf-binary",
          ".gltf": "model/gltf+json", ".fcstd": "application/octet-stream",
          ".zip": "application/zip", ".csv": "text/csv; charset=utf-8"}
LOCK = threading.Lock()


def slug(*parts):
    return re.sub(r"[^a-z0-9]+", "-", "-".join(parts).lower()).strip("-")


class Index:
    def __init__(self, config, root, state_path=None):
        self.config = config
        self.root = Path(root)
        self.docs = {}          # id -> entry
        self.by_path = {}       # resolved abs path -> id
        self.diagrams = {}      # id -> entry (fenced blocks + .drawio files)
        self.gallery_list = []
        self.structure_data = []
        self.by_diagram_path = {}
        self.snapshot = None    # frozenset of (path, mtime_ns, size)
        self.sources = []       # resolved source roots, for asset guarding
        self.rescan()
        self.manager = ProjectManager(config.get("projects", []), root,
                                      config.get("project_manifest_globs", []),
                                      config.get("ports", {}),
                                      state_path=state_path)

    # -- sweeping ---------------------------------------------------------
    def _source_files(self, src):
        base = Path(src["path"])
        base = base if base.is_absolute() else (self.root / base)
        if not base.exists():
            print(f"WARN source missing: {base}", file=sys.stderr)
            return base, []
        exts = set(self.config.get("extensions", [".md"]))
        exclude = set(self.config.get("exclude_dirs", []))
        includes = src.get("include")
        files = []
        if includes:
            for pat in includes:
                for p in sorted(base.glob(pat)):
                    if p.is_file() and p.suffix.lower() in exts:
                        files.append(p)
        else:
            for dirpath, dirnames, filenames in os.walk(base):
                dirnames[:] = [d for d in dirnames if d not in exclude]
                for fn in sorted(filenames):
                    if Path(fn).suffix.lower() in exts:
                        files.append(Path(dirpath) / fn)
        seen, uniq = set(), []
        for p in files:
            if p not in seen:
                seen.add(p)
                uniq.append(p)
        return base, uniq

    def _diagram_files(self, src):
        base = Path(src["path"])
        base = base if base.is_absolute() else (self.root / base)
        exts = {e.lower() for e in self.config.get("diagram_extensions", [".drawio"])}
        exclude = set(self.config.get("exclude_dirs", []))
        if not base.exists():
            return []
        out = []
        for dirpath, dirnames, filenames in os.walk(base):
            dirnames[:] = [d for d in dirnames if d not in exclude]
            for fn in sorted(filenames):
                if Path(fn).suffix.lower() in exts:
                    out.append(Path(dirpath) / fn)
        return out

    def _stat_snapshot(self):
        items = []
        exclude = set(self.config.get("exclude_dirs", [])) | {
            ".git", "node_modules", "__pycache__", "backup", ".history", "logs"}
        for src in self.config.get("sources", []):
            _, files = self._source_files(src)
            files = files + self._diagram_files(src)
            base = Path(src["path"])
            base = base if base.is_absolute() else (self.root / base)
            if base.exists():
                for dirpath, dirnames, filenames in os.walk(base):
                    dirnames[:] = [d for d in dirnames if d not in exclude]
                    for fn in filenames:
                        if Path(fn).suffix.lower() in GALLERY_EXTS:
                            files.append(Path(dirpath) / fn)
            for p in files:
                try:
                    st = p.stat()
                    items.append((str(p.resolve()), st.st_mtime_ns, st.st_size))
                except OSError:
                    pass
        for pattern in self.config.get("project_manifest_globs", []):
            for p in self.root.glob(pattern):
                if any(seg in exclude or seg == "templates"
                       for seg in p.relative_to(self.root).parts):
                    continue
                try:
                    st = p.stat()
                    items.append((str(p.resolve()), st.st_mtime_ns, st.st_size))
                except OSError:
                    pass
        return frozenset(items)

    _FENCE_RE = re.compile(r"```(mermaid|drawio|dot|graphviz|diagram)\s*\n(.*?)```",
                           re.S | re.I)

    def _collect_diagrams(self, docs, sources):
        """Index fenced diagrams inside docs + standalone .drawio files."""
        found, by_path = {}, {}
        for d in docs.values():
            # strip 4-backtick example blocks so code samples aren't indexed
            scan = re.sub(r"^`{4,}.*?^`{4,}\s*$", "", d["_text"], flags=re.M | re.S)
            for i, m in enumerate(self._FENCE_RE.finditer(scan)):
                hint = m.group(1).lower()
                did = slug(d["id"], f"diagram-{i + 1}")
                _, meta = diagrams.render_diagram(m.group(2), hint, d["title"])
                found[did] = {
                    "id": did, "type": meta["type"], "hint": hint,
                    "title": f"{d['title']} — diagram {i + 1}",
                    "source_id": d["source_id"], "source_label": d["source_label"],
                    "relpath": d["relpath"], "doc_id": d["id"],
                    "nodes": meta["nodes"], "edges": meta["edges"],
                    "warnings": meta["warnings"],
                    "_source": m.group(2), "_path": d["_path"],
                }
        for src in sources:
            raw_src = next(s for s in self.config["sources"] if s["id"] == src["id"])
            for p in self._diagram_files(raw_src):
                try:
                    text = p.read_text(encoding="utf-8", errors="replace")
                except OSError:
                    continue
                rel = p.relative_to(src["root"]).as_posix() \
                    if p.is_relative_to(src["root"]) else p.name
                did = slug(src["id"], rel[:-len(p.suffix)])
                _, meta = diagrams.render_diagram(text, "drawio", p.stem)
                found[did] = {
                    "id": did, "type": p.suffix.lower().lstrip("."),
                    "hint": "drawio", "title": p.stem,
                    "source_id": src["id"], "source_label": src["label"],
                    "relpath": rel, "doc_id": None,
                    "nodes": meta["nodes"], "edges": meta["edges"],
                    "warnings": meta["warnings"],
                    "_source": text, "_path": str(p.resolve()),
                }
                by_path[str(p.resolve())] = did
        return found, by_path

    def rescan(self):
        docs, by_path, sources = {}, {}, []
        for src in self.config.get("sources", []):
            base, files = self._source_files(src)
            sources.append({
                "id": src["id"], "label": src.get("label", src["id"]),
                "root": base.resolve() if base.exists() else base,
                "note": src.get("note", "")})
            for p in files:
                try:
                    text = p.read_text(encoding="utf-8", errors="replace")
                except OSError as e:
                    print(f"WARN unreadable {p}: {e}", file=sys.stderr)
                    continue
                rel = p.relative_to(base).as_posix() if p.is_relative_to(base) \
                    else p.name
                doc_id = slug(src["id"], rel[:-len(p.suffix)] if p.suffix else rel)
                _, headings = mdmini.render(text)
                title = next((h["text"] for h in headings if h["level"] == 1),
                             p.stem)
                st = p.stat()
                docs[doc_id] = {
                    "id": doc_id, "source_id": src["id"],
                    "source_label": src.get("label", src["id"]),
                    "relpath": rel,
                    "section": src.get("label", src["id"]) + (
                        " / " + str(Path(rel).parent.as_posix())
                        if str(Path(rel).parent) != "." else ""),
                    "title": title, "headings": headings,
                    "words": len(text.split()), "bytes": st.st_size,
                    "mtime": datetime.fromtimestamp(
                        st.st_mtime).astimezone().isoformat(timespec="seconds"),
                    "sha256": hashlib.sha256(text.encode()).hexdigest()[:12],
                    "_path": str(p.resolve()), "_text": text,
                }
                by_path[str(p.resolve())] = doc_id
        diag_found, diag_by_path = self._collect_diagrams(docs, sources)
        gal_sources = list(sources)
        for gs in self.config.get("gallery_sources", []):
            gp = Path(gs["path"])
            gp = gp if gp.is_absolute() else (self.root / gp)
            gal_sources.append({"id": gs["id"], "label": gs.get("label", gs["id"]),
                                "root": gp.resolve() if gp.exists() else gp})
        self._gallery_sources = gal_sources
        gallery = self._scan_gallery(gal_sources)
        structure = self._scan_structure()
        with LOCK:
            self.docs, self.by_path, self.sources = docs, by_path, sources
            self.diagrams, self.by_diagram_path = diag_found, diag_by_path
            self.gallery_list, self.structure_data = gallery, structure
            self.snapshot = self._stat_snapshot()
        mgr = getattr(self, "manager", None)
        if mgr is not None:
            mgr.reload_manifests()
        self._ws_cache = None
        self._orgs_cache = {}
        self._files_cache = {}
        return len(docs)

    def _scan_gallery(self, sources):
        exclude = set(self.config.get("exclude_dirs", [])) | {
            ".git", "node_modules", "__pycache__", "backup", ".history", "logs"}
        out = []
        for s in sources:
            root = s["root"]
            if not root.exists():
                continue
            for dirpath, dirnames, filenames in os.walk(root):
                dirnames[:] = [d for d in dirnames if d not in exclude]
                for fn in sorted(filenames):
                    if Path(fn).suffix.lower() in GALLERY_EXTS:
                        full = Path(dirpath) / fn
                        rel = full.relative_to(root).as_posix()
                        parent = str(Path(rel).parent.as_posix())
                        try:
                            st = full.stat()
                        except OSError:
                            continue
                        out.append({
                            "source_id": s["id"], "source_label": s["label"],
                            "relpath": rel,
                            "group": s["label"] + (" / " + parent if parent != "." else ""),
                            "url": f"/asset/{s['id']}/{urllib.parse.quote(rel)}",
                            "bytes": st.st_size,
                            "mtime": datetime.fromtimestamp(
                                st.st_mtime).astimezone().isoformat(timespec="seconds"),
                        })
        return sorted(out, key=lambda g: (g["group"], g["relpath"]))

    def _scan_structure(self):
        """Top-level layout map: per root child, subdirs + file-category counts."""
        exclude = set(self.config.get("exclude_dirs", [])) | {
            ".git", "node_modules", "__pycache__", "logs"}
        out = []
        if not self.root.exists():
            return out
        for child in sorted(p for p in self.root.iterdir() if p.is_dir()):
            if child.name in exclude:
                continue
            counts = {"files": 0, "docs_md": 0, "images": 0, "manifests": 0,
                      "fcstd": 0, "kicad": 0, "scripts_py": 0}
            subdirs = []
            for dirpath, dirnames, filenames in os.walk(child):
                dirnames[:] = [d for d in dirnames if d not in exclude]
                rel_dir = Path(dirpath).relative_to(child)
                if len(rel_dir.parts) == 1 and rel_dir.parts[0] != ".":
                    pass
                for fn in filenames:
                    counts["files"] += 1
                    suf = Path(fn).suffix.lower()
                    if suf == ".md":
                        counts["docs_md"] += 1
                    elif suf in GALLERY_EXTS:
                        counts["images"] += 1
                    elif fn == "pilOt.project.json":
                        counts["manifests"] += 1
                    elif suf == ".fcstd":
                        counts["fcstd"] += 1
                    elif suf in (".kicad_pcb", ".kicad_sch", ".kicad_pro"):
                        counts["kicad"] += 1
                    elif suf == ".py":
                        counts["scripts_py"] += 1
            try:
                subdirs = sorted(d.name for d in child.iterdir() if d.is_dir()
                                 and d.name not in exclude)
            except OSError:
                subdirs = []
            out.append({"name": child.name, "subdirs": subdirs, **counts})
        return out

    def all_gallery(self):
        with LOCK:
            return list(getattr(self, "gallery_list", []))

    def maybe_rescan(self):
        if self._stat_snapshot() != self.snapshot:
            n = self.rescan()
            print(f"rescan: {n} docs")

    def maybe_rescan_async(self):
        """Kick the mtime/size snapshot check on a background thread (at most
        once every 2 s, one at a time). The walk over the swept tree takes
        ~1.5 s here, so doing it inline in every GET starved the HTTP
        handlers and queued the UI's polling requests in front of the
        runner's Play/Stop POSTs."""
        now = time.time()
        if now - getattr(self, "_check_kicked", 0.0) < 2.0:
            return
        if getattr(self, "_check_running", False):
            return
        self._check_kicked = now
        self._check_running = True

        def work():
            try:
                self.maybe_rescan()
            except Exception as e:  # never let a check kill the thread noisily
                print("rescan check failed:", e, file=sys.stderr)
            finally:
                self._check_running = False

        threading.Thread(target=work, name="rescan-check", daemon=True).start()

    # -- lookup / search --------------------------------------------------
    def get(self, doc_id):
        with LOCK:
            return self.docs.get(doc_id)

    def all_docs(self):
        with LOCK:
            return sorted(self.docs.values(),
                          key=lambda d: (d["source_label"], d["relpath"]))

    def search(self, q):
        q = q.lower().strip()
        if not q:
            return []
        hits = []
        for d in self.all_docs():
            score = 0
            if q in d["title"].lower():
                score += 3
            if any(q in h["text"].lower() for h in d["headings"]):
                score += 2
            if q in d["_text"].lower():
                score += 1
            if score:
                hits.append((score, d))
        return [d for _, d in sorted(hits, key=lambda t: -t[0])]

    def resolve_section(self, target, doc=None):
        """{% link <doc-id|stem|relpath> [#anchor] %} → (href, title) | None.
        Title is the target doc's H1, or '<doc> § <heading>' for an anchor."""
        name, _, anchor = str(target).partition("#")
        name = name.strip()
        if not name:
            return None
        d = self.get(name)
        if d is None and doc is not None and ("/" in name or name.endswith(".md")):
            doc_dir = Path(doc["_path"]).parent
            tid = self.by_path.get(str((doc_dir / name).resolve()))
            d = self.get(tid) if tid else None
        if d is None:
            stem = name[:-3] if name.endswith(".md") else name
            leaf = stem.rsplit("/", 1)[-1]
            # also try without a leading <source>- segment
            # (e.g. control-plane-00-overview -> 00-overview)
            variants = [leaf] + ([leaf.split("-", 1)[1]] if "-" in leaf else [])
            for cand in self.all_docs():
                if any(cand["id"].endswith("-" + v) or Path(cand["relpath"]).stem == v
                       for v in variants):
                    d = cand
                    break
        if d is None:
            return None
        label = d["title"]
        href = f"/doc/{d['id']}"
        if anchor:
            hit = next((h for h in d.get("headings", []) if h["anchor"] == anchor), None)
            if hit:
                label = f"{d['title']} § {hit['text']}"
                href += f"#{anchor}"
        return href, label

    def resolve(self, kind, target, doc):
        """mdmini resolver: .md links -> /doc/<id>; images -> /asset/..."""
        if re.match(r"^[a-z][a-z0-9+.-]*://", target) or target.startswith(("#", "mailto:")):
            return None
        u = urllib.parse.urlparse(target)
        path_part = urllib.parse.unquote(u.path)
        if not path_part:
            return None
        doc_dir = Path(doc["_path"]).parent
        target_path = (doc_dir / path_part).resolve()
        if kind == "link" and u.path.lower().endswith((".md", ".markdown")):
            tid = self.by_path.get(str(target_path))
            if tid:
                frag = f"#{u.fragment}" if u.fragment else ""
                return f"/doc/{tid}{frag}"
            return None
        if target_path.suffix.lower() == ".drawio":
            did = self.by_diagram_path.get(str(target_path))
            return f"/diagram/{did}" if did else None
        asset_sources = getattr(self, "_gallery_sources", None) or self.sources
        if target_path.suffix.lower() in MODEL_EXTS and kind == "link":
            for s in asset_sources:
                if target_path.is_relative_to(s["root"]):
                    rel = target_path.relative_to(s["root"]).as_posix()
                    return f"/asset/{s['id']}/{urllib.parse.quote(rel)}"
        if kind == "image" and target_path.suffix.lower() in ASSET_EXTS:
            for s in asset_sources:
                if target_path.is_relative_to(s["root"]):
                    rel = target_path.relative_to(s["root"]).as_posix()
                    return f"/asset/{s['id']}/{urllib.parse.quote(rel)}"
        return None

    def public(self, d):
        return {k: v for k, v in d.items() if not k.startswith("_")}

    def all_diagrams(self):
        with LOCK:
            return sorted(self.diagrams.values(),
                          key=lambda d: (d["source_label"], d["relpath"], d["id"]))

    def get_diagram(self, did):
        with LOCK:
            return self.diagrams.get(did)

    # -- workspaces (generic discovery) ------------------------------------
    # A workspace is one tab: a manifest project, a swept doc source, or a
    # gallery source — whichever exist for a folder. Discovery is by path
    # overlap only (no per-project bespoke paths): sources/gallery whose
    # root lies inside a project dir (or vice versa) belong to that
    # project's workspace; leftovers become their own workspaces. Folders
    # outside code/ that hold several sibling workspaces (e.g. pcba/)
    # appear as one collection tab with the workspaces as sub-tabs.

    def _workspaces_raw(self):
        cached = getattr(self, "_ws_cache", None)
        if cached is not None:
            return cached
        mgr = getattr(self, "manager", None)
        projects = list(mgr.projects.values()) if mgr else []
        proj_root = {}
        for p in projects:
            try:
                proj_root[p["id"]] = mgr._dir(p).resolve()
            except Exception:
                continue

        def overlap(a, b):
            n = 0
            for x, y in zip(a.parts, b.parts):
                if x != y:
                    break
                n += 1
            return n

        def best_project(root):
            best, score = None, -1
            for pid, proot in proj_root.items():
                if root == proot or root.is_relative_to(proot) \
                        or proot.is_relative_to(root):
                    s = overlap(root, proot)
                    if s > score:
                        best, score = pid, s
            return best

        def rel_of(path):
            try:
                return path.relative_to(self.root).as_posix()
            except ValueError:
                return path.name

        def collection_of(root_rel):
            parts = root_rel.split("/")
            if len(parts) >= 2 and parts[0] != "code":
                return parts[0]
            return None

        by_pid = {p["id"]: {"project": p, "source_ids": [], "gallery_ids": []}
                  for p in projects if p["id"] in proj_root}
        extra_ws = {}
        for s in self.sources:
            pid = best_project(s["root"])
            if pid and pid in by_pid:
                by_pid[pid]["source_ids"].append(s["id"])
            else:
                extra_ws[s["id"]] = {"label": s["label"], "root": s["root"],
                                     "kind": "docs", "source_ids": [s["id"]],
                                     "gallery_ids": [s["id"]], "note": s.get("note", "")}
        # Explicit config binding wins over path overlap: a source may
        # declare "project": "<id>" to join that project's workspace
        # (e.g. code/docs notes belong to the dev-board DOC-SERVER tab).
        for raw_src in self.config.get("sources", []):
            pid = raw_src.get("project")
            sid = raw_src.get("id")
            if pid in by_pid and sid:
                for info in by_pid.values():
                    if sid in info["source_ids"]:
                        info["source_ids"].remove(sid)
                extra_ws.pop(sid, None)
                if sid not in by_pid[pid]["source_ids"]:
                    by_pid[pid]["source_ids"].append(sid)
        src_ids = {s["id"] for s in self.sources}
        for gs in getattr(self, "_gallery_sources", []):
            if gs["id"] in src_ids:
                continue
            pid = best_project(gs["root"])
            if pid and pid in by_pid:
                by_pid[pid]["gallery_ids"].append(gs["id"])
            elif gs["id"] not in extra_ws:
                extra_ws[gs["id"]] = {"label": gs["label"], "root": gs["root"],
                                      "kind": "gallery", "source_ids": [],
                                      "gallery_ids": [gs["id"]], "note": ""}
        out = []
        for pid, info in by_pid.items():
            p = info["project"]
            root = proj_root[pid]
            out.append({
                "id": pid, "label": p.get("label", pid),
                "short": (p.get("label", pid) or pid).split(" — ")[0],
                "kind": p.get("kind", "server"), "root": root,
                "root_rel": rel_of(root), "project_id": pid,
                "source_ids": info["source_ids"],
                "gallery_ids": info["gallery_ids"] + info["source_ids"],
                "collection": collection_of(rel_of(root)),
                "description": p.get("description", ""), "note": ""})
        for wid, info in extra_ws.items():
            root = info["root"]
            out.append({
                "id": wid, "label": info["label"],
                "short": info["label"].split(" — ")[0],
                "kind": info["kind"], "root": root,
                "root_rel": rel_of(root), "project_id": None,
                "source_ids": info["source_ids"], "gallery_ids": info["gallery_ids"],
                "collection": collection_of(rel_of(root)),
                "description": "", "note": info.get("note", "")})
        out.sort(key=lambda w: w["root_rel"])
        self._ws_cache = out
        return out

    def workspaces(self):
        return self._workspaces_raw()

    def get_workspace(self, wsid):
        for w in self._workspaces_raw():
            if w["id"] == wsid:
                return w
        return None

    def ws_collections(self):
        cols = {}
        for w in self._workspaces_raw():
            if w["collection"]:
                cols.setdefault(w["collection"], []).append(w)
        return cols

    def workspace_of_doc(self, d):
        for w in self._workspaces_raw():
            if d["source_id"] in w["source_ids"] \
                    or Path(d["_path"]).is_relative_to(w["root"]):
                return w
        return None

    def workspace_docs(self, ws):
        docs = {}
        for d in self.all_docs():
            if d["source_id"] in ws["source_ids"] \
                    or Path(d["_path"]).is_relative_to(ws["root"]):
                docs[d["id"]] = d
        if ws["project_id"]:
            raw = self.manager.projects.get(ws["project_id"], {})
            for did in raw.get("docs", []):
                d = self.get(did)
                if d:
                    docs[d["id"]] = d
        return sorted(docs.values(), key=lambda d: d["relpath"])

    def workspace_gallery(self, ws):
        """Gallery = swept gallery items assigned to this workspace PLUS every
        image anywhere under the workspace root (all subfolders), deduped."""
        roots = {s["id"]: s["root"] for s in getattr(self, "_gallery_sources", [])}
        out, seen_abs = [], set()
        for g in self.all_gallery():
            if g["source_id"] in ws["gallery_ids"]:
                out.append(g)
                if g["source_id"] in roots:
                    seen_abs.add(str((roots[g["source_id"]] / g["relpath"]).resolve()))
            elif g["source_id"] in roots and \
                    (roots[g["source_id"]] / g["relpath"]).is_relative_to(ws["root"]):
                out.append(g)
                seen_abs.add(str((roots[g["source_id"]] / g["relpath"]).resolve()))
        for f in self.workspace_files(ws):
            if f["category"] != "Image" or f["backup"]:
                continue
            ap = str((ws["root"] / f["rel"]).resolve())
            if ap in seen_abs:
                continue
            parent = f["rel"].rsplit("/", 1)[0] if "/" in f["rel"] else "."
            out.append({
                "source_id": ws["id"], "source_label": ws["label"],
                "relpath": f["rel"],
                "group": ws["label"] + (" / " + parent if parent != "." else ""),
                "url": _ws_file_url(ws, f["rel"]),
                "bytes": f["bytes"], "mtime": f["mtime"]})
        return sorted(out, key=lambda g: (g["group"], g["relpath"]))

    def workspace_files(self, ws):
        """Live recursive file scan of the workspace root: generic grouping
        by first folder (date-prefixed groups newest-first), backup files
        flagged, KiCad master files (root *.kicad_pcb/.kicad_sch/.kicad_pro
        plus same-stem .glb) flagged."""
        root = ws["root"]
        cache = getattr(self, "_files_cache", None)
        if cache is None:
            cache = self._files_cache = {}
        hit = cache.get(str(root))
        if hit and time.time() - hit[0] < 5:
            return hit[1]
        skip = set(self.config.get("exclude_dirs", [])) | {
            ".git", "__pycache__", "node_modules", "logs", ".history", "build", "dist"}
        files = []
        if not root.exists():
            return files
        master_stems = {p.stem for p in root.iterdir()
                        if p.is_file() and p.suffix.lower() in
                        (".kicad_pcb", ".kicad_sch", ".kicad_pro")}
        org_files = []
        for dirpath, dirnames, filenames in os.walk(root):
            dirnames[:] = [d for d in dirnames if d not in skip]
            for fn in sorted(filenames):
                full = Path(dirpath) / fn
                try:
                    st = full.stat()
                except OSError:
                    continue
                rel = full.relative_to(root).as_posix()
                parts = rel.split("/")
                backup = any(seg in ("backup", "backups") or ".bak" in seg
                             for seg in parts)
                suf = full.suffix.lower()
                master = (len(parts) == 1 and not backup and
                          (suf in (".kicad_pcb", ".kicad_sch", ".kicad_pro")
                           or (suf == ".glb" and full.stem in master_stems)))
                files.append({
                    "rel": rel, "name": fn, "ext": suf,
                    "group": parts[0] if len(parts) > 1 else ".",
                    "category": _file_category(full),
                    "bytes": st.st_size,
                    "mtime": datetime.fromtimestamp(
                        st.st_mtime).astimezone().isoformat(timespec="seconds"),
                    "backup": backup, "master": master,
                })
                if fn in ("ORGANIZATION.yaml", "ORGANIZATION.yml"):
                    org_files.append(full)
        # metadata cache: ORGANIZATION.yaml per folder (invalid => warning, ignored)
        orgs, errors = {}, []
        for of in org_files:
            dir_rel = of.parent.relative_to(root).as_posix() \
                if of.parent != root else "."
            try:
                orgs[dir_rel] = parse_yaml_subset(
                    of.read_text(encoding="utf-8", errors="replace"))
            except Exception as e:
                errors.append(f"{dir_rel}: {e}")
                print(f"WARN bad ORGANIZATION.yaml in {of.parent}: {e}",
                      file=sys.stderr)
        # prune: true in a folder's ORGANIZATION.yaml ends org iteration
        # there — nested orgs are dropped (files listing is unaffected);
        # nearest-ancestor lookup then resolves to the pruned folder's org.
        pruned = [d for d, o in orgs.items()
                  if isinstance(o, dict) and o.get("prune") is True]
        if pruned:
            orgs = {d: o for d, o in orgs.items()
                    if not any(d != p and (p == "." or d.startswith(p + "/"))
                               for p in pruned)}
        if not hasattr(self, "_orgs_cache"):
            self._orgs_cache = {}
        self._orgs_cache[str(root)] = {"orgs": orgs, "errors": errors}
        self._files_cache[str(root)] = (time.time(), files)
        return files

    def workspace_orgs(self, ws):
        """Parsed ORGANIZATION.yaml cache for a workspace: {dir_rel: org}.
        Built by workspace_files(); computed on demand if needed."""
        cache = getattr(self, "_orgs_cache", {})
        hit = cache.get(str(ws["root"]))
        if hit is not None:
            return hit
        self.workspace_files(ws)
        return self._orgs_cache.get(str(ws["root"]), {"orgs": {}, "errors": []})

    def org_for(self, ws, rel):
        """Nearest-ancestor ORGANIZATION.yaml for a rel path + its dir_rel."""
        orgs = self.workspace_orgs(ws)["orgs"]
        d = rel.rsplit("/", 1)[0] if "/" in rel else "."
        while True:
            if d in orgs:
                return orgs[d], d
            if d == ".":
                return None, "."
            d = d.rsplit("/", 1)[0] if "/" in d else "."

    def refresh_org(self, ws, dir_rel):
        """Re-parse ORGANIZATION.yaml only under ws.root/dir_rel (that folder
        + nested folders); other cached org entries are untouched."""
        root = ws["root"]
        target = root if dir_rel in (".", "") else (root / dir_rel).resolve()
        if not target.is_relative_to(root) or not target.is_dir():
            raise ValueError("folder outside workspace or missing")
        rel_dir = target.relative_to(root).as_posix() \
            if target != root else "."
        cache = self.workspace_orgs(ws)
        orgs, errors = cache["orgs"], cache["errors"]
        prefix = "" if rel_dir == "." else rel_dir + "/"
        for k in [k for k in orgs if k == rel_dir or k.startswith(prefix)]:
            del orgs[k]
        errors[:] = [e for e in errors
                     if not e.startswith(rel_dir + ":") and e != rel_dir]
        skip = set(self.config.get("exclude_dirs", [])) | {
            ".git", "__pycache__", "node_modules", "logs", ".history", "build", "dist"}
        refreshed = []
        for dirpath, dirnames, filenames in os.walk(target):
            dirnames[:] = [d for d in dirnames if d not in skip]
            for fn in ("ORGANIZATION.yaml", "ORGANIZATION.yml"):
                if fn in filenames:
                    of = Path(dirpath) / fn
                    drel = of.parent.relative_to(root).as_posix() \
                        if of.parent != root else "."
                    try:
                        orgs[drel] = parse_yaml_subset(
                            of.read_text(encoding="utf-8", errors="replace"))
                        refreshed.append(drel)
                        if isinstance(orgs[drel], dict) \
                                and orgs[drel].get("prune") is True:
                            dirnames[:] = []  # prune: end org iteration here
                    except Exception as e:
                        errors.append(f"{drel}: {e}")
        return {"dir": rel_dir, "refreshed": refreshed, "errors": list(errors)}

    def resolve_open_options(self, ws, f):
        """Open options for a file: ORGANIZATION.yaml `files:` exact-name
        entry, else extension entry ('*.glb' / '.glb'), else built-in
        defaults by extension/category. Allowlisted options only."""
        allowed = {"view", "glb-viewer", "kicad", "download", "explorer", "open"}
        org, odir = self.org_for(ws, f["rel"])
        if org and isinstance(org.get("files"), dict):
            rel_from_org = f["rel"] if odir == "." else \
                f["rel"][len(odir) + 1:] if f["rel"].startswith(odir + "/") else f["name"]
            for key in (rel_from_org, f["name"], "*" + f["ext"], f["ext"]):
                if key not in org["files"]:
                    continue
                entry = org["files"][key]
                if isinstance(entry, dict):
                    if "open-options" not in entry and "open_options" not in entry:
                        continue   # entry exists only for other metadata: keep looking
                    opts = entry.get("open-options", entry.get("open_options"))
                elif isinstance(entry, list):
                    opts = entry
                else:
                    opts = [] if entry is None else None
                if opts is None:
                    opts = []       # explicit `open-options: []` / null = no options
                return [o for o in opts if o in allowed]
        return _default_open_options(f)


def _default_open_options(f):
    ext = f["ext"]
    if ext == ".glb":
        return ["glb-viewer", "view", "download", "explorer"]
    if ext in (".kicad_pcb", ".kicad_sch", ".kicad_pro", ".kicad_sym"):
        return ["kicad", "download", "explorer"]
    if ext in MODEL_EXTS:
        return ["explorer", "download"]
    if ext in (".md", ".markdown", ".pdf", ".txt", ".csv", ".drawio") \
            or ext in GALLERY_EXTS:
        return ["view", "download"]
    return ["download", "explorer"]


MONTH_ABBR = ("Jan", "Feb", "Mar", "Apr", "May", "Jun",
              "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")


def _mtime_dt(mtime):
    try:
        return datetime.fromisoformat(str(mtime))
    except ValueError:
        return None


def fmt_short_date(mtime):
    """Sidebar meta: '23 Dec' (dd + month); full stamp stays in title=."""
    dt = _mtime_dt(mtime)
    if dt is None:
        return str(mtime)[:10]
    return f"{dt.day:02d} {MONTH_ABBR[dt.month - 1]}"


def fmt_full_timestamp(mtime):
    """'2026-12-23 14:32 GMT+8' from the stored ISO mtime."""
    dt = _mtime_dt(mtime)
    if dt is None:
        return str(mtime)
    local = dt.astimezone() if dt.tzinfo else dt
    off = local.utcoffset()
    hrs = int(off.total_seconds() // 3600) if off else 0
    return local.strftime("%Y-%m-%d %H:%M") + f" GMT{hrs:+d}"


def fmt_relative_age(mtime):
    """Estimated age: 'just now' / '12m ago' / '4h ago' / '3d ago'."""
    dt = _mtime_dt(mtime)
    if dt is None:
        return ""
    secs = (datetime.now().astimezone() - (dt if dt.tzinfo else dt.replace(tzinfo=timezone.utc).astimezone())).total_seconds()
    if secs < 60:
        return "just now"
    if secs < 3600:
        return f"{int(secs // 60)}m ago"
    if secs < 86400:
        return f"{int(secs // 3600)}h ago"
    return f"{int(secs // 86400)}d ago"


# -- HTML shell -------------------------------------------------------------
CSS = """
:root{color-scheme:dark;--bg:#05070d;--panel:#0d1322;--panel2:#111a2e;--ink:#e8edf6;--body:#b9c4d8;--muted:#7d8aa0;--accent:#e879f9;--accent2:#8b5cf6;--pink:#ec4899;--border:#1e2a42;--codebg:#0a0f1e}
/* ByteMonk-inspired theme: near-black blueprint grid, pink->violet gradients,
   neon outlines, dark glass cards. Diagram canvases share the same stage. */
*{box-sizing:border-box}html{scroll-behavior:smooth;scroll-padding-top:74px}
body{margin:0;font:15.5px/1.65 "Inter","Segoe UI",system-ui,sans-serif;background-color:var(--bg);color:var(--body);
  background-image:linear-gradient(rgba(56,89,153,.10) 1px,transparent 1px),linear-gradient(90deg,rgba(56,89,153,.10) 1px,transparent 1px);
  background-size:56px 56px;-webkit-font-smoothing:antialiased}
::selection{background:#701a75;color:#fff}
a{color:#f0abfc;text-decoration:none}a:hover{text-decoration:underline;color:#fbcfe8}
/* rendered-doc hypertext links only (main.doc-page): coloured underline;
   launchpad/overview/workspace pages keep the previous link format */
main.doc-page a{text-decoration:underline;text-decoration-color:rgba(240,171,252,.65);text-underline-offset:3px}
main.doc-page a:hover{text-decoration-thickness:2px}
main.doc-page a.card{text-decoration:none}
code{background:#231338;color:#f0abfc;padding:.12em .4em;border-radius:6px;font-size:.88em;font-family:ui-monospace,Consolas,monospace}
pre{background:var(--codebg);color:#dbeafe;padding:16px 18px;overflow:auto;border-radius:12px;border:1px solid #2a1b52;box-shadow:0 8px 24px rgba(0,0,0,.45);margin:16px 0}
pre code{background:none;color:inherit;padding:0}
header.topbar{position:sticky;top:0;z-index:50;display:flex;gap:18px;align-items:center;padding:10px 22px;background:rgba(5,7,13,.88);backdrop-filter:blur(12px);border-bottom:1px solid var(--border)}
.brand{display:flex;align-items:center;gap:10px;color:#fff;font-weight:800;font-size:17px;letter-spacing:-.02em;white-space:nowrap}
.brand:hover{text-decoration:none}
.brand .docs{background:linear-gradient(90deg,var(--pink),#a855f7);-webkit-background-clip:text;background-clip:text;color:transparent;font-weight:700}
.logo-ring{width:26px;height:26px;border-radius:50%;border:4px solid transparent;background:linear-gradient(#05070d,#05070d) padding-box,linear-gradient(135deg,var(--pink),#8b5cf6) border-box;box-shadow:0 0 12px rgba(236,72,153,.55)}
.searchbox{flex:1;max-width:560px;position:relative}
.searchbox input{width:100%;background:#0b1120;color:var(--ink);border:1px solid var(--border);border-radius:999px;padding:9px 44px 9px 16px;font-size:14px;outline:none;transition:.15s}
.searchbox input:focus{border-color:#a855f7;box-shadow:0 0 0 3px rgba(168,85,247,.25)}
.searchbox kbd{position:absolute;right:12px;top:50%;transform:translateY(-50%);background:#111a2e;border:1px solid var(--border);border-bottom-width:2px;border-radius:6px;padding:0 7px;font-size:11px;color:var(--muted);font-family:inherit}
/* live search dropdown: scrollable, history-ranked */
.search-results{position:absolute;top:calc(100% + 6px);left:0;right:0;max-height:340px;overflow-y:auto;background:var(--panel);border:1px solid var(--border);border-radius:12px;box-shadow:0 16px 40px rgba(0,0,0,.35);padding:6px;z-index:70;text-align:left}
.search-results[hidden]{display:none}
.sr-item{display:grid;grid-template-columns:1fr auto;gap:2px 10px;padding:6px 8px;border-radius:8px;color:var(--body);text-decoration:none}
.sr-item:hover,.sr-item.sel{background:var(--panel2)}
.sr-t{font-weight:700;color:var(--ink);font-size:13px}
.sr-u{grid-column:1;font-size:11px;color:var(--muted);font-family:ui-monospace,Consolas,monospace;word-break:break-all}
.sr-w{grid-column:2;grid-row:1;font-size:11px;color:var(--muted);white-space:nowrap}
.sr-head{font-size:10.5px;text-transform:uppercase;letter-spacing:.07em;color:var(--muted);padding:6px 8px 2px;font-weight:700}
.sr-empty{padding:8px;color:var(--muted);font-size:12.5px}
.sr-item.hist .sr-t::after{content:' · recent';color:#c026d3;font-weight:600;font-size:10.5px}
html.light .search-results{background:#fff;box-shadow:0 16px 40px rgba(15,23,42,.16)}
.badge{background:#160b2e;border:1px solid #4c1d95;border-radius:999px;padding:4px 12px;font-size:12px;font-weight:600}
.badge a{color:#d8b4fe}.badge a:hover{text-decoration:none;color:#fff}
/* Sync GitHub Pages button (topbar + docs-server project page).
   Fixed width so phase/timer labels never shift neighbouring controls;
   running shows a real progress spinner (the upload icon stays still). */
.pages-sync{display:inline-flex;align-items:center;gap:6px;background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border:none;border-radius:999px;padding:5px 12px;font-size:12px;font-weight:700;cursor:pointer;white-space:nowrap;font-family:inherit}
.pages-sync:hover{filter:brightness(1.12)}
.pages-sync:disabled{opacity:.85;cursor:progress}
.pages-sync .ic{width:14px;height:14px}
.pages-sync-ico{display:inline-flex;flex:none}
.pages-sync.is-ok{background:linear-gradient(90deg,#15803d,#16a34a)}
.pages-sync.is-err{background:linear-gradient(90deg,#b91c1c,#dc2626)}
.pages-sync-row{display:flex;align-items:center;gap:10px;flex-wrap:wrap;margin:6px 0 12px}
.pages-sync-page{display:inline-flex;align-items:center;gap:7px;background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border:none;border-radius:10px;padding:8px 14px;font-weight:700;cursor:pointer;font-family:inherit}
.pages-sync-page:hover{filter:brightness(1.12)}
.pages-sync-page:disabled{opacity:.85;cursor:progress}
.pages-sync-page.is-ok{background:linear-gradient(90deg,#15803d,#16a34a)}
.pages-sync-page.is-err{background:linear-gradient(90deg,#b91c1c,#dc2626)}
.pages-sync-txt{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;text-align:left}
.pages-sync,.pages-sync-page{width:190px;max-width:190px;box-sizing:border-box;flex:none}
.pages-sync-spin{display:none;flex:none;width:13px;height:13px;border:2px solid rgba(255,255,255,.35);border-top-color:#fff;border-radius:50%;animation:pagespin .75s linear infinite}
.pages-sync.is-running .pages-sync-ico,.pages-sync-page.is-running .pages-sync-ico{display:none}
.pages-sync.is-running .pages-sync-spin,.pages-sync-page.is-running .pages-sync-spin{display:inline-block}
.pages-sync-note{color:var(--muted);font-size:12px}
@keyframes pagespin{to{transform:rotate(360deg)}}
html.static-mirror [data-pages-sync],html.static-mirror .pages-sync-row{display:none!important}
.layout{display:flex;align-items:flex-start;max-width:1560px;margin:0 auto}
nav{position:sticky;top:57px;width:300px;min-width:300px;height:calc(100vh - 57px);overflow-y:auto;padding:22px 16px 30px;background:rgba(4,6,11,.92);border-right:1px solid var(--border);color:#cbd5e1;font-size:13.5px}
nav::-webkit-scrollbar{width:8px}nav::-webkit-scrollbar-thumb{background:#2b3b55;border-radius:8px}
nav .nav-title{font-size:10.5px;text-transform:uppercase;letter-spacing:.14em;color:var(--muted);margin:0 6px 14px;font-weight:700}
nav .nav-title-row{display:flex;align-items:flex-start;justify-content:space-between;gap:8px}
nav .doc-sort{display:inline-flex;gap:4px;margin:0 6px 0 0}
nav .doc-sort-btn{background:#171033;color:#8ea0ba;border:1px solid #1c2942;border-radius:999px;
  padding:2px 9px;font-size:10.5px;font-weight:700;cursor:pointer;transition:.12s}
nav .doc-sort-btn:hover{color:#fff;border-color:#4c1d95}
nav .doc-sort-btn.active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border-color:transparent}
nav details{margin-bottom:18px}
nav summary{cursor:pointer;color:#f1f5f9;font-weight:700;font-size:12.5px;text-transform:uppercase;letter-spacing:.06em;list-style:none;display:flex;align-items:center;gap:8px;padding:2px 6px}
nav summary::-webkit-details-marker{display:none}
nav summary::after{content:"▾";margin-left:auto;color:#64748b;transition:.15s}
nav details:not([open]) summary::after{transform:rotate(-90deg)}
nav .dot{width:9px;height:9px;border-radius:50%;flex:none;box-shadow:0 0 9px currentColor}
nav .note{color:var(--muted);font-size:11.5px;line-height:1.45;margin:5px 6px 8px 23px}
nav ul{list-style:none;padding:0;margin:6px 0 0 17px;border-left:1px solid #1c2942}
nav li{margin:2px 0}
nav li a{display:flex;justify-content:space-between;gap:8px;align-items:baseline;color:#a9bad2;padding:5px 10px;border-radius:0 8px 8px 0;transition:.12s}
nav li a:hover{background:rgba(168,85,247,.14);color:#fff;text-decoration:none}
nav li a.active{background:linear-gradient(90deg,var(--pink),#8b5cf6);color:#fff;font-weight:700;box-shadow:0 4px 14px rgba(236,72,153,.35)}
nav .meta{color:#5b6b84;font-size:10.5px;white-space:nowrap}
nav li a.active .meta{color:#fbcfe8}
main{flex:1;min-width:0;max-width:920px;margin:0 auto;padding:34px 48px 70px}
main h1{font-size:32px;line-height:1.18;letter-spacing:-.025em;margin:.2em 0 .5em;font-weight:800;color:#fff}
main h2{font-size:21px;letter-spacing:-.015em;margin:1.7em 0 .6em;padding-bottom:6px;border-bottom:1px solid var(--border);font-weight:750;color:#fff}
main h3{font-size:16.5px;margin:1.4em 0 .4em;color:#e9d5ff}
main p,main li{color:var(--body)}
main ul,main ol{padding-left:1.4em}main li{margin:.25em 0}
main li[data-indent="1"]{margin-left:22px}main li[data-indent="2"]{margin-left:44px}main li[data-indent="3"]{margin-left:66px}
main strong{color:#fff}
table{border-collapse:separate;border-spacing:0;margin:16px 0;background:var(--panel);border:1px solid var(--border);border-radius:12px;overflow:hidden;width:100%;font-size:13.5px;box-shadow:0 6px 18px rgba(0,0,0,.30)}
th{background:#0a0f1e;color:#9fb2cf;font-size:11px;text-transform:uppercase;letter-spacing:.07em;text-align:left;padding:10px 14px;border-bottom:1px solid var(--border)}
td{padding:9px 14px;border-bottom:1px solid #141f36;vertical-align:top;color:var(--body)}
tr:last-child td{border-bottom:none}tbody tr:hover{background:#101a30}
blockquote{border-left:4px solid var(--pink);background:#160b26;margin:16px 0;padding:10px 18px;border-radius:0 10px 10px 0;color:#d8c8f5}
/* expandable markdown section component: {% details Title %} ... {% enddetails %} */
details.md-expand{margin:14px 0;border:1px solid #2a1b52;border-radius:10px;background:rgba(13,19,34,.55);overflow:hidden}
details.md-expand>summary{cursor:pointer;list-style:none;padding:10px 14px;font-weight:700;color:#d8b4fe;display:flex;align-items:center;gap:8px;user-select:none}
details.md-expand>summary::-webkit-details-marker{display:none}
details.md-expand .md-expand-ico{display:inline-flex;align-items:center;justify-content:center;flex:none;width:18px;height:18px;color:#e879f9;transition:transform .15s}
details.md-expand .md-expand-ico svg{display:block}
details.md-expand[open]>summary>.md-expand-ico{transform:rotate(90deg)}
details.md-expand>summary:hover{background:rgba(168,85,247,.08)}
details.md-expand>.md-expand-body{padding:2px 16px 14px;border-top:1px solid #1c2942}
details.md-expand>.md-expand-body>:first-child{margin-top:10px}
details.md-expand>.md-expand-body>:last-child{margin-bottom:0}
details.md-expand .md-expand{margin:12px 0}
hr{border:none;border-top:1px solid var(--border);margin:26px 0}
.toc{background:var(--panel);border:1px solid #2a1b52;border-radius:14px;padding:14px 20px;margin:0 0 24px;font-size:13px;box-shadow:0 6px 18px rgba(0,0,0,.30)}
.toc b{font-size:10.5px;text-transform:uppercase;letter-spacing:.12em;color:#c084fc}
.toc ul{list-style:none;margin:8px 0 2px;padding:0}.toc li{margin:3px 0}
.crumb{color:#c4b5fd;font-size:12.5px;margin-bottom:14px;background:#120a28;border:1px solid #3b1d6e;display:flex;justify-content:space-between;gap:16px;padding:5px 14px;border-radius:999px}
.crumb .updated{margin-left:auto;white-space:nowrap;color:#a78bfa}
.hero{background:linear-gradient(92deg,#be185d 0%,#c026d3 38%,#9333ea 72%,#6d28d9 100%);color:#fff;border-radius:18px;padding:34px 36px;margin-bottom:30px;box-shadow:0 16px 40px rgba(219,39,119,.30)}
.hero h1{color:#fff;margin:0 0 8px;text-shadow:0 3px 14px rgba(0,0,0,.35)}
.hero p{color:#fbcfe8;margin:0 0 18px;max-width:640px}
.hero p a{color:#fff;text-decoration:underline}
.chips{display:flex;gap:8px;flex-wrap:wrap}
.chip{background:rgba(0,0,0,.28);border:1px solid rgba(255,255,255,.45);color:#fce7f3;border-radius:999px;padding:5px 14px;font-size:12.5px;font-weight:600}
.chip b{color:#fff}
.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(245px,1fr));gap:13px;margin:12px 0 8px}
.card{display:block;background:linear-gradient(160deg,var(--panel2),var(--panel));border:1px solid var(--border);border-radius:14px;padding:16px 18px;transition:.15s;color:var(--ink)}
.card:hover{text-decoration:none;transform:translateY(-2px);border-color:#c026d3;box-shadow:0 12px 28px rgba(192,38,211,.22)}
.card .eyebrow{font-size:10px;font-weight:700;text-transform:uppercase;letter-spacing:.1em;color:#e879f9}
.card .ctitle{display:block;font-weight:700;margin:4px 0 6px;line-height:1.35;color:#fff}
.card .cmeta{font-size:11.5px;color:var(--muted)}
.ok{color:#4ade80;font-weight:700}.warn-pill{color:#fbbf24;font-weight:700}
img{max-width:100%}
footer{color:var(--muted);font-size:12px;text-align:center;padding:26px 20px 34px;border-top:1px solid var(--border)}
footer code{background:#1c1033}
.diagram{background:#05070f;border:1px solid #3b1d6e;border-radius:16px;margin:20px 0;overflow:hidden;box-shadow:0 14px 36px rgba(0,0,0,.5)}
.diagram:focus{outline:3px solid rgba(217,70,239,.5);outline-offset:2px}
.diagram-toolbar{display:flex;gap:6px;align-items:center;flex-wrap:wrap;background:#0b1120;padding:8px 12px;border-bottom:1px solid var(--border)}
.diagram-toolbar button{background:#171033;color:#e9d5ff;border:1px solid #4c1d95;border-radius:8px;padding:4px 11px;cursor:pointer;font-size:12.5px;font-weight:600;transition:.12s}
.diagram-toolbar button:hover{background:#2a1454;border-color:#a855f7;color:#fff}
.diagram-hint{color:var(--muted);font-size:11.5px;margin-left:auto}
.diagram-viewport{overflow:hidden;cursor:grab;max-height:660px;touch-action:none}
.diagram-viewport.dragging{cursor:grabbing}
.diagram-canvas{transform-origin:0 0;width:max-content}
.diagram-svg{display:block;max-width:none}
.diagram .node{cursor:pointer;filter:drop-shadow(0 4px 10px rgba(168,85,247,.35))}
.diagram .node:hover{filter:brightness(1.3) drop-shadow(0 4px 14px rgba(236,72,153,.55))}
.diagram .node:focus{outline:none;filter:brightness(1.45)}
.diagram .edge.step-active>path:first-child{stroke:#f472b6;stroke-width:2.8}
.diagram .seq-msg.step-active>path:first-child{stroke:#f472b6;stroke-width:2.8}
.diagram .step-active .flowline,.diagram.playing .flowline{opacity:1!important;animation:dashmove .8s linear infinite}
@keyframes dashmove{to{stroke-dashoffset:-24}}
.diagram-warnings{background:#2a0a12;color:#fda4af;border-bottom:1px solid #881337;padding:8px 14px;font-size:12.5px}
.diagram-source{background:#0b1120;border-top:1px solid var(--border)}
.diagram-source summary{cursor:pointer;padding:8px 14px;color:#d8b4fe;font-size:12px;font-weight:600}
.diagram-source pre{margin:0 12px 12px;border-radius:10px}
@media (prefers-reduced-motion:reduce){html{scroll-behavior:auto}.diagram .flowline,.card{animation:none!important;transition:none!important}}
/* ---- responsive (phone / tablet): topbar wraps with full-width search,
   sidebar is a left overlay drawer opened by the sidebar toggle (hidden by
   default), the On-this-page minimap is a transparent outlined floating
   top-right outline shown while scrolling, tables scroll sideways ---- */
@media (max-width:960px){
  .layout{flex-direction:column}
  nav{position:fixed;top:0;left:0;bottom:0;width:min(86vw,330px);min-width:0;height:100vh;max-height:none;z-index:80;
    transform:translateX(-105%);visibility:hidden;transition:transform .22s ease,visibility .22s;
    border-right:1px solid var(--border);border-bottom:none;padding:18px 14px 28px;
    background:rgba(4,6,11,.98);box-shadow:12px 0 34px rgba(0,0,0,.45);-webkit-overflow-scrolling:touch}
  body.mobile-nav-open nav{transform:translateX(0);visibility:visible}
  body.nav-collapsed nav{display:block;max-width:min(86vw,330px)}
  body.mobile-nav-open{overflow:hidden}
  body.mobile-nav-open::before{content:"";position:fixed;inset:0;background:rgba(2,4,10,.58);z-index:75}
  main{padding:24px 20px 50px;width:100%;max-width:none}
  .hero{padding:24px 20px}.brand .docs{display:none}.badge{display:none}
  table{display:block;overflow-x:auto;-webkit-overflow-scrolling:touch;max-width:100%}
  .crumb{flex-wrap:wrap;border-radius:16px;gap:4px 10px}
  .crumb .updated{white-space:normal;margin-left:0}
  header.topbar{flex-wrap:wrap;gap:8px 10px;padding:8px 12px}
  .searchbox{order:5;flex:1 0 100%;max-width:none;min-width:0}
  .searchbox kbd{display:none}
  .searchbox input{padding:9px 14px}
  .search-results{max-height:60vh}
  .top-actions{margin-left:auto}
  .hist-panel{max-width:calc(100vw - 24px)}
  main h1{font-size:27px}
  main h2{font-size:19px}
  .cards{grid-template-columns:repeat(auto-fill,minmax(200px,1fr))}
  .gal-grid{grid-template-columns:repeat(auto-fill,minmax(150px,1fr))}
  .diagram-viewport{max-height:70vh}
}
@media (max-width:560px){
  main{padding:16px 13px 44px}
  main h1{font-size:23px}
  main h2{font-size:18px}
  pre{padding:12px;font-size:12.5px}
  .hero{padding:20px 16px;border-radius:14px}
  .hero h1{font-size:23px}
  .cards{grid-template-columns:1fr}
  .gal-grid{grid-template-columns:repeat(auto-fill,minmax(135px,1fr))}
  header.topbar{padding:7px 9px;gap:6px 6px}
  .brand{font-size:15px;gap:7px}
  .logo-ring{width:22px;height:22px;border-width:3px}
  .top-actions{gap:0}
  .diagram-toolbar{padding:6px 8px}
  .diagram-hint{flex-basis:100%;margin-left:0}
}
@media print{
  header.topbar,nav,.diagram-toolbar,.toc,.toc-rail,footer{display:none!important}
  body{background:#fff;color:#111;background-image:none}main{max-width:none;padding:0}
  main h1,main h2,main h3,main strong{color:#111}main p,main li,td{color:#222}
  .diagram{box-shadow:none;break-inside:avoid}
}
"""

DIAGRAM_JS = r"""
<script>
(function(){
"use strict";
function enhance(fig){
  var vp=fig.querySelector('.diagram-viewport'),cv=fig.querySelector('.diagram-canvas'),
      svg=fig.querySelector('svg'); if(!vp||!cv||!svg) return;
  var vb=(svg.getAttribute('viewBox')||'0 0 640 400').split(/\s+/).map(Number);
  var W=vb[2]||640,H=vb[3]||400,sc=1,tx=0,ty=0,timer=null,step=-1;
  svg.setAttribute('width',W); svg.setAttribute('height',H);
  var steps=Array.prototype.slice.call(cv.querySelectorAll('[data-step]'));
  function apply(){cv.style.transform='translate('+tx+'px,'+ty+'px) scale('+sc+')';}
  function fit(){sc=Math.min(1.25,vp.clientWidth/W);tx=0;ty=0;apply();}
  function setStep(i){
    if(!steps.length) return;
    step=((i%steps.length)+steps.length)%steps.length;
    steps.forEach(function(el,j){el.classList.toggle('step-active',j===step);});
    var flow=steps[step].querySelector('.flowline'); if(flow){flow.style.opacity=.95;}
  }
  function playToggle(btn){
    if(timer){clearInterval(timer);timer=null;fig.classList.remove('playing');btn.textContent='▶';}
    else{ if(!steps.length) return; fig.classList.add('playing');
      btn.textContent='⏸'; setStep(step<0?0:step+1);
      timer=setInterval(function(){setStep(step+1);},1500);}
  }
  fig.addEventListener('click',function(e){
    var b=e.target.closest?e.target.closest('button[data-act]'):null; if(!b) return;
    var a=b.getAttribute('data-act');
    if(a==='zin'){sc=Math.min(4,sc*1.25);apply();}
    else if(a==='zout'){sc=Math.max(.1,sc/1.25);apply();}
    else if(a==='fit'||a==='reset'){fit();}
    else if(a==='prev'){setStep(step-1);}
    else if(a==='next'){setStep(step+1);}
    else if(a==='play'){playToggle(b);}
    else if(a==='full'){ if(document.fullscreenElement)document.exitFullscreen(); else fig.requestFullscreen&&fig.requestFullscreen(); }
    else if(a==='svg'||a==='png'){download(a);}
  });
  function svgClone(){var c=svg.cloneNode(true);c.setAttribute('xmlns','http://www.w3.org/2000/svg');c.removeAttribute('width');c.removeAttribute('height');return c;}
  function download(kind){
    var text=new XMLSerializer().serializeToString(svgClone());
    var blob=new Blob([text],{type:'image/svg+xml'}),url=URL.createObjectURL(blob);
    if(kind==='svg'){save(url,'diagram.svg');return;}
    var img=new Image(); img.onload=function(){
      var c=document.createElement('canvas');c.width=W*2;c.height=H*2;
      var g=c.getContext('2d');g.fillStyle='#10161f';g.fillRect(0,0,c.width,c.height);
      g.drawImage(img,0,0,c.width,c.height);URL.revokeObjectURL(url);
      c.toBlob(function(b){save(URL.createObjectURL(b),'diagram.png');},'image/png');};
    img.src=url;
  }
  function save(url,name){var a=document.createElement('a');a.href=url;a.download=name;document.body.appendChild(a);a.click();a.remove();}
  var drag=null;
  vp.addEventListener('pointerdown',function(e){drag={x:e.clientX,y:e.clientY,tx:tx,ty:ty,moved:false};vp.setPointerCapture(e.pointerId);vp.classList.add('dragging');});
  vp.addEventListener('pointermove',function(e){if(!drag)return;var dx=e.clientX-drag.x,dy=e.clientY-drag.y;if(Math.abs(dx)+Math.abs(dy)>3)drag.moved=true;tx=drag.tx+dx;ty=drag.ty+dy;apply();});
  vp.addEventListener('pointerup',function(e){vp.classList.remove('dragging');if(drag&&drag.moved){e.preventDefault();e.stopPropagation();}drag=null;});
  vp.addEventListener('click',function(e){if(drag&&drag.moved)return;},true);
  vp.addEventListener('wheel',function(e){e.preventDefault();var r=vp.getBoundingClientRect(),mx=e.clientX-r.left,my=e.clientY-r.top;
    var f=e.deltaY<0?1.12:1/1.12,ns=Math.max(.1,Math.min(4,sc*f));
    tx=mx-(mx-tx)*(ns/sc);ty=my-(my-ty)*(ns/sc);sc=ns;apply();},{passive:false});
  vp.addEventListener('dblclick',function(){fit();});
  fig.addEventListener('keydown',function(e){
    if(e.key==='+'||e.key==='='){sc=Math.min(4,sc*1.25);apply();e.preventDefault();}
    else if(e.key==='-'){sc=Math.max(.1,sc/1.25);apply();e.preventDefault();}
    else if(e.key==='0'){fit();e.preventDefault();}
    else if(e.key==='ArrowLeft'){tx+=24;apply();e.preventDefault();}
    else if(e.key==='ArrowRight'){tx-=24;apply();e.preventDefault();}
    else if(e.key==='ArrowUp'){ty+=24;apply();e.preventDefault();}
    else if(e.key==='ArrowDown'){ty-=24;apply();e.preventDefault();}
  });
  fit();
}
document.querySelectorAll('figure.diagram').forEach(enhance);
})();
</script>
"""


SOURCE_COLORS = ["#38bdf8", "#34d399", "#fbbf24", "#f472b6", "#a78bfa", "#fb923c"]

# Inline stroke icons (24x24, feather-style paths drawn for this UI).
# Words live in title= tooltips; icons carry the affordance.
ICON_PATHS = {
    "eye": '<path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/>',
    "download": '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>',
    "folder": '<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>',
    "box": '<path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/>',
    "file": '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/>',
    "image": '<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/>',
    "grid": '<rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/>',
    "play": '<polygon points="5 3 19 12 5 21 5 3" fill="currentColor" stroke="none"/>',
    "stop": '<rect x="6" y="6" width="12" height="12" rx="1" fill="currentColor" stroke="none"/>',
    "zap": '<polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>',
    "tool": '<path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/>',
    "refresh": '<polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/>',
    "external": '<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/>',
    "copy": '<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
    "server": '<rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><line x1="6" y1="6" x2="6.01" y2="6"/><line x1="6" y1="18" x2="6.01" y2="18"/>',
    "chip": '<rect x="6" y="6" width="12" height="12" rx="1"/><rect x="10" y="10" width="4" height="4"/><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/>',
    "collapse": '<polyline points="17 11 12 6 7 11"/><polyline points="17 18 12 13 7 18"/>',
    "expand": '<polyline points="17 6 12 11 7 6"/><polyline points="17 13 12 18 7 13"/>',
    "tag": '<path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/><line x1="7" y1="7" x2="7.01" y2="7"/>',
    "clock": '<circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>',
    "db": '<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/>',
    "pointer": '<path d="M3 3l7.07 16.97 2.51-7.39 7.39-2.51L3 3z"/>',
    "terminal": '<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>',
    "activity": '<polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/>',
    "code": '<polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/>',
    "sidebar": '<rect x="3" y="3" width="18" height="18" rx="2"/><line x1="9" y1="3" x2="9" y2="21"/>',
    "sun": '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>',
    "moon": '<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>',
    "trash": '<polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/>',
    "check": '<polyline points="20 6 9 17 4 12"/>',
    "upload-cloud": '<polyline points="16 16 12 12 8 16"/><line x1="12" y1="12" x2="12" y2="21"/><path d="M20.39 18.39A5 5 0 0 0 18 9h-1.26A8 8 0 1 0 3 16.3"/><polyline points="16 16 12 12 8 16"/>',
    "x": '<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>',
    "gear": '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>',
    "sliders": '<line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/>',
    "rotate": '<polyline points="1 4 1 10 7 10"/><path d="M3.51 15a9 9 0 1 0 2.13-9.36L1 10"/>',
    "chevron-left": '<polyline points="15 18 9 12 15 6"/>',
    "chevron-right": '<polyline points="9 18 15 12 9 6"/>',
    "list": '<line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/>',
    "globe": '<circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>',
    "save": '<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>',
}


def icon(name, size=15):
    return (f"<svg class='ic' viewBox='0 0 24 24' width='{size}' height='{size}' "
            f"fill='none' stroke='currentColor' stroke-width='2' "
            f"stroke-linecap='round' stroke-linejoin='round' aria-hidden='true'>"
            f"{ICON_PATHS.get(name, '')}</svg>")

SHELL_JS = r"""
<script>
(function(){
"use strict";
var here=location.pathname;
document.querySelectorAll('nav li a').forEach(function(a){
  if(a.getAttribute('href')===here){a.classList.add('active');
    var d=a.closest('details'); if(d) d.open=true;}
});
/* expandable markdown sections: open any ancestor <details> around an anchor target */
function openHashDetails(){
  var id=''; try{ id=decodeURIComponent(location.hash.slice(1)); }catch(e){ return; }
  if(!id) return;
  var el=document.getElementById(id); if(!el||!el.closest) return;
  var d=el.closest('details');
  while(d){ d.open=true; d=d.parentElement?d.parentElement.closest('details'):null; }
}
document.addEventListener('click',function(e){
  var a=e.target.closest?e.target.closest('a[href^="#"]'):null; if(!a) return;
  var h=a.getAttribute('href')||''; if(!h||h==='#') return;
  var el=null; try{ el=document.getElementById(decodeURIComponent(h.slice(1))); }catch(err){}
  if(el&&el.closest){ var d=el.closest('details'); while(d){ d.open=true; d=d.parentElement?d.parentElement.closest('details'):null; } }
});
window.addEventListener('hashchange',openHashDetails);
openHashDetails();
document.addEventListener('keydown',function(e){
  if(e.key==='/'&&!/INPUT|TEXTAREA/.test(document.activeElement.tagName)){
    var q=document.querySelector('.searchbox input'); if(q){q.focus();e.preventDefault();}
  }
});
var cab=document.getElementById('collapse-all-btn');
function syncCollapseBtn(){
  if(!cab)return;
  var anyOpen=false;
  document.querySelectorAll('details').forEach(function(d){if(d.open)anyOpen=true;});
  var c1=cab.querySelector('.ic-cmp-collapse'),c2=cab.querySelector('.ic-cmp-expand');
  if(c1)c1.hidden=!anyOpen;
  if(c2)c2.hidden=anyOpen;
  cab.title=anyOpen?'Collapse all':'Expand all';
  cab.setAttribute('aria-label',cab.title);
}
if(cab){cab.addEventListener('click',function(){
  var ds=Array.prototype.slice.call(document.querySelectorAll('details'));
  var anyOpen=ds.some(function(d){return d.open;});
  ds.forEach(function(d){d.open=!anyOpen;});
  syncCollapseBtn();
  saveDetails();
});}
/* frontend memory: collapse/expand state + scroll position (localStorage) */
var DB_DETAILS_KEY='db.details.v1';
function detailKey(d,i){
  if(!d.id){
    var s=d.querySelector('summary');
    var t=s?s.textContent.trim().slice(0,48):'';
    d.id='d'+i+'-'+t.replace(/[^A-Za-z0-9]+/g,'-');
  }
  return d.id;
}
function saveDetails(){
  try{
    var m={};
    document.querySelectorAll('details').forEach(function(d,i){m[detailKey(d,i)]=d.open;});
    localStorage.setItem(DB_DETAILS_KEY,JSON.stringify(m));
  }catch(e){}
}
function restoreDetails(){
  var saved=null;
  try{saved=JSON.parse(localStorage.getItem(DB_DETAILS_KEY)||'null');}catch(e){}
  if(!saved)return;
  document.querySelectorAll('details').forEach(function(d,i){
    var k=detailKey(d,i);
    if(k in saved)d.open=!!saved[k];
  });
}
document.querySelectorAll('nav summary').forEach(function(s){
  s.addEventListener('click',function(e){
    var a=e.target.closest?e.target.closest('a'):null;
    if(a){e.preventDefault();location.href=a.getAttribute('href');}
  });
});
restoreDetails();
document.querySelectorAll('details').forEach(function(d){
  d.addEventListener('toggle',function(){saveDetails();syncCollapseBtn();});
});
syncCollapseBtn();
/* scroll memory: page scroll (per URL) + sidebar scroll (global).
   Saved on every scroll event (no debounce) and flushed on pagehide /
   beforeunload / tab-hide so clicking a link right after scrolling never
   loses the position. Restored after layout settles; the browser's own
   scroll restoration is disabled so it cannot fight the restore. */
try{
  var skey='db.scroll.v1:'+location.pathname+location.search;
  var nkey='db.navscroll.v1';
  var navEl=document.querySelector('nav');
  try{ if('scrollRestoration' in history) history.scrollRestoration='manual'; }catch(e){}
  var sy=parseInt(localStorage.getItem(skey)||'0',10);
  var userMoved=false;
  /* a #fragment in the URL wins over the saved scroll position: cross-doc
     section links ("/doc/x#anchor") must land exactly on the heading, the
     same way the same-page minimap anchors do (native jump + the 74px
     scroll-padding-top offset under the topbar). Without this the restore
     below re-scrolls to the previously saved position and the link lands
     in the middle of the section. */
  var fragEl=null;
  try{ if(location.hash) fragEl=document.getElementById(decodeURIComponent(location.hash.slice(1))); }catch(e){ fragEl=null; }
  function fragTop(){
    return Math.max(0,fragEl.getBoundingClientRect().top+(window.scrollY||window.pageYOffset||0)-74);
  }
  function saveWin(){ try{ localStorage.setItem(skey,String(Math.round(window.scrollY||window.pageYOffset||0))); }catch(e){} }
  function saveNav(){ if(navEl){ try{ localStorage.setItem(nkey,String(Math.round(navEl.scrollTop))); }catch(e){} } }
  window.addEventListener('scroll',saveWin,{passive:true});
  if(navEl) navEl.addEventListener('scroll',saveNav,{passive:true});
  window.addEventListener('pagehide',function(){saveWin();saveNav();});
  window.addEventListener('beforeunload',function(){saveWin();saveNav();});
  document.addEventListener('visibilitychange',function(){
    if(document.visibilityState==='hidden'){saveWin();saveNav();}
  });
  ['wheel','touchstart','keydown','pointerdown'].forEach(function(ev){
    window.addEventListener(ev,function(){userMoved=true;},{passive:true});
  });
  function applyScroll(){
    var ty=fragEl?fragTop():sy;
    if(!userMoved && ty>0) window.scrollTo({top:ty,behavior:'instant'});
    if(navEl){
      var ny=parseInt(localStorage.getItem(nkey)||'0',10);
      if(ny>0 && navEl.scrollTop===0) navEl.scrollTop=ny;
    }
  }
  applyScroll();
  window.addEventListener('DOMContentLoaded',applyScroll);
  window.addEventListener('load',function(){
    applyScroll(); setTimeout(applyScroll,120); setTimeout(applyScroll,450);
  });
  setTimeout(applyScroll,0);
  if(window.ResizeObserver){
    var ro=new ResizeObserver(function(){
      var ty=fragEl?fragTop():sy;
      if(!userMoved && ty>0 && Math.abs(window.scrollY-ty)>2 &&
         document.documentElement.scrollHeight-window.innerHeight>=ty){
        window.scrollTo({top:ty,behavior:'instant'});
      }
    });
    ro.observe(document.body);
    setTimeout(function(){ro.disconnect();},4000);
  }
}catch(e){}
document.addEventListener('click',function(e){
  var b=e.target.closest?e.target.closest('[data-wsopen]'):null; if(!b)return;
  var wid=b.getAttribute('data-wsopen');
  fetch('/api/workspace/'+encodeURIComponent(wid)+'/open',{method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify({target:b.getAttribute('data-target')||'dir',
      mode:b.getAttribute('data-mode')||'open'})})
    .then(function(r){return r.json();})
    .then(function(j){var orig=b.innerHTML;b.textContent=j.error?('⚠ '+j.error):'Opened ✓';
      setTimeout(function(){b.innerHTML=orig;},1500);})
    .catch(function(err){b.textContent='⚠ '+err;});
});
document.addEventListener('click',function(e){
  var b=e.target.closest?e.target.closest('[data-org-refresh]'):null; if(!b)return;
  var wid=b.getAttribute('data-org-refresh');
  var orig=b.innerHTML; b.disabled=true; b.textContent='Refreshing…';
  fetch('/api/workspace/'+encodeURIComponent(wid)+'/org-refresh',{method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify({dir:b.getAttribute('data-dir')||'.'})})
    .then(function(r){return r.json();})
    .then(function(j){
      if(j.error){b.textContent='⚠ '+j.error;b.disabled=false;return;}
      b.textContent='Refreshed '+(j.refreshed||[]).length+' org file(s) ✓';
      setTimeout(function(){location.reload();},700);})
    .catch(function(err){b.textContent='⚠ '+err;b.disabled=false;});
});
/* ---- sidebar collapse (Ctrl+B like VS Code), remembered; on phones the
   sidebar is a hidden left drawer opened by the toggle and closed on nav ---- */
var SB_KEY='db.sidebar.v1';
var MOBILE_NAV_MQ=window.matchMedia('(max-width:960px)');
function setSidebar(collapsed){
  document.body.classList.toggle('nav-collapsed',collapsed);
  try{localStorage.setItem(SB_KEY,collapsed?'1':'0');}catch(e){}
}
function setMobileNav(open){
  document.body.classList.toggle('mobile-nav-open',!!open && MOBILE_NAV_MQ.matches);
}
function toggleSidebar(){
  if(MOBILE_NAV_MQ.matches){
    setMobileNav(!document.body.classList.contains('mobile-nav-open'));
    return;
  }
  setSidebar(!document.body.classList.contains('nav-collapsed'));
}
try{ if(localStorage.getItem(SB_KEY)==='1') document.body.classList.add('nav-collapsed'); }catch(e){}
var sbBtn=document.getElementById('sidebar-toggle');
if(sbBtn) sbBtn.addEventListener('click',toggleSidebar);
document.addEventListener('keydown',function(e){
  if((e.ctrlKey||e.metaKey)&&(e.key==='b'||e.key==='B')){
    e.preventDefault();
    toggleSidebar();
  }
});
if(MOBILE_NAV_MQ.addEventListener){
  MOBILE_NAV_MQ.addEventListener('change',function(){ if(!MOBILE_NAV_MQ.matches) setMobileNav(false); });
}
document.querySelectorAll('nav a').forEach(function(a){
  a.addEventListener('click',function(){ if(MOBILE_NAV_MQ.matches) setMobileNav(false); });
});
document.addEventListener('click',function(e){
  if(!MOBILE_NAV_MQ.matches || !document.body.classList.contains('mobile-nav-open')) return;
  var onNav=e.target.closest?e.target.closest('nav'):null;
  var onToggle=e.target.closest?e.target.closest('#sidebar-toggle'):null;
  if(!onNav && !onToggle) setMobileNav(false);
});
/* ---- light / dark theme toggle (top right, remembered) ---------------- */
var TH_KEY='db.theme.v1';
var themeBtn=document.getElementById('theme-toggle');
function applyTheme(light){
  document.documentElement.classList.toggle('light',light);
  if(!themeBtn) return;
  var sun=themeBtn.querySelector('.ic-theme-sun'),moon=themeBtn.querySelector('.ic-theme-moon');
  if(sun) sun.hidden=light;
  if(moon) moon.hidden=!light;
  var label=light?'Switch to dark mode':'Switch to light mode';
  themeBtn.title=label; themeBtn.setAttribute('aria-label',label);
  themeBtn.setAttribute('aria-pressed',light?'true':'false');
}
applyTheme(document.documentElement.classList.contains('light'));
if(themeBtn) themeBtn.addEventListener('click',function(){
  var light=!document.documentElement.classList.contains('light');
  applyTheme(light);
  try{localStorage.setItem(TH_KEY,light?'light':'dark');}catch(e){}
});
/* ---- sidebar doc sort: most-recent-first (default) or by name ------- */
(function(){
  var KEY='db.docsort.v1';
  function applyDocSort(mode){
    document.querySelectorAll('button[data-sort]').forEach(function(b){
      var on=b.getAttribute('data-sort')===mode;
      b.classList.toggle('active',on);
      b.setAttribute('aria-pressed',on?'true':'false');
    });
    document.querySelectorAll('ul.nav-docs').forEach(function(ul){
      var items=Array.prototype.slice.call(ul.children);
      items.sort(function(a,b){
        if(mode==='name') return (a.getAttribute('data-title')||'').localeCompare(b.getAttribute('data-title')||'');
        return (b.getAttribute('data-mtime')||'').localeCompare(a.getAttribute('data-mtime')||'');
      });
      items.forEach(function(li){ ul.appendChild(li); });
    });
  }
  var saved='recent';
  try{ saved=localStorage.getItem(KEY)||'recent'; }catch(e){}
  applyDocSort(saved==='name'?'name':'recent');
  document.querySelectorAll('button[data-sort]').forEach(function(b){
    b.addEventListener('click',function(){
      var mode=b.getAttribute('data-sort');
      applyDocSort(mode);
      try{localStorage.setItem(KEY,mode);}catch(e){}
    });
  });
})();
/* ---- static-mirror guard (GitLab Pages export): window.DB_STATIC is injected
   by export_static.py. Server-only /api fetches reject instead of 404-ing, and
   the read-only side (docs, search, nav, history, minimap) runs client-side. ---- */
(function(){
  if(!window.DB_STATIC) return;
  var _f=window.fetch?window.fetch.bind(window):null;
  if(_f) window.fetch=function(u,o){
    var s=String((u&&u.url)||u||'');
    if(s.indexOf('/api/')>=0) return Promise.reject(new Error('static mirror'));
    return _f(u,o);
  };
})();
/* ---- live search dropdown (scrollable, ranked by server relevance + view history;
   static mirror: window.DB_SEARCH_INDEX from search-index.js) ---- */
(function(){
  var input=document.querySelector('.searchbox input'), box=document.getElementById('search-results');
  var form=document.querySelector('.searchbox');
  if(!input||!box) return;
  function esc(s){return String(s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];});}
  var histBoost={}, seq=0, selIdx=-1;
  function baseUrl(u){ return String(u||'').split('#')[0]; }
  function staticHist(){
    if(!window.DB_STATIC) return null;
    try{ var a=JSON.parse(localStorage.getItem('db.hist.v1')||'[]'); return Array.isArray(a)?a:[]; }catch(e){ return []; }
  }
  if(!window.DB_STATIC){
    fetch('/api/history').then(function(r){return r.json();}).then(function(j){
      (j.items||[]).forEach(function(it,i){ var u=baseUrl(it.url); if(u&&!(u in histBoost)) histBoost[u]=i; });
    }).catch(function(){});
  }
  (staticHist()||[]).forEach(function(it,i){ var u=baseUrl(it.url); if(u&&!(u in histBoost)) histBoost[u]=i; });
  try{ var lv=JSON.parse(localStorage.getItem('db.lastview.v1')||'null');
    if(lv&&lv.url){ var u2=baseUrl(lv.url); if(u2&&!(u2 in histBoost)) histBoost[u2]=0; } }catch(e){}
  function render(items, head){
    selIdx=items.length?0:-1;
    if(!items.length){ box.innerHTML="<div class='sr-empty'>"+esc(head||'No results')+"</div>"; box.hidden=false; return; }
    box.innerHTML=(head?("<div class='sr-head'>"+esc(head)+"</div>"):'')+items.map(function(it,i){
      return "<a class='sr-item"+(it._hist?' hist':'')+(i===selIdx?' sel':'')+"' href='"+esc(it.url)+"'>"
        +"<span class='sr-t'>"+esc(it.title)+"</span>"
        +(it.when?"<span class='sr-w'>"+esc(it.when)+"</span>":"")
        +"<span class='sr-u'>"+esc(it.url)+"</span></a>";
    }).join('');
    box.hidden=false;
  }
  function showRecent(){
    var items=[], seen={};
    try{ var lv=JSON.parse(localStorage.getItem('db.lastview.v1')||'null');
      if(lv&&lv.url&&lv.url!=='/'){ items.push({url:lv.url,title:lv.title||lv.url,_hist:true}); seen[baseUrl(lv.url)]=1; } }catch(e){}
    Object.keys(histBoost).sort(function(a,b){return histBoost[a]-histBoost[b];}).slice(0,8).forEach(function(u){
      if(!seen[u]){ seen[u]=1; items.push({url:u,title:u,_hist:true}); }
    });
    render(items,'Recently viewed');
  }
  function localSearch(q){
    var idx=window.DB_SEARCH_INDEX||[], toks=q.toLowerCase().split(/\s+/).filter(Boolean);
    if(!toks.length) return [];
    var out=[];
    for(var i=0;i<idx.length;i++){
      var d=idx[i], t=(d.t||'').toLowerCase(), h=(d.h||'').toLowerCase(), b=(d.b||'').toLowerCase();
      var score=0, ok=true;
      for(var k=0;k<toks.length;k++){
        var tk=toks[k], s=0;
        if(t.indexOf(tk)>=0) s+=12;
        if(h.indexOf(tk)>=0) s+=4;
        if(b.indexOf(tk)>=0) s+=1;
        if(!s){ ok=false; break; }
        score+=s;
      }
      if(!ok) continue;
      if(t.indexOf(toks.join(' '))>=0) score+=20;
      var u=d.u, hb=(u in histBoost);
      out.push({url:u, title:d.t||u, when:d.w||'', _hist:hb,
                score:score-(hb?(15-histBoost[u]):0), order:i});
    }
    out.sort(function(a,b){ return b.score-a.score || a.order-b.order; });
    return out;
  }
  function renderSearchResults(res, q, my){
    if(my!==seq) return;
    render(res.slice(0,40), res.length?('Results for "'+q+'" ('+res.length+')'):'No matches for "'+q+'"');
  }
  function showResults(q){
    var my=++seq;
    if(window.DB_STATIC){
      renderSearchResults(localSearch(q), q, my);
      return;
    }
    fetch('/api/search?q='+encodeURIComponent(q)).then(function(r){return r.json();}).then(function(j){
      if(my!==seq) return;
      var res=(j.results||[]).map(function(d,i){
        var url='/doc/'+d.id, hb=(url in histBoost);
        return {url:url, title:d.title||d.id, when:String(d.mtime||'').slice(0,10), _hist:hb,
                score:i-(hb?(30-histBoost[url]):0)};
      });
      res.sort(function(a,b){return a.score-b.score;});
      render(res.slice(0,40), res.length?('Results for "'+q+'" ('+res.length+')'):'No matches for "'+q+'"');
    }).catch(function(){});
  }
  if(form) form.addEventListener('submit', function(e){
    if(!window.DB_STATIC) return;    // live server handles GET /?q= itself
    e.preventDefault();
    var q=input.value.trim();
    if(q) showResults(q);
  });
  var deb=null;
  input.addEventListener('input',function(){
    clearTimeout(deb);
    var q=input.value.trim();
    deb=setTimeout(function(){ if(q) showResults(q); else showRecent(); },150);
  });
  input.addEventListener('focus',function(){
    if(box.hidden){ if(input.value.trim()) showResults(input.value.trim()); else showRecent(); }
  });
  input.addEventListener('keydown',function(e){
    var items=box.querySelectorAll('.sr-item'); if(box.hidden||!items.length) return;
    if(e.key==='ArrowDown'||e.key==='ArrowUp'){
      e.preventDefault();
      selIdx=(selIdx+(e.key==='ArrowDown'?1:-1)+items.length)%items.length;
      items.forEach(function(el,i){ el.classList.toggle('sel', i===selIdx); });
      items[selIdx].scrollIntoView({block:'nearest'});
    } else if(e.key==='Enter'&&selIdx>=0&&items[selIdx]){
      e.preventDefault(); location.href=items[selIdx].getAttribute('href');
    } else if(e.key==='Escape'){ box.hidden=true; }
  });
  document.addEventListener('click',function(e){
    if(!e.target.closest||!e.target.closest('.searchbox')) box.hidden=true;
  });
})();
/* ---- doc navigation hotkeys: Tab = next doc, Shift+Tab = previous ---- */
(function(){
  var links=[], seen={};
  document.querySelectorAll('nav a[href*="/doc/"]').forEach(function(a){
    var h=a.getAttribute('href').split('#')[0];
    if(!seen[h]){seen[h]=1; links.push(h);}
  });
  if(!links.length) return;
  var here=location.pathname, cur=links.indexOf(here);
  function go(delta){
    var i = cur<0 ? (delta>0?0:links.length-1) : (cur+delta+links.length)%links.length;
    location.href=links[i];
  }
  document.addEventListener('keydown',function(e){
    var tag=(document.activeElement&&document.activeElement.tagName)||'';
    if(/INPUT|TEXTAREA|SELECT/.test(tag)||e.ctrlKey||e.metaKey||e.altKey) return;
    if(e.key==='Tab'){ e.preventDefault(); go(e.shiftKey?-1:1); }
  });
})();
/* ---- floating "on this page" minimap: scroll-spy highlighting -------- */
(function(){
  var rail=document.querySelector('.toc-rail'); if(!rail) return;
  var links=Array.prototype.slice.call(rail.querySelectorAll('a[data-anchor]'));
  var targets=links.map(function(a){return document.getElementById(a.getAttribute('data-anchor'));});
  var ticking=false;
  function spy(){
    ticking=false;
    var sy=window.scrollY||window.pageYOffset||0;
    /* heading lands at scroll-padding-top (74px) below the viewport top
       after an anchor jump; a heading counts as current once its top is
       at or above that line (+6px tolerance), so clicking a minimap entry
       lights up the section you actually landed on */
    var y=sy+80, active=-1;
    for(var i=0;i<targets.length;i++){
      if(targets[i] && targets[i].getBoundingClientRect().top+sy<=y) active=i;
    }
    /* trailing short sections cannot scroll up to the threshold: when the
       page is at its bottom, the last section lights up instead */
    var de=document.documentElement, maxY=Math.max(de.scrollHeight,document.body.scrollHeight)-window.innerHeight;
    if(maxY>0 && sy>=maxY-2 && targets.length) active=targets.length-1;
    if(active<0 && sy<10) active=0;
    links.forEach(function(a,i){ a.classList.toggle('active', i===active); });
    var act=links[active];
    if(act){
      var r=act.getBoundingClientRect(), rr=rail.getBoundingClientRect();
      if(r.top<rr.top+30 || r.bottom>rr.bottom-20){
        rail.scrollTop += (r.top-rr.top)-rail.clientHeight/2;
      }
    }
  }
  window.addEventListener('scroll',function(){
    if(!ticking){ticking=true; requestAnimationFrame(spy);}
  },{passive:true});
  window.addEventListener('resize',spy);
  window.addEventListener('load',spy);
  spy();
  /* phone: transparent TOC floats in the top-right over content, appears
     when the page is scrolled, stays visible for 1s after the last scroll,
     fades out, and hides immediately when the user taps outside it */
  var tocTimer=null, tocMq=window.matchMedia('(max-width:960px)');
  var topbar=document.querySelector('header.topbar');
  function placeToc(){
    if(!topbar) return;
    var top=Math.max(8,Math.round(topbar.getBoundingClientRect().bottom+8));
    rail.style.setProperty('--toc-top',top+'px');
  }
  function clearTocTimer(){
    if(tocTimer){ clearTimeout(tocTimer); tocTimer=null; }
  }
  function hideToc(){
    clearTocTimer();
    document.body.classList.remove('toc-visible');
  }
  function showTocOnScroll(){
    if(!tocMq.matches) return;
    var sy=window.scrollY||window.pageYOffset||0;
    if(sy<=40){ hideToc(); return; }
    placeToc();
    document.body.classList.add('toc-visible');
    clearTocTimer();
    tocTimer=setTimeout(function(){
      tocTimer=null;
      if(tocMq.matches) document.body.classList.remove('toc-visible');
    },1000);
  }
  window.addEventListener('scroll',showTocOnScroll,{passive:true});
  window.addEventListener('resize',function(){
    if(!tocMq.matches){
      hideToc();
    } else if(document.body.classList.contains('toc-visible')){
      placeToc();
    }
  });
  window.addEventListener('load',showTocOnScroll);
  document.addEventListener('pointerdown',function(e){
    if(!tocMq.matches || !document.body.classList.contains('toc-visible')) return;
    var inside=e.target&&e.target.closest?e.target.closest('.toc-rail'):null;
    if(!inside) hideToc();
  },true);
  showTocOnScroll();
})();
})();
</script>
"""


PM_CSS = """
.proj{background:linear-gradient(160deg,#111a2e,#0d1322);border:1px solid var(--border);border-radius:16px;padding:18px 20px;margin:14px 0}
.proj-head{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.proj-head h3{margin:0;color:#fff;font-size:17px}
.proj-link{color:inherit!important;text-decoration:none}
.proj-link:hover{text-decoration:underline}
html.light .proj-link{color:#0f172a!important}
.kind-chip{background:#160b2e;border:1px solid #4c1d95;color:#d8b4fe;border-radius:999px;padding:2px 10px;font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:.06em}
.pm-status{font-size:12.5px;font-weight:700}
.pm-status.running,.pm-status.running-external{color:#4ade80}
.pm-status.stopped{color:#8494ad}
.pm-status.exited{color:#fbbf24}
.proj .desc{color:var(--body);font-size:13.5px;margin:6px 0 2px}
.proj .pdir{color:var(--muted);font-size:11.5px;font-family:ui-monospace,Consolas,monospace}
.proj-btns{display:flex;gap:8px;flex-wrap:wrap;margin-top:12px}
.pm-btn{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border:none;border-radius:999px;padding:7px 16px;font-size:13px;font-weight:700;cursor:pointer;transition:.15s;box-shadow:0 4px 14px rgba(219,39,119,.35)}
.pm-btn.is-running{animation:pmrunblink 1s steps(2,start) infinite}
@keyframes pmrunblink{50%{opacity:.55;filter:saturate(.3)}}
.pm-btn.is-error{background:linear-gradient(90deg,#b91c1c,#dc2626)}
.pm-btn.is-ok{box-shadow:0 0 0 2px #22c55e inset,0 4px 14px rgba(219,39,119,.35)}
.runner-tabs{display:flex;gap:6px;flex-wrap:nowrap;overflow-x:auto;margin:14px 0 0;padding-bottom:4px}
.runner-tab{background:var(--panel2);color:var(--body);border:1px solid var(--border);border-radius:999px;padding:6px 14px;font-size:12.5px;font-weight:700;cursor:pointer;white-space:nowrap;display:inline-flex;align-items:center;gap:7px}
.runner-tab.active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border-color:transparent}
.runner-dot{width:9px;height:9px;border-radius:50%;background:#64748b;flex:none}
.runner-dot.dot-running{background:#22c55e;animation:pmrunblink 1s steps(2,start) infinite}
.runner-dot.dot-error{background:#ef4444}
.runner-dot.dot-ok{background:#22c55e}
.runner-panel{border:1px solid var(--border);border-radius:12px;padding:12px 14px;margin-top:8px;background:var(--panel)}
.runner-panel[hidden]{display:none}
.runner-panel .cmd{font-family:ui-monospace,Consolas,monospace;font-size:12px;word-break:break-all;background:var(--codebg);border-radius:8px;padding:8px 10px;margin:0 0 8px}
.runner-panel .logview{max-height:340px;overflow:auto}
.runner-status{font-size:12.5px;font-weight:700;margin:0 0 8px}
.runner-status .rs-running{color:#22c55e}.runner-status .rs-error{color:#ef4444}.runner-status .rs-ok{color:#22c55e}
.runner-controls{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin:8px 0}
.runner-args{display:flex;gap:14px;flex-wrap:wrap;align-items:end;margin:10px 0 2px}
.runner-args label{display:flex;flex-direction:column;gap:3px;font-size:12px;font-weight:700}
.runner-args input,.runner-args select{background:var(--panel);color:var(--ink);border:1px solid var(--border);border-radius:8px;padding:6px 9px;font-size:13px}
.runner-args .chk{flex-direction:row;align-items:center;gap:7px}
/* ---- IDE-style runner (left tree, right command/args/console) ---- */
.ide{border:1px solid var(--border);border-radius:14px;background:var(--panel);margin-top:12px;overflow:hidden}
.ide>.runner-tabs{margin:0;padding:6px 8px 0;background:var(--panel2);border-bottom:1px solid var(--border);gap:2px}
.ide>.runner-tabs .runner-tab{border-radius:9px 9px 0 0;border-bottom:none;padding:8px 14px;background:transparent;border-color:transparent;color:var(--body)}
.ide>.runner-tabs .runner-tab:hover{background:var(--panel)}
.ide>.runner-tabs .runner-tab.active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff}
.ide-toolbar{display:flex;gap:10px;align-items:center;flex-wrap:wrap;padding:8px 12px;border-bottom:1px solid var(--border);background:var(--panel)}
.ide-toolbar .ide-run-label{font-weight:800;font-size:13px;margin-right:2px}
.ide-badge{font-size:11.5px;font-weight:800;letter-spacing:.05em;padding:4px 10px;border-radius:8px;border:1px solid var(--border);background:var(--panel2);color:var(--muted)}
.ide-badge.badge-running{color:#16a34a;border-color:#16a34a;background:rgba(34,197,94,.12)}
.ide-badge.badge-error{color:#dc2626;border-color:#dc2626;background:rgba(239,68,68,.10)}
.ide-badge.badge-ok{color:#16a34a;border-color:#16a34a}
.ide-body{display:block}
.ide-main{min-width:0;padding:10px 14px;background:var(--panel)}
.ide-label{font-size:11px;color:var(--muted);margin:10px 0 4px;font-weight:600}
.ide-label code{font-size:11px}
.ide-cmdbox{display:flex;gap:8px;align-items:baseline;background:var(--codebg);border:1px solid var(--border);border-radius:8px;padding:8px 10px;font-family:ui-monospace,Consolas,monospace;font-size:12px}
.ide-cmdbox .ide-cmd-prefix{color:var(--muted);flex:none}
.ide-cmdbox code{background:none;color:var(--ink);white-space:pre-wrap;word-break:break-all;padding:0}
.runner-args{display:grid;grid-template-columns:repeat(auto-fill,minmax(190px,1fr));gap:12px 16px;align-items:start;margin:4px 0 8px}
.runner-args label{display:flex;flex-direction:column;gap:4px;font-size:11.5px;font-weight:600;color:var(--muted)}
.runner-args label small{font-weight:400;font-size:10.5px;color:var(--muted);opacity:.85}
.runner-args input[type=text],.runner-args input[type=number],.runner-args select{background:var(--panel2);color:var(--ink);border:1px solid var(--border);border-radius:8px;padding:7px 9px;font-size:13px;min-width:0}
.runner-args .chk{flex-direction:row;align-items:center;gap:7px;color:var(--body);font-size:12.5px;padding-top:18px}
.range-wrap{display:flex;gap:8px;align-items:center}
.range-wrap input[type=range]{accent-color:#9333ea;flex:1;min-width:80px}
.ide-apply-row{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin:4px 0 10px}
.ide-apply-row .pm-btn{border-radius:8px;padding:7px 14px;font-size:12.5px}
/* icon-first chrome: icon buttons + icon section labels, text lives in title= tooltips */
/* tab carousel: invisible scrollbar + left/right scroll buttons + config gear */
.ide-tabbar{display:flex;align-items:center;gap:4px;padding:6px 8px 0;background:var(--panel2);border-bottom:1px solid var(--border)}
.ide-tabbar>.runner-tabs{margin:0;padding:0;border:none;background:transparent;flex:1;min-width:0;flex-wrap:nowrap;overflow-x:auto;scrollbar-width:none;-ms-overflow-style:none}
.ide-tabbar>.runner-tabs::-webkit-scrollbar{display:none;height:0}
.ide-tabbar .runner-tab{border-radius:9px 9px 0 0;border-bottom:none;padding:8px 14px;background:transparent;border-color:transparent;color:var(--body)}
.ide-tabbar .runner-tab:hover{background:var(--panel)}
.ide-tabbar .runner-tab.active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff}
.ide-tabscroll{flex:none;background:transparent;border:1px solid transparent;border-radius:8px;color:var(--muted);cursor:pointer;padding:5px;display:inline-flex;align-items:center}
.ide-tabscroll:hover{background:var(--panel);color:var(--ink);border-color:var(--border)}
.ide-tabscroll[hidden],.ic-play[hidden],.ic-stop[hidden],.ide-config[hidden],.ide-stats[hidden],.ide-console[hidden]{display:none!important}
.ide-cfgbtn{align-self:center;margin-bottom:4px}
.ide-cfgbtn.active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border-color:transparent}
.ic-play,.ic-stop{display:inline-flex;align-items:center}
.pm-run.is-running{background:linear-gradient(90deg,#b91c1c,#dc2626)!important}
/* hidden-by-default config editor */
.ide-config{margin:8px 0 4px;padding:10px 12px;border:1px solid var(--border);border-radius:10px;background:var(--panel2)}
.ide-cfgname{display:flex;align-items:center;gap:8px;font-size:12px;font-weight:700;color:var(--muted);margin-bottom:6px}
.ide-cfgname input{flex:1;max-width:320px;background:var(--panel);color:var(--ink);border:1px solid var(--border);border-radius:8px;padding:7px 9px;font-size:13px}
/* observability mode icons in the console header */
.ide-obs-modes{display:inline-flex;gap:2px;align-items:center}
.ide-obs{background:transparent;border:1px solid transparent;border-radius:7px;color:var(--muted);cursor:pointer;padding:5px 9px;display:inline-flex;align-items:center;min-height:28px}
.ide-obs-lbl{font-size:11px;font-weight:700;letter-spacing:.04em;margin-left:5px}
.ide-obs:hover{background:var(--panel);color:var(--ink)}
.ide-obs.active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff}
.ide-obs .ic{width:14px;height:14px}
.ide-stats{background:var(--codebg);color:var(--ink);border:1px solid var(--border);border-radius:0 0 8px 8px;padding:10px 12px;font-family:ui-monospace,Consolas,monospace;font-size:12px;height:300px;max-height:300px;overflow:auto}
.ide-stat-head{font-weight:700;margin-bottom:8px}
.ide-stat-head .ok{color:#16a34a}
.ide-statgrid{display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:6px 16px}
.ide-stat{display:flex;justify-content:space-between;gap:10px;border-bottom:1px dashed var(--border);padding:3px 0}
.ide-stat span{color:var(--muted)}
.ide-chartgrid{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:10px;margin:8px 0}
.ide-chartcard{background:var(--panel);border:1px solid var(--border);border-radius:10px;padding:8px 10px}
.ide-chartcard .lc{display:flex;justify-content:space-between;align-items:baseline;gap:8px}
.ide-chartcard .lc span{font-size:11px;text-transform:uppercase;letter-spacing:.08em;color:var(--muted);font-weight:700}
.ide-chartcard .lc b{font-size:16px;color:var(--ink);font-family:ui-monospace,Consolas,monospace}
.ide-chartcard canvas{width:100%;height:72px;display:block}
.ide-chartcard .sub{font-size:11px;color:var(--muted);margin-top:2px;font-family:ui-monospace,Consolas,monospace}
.ide-sumtable{width:100%;border-collapse:collapse;font-size:11px;margin-top:2px;font-family:ui-monospace,Consolas,monospace}
.ide-sumtable th,.ide-sumtable td{border-bottom:1px dashed var(--border);padding:3px 6px;text-align:right;white-space:nowrap}
.ide-sumtable th{color:var(--muted);font-size:10px;text-transform:uppercase;letter-spacing:.06em}
.ide-sumtable th:first-child,.ide-sumtable td:first-child{text-align:left;color:var(--muted)}
.ide-stat-head .prev{background:rgba(245,158,11,.14);color:#fbbf24;border:1px solid #92400e;border-radius:999px;padding:1px 8px;font-size:11px;margin-left:8px}
.ide-stat-head .prev.live{background:rgba(34,197,94,.12);color:#4ade80;border-color:#166534}
html.light .ide-stat-head .prev{color:#b45309}
html.light .ide-stat-head .prev.live{color:#15803d}
.ide-stat-window{font-size:11px;color:var(--muted);margin-top:6px}
.ide-iconbtn{width:34px;height:34px;padding:0!important;display:inline-flex;align-items:center;justify-content:center;border-radius:9px;flex:none}
.ide-iconbtn .ic{width:16px;height:16px}
.ide-select-wrap{display:inline-flex;align-items:center;gap:6px;color:var(--muted)}
.ide-select-wrap .ic{flex:none}
.ide-task-select{appearance:none;-webkit-appearance:none;color-scheme:dark;background-color:var(--codebg);color:var(--ink);border:1px solid var(--border);border-radius:8px;padding:6px 30px 6px 10px;font:600 12.5px/1.35 inherit;cursor:pointer;max-width:280px;background-image:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%237d8aa0' stroke-width='2.5' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M6 9l6 6 6-6'/%3E%3C/svg%3E");background-repeat:no-repeat;background-position:right 9px center;background-size:12px}
.ide-task-select:hover{border-color:var(--accent)}
.ide-task-select:focus{outline:2px solid var(--accent);outline-offset:1px}
html.light .ide-task-select{color-scheme:light}
.ide-label{display:inline-flex;align-items:center;gap:6px;margin:12px 0 5px;color:var(--muted);cursor:help}
.ide-label .ic{display:block}
.ide-cmd-prefix{display:inline-flex;align-items:center;color:var(--muted)}
.ide-headico{display:inline-flex;align-items:center;color:var(--muted);cursor:help}
.ide-autoscroll{cursor:help}
.ide-autoscroll .ic{width:13px;height:13px;color:var(--muted)}
.ide-console-msg{font-size:14px;line-height:1;cursor:help}
.ide-badge{cursor:help;min-width:26px;text-align:center}
.ide-timer{font-family:ui-monospace,Consolas,monospace;font-size:12px;font-weight:700;color:var(--muted);font-variant-numeric:tabular-nums;cursor:help;min-width:52px}
.ide-timer.run{color:#16a34a}
.ide-console-head{display:flex;align-items:center;gap:8px;flex-wrap:wrap;padding:7px 10px;border:1px solid var(--border);border-bottom:none;border-radius:8px 8px 0 0;background:var(--panel2);font-size:12px;color:var(--body)}
.ide-console-head .sep{color:var(--muted)}
.ide-console-msg{font-weight:700}
.ide-console-target{font-size:11px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:300px}
.ide-console-target b{color:var(--body)}
.ide-console-msg.ok{color:#16a34a}.ide-console-msg.err{color:#dc2626}
.ide-console-head .ide-autoscroll{margin-left:auto;display:inline-flex;gap:6px;align-items:center;color:var(--body);font-size:12px}
.ide-console{margin:0;background:var(--codebg);color:var(--ink);border:1px solid var(--border);border-radius:0 0 8px 8px;padding:10px;font-family:ui-monospace,Consolas,monospace;font-size:12px;line-height:1.55;height:300px;max-height:300px;overflow:auto;white-space:pre-wrap}
.ide-console:empty:before{content:'(no output yet)';color:var(--muted)}
.log-l{display:block;min-height:1.2em}
.log-info{color:#7c3aed} html:not(.light) .log-info{color:#c4b5fd}
.log-ok{color:#15803d} html:not(.light) .log-ok{color:#4ade80}
.log-warn{color:#b45309} html:not(.light) .log-warn{color:#fbbf24}
.log-err{color:#b91c1c} html:not(.light) .log-err{color:#f87171}
/* GLB model viewer quick views (shared .qv-* with gesture-visualiser) */
.glb-quickviews{position:static;margin:0 0 10px}
.qv-btn.view-xp,.qv-btn.view-xn{border-bottom:3px solid var(--x,#f43f5e)}
.qv-btn.view-yp,.qv-btn.view-yn{border-bottom:3px solid var(--y,#22c55e)}
.qv-btn.view-zp,.qv-btn.view-zn{border-bottom:3px solid var(--z,#3b82f6)}
/* subsection header copy-link (same anchors as the "On this page" minimap) */
.hlink{display:inline-flex;align-items:center;margin-left:8px;padding:2px 5px;border-radius:6px;vertical-align:middle;
  color:var(--muted);text-decoration:none;opacity:.35;transition:opacity .15s,background .15s}
.hlink:hover,.hlink:focus{opacity:1;background:var(--panel2);color:#c026d3}
.hlink.copied{opacity:1;color:#22c55e}
h2:hover>.hlink,h3:hover>.hlink,h4:hover>.hlink{opacity:.9}
.ide-noargs{color:var(--muted);font-size:12.5px}
/* ---- view history (top-right) + welcome-back greeting ---- */
.hist-wrap{position:relative;display:inline-flex}
.hist-panel{position:absolute;right:0;top:calc(100% + 8px);width:380px;max-width:88vw;max-height:460px;overflow:auto;
  background:var(--panel);border:1px solid var(--border);border-radius:12px;box-shadow:0 16px 40px rgba(0,0,0,.35);padding:10px;z-index:60}
.hist-head{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:6px;font-size:13px}
.hist-list{list-style:none;margin:0;padding:0}
.hist-list li{margin:2px 0}
.hist-list a{display:grid;grid-template-columns:1fr auto;gap:2px 10px;padding:6px 8px;border-radius:8px;text-decoration:none;color:var(--body)}
.hist-list a:hover{background:var(--panel2)}
.hist-t{font-weight:700;color:var(--ink);font-size:13px}
.hist-u{grid-column:1;font-family:ui-monospace,Consolas,monospace;font-size:11px;color:var(--muted);word-break:break-all}
.hist-w{grid-column:2;grid-row:1;font-size:11px;color:var(--muted);white-space:nowrap}
.hist-empty{padding:8px;color:var(--muted);font-size:12.5px}
.welcome-back{display:flex;align-items:center;gap:10px;flex-wrap:wrap;background:var(--panel);border:1px solid var(--border);
  border-radius:12px;padding:10px 14px;margin:0 0 18px;font-size:13.5px}
.welcome-back .wb-when{color:var(--muted);font-size:12px;margin-left:6px}
.welcome-back #wb-history{margin-left:auto}
.pm-btn:hover{filter:brightness(1.2)}
.pm-btn.ghost{background:#171033;color:#e9d5ff;border:1px solid #4c1d95;box-shadow:none}
.pm-btn.danger{background:#2a0a12;color:#fda4af;border:1px solid #881337;box-shadow:none}
.pm-btn:disabled{opacity:.5;cursor:wait}
.pm-open{align-self:center;font-weight:700;display:inline-flex;align-items:center}
.pm-open.off{opacity:.32;filter:grayscale(1);pointer-events:none;cursor:not-allowed}
.pm-stop[hidden],.pm-run[hidden]{display:none!important}
.proj details{margin-top:12px;border-top:1px solid #1c2942;padding-top:8px}
.proj summary{cursor:pointer;color:#d8b4fe;font-size:12.5px;font-weight:700}
.proj pre.cmds{font-size:12px;line-height:1.5}
.logview{max-height:300px;overflow:auto;font-size:11.5px;white-space:pre-wrap}
.pm-msg{font-size:12.5px;margin-top:8px}
.pm-msg.err{color:#fda4af}
.proj-group{font-size:12px;text-transform:uppercase;letter-spacing:.12em;color:#c084fc;margin:26px 0 4px}
.proj-group::after{content:" — file-tree group"}
.gal-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(210px,1fr));gap:14px;margin:12px 0 26px}
.gal-item{margin:0;background:linear-gradient(160deg,#111a2e,#0d1322);border:1px solid var(--border);border-radius:14px;overflow:hidden;transition:.15s}
.gal-item:hover{border-color:#c026d3;transform:translateY(-2px);box-shadow:0 10px 24px rgba(192,38,211,.22)}
.gal-item img{width:100%;height:150px;object-fit:cover;display:block;background:#0a0f1e}
.gal-item figcaption{font-size:11px;color:var(--muted);padding:8px 11px;word-break:break-all;line-height:1.4}
.gal-item figcaption b{color:#e9d5ff;font-weight:600}
.gal-filters{display:flex;gap:8px;flex-wrap:wrap;margin:10px 0 4px}
.struct-card{background:linear-gradient(160deg,#111a2e,#0d1322);border:1px solid var(--border);border-radius:14px;padding:16px 20px;margin:12px 0}
.struct-card h3{margin:0 0 6px;color:#fff}
.subchips{display:flex;gap:6px;flex-wrap:wrap;margin-top:8px}
.subchip{background:#160b2e;border:1px solid #4c1d95;color:#d8b4fe;border-radius:999px;padding:2px 10px;font-size:11.5px}
.ws-tabs{display:flex;gap:8px;flex-wrap:wrap;margin:14px 0}
.ws-tabs .chip{background:#160b2e;border:1px solid #4c1d95;color:#d8b4fe}
.ws-tabs .chip.ws-active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border-color:transparent}
nav .nav-subs{margin:4px 0 6px 12px;padding-left:10px;border-left:1px solid #1c2942}
nav .nav-sub{margin:9px 0 3px;font-weight:700;font-size:12.5px;line-height:1.3}
nav .nav-sub a{color:#e9d5ff}
nav ul.nav-docs{list-style:none;padding:0;margin:2px 0 4px 14px;border-left:1px solid #1c2942}
nav ul.nav-docs li{margin:1px 0}
nav ul.nav-docs li a{white-space:nowrap}
nav .nav-doc-title{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0}
nav ul.nav-docs li a .meta{flex:none}
nav .nav-home{margin:0 6px 12px}
nav .nav-home a{display:flex;align-items:center;color:#d8b4fe;font-weight:700;font-size:12.5px;letter-spacing:.04em;text-transform:uppercase;padding:4px 0}
nav .nav-home a:hover{text-decoration:none;color:#fff}
/* sidebar collapse (Ctrl+B) - desktop only; mobile uses the drawer */
@media (min-width:961px){
  body.nav-collapsed nav{display:none}
  body.nav-collapsed main{max-width:1120px}
}
/* floating right "on this page" minimap (doc pages) */
.toc-rail{position:sticky;top:57px;width:220px;min-width:220px;max-height:calc(100vh - 57px);overflow-y:auto;
  padding:26px 16px 30px 8px;font-size:11.5px;line-height:1.35}
.toc-rail .toc-title{font-size:10px;text-transform:uppercase;letter-spacing:.14em;color:var(--muted);
  margin:0 0 8px 4px;font-weight:700}
.toc-rail ul{list-style:none;margin:0;padding:0 0 0 4px;border-left:1px solid #1c2942}
.toc-rail li{margin:0}
.toc-rail a{display:flex;align-items:center;gap:6px;padding:3px 4px 3px 6px;color:#8ea0ba;border-radius:0 6px 6px 0;
  border-left:2px solid transparent;margin-left:-5px;transition:color .12s,background .12s}
.toc-rail a:hover{color:#fff;text-decoration:none;background:rgba(168,85,247,.10)}
.toc-rail .toc-tick{flex:none;height:4px;border-radius:2px;background:#3b4d6b;transition:.12s}
.toc-l2 .toc-tick{width:11px}.toc-l3{padding-left:10px}.toc-l3 .toc-tick{width:6px}.toc-l3 .toc-text{font-size:11px}
.toc-rail .toc-text{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.toc-rail a.active{color:#fff;background:linear-gradient(90deg,rgba(236,72,153,.22),rgba(139,92,246,.08));
  border-left:2px solid #e879f9;font-weight:700}
.toc-rail a.active .toc-tick{background:linear-gradient(90deg,#ec4899,#8b5cf6);width:20px}
/* {% link … %} section rings: inline hypertext links in doc text
   (coloured underline like a traditional hyperlink; the target doc/section
   name is the hover-preview tooltip via title=) */
.section-link{display:inline;color:#f0abfc;font-weight:600;text-decoration:underline;
  text-decoration-color:rgba(240,171,252,.65);text-underline-offset:3px;vertical-align:baseline;transition:.15s}
.section-link:hover{color:#fff;text-decoration-thickness:2px}
.section-link-dot{display:none}
.section-link-arrow{color:#f0abfc;font-weight:700;font-size:.85em;margin-left:2px;text-decoration:none}
.section-link.missing{color:#fbbf24;text-decoration-style:dashed;text-decoration-color:#b45309}
.section-link.missing .section-link-dot{display:none}
/* status pills (guarded / partial / unguarded / …) */
.status{display:inline-flex;align-items:center;gap:5px;margin:0 2px;padding:1px 9px;border-radius:999px;
  font-size:11.5px;font-weight:700;letter-spacing:.02em;line-height:1.55;white-space:nowrap;
  border:1px solid transparent;vertical-align:middle}
.status::before{content:"";width:6px;height:6px;border-radius:50%;background:currentColor}
.status-guarded{background:rgba(34,197,94,.14);border-color:#166534;color:#86efac}
.status-caveats{background:rgba(132,204,22,.14);border-color:#3f6212;color:#bef264}
.status-partial{background:rgba(245,158,11,.15);border-color:#92400e;color:#fcd34d}
.status-accepted{background:rgba(96,165,250,.14);border-color:#1e40af;color:#93c5fd}
.status-unguarded{background:rgba(239,68,68,.16);border-color:#991b1b;color:#fca5a5}
.status-design{background:rgba(190,24,93,.22);border-color:#831843;color:#f9a8d4}
.status-unknown{background:rgba(245,158,11,.2);border:1px dashed #b45309;color:#fcd34d}
/* top-right action group: collapse-all + light/dark theme toggle */
.top-actions{display:flex;align-items:center;gap:6px;margin-left:auto}
#theme-toggle{flex:none;padding:6px 9px}
/* light theme (html.light, toggled by the sun/moon button; persisted in
   localStorage db.theme.v1). Higher specificity than the dark base rules. */
html.light{color-scheme:light;--bg:#f3f6fb;--panel:#ffffff;--panel2:#f8fafc;--ink:#0f172a;--body:#334155;--muted:#64748b;--accent:#c026d3;--accent2:#7c3aed;--pink:#db2777;--border:#d7deea;--codebg:#f1f5f9}
html.light body{background-color:var(--bg);color:var(--body);
  background-image:linear-gradient(rgba(100,116,139,.08) 1px,transparent 1px),linear-gradient(90deg,rgba(100,116,139,.08) 1px,transparent 1px)}
html.light ::selection{background:#fbcfe8;color:#500724}
html.light a{color:#7c3aed}html.light a:hover{color:#5b21b6}
html.light main.doc-page a{text-decoration-color:rgba(124,58,237,.6)}
html.light code{background:#f1e8ff;color:#6d28d9}
html.light pre{background:var(--codebg);color:#1e293b;border-color:#d7deea;box-shadow:0 4px 14px rgba(15,23,42,.08)}
html.light header.topbar{background:rgba(255,255,255,.9);border-bottom-color:var(--border)}
html.light .brand{color:#0f172a}
html.light .logo-ring{background:linear-gradient(#fff,#fff) padding-box,linear-gradient(135deg,var(--pink),#8b5cf6) border-box;box-shadow:0 0 10px rgba(236,72,153,.35)}
html.light .searchbox input{background:#fff;color:var(--ink);border-color:var(--border)}
html.light .searchbox input:focus{border-color:#a855f7;box-shadow:0 0 0 3px rgba(168,85,247,.18)}
html.light .searchbox kbd{background:#f1f5f9;color:var(--muted)}
html.light .badge{background:#f5f3ff;border-color:#c4b5fd}
html.light .badge a{color:#6d28d9}
html.light nav .doc-sort-btn{background:#fff;color:#64748b;border-color:#d7deea}
html.light nav .doc-sort-btn:hover{color:#0f172a;border-color:#a855f7}
html.light nav .doc-sort-btn.active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border-color:transparent}
html.light nav{background:rgba(255,255,255,.95);color:#334155;border-right-color:var(--border)}
html.light nav::-webkit-scrollbar-thumb{background:#cbd5e1}
html.light nav summary{color:#0f172a}
html.light nav summary::after{color:#94a3b8}
html.light nav ul{border-left-color:#e2e8f0}
html.light nav li a{color:#475569}
html.light nav li a:hover{background:rgba(168,85,247,.10);color:#0f172a}
html.light nav li a.active{background:linear-gradient(90deg,rgba(236,72,153,.16),rgba(139,92,246,.12));color:#4c1d95;box-shadow:none}
html.light nav li a.active .meta{color:#7c3aed}
html.light nav .meta{color:#94a3b8}
html.light nav .nav-subs,html.light nav ul.nav-docs{border-left-color:#e2e8f0}
html.light nav .nav-sub a,html.light nav .nav-home a{color:#6d28d9}
html.light nav .nav-home a:hover{color:#0f172a}
html.light nav summary a.nav-tablink{color:#0f172a}
html.light main h1,html.light main h2{color:#0f172a}
html.light main h3{color:#6d28d9}
html.light main strong{color:#0f172a}
html.light table{box-shadow:0 4px 14px rgba(15,23,42,.07)}
html.light th{background:#f1f5f9;color:#475569}
html.light td{border-bottom-color:#e2e8f0}
html.light tbody tr:hover{background:#f8fafc}
html.light blockquote{background:#f5f3ff;color:#4c1d95}
html.light details.md-expand{background:#f8fafc;border-color:var(--border)}
html.light details.md-expand>summary{color:#6d28d9}
html.light details.md-expand .md-expand-ico{color:#6d28d9}
html.light details.md-expand>.md-expand-body{border-top-color:#e2e8f0}
html.light .hero h1{color:#fff}
html.light .hero p{color:#fbcfe8}
html.light .hero p a{color:#fff}
html.light .toc{border-color:#e9d5ff;box-shadow:0 4px 14px rgba(15,23,42,.07)}
html.light .toc b{color:#7c3aed}
html.light .crumb{color:#6d28d9;background:#f5f3ff;border-color:#ddd6fe}
html.light .crumb .updated{color:#7c3aed}
html.light .card .ctitle{color:#0f172a}
html.light .card .eyebrow{color:#be185d}
html.light .ok{color:#15803d}html.light .warn-pill{color:#b45309}
html.light footer code{background:#f1f5f9}
html.light .diagram{background:#f8fafc;border-color:#c4b5fd;box-shadow:0 10px 26px rgba(15,23,42,.12)}
/* diagram stage in light mode: pale canvas, dark edges/labels (CSS beats
   the SVG presentation attributes); node gradients keep white text */
html.light .diag-bg{fill:#f8fafc}
html.light .diag-grid{stroke:#dbe3ef}
html.light .diag-arrow{fill:#9333ea}
html.light .diag-lifeline{stroke:#cbd5e1}
html.light .edge-line{stroke:#475569}
html.light .diagram .flowline{stroke:#db2777}
html.light .edge-label-bg{fill:#ffffff;fill-opacity:1}
html.light .edge-label-text{fill:#4c1d95}
html.light .diag-group-bg{fill:#f8fafc}
html.light .diag-group-text{fill:#4c1d95}
html.light .diag-note-bg{fill:#f5f3ff}
html.light .diag-note-text{fill:#4c1d95}
html.light .diagram .activation{fill:#a855f7}
html.light .diag-overlap{fill:#b91c1c}
html.light .diag-error-text{fill:#b91c1c}
html.light .toc-rail ul{border-left-color:#e2e8f0}
html.light .toc-rail a{color:#64748b}
html.light .toc-rail a:hover{color:#0f172a;background:rgba(168,85,247,.08)}
html.light .toc-rail .toc-tick{background:#cbd5e1}
html.light .toc-rail a.active{color:#0f172a;background:linear-gradient(90deg,rgba(236,72,153,.14),rgba(139,92,246,.06))}
html.light .section-link{color:#7c3aed;text-decoration-color:rgba(124,58,237,.55)}
html.light .section-link:hover{color:#5b21b6}
html.light .section-link-arrow{color:#a855f7}
html.light .section-link.missing{color:#92400e;text-decoration-color:#b45309}
html.light .status-guarded{background:#dcfce7;border-color:#86efac;color:#166534}
html.light .status-caveats{background:#ecfccb;border-color:#bef264;color:#3f6212}
html.light .status-partial{background:#fef3c7;border-color:#fcd34d;color:#92400e}
html.light .status-accepted{background:#dbeafe;border-color:#93c5fd;color:#1e40af}
html.light .status-unguarded{background:#fee2e2;border-color:#fca5a5;color:#991b1b}
html.light .status-design{background:#fce7f3;border-color:#f9a8d4;color:#9d174d}
html.light .status-unknown{background:#fef3c7;border-color:#b45309;color:#92400e}
html.light .pm-btn.ghost{background:#fff;color:#6d28d9;border-color:#c4b5fd}
html.light .pm-btn.ghost:hover{background:#f5f3ff;border-color:#a855f7}
html.light .proj,html.light .gal-item,html.light .struct-card{background:linear-gradient(160deg,#ffffff,#f8fafc)}
html.light .proj-head h3,html.light .struct-card h3{color:#0f172a}
html.light .proj details{border-top-color:#e2e8f0}
html.light .proj summary{color:#6d28d9}
html.light .kind-chip,html.light .subchip,html.light .ws-tabs .chip,html.light .ws-group .org-keys .chip,
html.light .act-drop{background:#f5f3ff;border-color:#c4b5fd;color:#6d28d9}
html.light .ws-tabs .chip.ws-active{background:linear-gradient(90deg,#be185d,#9333ea);color:#fff;border-color:transparent}
html.light .act-drop>summary{color:#6d28d9}
html.light .chip{color:#334155}
html.light .chip b{color:#6d28d9}
html.light .act-drop>summary b{color:#6d28d9}
html.light main strong{color:#0f172a}
html.light .pm-status.running,html.light .pm-status.running-external{color:#15803d}
html.light .pm-status.stopped{color:#64748b}
html.light .pm-status.exited{color:#b45309}
html.light .pm-btn.danger{background:#fef2f2;color:#b91c1c;border-color:#fca5a5}
html.light .pm-msg.err{color:#b91c1c}
html.light .proj-group{color:#7c3aed}
html.light .gal-item img{background:#f1f5f9}
html.light .gal-item figcaption b{color:#6d28d9}
@media (min-width:961px) and (max-width:1340px){.toc-rail{display:none}}
@media (max-width:960px){
  html.light nav{background:rgba(255,255,255,.98);border-right-color:var(--border);box-shadow:12px 0 34px rgba(15,23,42,.18)}
  html.light .toc-rail{background:rgba(255,255,255,.95);border-color:var(--border)}
}
details.ws-group{margin:16px 0;background:var(--panel);border:1px solid var(--border);border-radius:12px;padding:10px 14px}
details.ws-group>summary{cursor:pointer}
details.ws-group .chips{display:inline-flex;margin-left:8px}
details.ws-group table{margin-top:10px}
.org-note{color:var(--muted);font-size:13px;margin:8px 0 2px}
.org-keys{margin:6px 0}
.ws-group .org-keys .chip{background:#160b2e;border:1px solid #4c1d95;color:#d8b4fe}
.dot{display:inline-block;width:9px;height:9px;border-radius:50%;flex:none;box-shadow:0 0 9px currentColor}
.ic{vertical-align:-3px;flex:none}
button .ic{display:block}
.act-drops{display:flex;gap:8px;flex-wrap:wrap;margin:10px 0 4px}
.act-drop{background:#160b2e;border:1px solid #4c1d95;border-radius:10px;padding:4px 10px;font-size:12.5px}
.act-drop>summary{cursor:pointer;color:#d8b4fe;font-weight:700;list-style:none}
.act-drop>summary::-webkit-details-marker{display:none}
.act-drop ul{list-style:none;padding:6px 2px 4px;margin:0;max-height:280px;overflow:auto}
.act-drop li{margin:3px 0}
nav summary .nav-arrow{display:inline-block;margin-right:8px;color:#64748b;cursor:pointer;transition:transform .15s}
nav details:not([open]) summary .nav-arrow{transform:rotate(-90deg)}
nav summary::after{content:""!important}
nav summary a.nav-tablink{color:#f1f5f9;font-weight:700}
/* phone/tablet: transparent floating "On this page" outline at top-right over
   content; hidden until scrolled, stays 1s after scrolling, tap outside hides.
   No panel background: dark text gets a small white outline for legibility;
   alignment, tick bars, subsection indenting and colored active highlight
   match the desktop rail. */
@media (max-width:960px){
  .toc-rail{display:block;position:fixed;top:var(--toc-top,108px);right:8px;width:min(64vw,220px);min-width:0;
    max-height:44vh;overflow-y:auto;padding:12px 10px 12px 6px;background:none;border:none;border-radius:0;box-shadow:none;
    z-index:65;font-size:11.5px;line-height:1.35;
    -webkit-overflow-scrolling:touch;opacity:0;visibility:hidden;transform:translateY(-6px);pointer-events:none;
    transition:opacity .22s ease,transform .22s ease,visibility .22s}
  body.toc-visible .toc-rail{opacity:1;visibility:visible;transform:none;pointer-events:auto}
  /* dark mode: light grey words with black outline; active keeps the desktop
     colored gradient/border/tick with white bold text */
  .toc-rail .toc-title{color:#e2e8f0;font-weight:700;
    text-shadow:-1px -1px 0 #000,1px -1px 0 #000,-1px 1px 0 #000,1px 1px 0 #000,0 0 2px rgba(0,0,0,.95)}
  .toc-rail ul{border-left:1px solid #1c2942;display:block;padding-left:4px;margin:0}
  .toc-rail a{justify-content:flex-start;text-align:left;color:#cbd5e1;background:none;box-shadow:none;
    text-shadow:-1px -1px 0 #000,1px -1px 0 #000,-1px 1px 0 #000,1px 1px 0 #000,0 0 2px rgba(0,0,0,.95)}
  .toc-rail a:hover{background:rgba(168,85,247,.12);color:#fff}
  .toc-rail .toc-text{white-space:nowrap;max-width:100%}
  .toc-rail .toc-tick{box-shadow:0 0 0 1px rgba(0,0,0,.85)}
  .toc-rail a.active{background:linear-gradient(90deg,rgba(236,72,153,.22),rgba(139,92,246,.08));
    border-left:2px solid #e879f9;color:#fff;font-weight:700;
    text-shadow:-1px -1px 0 #000,1px -1px 0 #000,-1px 1px 0 #000,1px 1px 0 #000,0 0 2px rgba(0,0,0,.95)}
  .toc-rail a.active .toc-tick{background:linear-gradient(90deg,#ec4899,#8b5cf6);width:20px}
  /* light mode reverses the outline: dark text with white outline */
  html.light .toc-rail{background:none;border:none;box-shadow:none}
  html.light .toc-rail ul{border-left-color:#e2e8f0}
  html.light .toc-rail .toc-title{color:#0f172a;
    text-shadow:-1px -1px 0 #fff,1px -1px 0 #fff,-1px 1px 0 #fff,1px 1px 0 #fff,0 0 2px rgba(255,255,255,.95)}
  html.light .toc-rail a{color:#111827;
    text-shadow:-1px -1px 0 #fff,1px -1px 0 #fff,-1px 1px 0 #fff,1px 1px 0 #fff,0 0 2px rgba(255,255,255,.95)}
  html.light .toc-rail a:hover{color:#111827;background:rgba(168,85,247,.10)}
  html.light .toc-rail .toc-tick{box-shadow:0 0 0 1px rgba(255,255,255,.85)}
  html.light .toc-rail a.active{color:#0f172a;background:linear-gradient(90deg,rgba(236,72,153,.16),rgba(139,92,246,.06));
    border-left:2px solid #e879f9;
    text-shadow:-1px -1px 0 #fff,1px -1px 0 #fff,-1px 1px 0 #fff,1px 1px 0 #fff,0 0 2px rgba(255,255,255,.95)}
  html.light .toc-rail a.active .toc-tick{background:linear-gradient(90deg,#ec4899,#8b5cf6);width:20px}
}
"""

PM_JS = r"""
<script>
(function(){
"use strict";
function $(s,r){return (r||document).querySelector(s);}
function escHtml(s){return String(s).replace(/[&<>"']/g,function(c){
  return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];});}
function post(path,body){
  return fetch(path,{method:'POST',headers:{'Content-Type':'application/json'},
    body:JSON.stringify(body||{})}).then(function(r){
    return r.json().then(function(j){j._http=r.status;return j;});});
}
function setStatus(pid,st){
  var el=document.getElementById('status-'+CSS.escape(pid));
  var label={running:'● running','running-external':'● running (external)',
    stopped:'○ stopped',exited:'■ exited'}[st.state]||st.state;
  if(st.state==='exited'&&st.exit_code!==undefined&&st.exit_code!==0) label+=' ('+st.exit_code+')';
  if(el){el.textContent=label; el.className='pm-status '+st.state;}
  var running=(st.state==='running'||st.state==='running-external');
  var anyRun=running||st.build_state==='running'||st.flash_state==='running';
  document.querySelectorAll('.pm-stop[data-pm="stop"][data-project="'+CSS.escape(pid)+'"]').forEach(function(b){b.hidden=!anyRun;});
  var presets=st.presets||{};
  document.querySelectorAll('.pm-preset[data-project="'+CSS.escape(pid)+'"]').forEach(function(b){
    var id=b.getAttribute('data-preset'), pr=presets[id]||{};
    var isRun=(st.state==='running'&&st.preset===id);
    b.classList.toggle('is-running',isRun);
    b.classList.toggle('is-error',pr.state==='exited'&&pr.exit_code!==undefined&&pr.exit_code!==null&&pr.exit_code!==0);
    b.classList.toggle('is-ok',pr.state==='exited'&&pr.exit_code===0);
  });
  document.querySelectorAll('[data-open-for="'+CSS.escape(pid)+'"]').forEach(function(a){
    a.classList.toggle('off',!running);
    a.setAttribute('aria-disabled',running?'false':'true');
    if(running&&st.url)a.href=st.url;});
  (window.__pmStatus=window.__pmStatus||{})[pid]=st;
  ideStatus(pid, st);
}
function act(btn,path,body){
  if(window.DB_STATIC){ return Promise.resolve({}); }   // static mirror: buttons are inert
  var pid=btn.getAttribute('data-project'); btn.disabled=true;
  return post(path,body||{}).then(function(j){
    var msg=document.getElementById('msg-'+CSS.escape(pid));
    if(j.error){ if(msg){msg.textContent='⚠ '+j.error;msg.className='pm-msg err';} }
    else if(msg){msg.textContent=j.note||'';msg.className='pm-msg';}
    if(j.status) setStatus(pid,j.status);
  }).catch(function(e){var m=document.getElementById('msg-'+CSS.escape(pid)); if(m)m.textContent='⚠ '+e;})
  .then(function(){btn.disabled=false;});
}
document.addEventListener('click',function(e){
  var cb=e.target.closest?e.target.closest('[data-copy]'):null;
  if(cb){var txt=cb.getAttribute('data-copy');
    function done(){var o=cb.innerHTML;cb.innerHTML='Copied ✓';setTimeout(function(){cb.innerHTML=o;},1400);}
    if(navigator.clipboard&&navigator.clipboard.writeText){navigator.clipboard.writeText(txt).then(done,function(){fallback();});}
    else fallback();
    function fallback(){var ta=document.createElement('textarea');ta.value=txt;document.body.appendChild(ta);ta.select();
      try{document.execCommand('copy');done();}catch(err){} ta.remove();}
    return;}
  var b=e.target.closest?e.target.closest('[data-pm]'):null; if(!b) return;
  var pid=b.getAttribute('data-project'),a=b.getAttribute('data-pm');
  if(a==='start') act(b,'/api/projects/'+encodeURIComponent(pid)+'/start',{preset:b.getAttribute('data-preset')||undefined});
  else if(a==='stop') act(b,'/api/projects/'+encodeURIComponent(pid)+'/stop',{});
  else if(a==='build') act(b,'/api/projects/'+encodeURIComponent(pid)+'/build',{});
  else if(a==='flash') act(b,'/api/projects/'+encodeURIComponent(pid)+'/flash',{});
  else if(a==='open') act(b,'/api/projects/'+encodeURIComponent(pid)+'/open',{target:b.getAttribute('data-target')||'dir'});
});
/* ---- IDE executable runner (tabs carousel, run/stop toggle, named configs,
       hidden config editor, logs + observability modes) ---- */
var OBS_ICONS={log:'<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>',
  proc:'<polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/>',
  io:'<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/>',
  net:'<circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>'};
function ideWrap(pid){ return document.querySelector('.ide.runner-tabs-wrap[data-project="'+CSS.escape(pid)+'"]'); }
function ideTabs(wrap){ return Array.prototype.slice.call(wrap.querySelectorAll('.runner-tabs .runner-tab')); }
function ideActiveTab(wrap){ return wrap.querySelector('.runner-tabs .runner-tab.active'); }
function ideTabInfo(t){
  return {idx:t.getAttribute('data-tab')||'0', kind:t.getAttribute('data-kind')||'preset',
          slot:t.getAttribute('data-slot')||'run', action:t.getAttribute('data-action')||'start',
          preset:t.getAttribute('data-preset')||'', label:t.getAttribute('data-label')||'',
          cmd:t.getAttribute('data-cmd')||''};
}
function ideTabsOverflow(wrap){
  var bar=wrap.querySelector('.runner-tabs'); if(!bar) return;
  var over=bar.scrollWidth>bar.clientWidth+2;
  var btns=wrap.querySelectorAll('.ide-tabscroll');
  btns.forEach(function(b){
    b.hidden=!over;
    var dir=parseInt(b.getAttribute('data-tabscroll'),10);
    b.disabled=dir<0 ? bar.scrollLeft<=2 : bar.scrollLeft+bar.clientWidth>=bar.scrollWidth-2;
  });
}
function ideSelect(wrap, idx, skipLogs){
  var tabs=ideTabs(wrap);
  tabs.forEach(function(t){ t.classList.toggle('active', t.getAttribute('data-tab')===String(idx)); });
  var sel=wrap.querySelector('[data-task-select]'); if(sel) sel.value=String(idx);
  var t=ideActiveTab(wrap); if(!t) return;
  var info=ideTabInfo(t);
  var cmd=wrap.querySelector('[data-ide-cmd]');
  if(cmd) cmd.textContent='$ '+(info.kind==='custom' ? (wrap.getAttribute('data-base-cmd')||'')+'   # config: '+info.label : info.cmd);
  var run=wrap.querySelector('[data-runner-run]'); if(run) run.setAttribute('data-run-cmd', info.cmd);
  var nameInp=wrap.querySelector('[data-cfg-name]'); if(nameInp) nameInp.value=info.label;
  var cfg=window.__ideCfg&&window.__ideCfg[wrap.getAttribute('data-project')];
  if(info.kind==='custom' && cfg && cfg[info.label]){
    var a=cfg[info.label]; var sa=wrap.querySelector('[data-ide-saved-args]');
    if(sa) sa.value=JSON.stringify(a);
    ideSetArgs(wrap, a);
  } else {
    var sa2=wrap.querySelector('[data-ide-saved-args]'); if(sa2) sa2.value='';
  }
  var pid=wrap.getAttribute('data-project');
  if(window.__pmStatus&&window.__pmStatus[pid]) ideStatus(pid, window.__pmStatus[pid]);
  if(!skipLogs){ if(ideObsMode(wrap)==='log') ideRefreshLog(wrap); else { wrap.setAttribute('data-stats-at','0'); ideRenderStats(wrap); } }
  var act=ideActiveTab(wrap); if(act&&act.scrollIntoView) try{act.scrollIntoView({block:'nearest',inline:'nearest'});}catch(e){}
  ideTabsOverflow(wrap);
}
function ideSetArgs(wrap, args){
  wrap.querySelectorAll('.runner-args [name]').forEach(function(inp){
    if(!(inp.name in args)) return;
    var v=args[inp.name];
    if(inp.type==='checkbox') inp.checked=!!v; else inp.value=v;
  });
  wrap.querySelectorAll('.runner-args [data-range-for]').forEach(function(rng){
    var n=rng.closest('.range-wrap'); var num=n?n.querySelector('input[type=number]'):null;
    if(num) rng.value=num.value;
  });
}
function ideRenderLog(pre, txt){
  if(!txt){ pre.textContent=''; return; }
  pre.innerHTML=txt.split('\n').map(function(line){
    var cls='log-l';
    if(/\[ERR|error:|Traceback|FAILED|CMake Error|No J-LINK|not found/i.test(line)) cls+=' log-err';
    else if(/\[WARN|warning/i.test(line)) cls+=' log-warn';
    else if(/\[OK|PASS|Build complete|Linking C executable|\[ring\]|\[t\d\]|\[board\]|\[ble\]/i.test(line)) cls+=' log-ok';
    else if(/^\s*\$\s|^=== /.test(line)) cls+=' log-info';
    return '<span class="'+cls+'">'+escHtml(line)+'</span>';
  }).join('');
}
function ideRefreshLog(wrap){
  var pid=wrap.getAttribute('data-project'), t=ideActiveTab(wrap); if(!t) return;
  var info=ideTabInfo(t), pre=wrap.querySelector('[data-ide-console]'); if(!pre||pre.hidden) return;
  if(window.DB_STATIC){ pre.textContent='Static docs mirror — the runner log is only available on the live dev-board.'; return; }
  // The exit line is appended to the log file by the manager when a process
  // ends (persisted), so it renders from the file as-is. Re-render only when
  // the text or the active slot changed (keeps selection/scroll stable while
  // the 300 ms live poll refetches the same tail).
  var key=pid+':'+info.slot+':'+info.preset;
  if(pre.getAttribute('data-log-busy')==='1') return;   // one log fetch in flight per console
  pre.setAttribute('data-log-busy','1');
  fetch('/api/projects/'+encodeURIComponent(pid)+'/logs?tail=400'+(info.slot!=='run'?'&slot='+info.slot:''))
    .then(function(r){return r.json();}).then(function(j){
      var txt=j.logs||'';
      if(pre.getAttribute('data-log-key')===key&&pre.getAttribute('data-last-log')===txt) return;
      pre.setAttribute('data-log-key', key); pre.setAttribute('data-last-log', txt);
      ideRenderLog(pre, txt);
      var auto=wrap.querySelector('[data-autoscroll]');
      if(auto&&auto.checked) pre.scrollTop=pre.scrollHeight;
    }).catch(function(){}).then(function(){ pre.setAttribute('data-log-busy','0'); });
}
function ideObsMode(wrap){
  var b=wrap.querySelector('.ide-obs.active'); return b?b.getAttribute('data-observ'):'log';
}
function ideSetObs(wrap, mode){
  wrap.querySelectorAll('.ide-obs').forEach(function(b){ b.classList.toggle('active', b.getAttribute('data-observ')===mode); });
  var pre=wrap.querySelector('[data-ide-console]'), st=wrap.querySelector('[data-ide-stats]');
  var isLog=(mode==='log');
  if(pre) pre.hidden=!isLog; if(st) st.hidden=isLog;
  if(isLog){ ideRefreshLog(wrap); } else { ideRenderStats(wrap); }
}
var IDE_METRICS={
  proc:[
    {k:'cpu_pct',label:'CPU',color:'#f472b6',fmt:function(v){return v==null?'-':v.toFixed(1)+' %';}},
    {k:'mem_mb',label:'Memory RSS',color:'#a78bfa',fmt:function(v){return v==null?'-':v.toFixed(1)+' MB';}},
    {k:'virt_mb',label:'Virtual (pagefile)',color:'#7dd3fc',fmt:function(v){return v==null?'-':v.toFixed(1)+' MB';}}
  ],
  io:[
    {k:'io_read_Bps',label:'Read rate',color:'#34d399',fmt:function(v){return v==null?'-':(v/1048576).toFixed(2)+' MB/s';}},
    {k:'io_write_Bps',label:'Write rate',color:'#fbbf24',fmt:function(v){return v==null?'-':(v/1048576).toFixed(2)+' MB/s';}},
    {k:'io_read_ops_s',label:'Read ops/s',color:'#38bdf8',fmt:function(v){return v==null?'-':v.toFixed(1)+'/s';}},
    {k:'io_write_ops_s',label:'Write ops/s',color:'#c084fc',fmt:function(v){return v==null?'-':v.toFixed(1)+'/s';}}
  ],
  net:[
    {k:'net_conns',label:'Open sockets',color:'#34d399',fmt:function(v){return v==null?'-':String(Math.round(v));}},
    {k:'net_listening',label:'Listening',color:'#f472b6',fmt:function(v){return v==null?'-':String(Math.round(v));}}
  ]
};
function ideSeriesFor(s,m){
  var cur=(s.series&&s.series[m.k])||[], sum=(s.summary&&s.summary[m.k])||null;
  if(s.session==='previous') return {points:cur,summary:sum,prev:true};
  if(cur.length<3&&s.previous){
    var pp=(s.previous.series&&s.previous.series[m.k])||[];
    if(pp.length>=cur.length) return {points:pp,summary:(s.previous.summary&&s.previous.summary[m.k])||sum,prev:true};
  }
  return {points:cur,summary:sum,prev:false};
}
function ideDrawChart(cv,m,data,winSec,hoverIdx){
  if(!cv) return;
  var dpr=Math.min(2,window.devicePixelRatio||1), W=cv.clientWidth||300, H=cv.clientHeight||72;
  if(cv.width!==Math.round(W*dpr)||cv.height!==Math.round(H*dpr)){ cv.width=Math.round(W*dpr); cv.height=Math.round(H*dpr); }
  var ctx=cv.getContext('2d'); ctx.setTransform(dpr,0,0,dpr,0,0); ctx.clearRect(0,0,W,H);
  var pts=data.points||[], sum=data.summary||{};
  var padL=4,padR=46,padT=10,padB=15,iw=Math.max(10,W-padL-padR),ih=Math.max(10,H-padT-padB);
  ctx.font='10px Inter,sans-serif';
  if(pts.length<2){
    ctx.fillStyle='#7d8aa0'; ctx.fillText(data.prev?'previous session ended':'collecting…',padL+4,H/2); return;
  }
  var t1=pts[pts.length-1][0], t0=t1-winSec;
  var ymax=Math.max(sum.max||0,(sum.p95||0)*1.12,1);
  function X(t){return padL+(t-t0)/winSec*iw;}
  function Y(v){return padT+ih-(v/ymax)*ih;}
  ctx.strokeStyle='rgba(125,138,160,.18)'; ctx.lineWidth=1; ctx.fillStyle='#7d8aa0';
  [0,0.5,1].forEach(function(f){
    var y=padT+ih*(1-f), v=ymax*f;
    ctx.beginPath(); ctx.moveTo(padL,y); ctx.lineTo(padL+iw,y); ctx.stroke();
    ctx.fillText(m.fmt(v).replace(/ MB\/s$/,'').replace(/ MB$/,'M'),padL+iw+4,y+3);
  });
  // p95 dashed line
  if(sum.p95!=null){
    ctx.save(); ctx.setLineDash([4,3]); ctx.strokeStyle='#fbbf24'; ctx.lineWidth=1;
    ctx.beginPath(); ctx.moveTo(padL,Y(sum.p95)); ctx.lineTo(padL+iw,Y(sum.p95)); ctx.stroke(); ctx.restore();
    ctx.fillStyle='#fbbf24'; ctx.fillText('p95',padL+2,Y(sum.p95)-3);
  }
  // area + line
  ctx.beginPath();
  var started=false;
  pts.forEach(function(p){
    var x=X(p[0]), y=Y(p[1]);
    if(!started){ctx.moveTo(x,y);started=true;}else ctx.lineTo(x,y);
  });
  ctx.strokeStyle=m.color; ctx.lineWidth=1.8; ctx.stroke();
  ctx.lineTo(X(pts[pts.length-1][0]),padT+ih); ctx.lineTo(X(Math.max(pts[0][0],t0)),padT+ih); ctx.closePath();
  ctx.globalAlpha=0.22; ctx.fillStyle=m.color; ctx.fill(); ctx.globalAlpha=1;
  // max marker
  var mi=0; pts.forEach(function(p,i){ if(p[1]>pts[mi][1]) mi=i; });
  ctx.beginPath(); ctx.arc(X(pts[mi][0]),Y(pts[mi][1]),3,0,Math.PI*2);
  ctx.fillStyle='#fff'; ctx.fill(); ctx.strokeStyle=m.color; ctx.lineWidth=2; ctx.stroke();
  ctx.fillStyle='#7d8aa0';
  ctx.fillText('-'+Math.round(winSec/60)+'m',padL,H-3);
  ctx.fillText('-'+Math.round(winSec/120)+'m',padL+iw/2-8,H-3);
  ctx.fillText('now',padL+iw-22,H-3);
  // hover crosshair + value (drawn on canvas, no DOM churn)
  if(hoverIdx!=null&&pts[hoverIdx]){
    var hp=pts[hoverIdx], hx=X(hp[0]), hy=Y(hp[1]);
    ctx.strokeStyle='rgba(255,255,255,.5)'; ctx.lineWidth=1;
    ctx.beginPath(); ctx.moveTo(hx,padT); ctx.lineTo(hx,padT+ih); ctx.stroke();
    ctx.beginPath(); ctx.arc(hx,hy,3.5,0,Math.PI*2); ctx.fillStyle=m.color; ctx.fill();
    var label=m.fmt(hp[1]);
    ctx.font='700 10px Inter,sans-serif';
    var tw=ctx.measureText(label).width;
    var tx=Math.min(Math.max(hx-tw/2,padL),padL+iw-tw);
    ctx.fillStyle='rgba(22,11,46,.92)'; ctx.fillRect(tx-3,padT-9,tw+6,13);
    ctx.fillStyle='#fbcfe8'; ctx.fillText(label,tx,padT+2);
    ctx.font='10px Inter,sans-serif';
  }
}
function ideBuildStats(box,metrics){
  var cards=metrics.map(function(m){
    return "<div class='ide-chartcard' data-metric='"+escHtml(m.k)+"'><div class='lc'><span>"+escHtml(m.label)+"</span><b data-cur>-</b></div><canvas data-series='"+escHtml(m.k)+"' title='"+escHtml(m.label)+" timeline (last hour)'></canvas><div class='sub' data-sub>-</div></div>";
  }).join('');
  var rows=metrics.map(function(m){
    return "<tr data-sumrow='"+escHtml(m.k)+"'><td>"+escHtml(m.label)+"</td><td data-c>-</td><td data-a>-</td><td data-p50>-</td><td data-p95>-</td><td data-max>-</td><td data-min>-</td></tr>";
  }).join('');
  box.innerHTML="<div class='ide-stat-head'></div><div class='ide-chartgrid'>"+cards+"</div>"+
    "<table class='ide-sumtable'><thead><tr><th>Metric</th><th>Cur</th><th>Avg</th><th>p50</th><th>p95</th><th>Max</th><th>Min</th></tr></thead><tbody>"+rows+"</tbody></table>"+
    "<div class='ide-stat-window'></div>";
  box.querySelectorAll('canvas[data-series]').forEach(function(cv){
    if(cv._hoverBound) return; cv._hoverBound=true;
    cv.addEventListener('mousemove',function(e){
      var st=box._chartState; if(!st) return;
      var data=st[cv.getAttribute('data-series')]; if(!data||data.points.length<2) return;
      var r=cv.getBoundingClientRect(), padL=4, padR=46, iw=r.width-padL-padR;
      var frac=Math.min(1,Math.max(0,(e.clientX-r.left-padL)/iw));
      var idx=Math.round(frac*(data.points.length-1));
      var prevHover=box._hover||{};
      if(prevHover[cv.getAttribute('data-series')]===idx) return;
      prevHover[cv.getAttribute('data-series')]=idx; box._hover=prevHover;
      ideDrawChart(cv,data.m,data.data,st.win,idx);
    });
    cv.addEventListener('mouseleave',function(){
      var st=box._chartState; if(!st) return;
      var k=cv.getAttribute('data-series');
      if(box._hover) delete box._hover[k];
      var data=st[k]; if(data) ideDrawChart(cv,data.m,data.data,st.win,null);
    });
  });
}
function ideRenderStats(wrap){
  var pid=wrap.getAttribute('data-project'), box=wrap.querySelector('[data-ide-stats]'); if(!box) return;
  if(window.DB_STATIC){ box.innerHTML="<div class='ide-stat-head'>Static docs mirror — live process metrics are only available on the live dev-board.</div>"; return; }
  var mode=ideObsMode(wrap);
  if(!box.innerHTML) box.innerHTML="<div class='ide-stat-head'>collecting…</div>";
  fetch('/api/projects/'+encodeURIComponent(pid)+'/stats?mode='+encodeURIComponent(mode)).then(function(r){return r.json();}).then(function(s){
    if(ideObsMode(wrap)!==mode) return;   // mode switched mid-flight; the new mode's poll renders
    var metrics=IDE_METRICS[mode]||IDE_METRICS.proc;
    var running=(s.state==='running');
    var prevEnded=(s.previous&&s.previous.ended_at)||(s.session==='previous'?s.ended_at:null);
    var key=[s.pid||'',mode,s.state,s.session||'',prevEnded||''].join('|');
    if(box._key!==key){ ideBuildStats(box,metrics); box._key=key; box._hover={}; }
    var winSec=s.window_s||3600;
    var headEl=box.querySelector('.ide-stat-head');
    var anyPrev=false;
    var chartState={win:winSec};
    metrics.forEach(function(m){
      var data=ideSeriesFor(s,m);
      if(data.prev) anyPrev=true;
      chartState[m.k]={m:m,data:data};
      var sum=data.summary||{};
      var instant={cpu_pct:s.cpu_pct,mem_mb:s.mem_mb,virt_mb:s.virt_mb,net_conns:s.net_conns,net_listening:s.net_listening}[m.k];
      var cur=(instant!=null?instant:(sum.cur!=null?sum.cur:null));
      // io rates have no instant field: summary cur is the live rate
      if(m.k.indexOf('io_')===0&&sum.cur!=null) cur=sum.cur;
      var card=box.querySelector("[data-metric='"+m.k+"']");
      if(card){
        card.querySelector('[data-cur]').textContent=m.fmt(cur);
        card.querySelector('[data-sub]').textContent='avg '+m.fmt(sum.avg)+' · p95 '+m.fmt(sum.p95)+' · max '+m.fmt(sum.max);
        var cv=card.querySelector('canvas[data-series]');
        ideDrawChart(cv,m,data,winSec,box._hover?box._hover[m.k]:null);
      }
      var rowEl=box.querySelector("[data-sumrow='"+m.k+"']");
      if(rowEl){
        rowEl.querySelector('[data-c]').textContent=m.fmt(cur);
        rowEl.querySelector('[data-a]').textContent=m.fmt(sum.avg);
        rowEl.querySelector('[data-p50]').textContent=m.fmt(sum.p50);
        rowEl.querySelector('[data-p95]').textContent=m.fmt(sum.p95);
        rowEl.querySelector('[data-max]').textContent=m.fmt(sum.max);
        rowEl.querySelector('[data-min]').textContent=m.fmt(sum.min);
      }
    });
    box._chartState=chartState;
    var srcBadge=anyPrev?"<span class='prev'>previous session"+(prevEnded?" · ended "+escHtml(new Date(prevEnded*1000).toLocaleTimeString()):'')+"</span>":(running?"<span class='prev live'>live · last "+Math.round(winSec/60)+" min</span>":'');
    headEl.innerHTML=(running?"<span class='ok'>● RUNNING</span>":"<span>○ "+escHtml(String(s.state||'idle').toUpperCase())+"</span>")+
      (s.pid?' · PID '+escHtml(s.pid):'')+(s.name?' · '+escHtml(s.name):'')+
      (s.elapsed_s!=null&&running?' · '+escHtml(s.elapsed_s)+'s':'')+
      (s.exit_code!==undefined&&s.exit_code!==null?" · exit "+escHtml(s.exit_code):'')+srcBadge;
    var winEl=box.querySelector('.ide-stat-window');
    if(winEl) winEl.textContent='Last '+Math.round(winSec/60)+' min · '+(s.samples||0)+' samples @1s · dashed amber = p95 · dot = max'+(anyPrev?' · showing previous session until the fresh run collects samples':'');
  }).catch(function(){
    if(!box.innerHTML) box.innerHTML="<div class='ide-stat-head'>stats unavailable (server not answering)</div>";
  });
}
function ideStatus(pid, st){
  var wrap=ideWrap(pid); if(!wrap) return;
  var presets=st.presets||{};
  var runSlot='', runPreset='', activeSt=st;
  if(st.build_state==='running'){runSlot='build';}
  else if(st.flash_state==='running'){runSlot='flash';}
  else if(st.state==='running'){runSlot='run'; runPreset=st.preset||'';}
  wrap.querySelectorAll('[data-runner-dot]').forEach(function(d){
    var parts=d.getAttribute('data-runner-dot').split(':'); if(parts[0]!==pid) return;
    var slot=parts[1], presetId=parts[2]||'', cls='runner-dot';
    if(runSlot&&slot===runSlot&&(!presetId||presetId===runPreset)) cls+=' dot-running';
    else if(slot==='run'&&presetId){var pr=presets[presetId]||{}; if(pr.state==='exited') cls+=(pr.exit_code===0?' dot-ok':' dot-error');}
    else if(slot==='build'&&st.build_state==='exited') cls+=(st.build_exit_code===0?' dot-ok':' dot-error');
    else if(slot==='flash'&&st.flash_state==='exited') cls+=(st.flash_exit_code===0?' dot-ok':' dot-error');
    d.className=cls;
    var isThisRun=(runSlot&&slot===runSlot&&(!presetId||presetId===runPreset));
    if(isThisRun){
      d.title='PID '+(st.pid||'?')+' · running'+(st.name?' · '+st.name:'')+
        (st.started_at?' · started '+String(st.started_at).slice(11,19):'')+
        (st.detached?' · re-attached after restart':'');
    } else if(slot==='run'&&presetId){ var prd=presets[presetId]||{};
      d.title=prd.state?('Last run: '+prd.state+(prd.exit_code!==undefined&&prd.exit_code!==null?' (exit '+prd.exit_code+')':'')+' · '+String(prd.started_at||'').replace('T',' ').slice(0,19)):'Not run yet';
    } else { d.title='Not run yet'; }
  });
  var active=ideActiveTab(wrap);
  if(runSlot&&active){
    var cur=ideTabInfo(active);
    var match=null;
    ideTabs(wrap).forEach(function(t){ var i=ideTabInfo(t);
      if(i.slot===runSlot&&(runSlot!=='run'||i.kind==='custom'||i.preset===runPreset)) match=i.idx; });
    if(match!==null&&cur.idx!==match) ideSelect(wrap, match, true);
  }
  var badge=wrap.querySelector('[data-ide-badge]');
  var msg=wrap.querySelector('[data-ide-console-msg]');
  var tgt=wrap.querySelector('[data-ide-console-target]');
  function setTarget(txt){ if(tgt) tgt.textContent=txt; }
  var runBtn=wrap.querySelector('[data-runner-run]');
  var t=ideActiveTab(wrap); if(!t) return;
  var info=ideTabInfo(t), state='idle', code=undefined, elapsed='';
  if(info.slot==='build'){state=st.build_state||'idle'; code=st.build_exit_code;}
  else if(info.slot==='flash'){state=st.flash_state||'idle'; code=st.flash_exit_code;}
  else{
    var isCur=(st.state==='running'&&((info.kind==='custom'&&!st.preset)||st.preset===info.preset));
    if(isCur){ state='running'; }
    else { var pr=presets[info.preset]||{}; state=pr.state||(info.kind==='custom'?'idle':(pr.state||'idle')); code=pr.exit_code; }
  }
  var anyRun=(st.state==='running'||st.build_state==='running'||st.flash_state==='running');
  function tip(el,glyph,text,cls){ if(!el) return; el.textContent=glyph; el.title=text;
    el.setAttribute('aria-label',text); if(cls!==undefined) el.className=cls; }
  if(runBtn){
    runBtn.classList.toggle('is-running', anyRun);
    var ip=runBtn.querySelector('.ic-play'), is=runBtn.querySelector('.ic-stop');
    if(ip) ip.hidden=anyRun; if(is) is.hidden=!anyRun;
    runBtn.title=anyRun ? 'Stop running task' : ('Run selected task - '+(runBtn.getAttribute('data-run-cmd')||''));
    runBtn.setAttribute('aria-label', anyRun?'Stop':'Run');
  }
  if(anyRun){
    var el=(st.started_at&&isFinite(Date.parse(st.started_at)))?Math.max(0,Math.round((Date.now()-Date.parse(st.started_at))/1000)):null;
    tip(badge,'●','Status: running'+(st.name?' ('+st.name+')':'')+(st.pid?', PID '+st.pid:''),'ide-badge badge-running');
    tip(msg,'●','Process running'+(st.pid?' (PID '+st.pid+')':'')+(st.name?' - '+st.name:''),'ide-console-msg ok');
    setTarget((st.name||wrap.getAttribute('data-project')||'project')+' process'+(st.pid?' · PID '+st.pid:''));
  } else if(state==='exited'){
    var ok=(code===0);
    tip(badge,ok?'✓':'✗',ok?'Status: completed':'Status: exited with error (code '+code+')',
        'ide-badge '+(ok?'badge-ok':'badge-error'));
    tip(msg,ok?'✓':'✗',ok?'Process completed successfully':'Process finished with error (code '+code+')',
        'ide-console-msg '+(ok?'ok':'err'));
    setTarget((st.name||wrap.getAttribute('data-project')||'project')+' process (exited'+(code!==undefined&&code!==null?', '+code:'')+')');
  } else {
    tip(badge,'○','Status: idle','ide-badge');
    tip(msg,'○','Idle - no process running','ide-console-msg');
  }
  if(ideObsMode(wrap)==='log') ideRefreshLog(wrap);
  else ideRenderStats(wrap);
  ideTickTimers(wrap);
}
function ideElapsedTxt(st){
  if(!st||!st.started_at) return '-';
  var t=Date.parse(st.started_at); if(!isFinite(t)) return '-';
  var s=Math.max(0,Math.round((Date.now()-t)/1000));
  var h=Math.floor(s/3600), m=Math.floor((s%3600)/60), ss=s%60;
  function p2(n){return String(n).padStart(2,'0');}
  return h>0 ? (h+':'+p2(m)+':'+p2(ss)) : (p2(m)+':'+p2(ss));
}
function ideTickTimers(root){
  (root||document).querySelectorAll('[data-ide-timer]').forEach(function(el){
    var wrap=el.closest('.runner-tabs-wrap'); if(!wrap) return;
    var pid=wrap.getAttribute('data-project');
    var st=(window.__pmStatus||{})[pid];
    var anyRun=st&&(st.state==='running'||st.build_state==='running'||st.flash_state==='running');
    if(anyRun&&st){
      el.textContent=ideElapsedTxt(st);
      el.className='ide-timer run';
      el.title='PID '+(st.pid||'?')+(st.name?' · '+st.name:'')+' · started '+
        String(st.started_at||'').replace('T',' ').slice(0,19)+' · elapsed '+ideElapsedTxt(st);
    } else {
      el.textContent='—'; el.className='ide-timer'; el.title='Elapsed run time';
    }
  });
}
setInterval(function(){ ideTickTimers(document); }, 1000);
/* ---- live polling: running log console ~300 ms, project status 1 s ----
   The log endpoint is a plain file tail; refetching only while a slot is
   running keeps idle pages quiet. Status poll also refreshes idle/exited
   consoles once through setStatus -> ideStatus -> ideRefreshLog. */
function ideAnyRunning(st){ return !!(st&&(st.state==='running'||st.build_state==='running'||st.flash_state==='running')); }
function idePollLive(){
  if(window.DB_STATIC||document.hidden||!window.__pmStatus) return;
  var now=Date.now();
  document.querySelectorAll('.ide.runner-tabs-wrap').forEach(function(wrap){
    var pid=wrap.getAttribute('data-project');
    if(!ideAnyRunning(window.__pmStatus[pid])||!ideActiveTab(wrap)) return;
    if(ideObsMode(wrap)==='log'){ ideRefreshLog(wrap); return; }
    // metrics tabs: refresh every ~600 ms per wrap (each wrap separately)
    var last=+(wrap.getAttribute('data-stats-at')||0);
    if(now-last>=600){ wrap.setAttribute('data-stats-at', String(now)); ideRenderStats(wrap); }
  });
}
setInterval(idePollLive, 300);
var __stPollBusy=false;
setInterval(function(){
  if(window.DB_STATIC||document.hidden||__stPollBusy) return;
  __stPollBusy=true;
  fetch('/api/projects?light=1').then(function(r){return r.json();}).then(function(j){
    (j.projects||[]).forEach(function(p){
      if(!document.querySelector('.ide.runner-tabs-wrap[data-project="'+CSS.escape(p.id)+'"]')) return;
      if(p.status) setStatus(p.id, p.status);
    });
  }).catch(function(){}).then(function(){ __stPollBusy=false; });
}, 1500);
/* ---- "Sync GitHub Pages" buttons: POST /api/pages/publish runs
   publish_pages.py (export + push pointflick/docs-server); poll status until
   done. Static mirror: buttons are hidden by html.static-mirror CSS. ---- */
(function(){
  var btns=Array.prototype.slice.call(document.querySelectorAll('[data-pages-sync]'));
  if(!btns.length||window.DB_STATIC){ btns.forEach(function(b){ b.hidden=true; }); return; }
  var timer=null, tick=null, t0=0, fails=0;
  function phaseOf(log){
    var s=String(log||'');
    if(s.indexOf('[publish] waiting for GitHub Pages')>=0) return 'Deploying Pages…';
    if(s.indexOf('[publish] pushing')>=0) return 'Pushing…';
    if(s.indexOf('static export:')>=0) return 'Committing…';
    if(s.indexOf('[export] assets/files')>=0) return 'Copying files…';
    if(s.indexOf('[export] rendered')>=0) return 'Rendering…';
    if(s.indexOf('[export] start')>=0) return 'Exporting…';
    return '';
  }
  function setAll(state, j){
    btns.forEach(function(b){
      b.classList.toggle('is-running', state==='running');
      b.classList.toggle('is-ok', state==='exited'&&j&&j.exit_code===0);
      b.classList.toggle('is-err', state==='exited'&&j&&j.exit_code!==0);
      b.disabled=(state==='running');
      b.setAttribute('aria-busy', state==='running' ? 'true' : 'false');
    });
  }
  function setLabels(state, j){
    var secs=t0?Math.max(0,Math.round((Date.now()-t0)/1000)):0;
    var txt, title;
    if(state==='running'){
      txt=(phaseOf(j&&j.log)||'Publishing…')+(secs?' '+secs+'s':''); title='Exporting the docs mirror and pushing pointflick/docs-server… ('+secs+'s)';
    } else if(state==='exited'&&j&&j.exit_code===0){
      txt='Published ✓'; title='GitHub Pages updated: https://pointflick.github.io/docs-server/\n'+(j.log||'');
    } else if(state==='exited'){
      txt='Publish failed'; title='publish_pages.py exited '+(j&&j.exit_code)+' — see logs/pages-publish.log\n'+((j&&j.log)||'');
    } else {
      txt='Sync Pages'; title='Sync GitHub Pages: export the docs mirror and push pointflick/docs-server';
    }
    btns.forEach(function(b){
      b.title=title;
      var t=b.querySelector('.pages-sync-txt'); if(t) t.textContent=txt;
    });
  }
  function schedule(ms){ clearTimeout(timer); timer=setTimeout(function(){ poll(false); }, ms); }
  function poll(once){
    fetch('/api/pages/publish').then(function(r){
      if(!r.ok) throw new Error('http '+r.status);
      return r.json();
    }).then(function(j){
      fails=0;
      if(j.state==='running'){
        if(!t0&&j.started_at){ var s=Date.parse(j.started_at); t0=isFinite(s)?s:Date.now(); }
        setAll('running', j); setLabels('running', j);
        schedule(1000);
        if(!tick) tick=setInterval(function(){ setLabels('running', j); }, 1000);
      } else {
        clearInterval(tick); tick=null;
        setAll(j.state, j); setLabels(j.state, j);
        if(once) return;
        // refresh the page content so the mirror state is current (docs/log only)
      }
    }).catch(function(){
      if(once) return;
      fails++;
      if(fails<10){ schedule(1000); return; }
      clearInterval(tick); tick=null;
      setAll('exited', {exit_code:-1});
      setLabels('exited', {exit_code:-1});
      btns.forEach(function(b){ b.title='Lost contact with the dev-board server while publishing'; });
    });
  }
  btns.forEach(function(b){
    b.addEventListener('click', function(){
      if(b.disabled) return;
      t0=Date.now(); fails=0; setAll('running', null); setLabels('running', null);
      post('/api/pages/publish', {}).then(function(j){
        if(j.error){ setAll('exited', {exit_code:-1}); setLabels('exited', {exit_code:-1}); b.title='Publish could not start: '+j.error; return; }
        schedule(700);
      }).catch(function(){ setAll('idle', null); setLabels('idle', null); });
    });
  });
  poll(true);   // reflect an already-running/last publish on page load
})();
function ideCollectArgs(wrap){
  var args={};
  wrap.querySelectorAll('.runner-args [name]').forEach(function(inp){
    if(inp.type==='checkbox'){args[inp.name]=inp.checked;}
    else if(inp.value===''){/* omit empty */}
    else if(inp.type==='number'||inp.type==='range'){args[inp.name]=parseFloat(inp.value);}
    else{args[inp.name]=inp.value;}
  });
  return args;
}
function ideResetArgs(wrap){
  wrap.querySelectorAll('.runner-args [name]').forEach(function(inp){
    if(inp.type==='checkbox'){inp.checked=inp.getAttribute('data-default')==='1';}
    else{var d=inp.getAttribute('data-default'); inp.value=(d===null?'':d);}
  });
  wrap.querySelectorAll('.runner-args [data-range-for]').forEach(function(rng){
    var n=rng.closest('.range-wrap'); var num=n?n.querySelector('input[type=number]'):null;
    if(num) rng.value=num.value;
  });
}
function ideCfgName(wrap){
  var i=wrap.querySelector('[data-cfg-name]');
  return i ? (i.value||'').trim() : '';
}
/* saved named run configs (server: run_configs.json) */
function ideAddConfigTab(wrap, name, args){
  var pid=wrap.getAttribute('data-project');
  (window.__ideCfg=window.__ideCfg||{})[pid]=window.__ideCfg[pid]||{};
  window.__ideCfg[pid][name]=args||{};
  var tabs=ideTabs(wrap);
  var existing=null;
  tabs.forEach(function(t){ var i=ideTabInfo(t); if(i.kind==='custom'&&i.label===name) existing=t; });
  var idx;
  if(existing){ idx=existing.getAttribute('data-tab'); }
  else {
    idx=String(tabs.length);
    var b=document.createElement('button');
    b.type='button'; b.className='runner-tab'; b.setAttribute('role','tab');
    b.setAttribute('data-tab', idx); b.setAttribute('data-kind','custom');
    b.setAttribute('data-slot','run'); b.setAttribute('data-action','start');
    b.setAttribute('data-preset',''); b.setAttribute('data-label', name);
    b.setAttribute('data-cmd', wrap.getAttribute('data-base-cmd')||'');
    b.innerHTML="<span class='runner-dot' data-runner-dot='"+escHtml(pid)+":run:custom:"+escHtml(name)+"'></span>"+escHtml(name);
    var tabsBox=wrap.querySelector('.runner-tabs'); tabsBox.appendChild(b);
    var sel=wrap.querySelector('[data-task-select]');
    if(sel){ var o=document.createElement('option'); o.value=idx; o.textContent=name; sel.insertBefore(o, sel.querySelector('option[value="new"]')); }
  }
  return idx;
}
function ideLoadConfigs(wrap){
  if(window.DB_STATIC) return;
  var pid=wrap.getAttribute('data-project');
  fetch('/api/projects/'+encodeURIComponent(pid)+'/configs').then(function(r){return r.json();}).then(function(j){
    (j.configs||[]).forEach(function(c){ ideAddConfigTab(wrap, c.name, c.args||{}); });
    ideTabsOverflow(wrap);
  }).catch(function(){});
}
function ideOpenConfig(wrap, open){
  var cfg=wrap.querySelector('[data-ide-config]'); if(!cfg) return;
  cfg.hidden=!open;
  wrap.querySelectorAll('[data-config-toggle]').forEach(function(b){ b.classList.toggle('active',open); });
  if(open){ var i=wrap.querySelector('[data-cfg-name]'); if(i) i.focus(); }
}
function ideRun(wrap, btn, mode){
  var pid=wrap.getAttribute('data-project'), t=ideActiveTab(wrap); if(!t) return;
  var info=ideTabInfo(t);
  var body={args:ideCollectArgs(wrap)}, name=ideCfgName(wrap)||info.label;
  var path, proceed=true;
  if(mode==='apply'){                       // Apply & Rerun: base command + current args/name
    path='/api/projects/'+encodeURIComponent(pid)+'/start'; body.name=name;
  } else {
    if(info.kind==='custom'){
      path='/api/projects/'+encodeURIComponent(pid)+'/start'; body.name=name;
    } else {
      if(info.preset) body.preset=info.preset;
      body.name=name;
      path='/api/projects/'+encodeURIComponent(pid)+'/'+info.action;
    }
  }
  ideSetObs(wrap,'log');
  act(btn, path, body).then(function(){ ideRefreshLog(wrap); });
}
document.addEventListener('click',function(e){
  var tab=e.target.closest?e.target.closest('.runner-tabs .runner-tab,.ide-task'):null;
  if(tab){ var w=tab.closest('.runner-tabs-wrap'); if(w){ e.preventDefault(); ideSelect(w, tab.getAttribute('data-tab')); } return; }
  var sc=e.target.closest?e.target.closest('[data-tabscroll]'):null;
  if(sc){ var bar=sc.closest('.runner-tabs-wrap').querySelector('.runner-tabs');
    bar.scrollBy({left:parseInt(sc.getAttribute('data-tabscroll'),10)*240,behavior:'smooth'});
    setTimeout(function(){ ideTabsOverflow(sc.closest('.runner-tabs-wrap')); },350); return; }
  var ct=e.target.closest?e.target.closest('[data-config-toggle]'):null;
  if(ct){ var cw=ct.closest('.runner-tabs-wrap'); var cf=cw.querySelector('[data-ide-config]');
    ideOpenConfig(cw, cf.hidden); return; }
  var sv=e.target.closest?e.target.closest('[data-cfg-save]'):null;
  if(sv){ var sw=sv.closest('.runner-tabs-wrap'), spid=sv.getAttribute('data-project');
    var nm=ideCfgName(sw); if(!nm){ var ni=sw.querySelector('[data-cfg-name]'); if(ni){ni.focus(); ni.title='Enter a config name first';} return; }
    var a=ideCollectArgs(sw);
    post('/api/projects/'+encodeURIComponent(spid)+'/configs',{name:nm,args:a}).then(function(j){
      if(j.error){ sv.title='Save failed: '+j.error; return; }
      var idx=ideAddConfigTab(sw, nm, a); ideSelect(sw, idx, true); ideTabsOverflow(sw);
      sv.title='Saved config "'+nm+'"';
    }); return; }
  var rst=e.target.closest?e.target.closest('[data-runner-reset]'):null;
  if(rst){ var rw=rst.closest('.runner-tabs-wrap'); if(rw) ideResetArgs(rw); return; }
  var ob=e.target.closest?e.target.closest('.ide-obs'):null;
  if(ob){ var ow=ob.closest('.runner-tabs-wrap'); var m=ob.getAttribute('data-observ');
    ow.setAttribute('data-stats-at','0');   // refresh stats on the next live poll tick
    ideSetObs(ow, m); return; }
  var run=e.target.closest?e.target.closest('[data-runner-run]'):null;
  if(run){ var rwrap=run.closest('.runner-tabs-wrap'); if(!rwrap) return;
    if(run.classList.contains('is-running')){ act(run,'/api/projects/'+encodeURIComponent(rwrap.getAttribute('data-project'))+'/stop',{}); }
    else { ideRun(rwrap, run, 'run'); }
    return; }
  var ap=e.target.closest?e.target.closest('[data-runner-apply]'):null;
  if(ap){ var aw=ap.closest('.runner-tabs-wrap'); if(aw){ ideRun(aw, ap, 'apply'); } return; }
});
document.addEventListener('change',function(e){
  var t=e.target;
  if(t&&t.matches&&t.matches('[data-task-select]')){
    var w=t.closest('.runner-tabs-wrap'); if(!w) return;
    if(t.value==='new'){ ideOpenConfig(w, true); var ti=w.querySelector('[data-cfg-name]'); if(ti){ti.value=''; ti.focus();}
      var cur=ideActiveTab(w); if(cur) t.value=cur.getAttribute('data-tab'); return; }
    ideSelect(w, t.value); return;
  }
  if(t&&t.matches&&t.matches('[data-autoscroll]')){
    var w2=t.closest('.runner-tabs-wrap'); if(w2){ ideRefreshLog(w2);
      var lab=w2.querySelector('.ide-autoscroll'); if(lab) lab.title='Follow new log lines (auto-scroll) ['+(t.checked?'ON':'OFF')+']'; }
  }
});
document.addEventListener('input',function(e){
  var t=e.target; if(!t||!t.getAttribute) return;
  if(t.getAttribute('data-range-for')){
    var n=t.closest('.range-wrap'); var num=n?n.querySelector('input[type=number]'):null;
    if(num) num.value=t.value;
  } else if(t.type==='number'){
    var n2=t.closest('.range-wrap'); var rng=n2?n2.querySelector('input[type=range]'):null;
    if(rng) rng.value=t.value;
  }
});
window.addEventListener('resize',function(){
  document.querySelectorAll('.ide.runner-tabs-wrap').forEach(function(w){ ideTabsOverflow(w); });
});
document.querySelectorAll('.ide.runner-tabs-wrap').forEach(function(w){
  ideTabsOverflow(w); ideLoadConfigs(w);
});
/* ---- view history: top-right panel, per-view recording, last-view memory ---- */
(function(){
  var toggle=document.getElementById('history-toggle'), panel=document.getElementById('history-panel'),
      list=document.getElementById('history-list'), clearBtn=document.getElementById('history-clear');
  var HIST_KEY='db.hist.v1';   // static mirror: history lives in localStorage
  function localHist(){
    try{ var a=JSON.parse(localStorage.getItem(HIST_KEY)||'[]'); return Array.isArray(a)?a:[]; }catch(e){ return []; }
  }
  function renderHist(items){
    if(!items.length){list.innerHTML="<li class='hist-empty'>No history yet — pages you open show up here.</li>";return;}
    list.innerHTML=items.map(function(it){
      var when=String(it.at||'').slice(0,16).replace('T',' ');
      return "<li><a href='"+escHtml(it.url||'#')+"'><span class='hist-t'>"+escHtml(it.title||it.url||'')+"</span>"
        +"<span class='hist-w'>"+escHtml(when)+"</span><span class='hist-u'>"+escHtml(it.url||'')+"</span></a></li>";
    }).join('');
  }
  function loadHist(){
    if(window.DB_STATIC){ renderHist(localHist()); return; }
    fetch('/api/history').then(function(r){return r.json();}).then(function(j){
      renderHist(j.items||[]);
    }).catch(function(){});
  }
  function openPanel(on){ if(!panel)return; panel.hidden=!on;
    if(toggle)toggle.setAttribute('aria-expanded',on?'true':'false'); if(on)loadHist(); }
  if(toggle) toggle.addEventListener('click',function(e){e.stopPropagation(); openPanel(panel.hidden);});
  var wb=document.getElementById('wb-history');
  if(wb) wb.addEventListener('click',function(e){e.stopPropagation(); openPanel(true);});
  document.addEventListener('click',function(e){ if(panel&&!panel.hidden&&!(e.target.closest&&e.target.closest('.hist-wrap'))) openPanel(false); });
  if(clearBtn) clearBtn.addEventListener('click',function(){
    if(window.DB_STATIC){ try{ localStorage.removeItem(HIST_KEY); }catch(e){} loadHist(); return; }
    fetch('/api/history/clear',{method:'POST',headers:{'Content-Type':'application/json'},body:'{}'}).then(loadHist);
  });
  /* subsection header copy-link buttons */
  document.addEventListener('click',function(e){
    var hl=e.target.closest?e.target.closest('[data-copy-link]'):null; if(!hl) return;
    e.preventDefault();
    var anchor=hl.getAttribute('data-copy-link');
    var url=location.origin+location.pathname+'#'+anchor;
    function done(){ hl.classList.add('copied'); setTimeout(function(){hl.classList.remove('copied');},1200); }
    if(navigator.clipboard&&navigator.clipboard.writeText){ navigator.clipboard.writeText(url).then(done,function(){}); }
    else{ var ta=document.createElement('textarea'); ta.value=url; document.body.appendChild(ta); ta.select();
      try{document.execCommand('copy'); done();}catch(err){} ta.remove(); }
  });
  /* last-viewed page + section (localStorage for instant restore, server log survives restarts) */
  var LV_KEY='db.lastview.v1';
  var pageTitle=(document.title||'').replace(/\s+—\s+Dev-Board$/,'');
  function postView(url,title,anchor){
    if(window.DB_STATIC){
      var items=localHist().filter(function(it){ return it.url!==url; });
      items.unshift({url:url,title:title,anchor:anchor||'',at:new Date().toISOString()});
      try{ localStorage.setItem(HIST_KEY, JSON.stringify(items.slice(0,10))); }catch(e){}
      return;
    }
    fetch('/api/history',{method:'POST',headers:{'Content-Type':'application/json'},
      body:JSON.stringify({url:url,title:title,anchor:anchor||''})}).catch(function(){});
  }
  try{ localStorage.setItem(LV_KEY, JSON.stringify({url:location.pathname+location.search+(location.hash||''),
    title:pageTitle, at:new Date().toISOString()})); }catch(e){}
  postView(location.pathname+location.search, pageTitle);
  /* doc pages: remember the active section (scroll-spy link) */
  if(document.querySelector('.toc-rail')){
    var lastAnchor='';
    setInterval(function(){
      var a=document.querySelector('.toc-rail a.active');
      if(!a) return;
      var anchor=a.getAttribute('data-anchor')||'';
      if(!anchor || anchor===lastAnchor) return;
      lastAnchor=anchor;
      var txt=(a.textContent||'').trim();
      var u=location.pathname+'#'+anchor;
      var title=pageTitle+(txt?' § '+txt:'');
      try{ localStorage.setItem(LV_KEY, JSON.stringify({url:u, title:title, anchor:anchor, at:new Date().toISOString()})); }catch(e){}
      postView(u, title, anchor);
    }, 1200);
  }
})();
})();
</script>
"""


# ---- view history (persisted next to the server binary, survives restarts) ----
_HISTORY_LOCK = threading.Lock()
_HISTORY_MAX = 10   # history keeps at most 10 recent views


def _history_path():
    return _app_dir() / "view_history.json"


def load_history():
    try:
        data = json.loads(_history_path().read_text(encoding="utf-8"))
        return data if isinstance(data, list) else []
    except (OSError, ValueError):
        return []


def record_view(url, title="", anchor=""):
    """Record a viewed page in the persistent history log. Consecutive repeat
    views of the same URL update the top entry instead of duplicating it."""
    url = str(url or "").strip()[:500]
    if not url.startswith("/"):
        return None
    item = {"url": url, "title": str(title or url)[:200],
            "anchor": str(anchor or "")[:200],
            "at": datetime.now().astimezone().isoformat(timespec="seconds")}
    with _HISTORY_LOCK:
        items = load_history()
        # content + subsection URL is the key: one entry per URL#anchor,
        # re-visiting moves it to the top (no duplicate subsection entries)
        items = [it for it in items if it.get("url") != item["url"]]
        items.insert(0, item)
        del items[_HISTORY_MAX:]
        try:
            _history_path().write_text(json.dumps(items, ensure_ascii=False, indent=1),
                                       encoding="utf-8")
        except OSError:
            pass
    return item


def clear_history():
    with _HISTORY_LOCK:
        try:
            _history_path().write_text("[]", encoding="utf-8")
        except OSError:
            pass


# ---- saved run configs (named arg sets per project, persisted next to exe) ----
_CONFIGS_LOCK = threading.Lock()


def _configs_path():
    return _app_dir() / "run_configs.json"


def _load_all_configs():
    try:
        data = json.loads(_configs_path().read_text(encoding="utf-8"))
        return data if isinstance(data, dict) else {}
    except (OSError, ValueError):
        return {}


def load_run_configs(pid):
    return _load_all_configs().get(pid, [])


def save_run_config(pid, name, args):
    """Save (or overwrite by name) a named argument config for a project."""
    name = str(name or "").strip()[:60]
    if not name or any(c in name for c in "\r\n\x00"):
        raise ProjectError("config name required (1-60 chars, single line)")
    clean = {}
    for k, v in (args or {}).items():
        if isinstance(v, bool) or isinstance(v, (int, float)):
            clean[str(k)] = v
        elif v is not None:
            clean[str(k)] = str(v)[:300]
    entry = {"name": name, "args": clean,
             "at": datetime.now().astimezone().isoformat(timespec="seconds")}
    with _CONFIGS_LOCK:
        allc = _load_all_configs()
        items = [it for it in allc.get(pid, []) if it.get("name") != name]
        items.insert(0, entry)
        allc[pid] = items[:50]
        try:
            _configs_path().write_text(json.dumps(allc, ensure_ascii=False, indent=1),
                                       encoding="utf-8")
        except OSError:
            pass
    return entry


def delete_run_config(pid, name):
    with _CONFIGS_LOCK:
        allc = _load_all_configs()
        allc[pid] = [it for it in allc.get(pid, []) if it.get("name") != name]
        try:
            _configs_path().write_text(json.dumps(allc, ensure_ascii=False, indent=1),
                                       encoding="utf-8")
        except OSError:
            pass


def _project_card(index, p):
    """Slim project card header (title, kind chip, status, Open UI, copy/open
    folder). Used only through _project_runner_block(), which appends the IDE
    runner — all inline pill/log/argument markup lives in the runner."""
    pid = p["id"]
    pid_e = html.escape(pid)
    st = p["status"]
    app = p.get("app") or p["kind"]
    is_server = app == "app-be" and not p["self"]
    running = is_server and st["state"] in ("running", "running-external")
    copy_open = (f"<button class='pm-btn ghost' data-copy='{html.escape(p.get('abs_dir', ''), quote=True)}' "
                 f"title='Copy path' aria-label='Copy path'>{icon('copy')}</button>"
                 f"<button class='pm-btn ghost' data-pm='open' data-project='{pid_e}' "
                 f"data-target='dir' title='Open folder' aria-label='Open folder'>{icon('folder')}</button>")
    open_link = (f"<a class='pm-open{' off' if not running else ''}' id='open-{pid_e}' "
                 f"data-open-for='{pid_e}' "
                 f"href='{html.escape(st.get('url') or p['url'] or '#')}' "
                 f"target='_blank' rel='noopener' title='Open UI' aria-label='Open UI' "
                 f"aria-disabled='{'false' if running else 'true'}'>{icon('external')}</a>"
                 if p["url"] else "")
    app_chip_html = ("" if app == p["kind"] else
                     f"<span class='kind-chip' title='App type'>{html.escape(app)}</span>")
    conflict = p.get("port_conflict") or []
    conflict_html = (f"<span class='kind-chip' style='border-color:#f59e0b;color:#fbbf24' "
                     f"title='Port {p.get('port')} also used by {html.escape(', '.join(conflict))}'>"
                     f"⚠ port {p.get('port')} clash</span>") if conflict else ""
    port_html = (f"<span class='kind-chip' title='Port ({p.get('port_source') or 'derived'})'>:{p.get('port')}</span>"
                 if p.get("port") else "")
    status_html = (f"<span class='pm-status {html.escape(st['state'])}' id='status-{pid_e}'>"
                   f"{html.escape(st['state'])}</span>"
                   if (app == "app-be" or p["kind"] in ("job", "firmware")) else "")
    return (
        f"<div class='proj' data-project='{pid_e}' data-app='{html.escape(app)}'>"
        f"<div class='proj-head'><h3><a class='proj-link' href='/project/{pid_e}'>{html.escape(p['label'])}</a></h3>"
        f"<span class='kind-chip'>{html.escape(p['kind'])}</span>{app_chip_html}{port_html}{conflict_html}"
        f"{status_html}{open_link}</div>"
        f"<p class='desc'>{html.escape(p['description'])}</p>"
        f"<span class='pdir'>{html.escape(p['dir'])}</span>"
        f"<div class='pm-msg' id='msg-{pid_e}'></div>"
        f"<div class='proj-btns'>{copy_open}</div></div>")


def _project_checks(p):
    """Normalised preflight rows: [(ok, label, detail, hint), ...]. Single
    source for the IDE runner tree and the project page Preflight list."""
    return [(bool(c.get("ok")), c.get("label") or "", c.get("detail") or "",
             c.get("hint") or "") for c in p.get("preflight", [])]


def _project_runner_block(index, p):
    """THE single project block for every view: home launchpad, /project/<id>
    and /workspace/<id> overview all call this — slim project card + the
    reference-format IDE runner. Never hand-roll a project card or runner
    markup elsewhere; change this function instead."""
    return _project_card(index, p) + _runner_tabs(p)


def projects_section(index):
    mgr = index.manager
    parts = ["<section id='projects'><h2>Projects — launchpad</h2>",
             "<p style='color:var(--muted);font-size:13.5px'>Every computer-runnable "
             "sub-project shares one interface: a published command, named presets, and "
             "typed arguments mirroring the program's own flags. Start/stop here, or "
             "drive it from <code>/api/projects</code>. See "
             "<a href='/doc/software-07-project-manager'>Project manager doc</a>.</p>"]
    cur_group = None
    for p in sorted(mgr.all_public(), key=lambda x: x.get("dir", "")):
        group = (p.get("dir", "").split("/")[0] or "(root)") + "/"
        if group != cur_group:
            cur_group = group
            parts.append(f"<h3 class='proj-group'>{html.escape(group)}</h3>")
        parts.append(_project_runner_block(index, p))
    parts.append("</section>")
    return "".join(parts)


def _ide_arg_field(spec):
    """Argument control for the IDE runner pane: enum -> select, bool ->
    checkbox flag, number with min+max -> range slider + numeric input,
    everything else -> text/number input. All values are tracked server-side
    by manager._validate_value; defaults restore via data-default."""
    name = html.escape(spec["name"], quote=True)
    help_html = f"<small>{html.escape(spec.get('help', ''))}</small>" if spec.get("help") else ""
    label = html.escape(spec.get("flag") or spec["name"])
    typ = spec.get("type", "string")
    if typ == "bool":
        dflt = "1" if spec.get("default") else "0"
        return (f"<label class='chk'><input type='checkbox' name='{name}' data-default='{dflt}'"
                f"{' checked' if spec.get('default') else ''}> {label}{help_html}</label>")
    if typ == "enum":
        opts = "".join(
            f"<option{' selected' if c == spec.get('default') else ''}>{html.escape(c)}</option>"
            for c in spec.get("choices", []))
        return f"<label>{label}{help_html}<select name='{name}' data-default='{html.escape(str(spec.get('default', '')), quote=True)}'>{opts}</select></label>"
    val = "" if spec.get("default") is None else html.escape(str(spec.get("default")), quote=True)
    if typ == "number" and "min" in spec and "max" in spec:
        step = spec.get("step", 1)
        return (f"<label>{label}{help_html}<span class='range-wrap'>"
                f"<input type='range' min='{spec['min']}' max='{spec['max']}' step='{step}' value='{val}' "
                f"data-range-for='{name}' aria-label='{name} slider'>"
                f"<input type='number' name='{name}' min='{spec['min']}' max='{spec['max']}' step='{step}' "
                f"value='{val}' data-default='{val}' style='width:86px'>"
                f"</span></label>")
    itype = "number" if typ == "number" else "text"
    step = ' step="any"' if typ == "number" else ""
    return (f"<label>{label}{help_html}<input type='{itype}' name='{name}' value='{val}'{step} "
            f"data-default='{val}'></label>")


def _runner_tabs(p):
    """IDE executable runner (reference layout, icon-first): top task tabs
    (preset tasks = named run configs; saved custom configs are appended by
    JS via /api/projects/<id>/configs) with overflow scroll buttons + config
    gear -> toolbar with a single Run/Stop toggle, status glyph and task
    dropdown -> left tree (Scan Board checks, Executable + args) -> right
    pane with command box, hidden config editor (name + args + save/apply),
    console header with observability mode icons (logs / process / io / net)
    and the console / stats area."""
    pid_e = html.escape(p["id"])
    tabs = []  # (label, command, slot, action, preset_id)
    for pr in p.get("presets", []):
        tabs.append((pr.get("label") or pr.get("id") or "preset",
                     pr.get("command") or pr.get("error") or "(unavailable)",
                     "run", "start", pr.get("id") or ""))
    if p.get("build_command"):
        tabs.append(("Build", p["build_command"], "build", "build", ""))
    if p.get("flash_command"):
        tabs.append(("Flash", p["flash_command"], "flash", "flash", ""))
    if not tabs:
        return ""
    base_cmd = p.get("command_preview") or "(project base command)"
    args_html = "".join(_ide_arg_field(s) for s in p.get("args", []))
    args_panel = args_html or "<span class='ide-noargs'>(no arguments declared for this project)</span>"
    tab_btns, opt_items = [], []
    for i, (label, cmd, slot, action, preset_id) in enumerate(tabs):
        lab = html.escape(str(label).lstrip("▶ ").strip())
        dot_key = f"{pid_e}:{html.escape(slot)}:{html.escape(preset_id)}"
        tab_btns.append(
            f"<button type='button' class='runner-tab{' active' if i == 0 else ''}' role='tab' data-tab='{i}' "
            f"data-kind='preset' data-slot='{slot}' data-action='{action}' data-preset='{html.escape(preset_id)}' "
            f"data-label='{html.escape(lab, quote=True)}' data-cmd='{html.escape(str(cmd), quote=True)}'>"
            f"<span class='runner-dot' data-runner-dot='{dot_key}'></span>{lab}</button>")
        opt_items.append(f"<option value='{i}'{' selected' if i == 0 else ''}>{lab}</option>")
    lab0 = str(tabs[0][0]).lstrip("▶ ").strip()
    lab0_e = html.escape(lab0)
    cmd0 = html.escape(str(tabs[0][1]))
    dot0 = f"{pid_e}:{tabs[0][2]}:{html.escape(tabs[0][4])}"
    return (
        f"<div class='ide runner-tabs-wrap' data-project='{pid_e}' "
        f"data-base-cmd='{html.escape(base_cmd, quote=True)}'>"
        f"<div class='ide-tabbar'>"
        f"<button type='button' class='ide-tabscroll' data-tabscroll='-1' title='Scroll tabs left' "
        f"aria-label='Scroll tabs left' hidden>{icon('chevron-left')}</button>"
        f"<div class='runner-tabs' role='tablist'>{''.join(tab_btns)}</div>"
        f"<button type='button' class='ide-tabscroll' data-tabscroll='1' title='Scroll tabs right' "
        f"aria-label='Scroll tabs right' hidden>{icon('chevron-right')}</button>"
        f"<button type='button' class='pm-btn ghost ide-iconbtn ide-cfgbtn' data-config-toggle "
        f"title='Configure arguments / save a new named run config' aria-label='Configure arguments'>{icon('gear')}</button>"
        f"</div>"
        f"<div class='ide-toolbar'>"
        f"<button type='button' class='pm-btn ide-iconbtn pm-run pm-stop' data-runner-run data-project='{pid_e}' "
        f"title='Run selected task - {html.escape(str(tabs[0][1]), quote=True)}' aria-label='Run'>"
        f"<span class='ic-play'>{icon('play')}</span><span class='ic-stop' hidden>{icon('stop')}</span></button>"
        f"<span class='ide-badge' data-ide-badge='{pid_e}' title='Status: idle' aria-label='Status: idle'>○</span>"
        f"<span class='ide-timer' data-ide-timer title='Elapsed run time'>—</span>"
        f"<span class='ide-select-wrap' title='Select task / run config'>{icon('list')}"
        f"<select class='ide-task-select' data-task-select aria-label='Task'>{''.join(opt_items)}"
        f"<option value='new'>+ New config...</option></select></span>"
        f"</div>"
        f"<div class='ide-body'>"
        f"<section class='ide-main'>"
        f"<div class='ide-cmdbox'><span class='ide-cmd-prefix' title='Executable path &amp; command run'>{icon('code')}</span>"
        f"<code data-ide-cmd>$ {cmd0}</code></div>"
        f"<div class='ide-config' data-ide-config hidden>"
        f"<label class='ide-cfgname' title='Name of this run / saved config'>{icon('tag')}"
        f"<input type='text' data-cfg-name maxlength='60' placeholder='run / config name' "
        f"value='{html.escape(lab0, quote=True)}'></label>"
        f"<div class='runner-args'>{args_panel}</div>"
        f"<div class='ide-apply-row'>"
        f"<button type='button' class='pm-btn ide-iconbtn' data-cfg-save data-project='{pid_e}' "
        f"title='Save these arguments as a named config' aria-label='Save config'>{icon('save')}</button>"
        f"<button type='button' class='pm-btn ide-iconbtn' data-runner-apply data-project='{pid_e}' "
        f"title='Apply argument values and rerun with this name' aria-label='Apply and rerun'>{icon('rotate')}</button>"
        f"<button type='button' class='pm-btn ghost ide-iconbtn' data-runner-reset data-project='{pid_e}' "
        f"title='Reset arguments to defaults' aria-label='Reset to defaults'>{icon('refresh')}</button>"
        f"</div></div>"
        f"<div class='ide-console-head'>"
        f"<span class='ide-console-msg' data-ide-console-msg title='Idle - no process running' aria-label='Idle'>○</span>"
        f"<span class='ide-console-target' data-ide-console-target title='Logs / Process / Disk IO / Network below monitor the server process dev-board launched for this project (command above) — not the browser Admin UI'>"
        f"<b>{html.escape(str(p.get('name') or pid_e))}</b> process</span>"
        f"<span class='sep'>·</span>"
        f"<span class='ide-obs-modes'>"
        f"<button type='button' class='ide-obs active' data-observ='log' title='Output console: stdout + stderr' "
        f"aria-label='Output console'>{icon('terminal')}<span class='ide-obs-lbl'>Logs</span></button>"
        f"<button type='button' class='ide-obs' data-observ='proc' title='Process: CPU, memory, elapsed — last-hour charts' "
        f"aria-label='Process stats'>{icon('activity')}<span class='ide-obs-lbl'>Process</span></button>"
        f"<button type='button' class='ide-obs' data-observ='io' title='Disk IO: read / write rates — last-hour charts' "
        f"aria-label='Disk IO'>{icon('db')}<span class='ide-obs-lbl'>Disk IO</span></button>"
        f"<button type='button' class='ide-obs' data-observ='net' title='Network connections — last-hour charts' "
        f"aria-label='Network'>{icon('globe')}<span class='ide-obs-lbl'>Network</span></button>"
        f"</span>"
        f"<span class='sep'>·</span>"
        f"<label class='ide-autoscroll' title='Follow new log lines (auto-scroll)'>"
        f"<input type='checkbox' data-autoscroll checked>{icon('expand')}</label>"
        f"</div>"
        f"<pre class='ide-console runner-log' data-ide-console></pre>"
        f"<div class='ide-stats' data-ide-stats hidden></div>"
        f"</section></div></div>")


def project_body(index, raw):
    p = index.manager.public(raw)
    pid = p["id"]
    tree = " / ".join(html.escape(s) for s in p["dir"].split("/") if s)
    crumb = (f"<p class='crumb'>projects / {tree} · "
             f"{html.escape(p['kind'])} · <a href='/#projects'>launchpad</a></p>"
             f"<p class='crumb'><code>{html.escape(p.get('abs_dir', ''))}</code></p>")
    pre_rows = "".join(
        f"<li><span class='{'ok' if ok else 'warn-pill'}'>{'✓' if ok else '✗'}</span> "
        f"<strong>{html.escape(label)}</strong> "
        f"<span style='color:var(--muted)'>{html.escape(detail)}</span>"
        + (f" — <span style='color:var(--muted)'>{html.escape(hint)}</span>" if hint else "")
        + "</li>" for ok, label, detail, hint in _project_checks(p))
    preflight = (f"<h2>Preflight — toolchain &amp; files</h2><ul>{pre_rows}</ul>"
                 if pre_rows else "")
    tools = "".join(f"<li><strong>{html.escape(t.get('name', ''))}</strong> — "
                    f"{html.escape(t.get('note', ''))}</li>" for t in p.get("toolchain", []))
    toolchain = f"<h2>Toolchain</h2><ul>{tools}</ul>" if tools else ""
    doc_links = []
    for did in p.get("docs", []):
        d = index.get(did)
        if d:
            doc_links.append(f"<li><a href='/doc/{d['id']}'>{html.escape(d['title'])}</a></li>")
    docs_html = ("<h2>Documentation</h2><ul>" + "".join(doc_links) + "</ul>") if doc_links else ""
    manifest = (f"<p class='crumb'>manifest: <code>{html.escape(p.get('manifest') or '(inline config)')}</code></p>")
    pages_btn = ""
    if pid == "dev-board":
        pages_btn = (
            "<p class='pages-sync-row'>"
            "<button type='button' class='pm-btn pages-sync-page' data-pages-sync "
            "title='Export the static docs mirror and push it to GitHub Pages (pointflick/docs-server)'>"
            f"<span class='pages-sync-ico'>{icon('upload-cloud')}</span>"
            "<span class='pages-sync-spin' aria-hidden='true'></span>"
            "<span class='pages-sync-txt'>Sync GitHub Pages</span></button> "
            "<span class='pages-sync-note'>export docs/gallery/3D viewer &rarr; push <code>pointflick/docs-server</code> "
            "&rarr; https://pointflick.github.io/docs-server/</span></p>")
    return (crumb + f"<h1>{html.escape(p['label'])}</h1>" + pages_btn + manifest
            + _project_runner_block(index, p) + preflight + toolchain + docs_html)


WS_SUBLABELS = {"ring-pcb": "Ring PCB", "pcba-fab": "Fab — PCBWay",
                "pcba-batteries": "Batteries"}
WS_TAB_LABELS = {"software": "DOC-SERVER", "dev-board": "DOC-SERVER",
                 "gesture-visualiser": "Gesture Visualiser", "ring-viewer": "Ring Viewer",
                 "rf-sim": "RF sim", "ring-router": "Ring Router",
                 "test-bmi270": "Test BMI270", "test-mtch6102": "Test MTCH6102",
                 "control-plane": "Control Plane", "shell": "Shell"}
DATE_GROUP_RE = re.compile(r"^\d{4}-\d{2}-\d{2}")


def _ws_sublabel(ws):
    return WS_SUBLABELS.get(ws["id"], ws["short"])


def _ws_file_url(ws, rel):
    return f"/workspace/{html.escape(ws['id'])}/file/{urllib.parse.quote(rel)}"


def _ws_model_url(ws, rel):
    return f"/workspace/{html.escape(ws['id'])}/model/{urllib.parse.quote(rel)}"


def _ws_tabs_html(index, ws, tab, counts):
    links = [("overview", "Overview", "grid", None),
             ("docs", "Docs", "file", counts["docs"]),
             ("files", "Files", "folder", counts["files"]),
             ("gallery", "Gallery", "image", counts["gallery"])]
    if counts["models"]:
        links.append(("models", "Models", "box", counts["models"]))
    out = ["<p class='ws-tabs'>"]
    for key, label, ic, n in links:
        cur = " class='chip ws-active'" if key == tab else " class='chip'"
        cnt = f" <b>{n}</b>" if n is not None else ""
        out.append(f"<a{cur} title='{label}' aria-label='{label}' "
                   f"href='/workspace/{html.escape(ws['id'])}?tab={key}'>"
                   f"{icon(ic)}{cnt}</a>")
    if ws["project_id"]:
        out.append(f"<a class='chip' title='Project page' aria-label='Project page' "
                   f"href='/project/{html.escape(ws['project_id'])}'>{icon('external')}</a>")
    out.append("</p>")
    return "".join(out)


def _ws_sibling_html(index, ws):
    if not ws["collection"]:
        return ""
    sibs = index.ws_collections().get(ws["collection"], [])
    if len(sibs) < 2:
        return ""
    out = ["<p class='ws-tabs'>"]
    all_ws = index.workspaces()
    for s in sibs:
        cur = " class='chip ws-active'" if s["id"] == ws["id"] else " class='chip'"
        ci = all_ws.index(s) if s in all_ws else 0
        c = SOURCE_COLORS[ci % len(SOURCE_COLORS)]
        dot = (f"<span class='dot' style='background:{c};color:{c};"
               f"margin-right:7px;vertical-align:middle'></span>")
        out.append(f"<a{cur} href='/workspace/{html.escape(s['id'])}'>{dot}"
                   f"{html.escape(_ws_sublabel(s))}</a>")
    out.append("</p>")
    return "".join(out)


def _ws_counts(index, ws, files=None):
    if files is None:
        files = index.workspace_files(ws)
    models = [f for f in files if f["ext"] in MODEL_EXTS and not f["backup"]]
    return {"docs": len(index.workspace_docs(ws)),
            "gallery": len(index.workspace_gallery(ws)),
            "files": len([f for f in files if not f["backup"]]),
            "models": len(models)}


def _group_summary(files):
    from collections import Counter
    cats = Counter(f["category"] for f in files)
    return "".join(f"<span class='chip'>{html.escape(k)} <b>{v}</b></span>"
                   for k, v in cats.most_common())


def _open_options_html(index, ws, f, doc_id=None):
    """Render resolved open-options (ORGANIZATION.yaml or extension defaults)
    as links/buttons for one file row."""
    out = []
    for opt in index.resolve_open_options(ws, f):
        if opt == "view":
            if doc_id:
                out.append(f"<a href='/doc/{doc_id}' title='View' aria-label='View'>{icon('eye')}</a>")
            elif f["ext"] == ".drawio":
                did = index.by_diagram_path.get(str((ws["root"] / f["rel"]).resolve()))
                href = f"/diagram/{did}" if did else _ws_file_url(ws, f["rel"])
                out.append(f"<a href='{href}' title='View' aria-label='View'>{icon('eye')}</a>")
            else:
                out.append(f"<a href='{_ws_file_url(ws, f['rel'])}' title='View' aria-label='View'>{icon('eye')}</a>")
        elif opt == "glb-viewer":
            out.append(f"<a href='{_ws_model_url(ws, f['rel'])}' title='View 3D (GLB viewer)' aria-label='View 3D'>{icon('box')}</a>")
        elif opt == "download":
            sep = "&" if "?" in _ws_file_url(ws, f["rel"]) else "?"
            out.append(f"<a href='{_ws_file_url(ws, f['rel'])}{sep}download=1' title='Download' aria-label='Download'>{icon('download')}</a>")
        elif opt == "kicad":
            if ws["project_id"]:
                out.append(f"<button class='pm-btn ghost' style='padding:2px 10px' title='Open in KiCad' aria-label='Open in KiCad' "
                           f"data-pm='open' data-project='{html.escape(ws['project_id'])}' "
                           f"data-target='{html.escape(f['rel'], quote=True)}'>{icon('chip')}</button>")
            else:
                out.append(f"<button class='pm-btn ghost' style='padding:2px 10px' title='Open in KiCad' aria-label='Open in KiCad' "
                           f"data-wsopen='{html.escape(ws['id'])}' data-mode='open' "
                           f"data-target='{html.escape(f['rel'], quote=True)}'>{icon('chip')}</button>")
        elif opt == "explorer":
            out.append(f"<button class='pm-btn ghost' style='padding:2px 10px' title='Show in Explorer' aria-label='Show in Explorer' "
                       f"data-wsopen='{html.escape(ws['id'])}' data-mode='explorer' "
                       f"data-target='{html.escape(f['rel'], quote=True)}'>{icon('folder')}</button>")
        elif opt == "open":
            out.append(f"<button class='pm-btn ghost' style='padding:2px 10px' title='Open' aria-label='Open' "
                       f"data-wsopen='{html.escape(ws['id'])}' data-mode='open' "
                       f"data-target='{html.escape(f['rel'], quote=True)}'>{icon('external')}</button>")
    return " · ".join(out)


def _org_note_html(index, ws, dir_rel):
    org = index.workspace_orgs(ws)["orgs"].get(dir_rel)
    if not org:
        return ""
    bits = []
    if org.get("title"):
        bits.append(f"<b>{html.escape(str(org['title']))}</b>")
    if org.get("role"):
        bits.append(f"<span class='kind-chip'>{html.escape(str(org['role']))}</span>")
    desc = org.get("description") or org.get("summary")
    if desc:
        bits.append(html.escape(str(desc)))
    return f"<div class='org-note'>{' · '.join(bits)}</div>" if bits else ""


def _key_files_html(index, ws, dir_rel, org):
    """Key-file chips from an ORGANIZATION.yaml (paths relative to its folder)."""
    entries = org.get("key_files") or org.get("key-files") or []
    if not isinstance(entries, list) or not entries:
        return ""
    chips = []
    for e in entries:
        if isinstance(e, str):
            e = {"path": e}
        if not isinstance(e, dict):
            continue
        label = e.get("label") or Path(str(e.get("path", "?"))).name
        if e.get("doc"):
            d = index.get(str(e["doc"]))
            if d:
                chips.append(f"<a class='chip' href='/doc/{d['id']}'>{html.escape(label)}</a>")
            continue
        path = str(e.get("path") or "")
        rel = path if dir_rel == "." else f"{dir_rel}/{path}"
        role = f" ({html.escape(str(e['role']))})" if e.get("role") else ""
        if (ws["root"] / rel).exists():
            chips.append(f"<a class='chip' href='{_ws_file_url(ws, rel)}'>"
                         f"{html.escape(label)}{role}</a>")
        else:
            chips.append(f"<span class='chip'>{html.escape(label)}{role} ⚠ missing</span>")
    return f"<div class='chips org-keys'>{''.join(chips)}</div>" if chips else ""


OPTION_LABELS = {"view": ("eye", "View"), "glb-viewer": ("box", "View 3D"),
                 "kicad": ("chip", "KiCad"), "download": ("download", "Download"),
                 "explorer": ("folder", "Explorer"), "open": ("external", "Open")}


def _folder_actions_html(index, ws, files, doc_ids):
    """When several files in a folder share an open-option, present it once
    as a dropdown listing those files. Project workspaces also get a
    Backend/UI dropdown (start presets, build/flash/stop, Open UI)."""
    by_opt = {}
    for f in files:
        for opt in index.resolve_open_options(ws, f):
            by_opt.setdefault(opt, []).append(f)
    parts = []
    for opt in ("view", "glb-viewer", "kicad", "download", "explorer", "open"):
        fl = by_opt.get(opt)
        if not fl:
            continue
        items = []
        for f in fl[:40]:
            if opt == "view":
                did = doc_ids.get(f["rel"])
                href = f"/doc/{did}" if did else _ws_file_url(ws, f["rel"])
                items.append(f"<li><a href='{href}'>{html.escape(f['name'])}</a></li>")
            elif opt == "glb-viewer":
                items.append(f"<li><a href='{_ws_model_url(ws, f['rel'])}'>{html.escape(f['name'])}</a></li>")
            elif opt == "download":
                items.append(f"<li><a href='{_ws_file_url(ws, f['rel'])}?download=1'>{html.escape(f['name'])}</a></li>")
            elif opt == "kicad" and ws["project_id"]:
                items.append(f"<li><button class='pm-btn ghost' style='padding:2px 10px' "
                             f"data-pm='open' data-project='{html.escape(ws['project_id'])}' "
                             f"data-target='{html.escape(f['rel'], quote=True)}'>{html.escape(f['name'])}</button></li>")
            else:
                items.append(f"<li><button class='pm-btn ghost' style='padding:2px 10px' "
                             f"data-wsopen='{html.escape(ws['id'])}' "
                             f"data-mode='{'explorer' if opt == 'explorer' else 'open'}' "
                             f"data-target='{html.escape(f['rel'], quote=True)}'>{html.escape(f['name'])}</button></li>")
        extra = f"<li><span class='meta'>+{len(fl) - 40} more below</span></li>" if len(fl) > 40 else ""
        ic, label = OPTION_LABELS[opt]
        parts.append(
            f"<details class='act-drop'><summary title='{label} ({len(fl)} files)'>"
            f"{icon(ic)} <b>{len(fl)}</b> ▾</summary>"
            f"<ul>{''.join(items)}{extra}</ul></details>")
    if ws["project_id"]:
        raw = index.manager.projects.get(ws["project_id"])
        if raw:
            p = index.manager.public(raw)
            pid = html.escape(p["id"])
            app = p.get("app") or p["kind"]
            if app == "app-be" and not p["self"]:
                # server apps: play / stop toggle + greyed Open UI (app-be only)
                running = p["status"]["state"] in ("running", "running-external")
                btns = ""
                for pr in p["presets"]:
                    lab = html.escape(pr["label"].lstrip("▶ ").strip())
                    btns += (f"<li><button class='pm-btn pm-run' data-pm='start' data-project='{pid}' "
                             f"data-preset='{html.escape(pr['id'])}' title='Play: {lab}' aria-label='Play: {lab}'"
                             f"{' hidden' if running else ''}>{icon('play')} <span>{lab}</span></button></li>")
                btns += (f"<li><button class='pm-btn danger pm-stop' data-pm='stop' data-project='{pid}' "
                         f"title='Stop' aria-label='Stop'{'' if running else ' hidden'}>{icon('stop')}</button></li>")
                if p.get("url"):
                    btns += (f"<li><a href='{html.escape(p['url'])}' target='_blank' "
                             f"class='pm-open{' off' if not running else ''}' "
                             f"data-open-for='{pid}' title='Open UI' aria-label='Open UI' "
                             f"aria-disabled='{'false' if running else 'true'}' rel='noopener'>{icon('external')}</a></li>")
                parts.append(
                    f"<details class='act-drop'><summary title='Server (app-be): play / stop / open UI'>{icon('server')} ▾</summary>"
                    f"<ul>{btns}</ul></details>")
            elif not p["self"] and (p["presets"] or p.get("build_command") or p.get("flash_command")):
                # desktop / job / firmware: launch presets + stop (auto-stop
                # on a new command is handled manager-side)
                btns = ""
                for pr in p["presets"]:
                    lab = html.escape(pr["label"].lstrip("▶ ").strip())
                    btns += (f"<li><button class='pm-btn pm-preset' data-pm='start' data-project='{pid}' "
                             f"data-preset='{html.escape(pr['id'])}' "
                             f"title='{html.escape(pr.get('command') or lab, quote=True)}'>{icon('play')} <span>{lab}</span></button></li>")
                btns += (f"<li><button class='pm-btn danger pm-stop' data-pm='stop' data-project='{pid}' "
                         f"title='Stop running command' aria-label='Stop' hidden>{icon('stop')}</button></li>")
                if p.get("build_command") and p.get("kind") == "firmware":
                    btns += f"<li><button class='pm-btn ghost' data-pm='build' data-project='{pid}' title='{html.escape(p['build_command'], quote=True)}' aria-label='Build'>{icon('tool')}</button></li>"
                if p.get("flash_command"):
                    btns += f"<li><button class='pm-btn ghost' data-pm='flash' data-project='{pid}' title='{html.escape(p['flash_command'], quote=True)}' aria-label='Flash'>{icon('zap')}</button></li>"
                if btns:
                    licon = "chip" if app == "app-desktop" else "tool"
                    parts.append(
                        f"<details class='act-drop'><summary title='{html.escape(app)} launch options'>{icon(licon)} ▾</summary>"
                        f"<ul>{btns}</ul></details>")
    return f"<div class='act-drops'>{''.join(parts)}</div>" if parts else ""


def _doc_ids_for(index, ws, files):
    by_path = {d["_path"].lower(): d["id"] for d in index.all_docs()}
    out = {}
    for f in files:
        did = by_path.get(str(ws["root"] / f["rel"]).lower())
        if did:
            out[f["rel"]] = did
    return out


def _ws_files_html(index, ws, files):
    by_path = {d["_path"].lower(): d["id"] for d in index.all_docs()}
    root_res = str(ws["root"]).lower()
    orgs = index.workspace_orgs(ws)["orgs"]
    groups = {}
    for f in files:
        groups.setdefault(f["group"], []).append(f)

    def gkey(g):
        if g == ".":
            return (0, "")
        if g == "__backup__":
            return (3, "")
        if DATE_GROUP_RE.search(g):
            return (1, "¬" + g)  # descending within dated groups via reverse below
        return (2, g)

    dated = sorted([g for g in groups if DATE_GROUP_RE.search(g)], reverse=True)
    rest = sorted(g for g in groups if g != "." and g != "__backup__"
                  and not DATE_GROUP_RE.search(g))
    order = (["."] if "." in groups else []) + dated + rest + \
        (["__backup__"] if "__backup__" in groups else [])
    parts = []
    for gi, g in enumerate(order):
        gfiles = groups[g]
        backup = g == "__backup__"
        title = ("Backups / superseded" if backup else
                 "Root files" if g == "." else g)
        open_attr = "" if backup else " open"
        org = orgs.get(g) if not backup else None
        org_ref = (f"<button class='pm-btn ghost' style='padding:2px 10px' "
                   f"data-org-refresh='{html.escape(ws['id'])}' "
                   f"data-dir='{html.escape(g, quote=True)}' "
                   f"title='Refresh org (this folder + nested)' aria-label='Refresh org cache'>"
                   f"{icon('refresh')}</button>") if not backup else ""
        parts.append(
            f"<details class='ws-group'{open_attr} id='grp-{slug(title)}'>"
            f"<summary><strong>{html.escape(title)}</strong> "
            f"<span class='meta'>{len(gfiles)} file(s)</span> "
            f"<span class='chips'>{_group_summary(gfiles)}</span> {org_ref}</summary>"
            f"{_org_note_html(index, ws, g) if org else ''}"
            f"{_key_files_html(index, ws, g, org) if org else ''}"
            f"{_folder_actions_html(index, ws, gfiles, _doc_ids_for(index, ws, gfiles)) if not backup else ''}<table>"
            f"<thead><tr><th title='File'>{icon('file')}</th><th title='Category'>{icon('tag')}</th>"
            f"<th title='Size'>{icon('db')}</th><th title='Updated'>{icon('clock')}</th>"
            f"<th title='Open options'>{icon('pointer')}</th></tr></thead><tbody>")
        for f in gfiles:
            badges = ""
            if f["master"]:
                badges += " <span class='kind-chip'>MASTER</span>"
            if f["backup"]:
                badges += " <span class='kind-chip'>backup</span>"
            doc_id = by_path.get((root_res + "/" + f["rel"].replace("/", "\\")).lower()) \
                or by_path.get(str(ws["root"] / f["rel"]).lower())
            if doc_id:
                link = f"<a href='/doc/{doc_id}'>{html.escape(f['name'])}</a>"
            else:
                link = f"<a href='{_ws_file_url(ws, f['rel'])}'>{html.escape(f['name'])}</a>"
            acts = _open_options_html(index, ws, f, doc_id)
            parts.append(
                f"<tr><td>{link}{badges}<br><span class='meta'>{html.escape(f['rel'])}</span></td>"
                f"<td>{html.escape(f['category'])}</td><td>{f['bytes'] // 1024} KB</td>"
                f"<td>{html.escape(f['mtime'][:10])}</td><td>{acts}</td></tr>")
        parts.append("</tbody></table></details>")
    return "".join(parts)


def workspace_body(index, wsid, tab="overview"):
    cols = index.ws_collections()
    if wsid in cols:
        sibs = cols[wsid]
        parts = [f"<p class='crumb'>{html.escape(wsid)}/ collection</p>",
                 f"<h1>{html.escape(wsid.upper())}</h1>",
                 "<p style='color:var(--muted)'>Sibling workspaces in this folder — "
                 "pick one (each has its own Overview / Docs / Files / Gallery tabs).</p>"
                 "<div class='cards'>"]
        for s in sibs:
            docs = index.workspace_docs(s)
            gal = index.workspace_gallery(s)
            parts.append(
                f"<a class='card' href='/workspace/{html.escape(s['id'])}'>"
                f"<span class='eyebrow'>{html.escape(s['root_rel'])}</span>"
                f"<span class='ctitle'>{html.escape(_ws_sublabel(s))}</span>"
                f"<span class='cmeta'>{html.escape(s['kind'])} · {len(docs)} docs · "
                f"{len(gal)} gallery images</span></a>")
        return "".join(parts) + "</div>"
    ws = index.get_workspace(wsid)
    if not ws:
        return None
    files_all = index.workspace_files(ws)
    files = [f for f in files_all if not f["backup"]]
    backups = [f for f in files_all if f["backup"]]
    counts = _ws_counts(index, ws, files)
    counts["files"] = len(files)
    crumb = (f"<p class='crumb'>{html.escape(ws['root_rel'])} · "
             f"{html.escape(ws['kind'])} · workspace</p>")
    head = (f"<h1>{html.escape(ws['label'])}</h1>"
            f"<div class='chips'>"
            f"<span class='chip'><b>{counts['docs']}</b> docs</span>"
            f"<span class='chip'><b>{counts['files']}</b> files</span>"
            f"<span class='chip'><b>{counts['gallery']}</b> gallery images</span>"
            f"<span class='chip'><b>{counts['models']}</b> models</span></div>"
            f"<p class='crumb'><code>{html.escape(str(ws['root']))}</code></p>")
    tabs = _ws_sibling_html(index, ws) + _ws_tabs_html(index, ws, tab, counts)
    if tab == "docs":
        docs = index.workspace_docs(ws)
        if docs:
            cards = "".join(
                f"<a class='card' href='/doc/{d['id']}'>"
                f"<span class='eyebrow'>{html.escape(d['source_label'])}</span>"
                f"<span class='ctitle'>{html.escape(d['title'])}</span>"
                f"<span class='cmeta'>{d['words']} words · {html.escape(d['relpath'])}</span></a>"
                for d in docs)
            body = f"<div class='cards'>{cards}</div>"
        else:
            body = "<p>No swept docs in this workspace yet.</p>"
        return crumb + head + tabs + body
    if tab == "gallery":
        gal = index.workspace_gallery(ws)
        if gal:
            body = "<div class='gal-grid'>" + "".join(_gal_figure(g) for g in gal) + "</div>"
        else:
            body = "<p>No gallery images under this workspace root.</p>"
        return crumb + head + tabs + body
    if tab == "files":
        if files_all:
            regrouped = []
            for f in files:
                regrouped.append(f)
            for f in backups:
                bf = dict(f)
                bf["group"] = "__backup__"
                regrouped.append(bf)
            body = _ws_files_html(index, ws, regrouped)
        else:
            body = "<p>No files found (or workspace root is missing).</p>"
        return crumb + head + tabs + body
    if tab == "models":
        models = [f for f in files if f["ext"] in MODEL_EXTS]
        if models:
            cards = []
            for f in models:
                view = (f"<a class='card' href='{_ws_model_url(ws, f['rel'])}'>"
                        f"<span class='eyebrow'>3D viewer</span>") if f["ext"] == ".glb" \
                    else f"<a class='card' href='{_ws_file_url(ws, f['rel'])}'>"
                cards.append(
                    f"{view}<span class='ctitle'>{html.escape(f['name'])}</span>"
                    f"<span class='cmeta'>{html.escape(f['category'])} · "
                    f"{f['bytes'] // 1024} KB · {html.escape(f['rel'])}</span></a>")
            body = "<div class='cards'>" + "".join(cards) + "</div>"
        else:
            body = "<p>No 3D model files (.glb/.stl/.step/.FCStd…) in this workspace.</p>"
        return crumb + head + tabs + body
    # overview tab
    parts = [crumb, head, tabs]
    orgs_all = index.workspace_orgs(ws)
    root_org = orgs_all["orgs"].get(".")
    if orgs_all["errors"]:
        parts.append(f"<p class='crumb'>⚠ ORGANIZATION.yaml parse errors: "
                     f"{html.escape('; '.join(orgs_all['errors']))}</p>")
    if root_org:
        parts.append("<h2>Organization</h2>"
                     + _org_note_html(index, ws, ".")
                     + _key_files_html(index, ws, ".", root_org)
                     + (f"<p><button class='pm-btn ghost' data-org-refresh='{html.escape(ws['id'])}' "
                        f"data-dir='.' title='Refresh org cache (this folder + nested)' aria-label='Refresh org cache'>"
                        f"{icon('refresh')}</button></p>"))
    # generic comparison table: depth-1 child folders carrying `compare:` metadata
    child_orgs = [(d, o) for d, o in orgs_all["orgs"].items()
                  if d != "." and "/" not in d and isinstance(o.get("compare"), dict)]
    if len(child_orgs) >= 2:
        child_orgs.sort()
        keys, seen = [], set()
        for _, o in child_orgs:
            for k in o["compare"]:
                if k not in seen and k != "vendor":
                    seen.add(k)
                    keys.append(k)
        keys.sort(key=lambda k: ({"cell_model": 0, "capacity_mah": 1}.get(k, 5), k))
        rows = ["<thead><tr><th>Folder</th>" +
                "".join(f"<th>{html.escape(k)}</th>" for k in keys) +
                "<th>Key files</th></tr></thead><tbody>"]
        for d, o in child_orgs:
            comp = o["compare"]
            label = comp.get("vendor") or o.get("title") or d
            cells = "".join(f"<td>{html.escape(str(comp.get(k, '—')))}</td>" for k in keys)
            rows.append(
                f"<tr><td><a href='/workspace/{html.escape(ws['id'])}?tab=files#grp-{slug(d)}'>"
                f"<b>{html.escape(str(label))}</b></a><br><span class='meta'>{html.escape(d)}</span></td>"
                f"{cells}<td>{_key_files_html(index, ws, d, o)}</td></tr>")
        parts.append("<h2>Comparison</h2><table>" + "".join(rows) + "</tbody></table>")
    masters = [f for f in files if f["master"]]
    if masters:
        rows = "".join(
            f"<tr><td><span class='kind-chip'>MASTER</span> "
            f"<a href='{_ws_file_url(ws, f['rel'])}'>{html.escape(f['name'])}</a></td>"
            f"<td>{html.escape(f['category'])}</td>"
            f"<td>{'<a href=' + _ws_model_url(ws, f['rel']) + '>View 3D</a>' if f['ext'] == '.glb' else ''}</td></tr>"
            for f in masters)
        parts.append("<h2>Master files (non-backup)</h2><table><thead><tr>"
                     "<th>File</th><th>Category</th><th></th></tr></thead>"
                     f"<tbody>{rows}</tbody></table>")
    if ws["project_id"]:
        raw = index.manager.projects.get(ws["project_id"])
        if raw:
            p = index.manager.public(raw)
            parts.append(_project_runner_block(index, p))
    elif ws["description"]:
        parts.append(f"<p>{html.escape(ws['description'])}</p>")
    if ws["note"]:
        parts.append(f"<p style='color:var(--muted)'>{html.escape(ws['note'])}</p>")
    dated = sorted({f["group"] for f in files
                    if DATE_GROUP_RE.search(f["group"])}, reverse=True)
    if dated:
        chips = "".join(
            f"<a class='chip' href='/workspace/{html.escape(ws['id'])}?tab=files#grp-{slug(g)}'>"
            f"{html.escape(g)}</a>" for g in dated)
        parts.append(f"<h2>Dated groups</h2><div class='chips'>{chips}</div>")
    models = [f for f in files if f["ext"] in MODEL_EXTS][:6]
    if models:
        links = "".join(
            f"<li><a href='{_ws_model_url(ws, f['rel']) if f['ext'] == '.glb' else _ws_file_url(ws, f['rel'])}'>"
            f"{html.escape(f['name'])}</a> <span class='meta'>{f['bytes'] // 1024} KB</span></li>"
            for f in models)
        parts.append(f"<h2>Models</h2><ul>{links}</ul>")
    docs = index.workspace_docs(ws)[:8]
    if docs:
        links = "".join(f"<li><a href='/doc/{d['id']}'>{html.escape(d['title'])}</a></li>"
                        for d in docs)
        parts.append(f"<h2>Docs</h2><ul>{links}</ul>"
                     f"<p><a href='/workspace/{html.escape(ws['id'])}?tab=docs'>All docs →</a></p>")
    return "".join(parts)


def model_body(index, ws, rel):
    views = "".join(
        f"<button type='button' class='qv-btn view-{c} glb-view' data-glbview='{v}' title='{t}'>{lab}</button>"
        for v, c, lab, t in [
            ("x", "xp", "+X", "View from +X (right)"), ("-x", "xn", "−X", "View from −X (left)"),
            ("y", "yp", "+Y", "View from +Y (top)"), ("-y", "yn", "−Y", "View from −Y (bottom)"),
            ("z", "zp", "+Z", "View from +Z (front)"), ("-z", "zn", "−Z", "View from −Z (back)"),
            ("home", "", "⌂", "Reset to home view")])
    pans = "".join(
        f"<button type='button' class='qv-btn' data-glbpan='{v}' title='{t}'>{lab}</button>"
        for v, lab, t in [
            ("-x", "−X⇤", "Translate centre −X"), ("x", "+X⇥", "Translate centre +X"),
            ("-y", "−Y⇤", "Translate centre −Y"), ("y", "+Y⇥", "Translate centre +Y"),
            ("-z", "−Z⇤", "Translate centre −Z"), ("z", "+Z⇥", "Translate centre +Z")])
    return (f"<p class='crumb'>{html.escape(ws['root_rel'])} / {html.escape(rel)}</p>"
            f"<h1>{html.escape(Path(rel).name)}</h1>"
            f"<p style='color:var(--muted)'>Drag to orbit · wheel to zoom · "
            f"double-click to reset. "
            f"<a href='{_ws_file_url(ws, rel)}'>Download .glb</a></p>"
            f"<div class='viewport-quickviews glb-quickviews' role='group' aria-label='Quick camera views and translations'>"
            f"<span class='qv-group' role='group' aria-label='Preset camera views'>{views}</span>"
            f"<span class='qv-sep' aria-hidden='true'></span>"
            f"<span class='qv-group' role='group' aria-label='Translate model centre'>{pans}</span>"
            f"</div>"
            f"<canvas id='glb-canvas' width='920' height='560' "
            f"data-src='{_ws_file_url(ws, rel)}' "
            f"style='width:100%;height:auto;aspect-ratio:920/560;display:block;background:#87ceeb;border:1px solid var(--border);border-radius:14px;touch-action:none'></canvas>"
            f"<p id='glb-info' class='crumb'>loading…</p>")


GLB_JS = r"""
<script>
(function(){
"use strict";
function mat4Mul(a,b){var o=new Float32Array(16);for(var c=0;c<4;c++)for(var r=0;r<4;r++){var s=0;for(var k=0;k<4;k++)s+=a[k*4+r]*b[c*4+k];o[c*4+r]=s;}return o;}
function compose(t,q,s){
  var x=q[0],y=q[1],z=q[2],w=q[3],x2=x+x,y2=y+y,z2=z+z;
  var xx=x*x2,xy=x*y2,xz=x*z2,yy=y*y2,yz=y*z2,zz=z*z2,wx=w*x2,wy=w*y2,wz=w*z2;
  var m=new Float32Array(16);
  m[0]=(1-(yy+zz))*s[0];m[1]=(xy+wz)*s[0];m[2]=(xz-wy)*s[0];m[3]=0;
  m[4]=(xy-wz)*s[1];m[5]=(1-(xx+zz))*s[1];m[6]=(yz+wx)*s[1];m[7]=0;
  m[8]=(xz+wy)*s[2];m[9]=(yz-wx)*s[2];m[10]=(1-(xx+yy))*s[2];m[11]=0;
  m[12]=t[0];m[13]=t[1];m[14]=t[2];m[15]=1;
  return m;
}
function xform(m,v){return [m[0]*v[0]+m[4]*v[1]+m[8]*v[2]+m[12],
  m[1]*v[0]+m[5]*v[1]+m[9]*v[2]+m[13], m[2]*v[0]+m[6]*v[1]+m[10]*v[2]+m[14]];}
function xformN(m,v){var x=m[0]*v[0]+m[4]*v[1]+m[8]*v[2],y=m[1]*v[0]+m[5]*v[1]+m[9]*v[2],z=m[2]*v[0]+m[6]*v[1]+m[10]*v[2];
  var l=Math.hypot(x,y,z)||1;return [x/l,y/l,z/l];}
var CT={5120:Int8Array,5121:Uint8Array,5122:Int16Array,5123:Uint16Array,5125:Uint32Array,5126:Float32Array};
var NC={SCALAR:1,VEC2:2,VEC3:3,VEC4:4,MAT2:4,MAT3:9,MAT4:16};
function parseGLB(buf){
  var dv=new DataView(buf);
  if(dv.getUint32(0,true)!==0x46546C67) throw new Error("not a GLB (bad magic)");
  var total=dv.getUint32(8,true),off=12,gltf=null,bin=null;
  var td=new TextDecoder();
  while(off+8<=total){var cl=dv.getUint32(off,true),ct=dv.getUint32(off+4,true);
    if(ct===0x4E4F534A) gltf=JSON.parse(td.decode(new Uint8Array(buf,off+8,cl)));
    else if(ct===0x004E4942) bin=new Uint8Array(buf,off+8,cl);
    off+=8+cl;}
  if(!gltf) throw new Error("GLB has no JSON chunk");
  function accData(ai){
    var acc=gltf.accessors[ai],bv=gltf.bufferViews[acc.bufferView];
    var Ctor=CT[acc.componentType],nc=NC[acc.type],bpc=Ctor.BYTES_PER_ELEMENT;
    var start=(bv.byteOffset||0)+(acc.byteOffset||0),stride=bv.byteStride||nc*bpc;
    var base=bin.byteOffset+start,out=new Float32Array(acc.count*nc);
    if(stride===nc*bpc){var src=new Ctor(bin.buffer,base,acc.count*nc);
      for(var i=0;i<src.length;i++)out[i]=normVal(src[i],acc);}
    else{for(var j=0;j<acc.count;j++){var dv2=new DataView(bin.buffer,base+j*stride,nc*bpc);
      for(var k=0;k<nc;k++)out[j*nc+k]=normVal(dv2["get"+(bpc===4?"Float32":bpc===2?(acc.componentType===5123?"Uint16":"Int16"):(acc.componentType===5120?"Int8":"Uint8"))](k*bpc,true),acc);}}
    return out;
  }
  function normVal(v,acc){if(!acc.normalized)return v;
    var m={5120:-128,5121:255,5122:-32768,5123:65535}[acc.componentType];
    return m<0?Math.max(v/m,-1):v/m;}
  var palette=[[0.85,0.85,0.88],[0.75,0.55,0.45],[0.55,0.7,0.85],[0.6,0.85,0.65],[0.9,0.8,0.55],[0.8,0.65,0.85]];
  var posA=[],norA=[],colA=[],mn=[1e9,1e9,1e9],mx=[-1e9,-1e9,-1e9];
  function emissive(mesh,mat4,mi){
    var m=gltf.meshes[mesh]; if(!m)return;
    m.primitives.forEach(function(pr){
      var p=accData(pr.attributes.POSITION);
      var n=pr.attributes.NORMAL!==undefined?accData(pr.attributes.NORMAL):null;
      var idx=null;
      if(pr.indices!==undefined){var ia=accData(pr.indices);idx=new Uint32Array(ia.length);
        for(var i=0;i<ia.length;i++)idx[i]=Math.round(ia[i]);}
      else{idx=new Uint32Array(p.length/3);for(var i2=0;i2<idx.length;i2++)idx[i2]=i2;}
      var col=palette[mi%palette.length];
      if(pr.material!==undefined&&gltf.materials&&gltf.materials[pr.material]){
        var f=(gltf.materials[pr.material].pbrMetallicRoughness||{}).baseColorFactor;
        if(f)col=[f[0],f[1],f[2]];}
      for(var t=0;t<idx.length;t++){
        var vi=idx[t];
        var v=xform(mat4,[p[vi*3],p[vi*3+1],p[vi*3+2]]);
        var nv=n?xformN(mat4,[n[vi*3],n[vi*3+1],n[vi*3+2]]):[0,1,0];
        posA.push(v[0],v[1],v[2]);norA.push(nv[0],nv[1],nv[2]);colA.push(col[0],col[1],col[2]);
        for(var a=0;a<3;a++){if(v[a]<mn[a])mn[a]=v[a];if(v[a]>mx[a])mx[a]=v[a];}
      }
    });
  }
  function walk(ni,parent){
    var node=gltf.nodes[ni];
    var local=node.matrix?new Float32Array(node.matrix):
      compose(node.translation||[0,0,0],node.rotation||[0,0,0,1],node.scale||[1,1,1]);
    var world=mat4Mul(parent,local);
    if(node.mesh!==undefined)emissive(node.mesh,world,ni);
    (node.children||[]).forEach(function(c){walk(c,world);});
  }
  var I=new Float32Array([1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]);
  var roots=(gltf.scenes&&gltf.scenes[gltf.scene||0]&&gltf.scenes[gltf.scene||0].nodes)||
    gltf.nodes.map(function(_,i){return i;});
  roots.forEach(function(r){walk(r,I);});
  return {position:new Float32Array(posA),normal:new Float32Array(norA),
    color:new Float32Array(colA),vertexCount:posA.length/3,
    bounds:{min:mn,max:mx},meshCount:(gltf.meshes||[]).length};
}
function perspective(fovy,asp,near,far){var f=1/Math.tan(fovy/2),o=new Float32Array(16);
  o[0]=f/asp;o[5]=f;o[10]=(far+near)/(near-far);o[11]=-1;o[14]=2*far*near/(near-far);return o;}
function lookAt(e,c,up){var z=norm(sub(e,c)),x=norm(cross(up,z)),y=cross(z,x),o=new Float32Array(16);
  o[0]=x[0];o[1]=y[0];o[2]=z[0];o[4]=x[1];o[5]=y[1];o[6]=z[1];o[8]=x[2];o[9]=y[2];o[10]=z[2];
  o[12]=-dot(x,e);o[13]=-dot(y,e);o[14]=-dot(z,e);o[15]=1;return o;}
function sub(a,b){return [a[0]-b[0],a[1]-b[1],a[2]-b[2]];}
function cross(a,b){return [a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]];}
function dot(a,b){return a[0]*b[0]+a[1]*b[1]+a[2]*b[2];}
function norm(v){var l=Math.hypot(v[0],v[1],v[2])||1;return [v[0]/l,v[1]/l,v[2]/l];}
function init(){
  var canvas=document.getElementById('glb-canvas'); if(!canvas)return;
  var info=document.getElementById('glb-info');
  var gl=canvas.getContext('webgl',{antialias:true});
  if(!gl){info.textContent='WebGL unavailable in this browser — use Download.';return;}
  var vs='attribute vec3 aPos;attribute vec3 aNor;attribute vec3 aCol;'+
    'uniform mat4 uMVP;uniform mat4 uMV;varying vec3 vCol;varying vec3 vNor;'+
    'void main(){vCol=aCol;vNor=mat3(uMV)*aNor;gl_Position=uMVP*vec4(aPos,1.0);}';
  var fs='precision mediump float;varying vec3 vCol;varying vec3 vNor;'+
    'void main(){vec3 L=normalize(vec3(0.5,0.8,0.6));float d=max(dot(normalize(vNor),L),0.0);'+
    'vec3 c=vCol*(0.35+0.75*d);gl_FragColor=vec4(c,1.0);}';
  function sh(t,s){var o=gl.createShader(t);gl.shaderSource(o,s);gl.compileShader(o);return o;}
  var prog=gl.createProgram();gl.attachShader(prog,sh(gl.VERTEX_SHADER,vs));
  gl.attachShader(prog,sh(gl.FRAGMENT_SHADER,fs));gl.linkProgram(prog);gl.useProgram(prog);
  var loc={pos:gl.getAttribLocation(prog,'aPos'),nor:gl.getAttribLocation(prog,'aNor'),
    col:gl.getAttribLocation(prog,'aCol'),mvp:gl.getUniformLocation(prog,'uMVP'),
    mv:gl.getUniformLocation(prog,'uMV')};
  var az=0.7,el=0.45,dist=0,center=[0,0,0],radius=1,model=null;
  function buf(arr){var b=gl.createBuffer();gl.bindBuffer(gl.ARRAY_BUFFER,b);
    gl.bufferData(gl.ARRAY_BUFFER,arr,gl.STATIC_DRAW);return b;}
  var bPos,bNor,bCol;
  function resetView(){if(!model)return;radius=0;
    for(var a=0;a<3;a++)radius=Math.max(radius,model.bounds.max[a]-model.bounds.min[a]);
    center=[0,1,2].map(function(a){return (model.bounds.min[a]+model.bounds.max[a])/2;});
    dist=radius*1.9||1;}
  function draw(){
    if(!model)return;
    var asp=canvas.width/canvas.height;
    var eye=[center[0]+dist*Math.cos(el)*Math.sin(az),center[1]+dist*Math.sin(el),
      center[2]+dist*Math.cos(el)*Math.cos(az)];
    var view=lookAt(eye,center,[0,1,0]);
    var proj=perspective(0.8,asp,Math.max(dist/100,0.001),dist*20+radius*10);
    gl.uniformMatrix4fv(loc.mvp,false,mat4Mul(proj,view));
    gl.uniformMatrix4fv(loc.mv,false,view);
    gl.bindBuffer(gl.ARRAY_BUFFER,bPos);gl.enableVertexAttribArray(loc.pos);
    gl.vertexAttribPointer(loc.pos,3,gl.FLOAT,false,0,0);
    gl.bindBuffer(gl.ARRAY_BUFFER,bNor);gl.enableVertexAttribArray(loc.nor);
    gl.vertexAttribPointer(loc.nor,3,gl.FLOAT,false,0,0);
    gl.bindBuffer(gl.ARRAY_BUFFER,bCol);gl.enableVertexAttribArray(loc.col);
    gl.vertexAttribPointer(loc.col,3,gl.FLOAT,false,0,0);
    gl.clearColor(0.529,0.808,0.922,1);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);
    gl.drawArrays(gl.TRIANGLES,0,model.vertexCount);
  }
  function loop(){draw();requestAnimationFrame(loop);}
  var drag=null;
  canvas.addEventListener('pointerdown',function(e){drag={x:e.clientX,y:e.clientY};canvas.setPointerCapture(e.pointerId);});
  canvas.addEventListener('pointermove',function(e){if(!drag)return;
    az+=(e.clientX-drag.x)*0.01;el=Math.max(-1.4,Math.min(1.4,el+(e.clientY-drag.y)*0.01));
    drag={x:e.clientX,y:e.clientY};});
  canvas.addEventListener('pointerup',function(){drag=null;});
  canvas.addEventListener('wheel',function(e){e.preventDefault();
    dist=Math.max(radius*0.3,Math.min(radius*12,dist*(e.deltaY<0?0.9:1.1)));},{passive:false});
  canvas.addEventListener('dblclick',function(){az=0.7;el=0.45;resetView();});
  function setGlbView(v){
    if(v==='home'){az=0.7;el=0.45;resetView();return;}
    if(v==='x'){az=Math.PI/2;el=0;}
    else if(v==='-x'){az=-Math.PI/2;el=0;}
    else if(v==='z'){az=0;el=0;}
    else if(v==='-z'){az=Math.PI;el=0;}
    else if(v==='y'){el=1.45;}
    else if(v==='-y'){el=-1.45;}
  }
  document.querySelectorAll('[data-glbview]').forEach(function(b){
    b.addEventListener('click',function(){setGlbView(b.getAttribute('data-glbview'));});
  });
  document.querySelectorAll('[data-glbpan]').forEach(function(b){
    b.addEventListener('click',function(){
      if(!model)return;
      var t=b.getAttribute('data-glbpan'),sign=t.charAt(0)==='-'?-1:1,axis=t.replace('-',''),step=radius*0.25;
      var idx={x:0,y:1,z:2}[axis];
      if(idx!==undefined) center[idx]+=sign*step;
    });
  });
  fetch(canvas.getAttribute('data-src')).then(function(r){return r.arrayBuffer();})
    .then(function(ab){model=parseGLB(ab);bPos=buf(model.position);bNor=buf(model.normal);
      bCol=buf(model.color);resetView();gl.enable(gl.DEPTH_TEST);
      info.textContent=model.meshCount+' meshes · '+(model.vertexCount/3|0)+
        ' triangles · bounds '+model.bounds.min.map(function(v){return v.toFixed(1);}).join(',')+
        ' … '+model.bounds.max.map(function(v){return v.toFixed(1);}).join(',');loop();})
    .catch(function(e){info.textContent='failed to load GLB: '+e.message;});
}
if(typeof document!=='undefined')document.addEventListener('DOMContentLoaded',init);
if(typeof module!=='undefined'&&module.exports)module.exports={parseGLB:parseGLB};
})();
</script>
"""


def _gal_figure(g):
    return (f"<figure class='gal-item'><a href='{html.escape(g['url'])}' target='_blank' rel='noopener'>"
            f"<img loading='lazy' src='{html.escape(g['url'])}' alt='{html.escape(g['relpath'])}'></a>"
            f"<figcaption><b>{html.escape(Path(g['relpath']).name)}</b><br>{html.escape(g['relpath'])}"
            f"<br>{g['bytes'] // 1024} KB · {html.escape(g['mtime'][:10])}</figcaption></figure>")


def gallery_body(index, src_filter="", q=""):
    items = index.all_gallery()
    if src_filter:
        items = [g for g in items if g["source_id"] == src_filter]
    if q:
        items = [g for g in items if q.lower() in g["relpath"].lower()]
    chips = [f"<a class='chip' href='/gallery'>all</a>"]
    for s in index.sources:
        active = " style='background:linear-gradient(90deg,#be185d,#9333ea);color:#fff'" \
            if s["id"] == src_filter else ""
        chips.append(f"<a class='chip'{active} href='/gallery?src={html.escape(s['id'])}'>{html.escape(s['label'])}</a>")
    parts = [f"<h1>Gallery</h1><p style='color:var(--muted)'>{len(items)} image(s) from swept "
             f"sources (pcba specs &amp; assembly photos, shell renders…). Click to open full size.</p>"
             f"<div class='gal-filters'>{''.join(chips)}</div>"]
    cur = None
    for g in items:
        if g["group"] != cur:
            if cur is not None:
                parts.append("</div>")
            cur = g["group"]
            parts.append(f"<h2>{html.escape(cur)}</h2><div class='gal-grid'>")
        parts.append(_gal_figure(g))
    if cur is not None:
        parts.append("</div>")
    if not items:
        parts.append("<p>No images match.</p>")
    return "".join(parts)


def gallery_preview(index):
    items = index.all_gallery()
    if not items:
        return ""
    figs = "".join(_gal_figure(g) for g in items[:12])
    return (f"<section><h2>Gallery ({len(items)} images)</h2><div class='gal-grid'>{figs}</div>"
            f"<p><a href='/gallery'>View all gallery images →</a></p></section>")


def structure_body(index):
    parts = ["<h1>Repository structure</h1>",
             "<p style='color:var(--muted)'>Live map of the pilOt tree (top-level folders, "
             "subfolders, and file-category counts). Recomputed on every rescan — move "
             "folders, hit rescan, and this page follows.</p>"]
    for e in getattr(index, "structure_data", []):
        chips = "".join(f"<span class='subchip'>{html.escape(s)}</span>" for s in e["subdirs"])
        parts.append(
            f"<div class='struct-card'><h3>{html.escape(e['name'])}/</h3>"
            f"<div class='chips'>"
            f"<span class='chip'><b>{e['files']}</b> files</span>"
            f"<span class='chip'><b>{e['docs_md']}</b> docs</span>"
            f"<span class='chip'><b>{e['images']}</b> images</span>"
            f"<span class='chip'><b>{e['manifests']}</b> project manifests</span>"
            f"<span class='chip'><b>{e['fcstd']}</b> FreeCAD</span>"
            f"<span class='chip'><b>{e['kicad']}</b> KiCad</span>"
            f"<span class='chip'><b>{e['scripts_py']}</b> python</span></div>"
            f"<div class='subchips'>{chips}</div></div>")
    return "".join(parts)


def _ws_tab_order(index):
    """Top-level tabs: standalone workspaces + one tab per collection,
    in workspace (root_rel) order."""
    tabs, seen_cols = [], set()
    for w in index.workspaces():
        if w["collection"]:
            if w["collection"] not in seen_cols:
                seen_cols.add(w["collection"])
                tabs.append({"id": w["collection"],
                             "label": w["collection"].upper(),
                             "href": f"/workspace/{html.escape(w['collection'])}",
                             "members": [x for x in index.workspaces()
                                          if x["collection"] == w["collection"]]})
        else:
            tabs.append({"id": w["id"],
                         "label": WS_TAB_LABELS.get(w["id"], w["short"]),
                         "href": f"/workspace/{html.escape(w['id'])}",
                         "members": [w]})
    return tabs


def page(title, body, index, query="", active_ws=None, toc_html="", doc_page=False):
    q = html.escape(query, quote=True)
    tabs = _ws_tab_order(index)

    def dot(i):
        c = SOURCE_COLORS[i % len(SOURCE_COLORS)]
        return (f"<span class='dot' style='background:{c};color:{c};"
                f"margin-right:7px;vertical-align:middle'></span>")
    # sidebar: collapsible tab per workspace/collection. Only main project
    # tabs carry the colored dot; sub-sections (collection members, doc
    # folders) are indented plain text. Doc links sit directly under the
    # tab (no duplicate sub-heading, no "root" group).

    def doc_list(ds):
        # default order: most recently changed first (mtime desc, relpath
        # tie-break); the sidebar Recent/Name toggle re-sorts client-side
        # via data-mtime / data-title (persisted in localStorage).
        ds = sorted(ds, key=lambda d: (d["mtime"], d["relpath"]), reverse=True)
        out = ["<ul class='nav-docs'>"]
        for d in ds:
            t = html.escape(d["title"], quote=True)
            out.append(f"<li data-mtime='{html.escape(d['mtime'], quote=True)}' "
                       f"data-title='{html.escape(d['title'].lower(), quote=True)}'>"
                       f"<a href='/doc/{d['id']}' title='{t}'>"
                       f"<span class='nav-doc-title'>{html.escape(d['title'])}</span> "
                       f"<span class='meta' title='Last updated "
                       f"{html.escape(fmt_full_timestamp(d['mtime']))} "
                       f"({html.escape(fmt_relative_age(d['mtime']))})'>"
                       f"{html.escape(fmt_short_date(d['mtime']))}</span></a></li>")
        out.append("</ul>")
        return "".join(out)

    nav = ["<nav><div class='nav-title-row'><p class='nav-title'>Workspaces · docs</p>"
           "<span class='doc-sort' role='group' aria-label='Sort documents'>"
           "<button type='button' data-sort='recent' class='doc-sort-btn' "
           "title='Most recently changed first' aria-pressed='true'>Recent</button>"
           "<button type='button' data-sort='name' class='doc-sort-btn' "
           "title='Sort by name (A-Z)' aria-pressed='false'>Name</button>"
           "</span></div>"
           "<p class='nav-home'><a href='/'><span>Overview</span></a></p>"]
    for ti, t in enumerate(tabs):
        members = t["members"]
        nav.append(f"<details open><summary>"
                   f"<span class='nav-arrow' title='Collapse / expand'>▾</span>{dot(ti + 1)}"
                   f"<a class='nav-tablink' href='{t['href']}'>{html.escape(t['label'])}</a>"
                   f"</summary><div class='nav-subs'>")
        for w in members:
            if len(members) > 1:
                # collection sub-tabs (PCBA → Ring PCB, Fab, Batteries) — indented, no dot
                nav.append(f"<div class='nav-sub'>"
                           f"<a href='/workspace/{html.escape(w['id'])}'>"
                           f"{html.escape(_ws_sublabel(w))}</a></div>")
            # flat doc list directly under the workspace/member: no per-folder
            # headers (dates, "root", …) — the tree is tab → docs.
            docs = index.workspace_docs(w)
            if docs:
                nav.append(doc_list(docs))
        nav.append("</div></details>")
    nav.append("</nav>")
    return ("<!doctype html><html lang='en'><head><meta charset='utf-8'>"
            "<meta name='viewport' content='width=device-width,initial-scale=1'>"
            "<meta http-equiv='Cache-Control' content='no-cache, no-store, must-revalidate'>"
            "<meta http-equiv='Pragma' content='no-cache'>"
            "<meta http-equiv='Expires' content='0'>"
            "<link rel='icon' href='data:image/svg+xml,<svg xmlns=%22http://www.w3.org/2000/svg%22 viewBox=%220 0 32 32%22><circle cx=%2216%22 cy=%2216%22 r=%2211%22 fill=%22none%22 stroke=%22%232563eb%22 stroke-width=%226%22/></svg>'>"
            f"<title>{html.escape(title)} — Dev-Board</title>"
            "<script>try{if(localStorage.getItem('db.theme.v1')==='light')"
            "document.documentElement.classList.add('light');}catch(e){}</script>"
            f"<style>{CSS}</style><style>{PM_CSS}</style></head><body>"
            "<header class='topbar'>"
            f"<button class='pm-btn ghost' id='sidebar-toggle' type='button' "
            f"title='Toggle sidebar (Ctrl+B)' aria-label='Toggle sidebar'>{icon('sidebar')}</button>"
            "<a class='brand' href='/'><span class='logo-ring'></span>Dev<span class='docs'>-Board</span></a>"
            f"<form class='searchbox' method='get' action='/' autocomplete='off'><input id='q' name='q' value='{q}' placeholder='Search title, headings, body…  (/ · Tab next doc · Shift+Tab prev)'><kbd>/</kbd><div class='search-results' id='search-results' hidden></div></form>"
            f"<span class='badge'><a href='/#projects' title='Projects (launchpad)' aria-label='Projects'>{icon('play')}</a></span>"
            f"<span class='badge'><a href='/gallery' title='Gallery' aria-label='Gallery'>{icon('image')}</a></span>"
            "<button type='button' class='pages-sync' data-pages-sync id='pages-sync' "
            "title='Sync GitHub Pages: export the docs mirror and push pointflick/docs-server' "
            "aria-label='Sync GitHub Pages'>"
            f"<span class='pages-sync-ico'>{icon('upload-cloud')}</span>"
            "<span class='pages-sync-spin' aria-hidden='true'></span>"
            "<span class='pages-sync-txt'>Sync Pages</span></button>"
            "<span class='hist-wrap'>"
            f"<button class='pm-btn ghost' id='history-toggle' type='button' title='View history' "
            f"aria-label='View history' aria-expanded='false'>{icon('clock')}</button>"
            "<div class='hist-panel' id='history-panel' hidden>"
            "<div class='hist-head'><b>Recently viewed</b>"
            f"<button type='button' class='pm-btn ghost' id='history-clear' title='Clear history'>{icon('trash')} Clear</button></div>"
            "<ul class='hist-list' id='history-list'><li class='hist-empty'>Loading…</li></ul></div>"
            "</span>"
            "<span class='top-actions'>"
            "<button class='pm-btn ghost' id='collapse-all-btn' type='button' "
            "title='Collapse all' aria-label='Collapse all'>"
            f"<span class='ic-cmp-collapse'>{icon('collapse')}</span>"
            f"<span class='ic-cmp-expand' hidden>{icon('expand')}</span>"
            "</button>"
            "<button class='pm-btn ghost' id='theme-toggle' type='button' "
            "title='Switch to light mode' aria-label='Switch to light mode' aria-pressed='false'>"
            f"<span class='ic-theme-sun'>{icon('sun')}</span>"
            f"<span class='ic-theme-moon' hidden>{icon('moon')}</span>"
            "</button></span></header>"
            f"<div class='layout' id='layout'>{''.join(nav)}<main class='{'doc-page' if doc_page else ''}'>{body}</main>{toc_html}</div>"
            + SHELL_JS + DIAGRAM_JS + PM_JS + GLB_JS + "</body></html>")


def overview_section(index):
    """Major-tab overview: every workspace grouped by type (kind)."""
    parts = ["<section id='overview'><h2>Project overview</h2>",
             "<p style='color:var(--muted);font-size:13.5px'>Every workspace — "
             "app, firmware, desktop tool, job, doc set, or collection — in one "
             "generic view. Click a card for its Overview / Docs / Files / "
             "Gallery / Models tabs.</p>"]
    groups = {}
    for w in index.workspaces():
        key = w["kind"] if w["project_id"] else (
            "collection" if w["collection"] else "docs")
        groups.setdefault(key, []).append(w)
    order = ["server", "desktop", "firmware", "job", "collection", "docs", "gallery"]
    for key in order:
        if key not in groups:
            continue
        parts.append(f"<h3 class='proj-group'>{html.escape(key)}</h3><div class='cards'>")
        for w in groups[key]:
            nd = len(index.workspace_docs(w))
            ng = len(index.workspace_gallery(w))
            parts.append(
                f"<a class='card' href='/workspace/{html.escape(w['id'])}'>"
                f"<span class='eyebrow'>{html.escape(w['root_rel'])}</span>"
                f"<span class='ctitle'>{html.escape(w['label'])}</span>"
                f"<span class='cmeta'>{html.escape(w['kind'])} · {nd} docs · "
                f"{ng} gallery</span></a>")
        parts.append("</div>")
    for key in sorted(set(groups) - set(order)):
        parts.append(f"<h3 class='proj-group'>{html.escape(key)}</h3>")
    parts.append("</section>")
    return "".join(parts)


def home_body(index, query):
    docs = index.search(query) if query else index.all_docs()
    if query:
        head = f"<h1>Search: {html.escape(query)}</h1>"
        rows = "".join(
            f"<tr><td><a href='/doc/{d['id']}'>{html.escape(d['title'])}</a></td>"
            f"<td>{html.escape(d['section'])}</td><td>{d['words']}</td>"
            f"<td>{html.escape(d['mtime'][:10])}</td></tr>" for d in docs)
        listing = (f"<p class='crumb'>{len(docs)} result(s)</p>"
                   f"<table><thead><tr><th>Title</th><th>Section</th><th>Words</th><th>Updated</th>"
                   f"</tr></thead><tbody>{rows}</tbody></table>")
    else:
        ndiags = len(index.all_diagrams())
        hero = ("<section class='hero'><h1>pilOt software documentation</h1>"
                "<p>Smart-ring system — Go control-plane, C/C++ ring / rx / peripheral "
                "firmware, Ed25519 lease trust chain. Start with the "
                "<a href='/doc/control-plane-docs-00-overview'>Overview</a>.</p>"
                "<div class='chips'>"
                f"<span class='chip'><b>{len(docs)}</b> docs</span>"
                f"<span class='chip'><b>{ndiags}</b> diagrams</span>"
                f"<span class='chip'><b>{len(index.sources)}</b> sources</span>"
                f"<span class='chip'><b>{len(index.manager.projects)}</b> projects</span>"
                f"<span class='chip'><b>{len(index.all_gallery())}</b> gallery images</span>"
                "</div></section>")
        hist = load_history()
        greet = ""
        if hist:
            last = hist[0]
            greet = (f"<section class='welcome-back' id='welcome-back'>"
                     f"<span class='wb-ico'>👋</span><span>Welcome back — last viewed: "
                     f"<a href='{html.escape(last.get('url') or '/', quote=True)}'>"
                     f"{html.escape(last.get('title') or last.get('url') or '')}</a> "
                     f"<span class='wb-when'>{html.escape(str(last.get('at') or '')[:16].replace('T', ' '))}</span></span>"
                     f"<button type='button' class='pm-btn ghost' id='wb-history' title='Open view history'>{icon('clock')} History</button>"
                     f"</section>")
        parts, cur = [hero, greet, overview_section(index), projects_section(index),
                      gallery_preview(index)], None
        for d in docs:
            if d["section"] != cur:
                if cur is not None:
                    parts.append("</div>")
                cur = d["section"]
                parts.append(f"<h2>{html.escape(cur)}</h2><div class='cards'>")
            parts.append(
                f"<a class='card' href='/doc/{d['id']}'>"
                f"<span class='eyebrow'>{html.escape(d['source_label'])}</span>"
                f"<span class='ctitle'>{html.escape(d['title'])}</span>"
                f"<span class='cmeta'>{d['words']} words · {html.escape(d['relpath'])}</span></a>")
        if cur is not None:
            parts.append("</div>")
        listing = "".join(parts)
    diag_rows = "".join(
        f"<tr><td><a href='/diagram/{d['id']}'>{html.escape(d['title'])}</a></td>"
        f"<td>{html.escape(d['type'])}</td><td>{html.escape(d['source_label'])}</td>"
        f"<td>{d['nodes']} nodes · {d['edges']} edges</td>"
        f"<td class='{'warn-pill' if d['warnings'] else 'ok'}'>"
        f"{'⚠ ' + str(len(d['warnings'])) if d['warnings'] else 'ok'}</td></tr>"
        for d in index.all_diagrams())
    diag_table = (f"<h2>Diagrams ({len(index.all_diagrams())})</h2>"
                  "<table><thead><tr><th>Title</th><th>Type</th><th>Source</th><th>Size</th>"
                  f"<th>Layout check</th></tr></thead><tbody>{diag_rows}</tbody></table>"
                  ) if diag_rows else ""
    return listing + diag_table

def doc_body(index, d):
    """Returns (body_html, toc_html). The TOC is the floating right-hand
    minimap rail (scroll-spy highlights the section you are reading)."""
    body_html, headings = mdmini.render(
        d["_text"], resolve=lambda k, t, dd: index.resolve(k, t, d),
        doc_dir=str(Path(d["_path"]).parent),
        diagram_fn=lambda src, hint: diagrams.render_diagram(src, hint, d["title"]),
        section_fn=lambda target: index.resolve_section(target, d))
    toc_items = "".join(
        f"<li class='toc-l{h['level']}'><a href='#{h['anchor']}' "
        f"data-anchor='{h['anchor']}' title='{html.escape(h['text'], quote=True)}'>"
        f"<span class='toc-tick'></span><span class='toc-text'>{html.escape(h['text'])}</span></a></li>"
        for h in headings if 2 <= h["level"] <= 3)
    toc = (f"<aside class='toc-rail' aria-label='On this page'>"
           f"<p class='toc-title'>On this page</p><ul>{toc_items}</ul></aside>"
           ) if toc_items else ""
    crumb = (f"<p class='crumb'><span>{html.escape(d['section'])} / "
             f"{html.escape(d['relpath'])} · {d['words']} words · "
             f"sha {d['sha256']} · "
             f"<a href='/doc/{d['id']}?raw=1'>raw markdown</a></span>"
             f"<span class='updated'><time datetime='{html.escape(d['mtime'], quote=True)}' "
             f"title='Last updated {html.escape(fmt_full_timestamp(d['mtime']))}'>"
             f"Updated {html.escape(fmt_full_timestamp(d['mtime']))} · "
             f"{html.escape(fmt_relative_age(d['mtime']))}</time></span></p>")
    return crumb + body_html, toc


def diagram_body(index, dg):
    svg, meta = diagrams.render_diagram(dg["_source"], dg["hint"], dg["title"])
    crumb = (f"<p class='crumb'>{html.escape(dg['source_label'])} / "
             f"{html.escape(dg['relpath'])} · {html.escape(dg['type'])} · "
             f"{dg['nodes']} nodes · {dg['edges']} edges · "
             f"<a href='/diagram/{dg['id']}?svg=1'>SVG</a> · "
             f"<a href='/diagram/{dg['id']}?raw=1'>raw source</a>"
             + (f" · <a href='/doc/{dg['doc_id']}'>in doc</a>" if dg["doc_id"] else "")
             + "</p>")
    return crumb + mdmini.figure_html(svg, dg["hint"], dg["_source"], meta["warnings"])


# -- GitHub Pages publish job (one-click "Sync Pages" button) ----------------
_PAGES_LOCK = threading.Lock()
_PAGES_JOB = {"proc": None, "log": None, "started": None, "ended": None, "exit": None}


def _pages_log_path():
    logs = _app_dir() / "logs"
    logs.mkdir(exist_ok=True)
    return logs / "pages-publish.log"


def _pages_status():
    with _PAGES_LOCK:
        proc = _PAGES_JOB["proc"]
        if proc is not None and proc.poll() is not None:
            _PAGES_JOB["exit"] = proc.poll()
            _PAGES_JOB["ended"] = datetime.now().astimezone().isoformat(timespec="seconds")
            try:
                if _PAGES_JOB.get("logf"):
                    _PAGES_JOB["logf"].close()
            except Exception:
                pass
            _PAGES_JOB["logf"] = None
            _PAGES_JOB["proc"] = None
            proc = None
        state = ("running" if proc is not None
                 else "exited" if _PAGES_JOB["exit"] is not None else "idle")
        out = {"state": state, "running": state == "running",
               "exit_code": _PAGES_JOB["exit"],
               "started_at": _PAGES_JOB["started"], "ended_at": _PAGES_JOB["ended"]}
    tail = ""
    try:
        lp = _pages_log_path()
        if lp.exists():
            tail = "\n".join(lp.read_text(encoding="utf-8", errors="replace").splitlines()[-14:])
    except OSError:
        pass
    out["log"] = tail
    return out


def _pages_start():
    import shutil
    with _PAGES_LOCK:
        proc = _PAGES_JOB["proc"]
        if proc is not None and proc.poll() is None:
            return False
        py = shutil.which("python") or shutil.which("python3") or shutil.which("py")
        if not py:
            raise ProjectError("python interpreter not found on PATH for publish_pages.py")
        script = _app_dir() / "publish_pages.py"
        if not script.exists():
            raise ProjectError(f"publish_pages.py not found next to the server ({script})")
        lp = _pages_log_path()
        logf = open(lp, "wb")
        logf.write((f"=== pages publish {datetime.now().astimezone().isoformat(timespec='seconds')}"
                    f"  $ {py} -u {script}\n").encode())
        logf.flush()
        flags = (subprocess.CREATE_NEW_PROCESS_GROUP | subprocess.CREATE_NO_WINDOW) \
            if os.name == "nt" else 0
        proc = subprocess.Popen([py, "-u", str(script)], cwd=str(_app_dir()),
                                stdin=subprocess.DEVNULL, stdout=logf,
                                stderr=subprocess.STDOUT, creationflags=flags)
        _PAGES_JOB.update(proc=proc, log=str(lp), logf=logf,
                          started=datetime.now().astimezone().isoformat(timespec="seconds"),
                          ended=None, exit=None)
        return True


# -- HTTP -------------------------------------------------------------------
def make_handler(index):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, fmt, *args):
            sys.stderr.write("%s %s\n" % (self.address_string(), fmt % args))

        def _send(self, code, body, ctype="text/html; charset=utf-8"):
            data = body.encode() if isinstance(body, str) else body
            self.send_response(code)
            self.send_header("Content-Type", ctype)
            self.send_header("Content-Length", str(len(data)))
            # Live UI: never let a long-lived browser tab keep serving stale
            # inline JS/CSS across dev-board rebuilds (heuristic caching).
            self.send_header("Cache-Control", "no-store, no-cache, must-revalidate")
            self.send_header("Pragma", "no-cache")
            self.send_header("Expires", "0")
            self.end_headers()
            self.wfile.write(data)

        def _json(self, code, obj):
            self._send(code, json.dumps(obj, indent=1), "application/json")

        def do_GET(self):
            index.maybe_rescan_async()   # background, throttled: handlers stay fast
            u = urllib.parse.urlparse(self.path)
            qs = urllib.parse.parse_qs(u.query)
            path = urllib.parse.unquote(u.path)
            try:
                if path == "/":
                    q = qs.get("q", [""])[0]
                    self._send(200, page("Home", home_body(index, q), index, q))
                elif path == "/favicon.ico":
                    self._send(204, b"")
                elif path == "/api/pages/publish":
                    self._json(200, _pages_status())
                elif path == "/api/health":
                    self._json(200, {"ok": True, "docs": len(index.all_docs()),
                                     "diagrams": len(index.all_diagrams()),
                                     "projects": len(index.manager.projects),
                                     "workspaces": len(index.workspaces()),
                                     "ports_ok": not index.manager.port_conflicts,
                                     "images": len(index.all_gallery()),
                                     "sources": [s["id"] for s in index.sources]})
                elif path == "/gallery":
                    self._send(200, page("Gallery", gallery_body(
                        index, qs.get("src", [""])[0], qs.get("q", [""])[0]), index))
                elif path == "/structure":
                    self._send(200, page("Repository structure", structure_body(index), index))
                elif path == "/api/gallery.json":
                    self._json(200, {"images": index.all_gallery()})
                elif path == "/api/structure.json":
                    self._json(200, {"root": str(index.root), "tree": index.structure_data})
                elif path == "/api/history":
                    self._json(200, {"items": load_history()})
                elif re.match(r"^/api/projects/([^/]+)/configs$", path):
                    pid = urllib.parse.unquote(re.match(r"^/api/projects/([^/]+)/configs$", path).group(1))
                    try:
                        index.manager.get(pid)
                    except NotFound:
                        self._json(404, {"error": f"unknown project '{pid}'"})
                        return
                    self._json(200, {"id": pid, "configs": load_run_configs(pid)})
                elif re.match(r"^/api/projects/([^/]+)/stats$", path):
                    pid = urllib.parse.unquote(re.match(r"^/api/projects/([^/]+)/stats$", path).group(1))
                    mode = qs.get("mode", [None])[0]
                    try:
                        self._json(200, index.manager.proc_stats(
                            pid, mode if mode in ("proc", "io", "net") else None))
                    except NotFound:
                        self._json(404, {"error": f"unknown project '{pid}'"})
                elif path == "/api/projects":
                    if qs.get("light", [""])[0] in ("1", "true"):
                        # poll endpoint: id + label + live status only (no
                        # preflight probes / preset previews)
                        self._json(200, {"projects": [
                            index.manager.light_public(pid)
                            for pid in index.manager.projects]})
                    else:
                        self._json(200, {"projects": index.manager.all_public()})
                elif path == "/api/ports":
                    mgr = index.manager
                    self._json(200, {
                        "registry": mgr.port_registry,
                        "projects": mgr.port_map,
                        "conflicts": mgr.port_conflicts,
                        "ok": not mgr.port_conflicts})
                elif re.match(r"^/api/projects/([^/]+)/logs$", path):
                    pid = urllib.parse.unquote(re.match(r"^/api/projects/([^/]+)/logs$", path).group(1))
                    try:
                        tail = int(qs.get("tail", ["120"])[0])
                        logs = index.manager.logs(pid, tail, qs.get("slot", ["run"])[0])
                        self._json(200, {"id": pid, "logs": logs})
                    except NotFound:
                        self._json(404, {"error": f"unknown project '{pid}'"})
                    except (ValueError, TypeError):
                        self._json(400, {"error": "invalid tail/slot"})
                elif path == "/api/index.json":
                    self._json(200, {"generated": datetime.now().astimezone().isoformat(),
                                     "docs": [index.public(d) for d in index.all_docs()],
                                     "diagrams": [index.public(d) for d in index.all_diagrams()],
                                     "projects": index.manager.all_public(),
                                      "workspaces": [
                                          {"id": w["id"], "label": w["label"],
                                           "kind": w["kind"], "root": w["root_rel"],
                                           "collection": w["collection"],
                                           "project_id": w["project_id"],
                                           "page": f"/workspace/{w['id']}"}
                                          for w in index.workspaces()],
                                     "gallery": index.all_gallery(),
                                     "structure": index.structure_data})
                elif path == "/api/search":
                    q = qs.get("q", [""])[0]
                    self._json(200, {"q": q, "results": [
                        index.public(d) for d in index.search(q)]})
                elif path == "/api/workspaces":
                    out = []
                    for w in index.workspaces():
                        out.append({
                            "id": w["id"], "label": w["label"], "kind": w["kind"],
                            "root": w["root_rel"], "collection": w["collection"],
                            "project_id": w["project_id"],
                            "docs": len(index.workspace_docs(w)),
                            "gallery": len(index.workspace_gallery(w)),
                            "page": f"/workspace/{w['id']}"})
                    self._json(200, {"workspaces": out})
                elif path.startswith("/workspace/"):
                    self._workspace(path[len("/workspace/"):], qs)
                elif path.startswith("/project/"):
                    pid = urllib.parse.unquote(path[9:])
                    try:
                        raw = index.manager.get(pid)
                    except NotFound:
                        self._send(404, page("Not found", "<h1>Not found</h1>", index))
                    else:
                        pub = index.manager.public(raw)
                        record_view(path, pub["label"])
                        self._send(200, page(pub["label"], project_body(index, raw), index))
                elif path.startswith("/doc/"):
                    d = index.get(path[5:])
                    if not d:
                        self._send(404, page("Not found", "<h1>Not found</h1>", index))
                    elif qs.get("raw"):
                        self._send(200, d["_text"], "text/markdown; charset=utf-8")
                    else:
                        body_html, toc_html = doc_body(index, d)
                        record_view(path, d["title"])
                        self._send(200, page(d["title"], body_html, index, toc_html=toc_html,
                                             doc_page=True))
                elif path.startswith("/diagram/"):
                    dg = index.get_diagram(path[9:])
                    if not dg:
                        self._send(404, page("Not found", "<h1>Not found</h1>", index))
                    elif qs.get("raw"):
                        self._send(200, dg["_source"],
                                   "text/xml; charset=utf-8" if dg["hint"] == "drawio"
                                   else "text/plain; charset=utf-8")
                    elif qs.get("svg"):
                        svg, _ = diagrams.render_diagram(dg["_source"], dg["hint"], dg["title"])
                        self._send(200, svg, "image/svg+xml")
                    else:
                        record_view(path, dg["title"])
                        self._send(200, page(dg["title"], diagram_body(index, dg), index))
                elif path.startswith("/asset/"):
                    self._asset(path[7:])
                else:
                    self._send(404, page("Not found", "<h1>Not found</h1>", index))
            except BrokenPipeError:
                pass

        def _asset(self, rest):
            src_id, _, rel = rest.partition("/")
            pool = getattr(index, "_gallery_sources", None) or index.sources
            src = next((s for s in pool if s["id"] == src_id), None)
            if not src or Path(rel).suffix.lower() not in (ASSET_EXTS | MODEL_EXTS):
                return self._send(404, "not found", "text/plain")
            target = (src["root"] / rel).resolve()
            if not target.is_relative_to(src["root"]) or not target.is_file():
                return self._send(404, "not found", "text/plain")
            ctype = CTYPES.get(target.suffix.lower()) or \
                mimetypes.guess_type(target.name)[0] or "application/octet-stream"
            self._send(200, target.read_bytes(), ctype)

        def _send_file(self, target, ctype=None, download=False):
            import shutil
            ctype = ctype or CTYPES.get(target.suffix.lower()) or \
                mimetypes.guess_type(target.name)[0] or "application/octet-stream"
            self.send_response(200)
            self.send_header("Content-Type", ctype)
            self.send_header("Content-Length", str(target.stat().st_size))
            if download:
                self.send_header("Content-Disposition",
                                 f'attachment; filename="{target.name}"')
            self.end_headers()
            with open(target, "rb") as fh:
                shutil.copyfileobj(fh, self.wfile, 1024 * 256)

        def _workspace(self, rest, qs):
            seg = [s for s in rest.split("/") if s != ""]
            if not seg:
                return self._send(404, page("Not found", "<h1>Not found</h1>", index))
            wsid = urllib.parse.unquote(seg[0])
            ws = index.get_workspace(wsid)
            is_collection = wsid in index.ws_collections()
            if not ws and not is_collection:
                return self._send(404, page("Not found", "<h1>Not found</h1>", index))
            if len(seg) >= 3 and seg[1] in ("file", "model"):
                if not ws:
                    return self._send(404, "not found", "text/plain")
                rel = "/".join(seg[2:])
                target = (ws["root"] / rel).resolve()
                if not target.is_relative_to(ws["root"]) or not target.is_file():
                    return self._send(404, "not found", "text/plain")
                if seg[1] == "model":
                    if target.suffix.lower() != ".glb":
                        return self._send(404, "only .glb models have an in-browser viewer",
                                          "text/plain")
                    rel_posix = target.relative_to(ws["root"]).as_posix()
                    return self._send(200, page(target.stem,
                                                model_body(index, ws, rel_posix), index,
                                                active_ws=wsid))
                return self._send_file(target, download=bool(qs.get("download")))
            if len(seg) != 1:
                return self._send(404, "not found", "text/plain")
            tab = qs.get("tab", ["overview"])[0]
            if tab not in ("overview", "docs", "files", "gallery", "models"):
                tab = "overview"
            body = workspace_body(index, wsid, tab)
            if body is None:
                return self._send(404, page("Not found", "<h1>Not found</h1>", index))
            label = ws["label"] if ws else wsid.upper()
            return self._send(200, page(label, body, index, active_ws=wsid))

        def _body_json(self):
            try:
                n = int(self.headers.get("Content-Length") or 0)
            except ValueError:
                n = 0
            if n <= 0 or n > 65536:
                return {}
            try:
                return json.loads(self.rfile.read(n).decode("utf-8"))
            except (ValueError, UnicodeDecodeError):
                raise ProjectError("invalid JSON body")

        def do_POST(self):
            u = urllib.parse.urlparse(self.path)
            path = urllib.parse.unquote(u.path)
            try:
                if path == "/api/rescan":
                    n = index.rescan()
                    self._json(200, {"ok": True, "docs": n})
                    return
                if path == "/api/pages/publish":
                    try:
                        started = _pages_start()
                    except ProjectError as e:
                        self._json(400, {"error": str(e)})
                        return
                    st = _pages_status()
                    st["started"] = started
                    self._json(200, st)
                    return
                if path == "/api/history":
                    body = self._body_json()
                    it = record_view(body.get("url"), body.get("title"), body.get("anchor"))
                    self._json(200, {"ok": True, "item": it})
                    return
                if path == "/api/history/clear":
                    clear_history()
                    self._json(200, {"ok": True})
                    return
                cm = re.match(r"^/api/projects/([^/]+)/configs(?:/delete)?$", path)
                if cm:
                    pid = urllib.parse.unquote(cm.group(1))
                    try:
                        index.manager.get(pid)
                    except NotFound:
                        self._json(404, {"error": f"unknown project '{pid}'"})
                        return
                    body = self._body_json()
                    if path.endswith("/delete"):
                        delete_run_config(pid, body.get("name"))
                    else:
                        save_run_config(pid, body.get("name"), body.get("args") or {})
                    self._json(200, {"ok": True, "id": pid, "configs": load_run_configs(pid)})
                    return
                om = re.match(r"^/api/workspace/([^/]+)/org-refresh$", path)
                if om:
                    wid = urllib.parse.unquote(om.group(1))
                    ws = index.get_workspace(wid)
                    if not ws:
                        self._json(404, {"error": f"unknown workspace '{wid}'"})
                        return
                    body = self._body_json()
                    try:
                        result = index.refresh_org(ws, str(body.get("dir") or "."))
                    except ValueError as e:
                        raise ProjectError(str(e))
                    self._json(200, {"ok": True, **result})
                    return
                wm = re.match(r"^/api/workspace/([^/]+)/open$", path)
                if wm:
                    wid = urllib.parse.unquote(wm.group(1))
                    ws = index.get_workspace(wid)
                    if not ws:
                        self._json(404, {"error": f"unknown workspace '{wid}'"})
                        return
                    body = self._body_json()
                    rel = str(body.get("target") or "dir")
                    target = ws["root"] if rel in ("dir", "") else \
                        (ws["root"] / rel).resolve()
                    if not target.is_relative_to(ws["root"]) or not target.exists():
                        raise ProjectError("target outside workspace or missing")
                    if body.get("mode") == "explorer":
                        if os.name == "nt":
                            if target.is_dir():
                                subprocess.Popen(["explorer", str(target)])
                            else:
                                subprocess.Popen(["explorer", "/select," + str(target)])
                        else:
                            subprocess.run(["xdg-open", str(target.parent)], timeout=10)
                    elif os.name == "nt":
                        os.startfile(str(target))
                    else:
                        subprocess.run(["xdg-open", str(target)], timeout=10)
                    self._json(200, {"ok": True, "path": str(target)})
                    return
                m = re.match(r"^/api/projects/([^/]+)/(start|stop|build|flash|open)$", path)
                if m:
                    pid, action = m.group(1), m.group(2)
                    body = self._body_json()
                    mgr = index.manager
                    if action == "start":
                        st = mgr.start(pid, body.get("preset"), body.get("args") or {},
                                       name=body.get("name"))
                    elif action == "stop":
                        st = mgr.stop(pid)
                    elif action == "flash":
                        st = mgr.flash(pid, body.get("args") or {})
                    elif action == "open":
                        opened = mgr.open_path(pid, body.get("target") or "dir")
                        self._json(200, {"ok": True, "status": mgr.status(pid), **opened})
                        return
                    else:
                        st = mgr.build(pid, body.get("args") or {})
                    self._json(200, {"ok": True, "status": st})
                    return
                self._json(404, {"error": "not found"})
            except NotFound:
                self._json(404, {"error": f"unknown project '{path}'"})
            except AlreadyRunning as e:
                self._json(409, {"error": str(e)})
            except PermissionError as e:
                self._json(403, {"error": str(e)})
            except ProjectError as e:
                self._json(400, {"error": str(e)})

    return Handler


def find_root(start):
    """pilOt root = nearest ancestor with AGENTS.md + code/ (location-agnostic:
    Dev-Board may be moved/nested anywhere without breaking discovery)."""
    start = Path(start).resolve()
    for d in [start, *start.parents]:
        if (d / "AGENTS.md").exists() and (d / "code").exists():
            return d
    return start.parent.parent


def _app_dir():
    """Dir holding config.json/logs: the .py folder, or the .exe folder when
    frozen by PyInstaller (where __file__ points at the temp unpack dir)."""
    if getattr(sys, "frozen", False):
        return Path(sys.executable).resolve().parent
    return Path(__file__).resolve().parent


def _default_config(here):
    adjacent = here / "config.json"
    if adjacent.exists():
        return str(adjacent)
    bundled = Path(getattr(sys, "_MEIPASS", here)) / "config.json"
    return str(bundled if bundled.exists() else adjacent)


def _health_ok(url):
    try:
        with urllib.request.urlopen(url + "/api/health", timeout=4) as r:
            return r.status == 200
    except Exception:
        return False


def _listener_pids(port):
    """PIDs listening on TCP port (Windows netstat; lsof fallback elsewhere)."""
    pids = set()
    if os.name == "nt":
        out = subprocess.run(["netstat", "-ano", "-p", "TCP"],
                             capture_output=True, text=True, timeout=10).stdout
        for line in out.splitlines():
            parts = line.split()
            if len(parts) >= 5 and parts[0] == "TCP" and parts[3] == "LISTENING" \
                    and parts[1].endswith(f":{port}"):
                try:
                    pids.add(int(parts[4]))
                except ValueError:
                    pass
    else:
        out = subprocess.run(["lsof", "-ti", f"tcp:{port}", "-sTCP:LISTEN"],
                             capture_output=True, text=True, timeout=10).stdout
        for tok in out.split():
            try:
                pids.add(int(tok))
            except ValueError:
                pass
    pids.discard(os.getpid())
    return pids


def _stop_running(url, port):
    """Kill the Dev-Board instance answering on url (health-verified by the
    caller) so this launch can take over — e.g. a freshly rebuilt .exe
    replacing the previously running one. Raises SystemExit if it cannot."""
    pids = _listener_pids(port)
    if not pids:
        raise SystemExit(f"Dev-Board is already running at {url}/ but its PID "
                         f"could not be identified to stop it; close the old "
                         f"Dev-Board console window and relaunch.")
    print(f"Dev-Board already running at {url}/ — stopping PID(s) "
          f"{', '.join(map(str, sorted(pids)))} and relaunching this version...")
    for pid in pids:
        if os.name == "nt":
            subprocess.run(["taskkill", "/PID", str(pid), "/F"],
                           capture_output=True, timeout=15)
        else:
            try:
                os.kill(pid, 15)
            except ProcessLookupError:
                pass
    for _ in range(40):
        if not _health_ok(url):
            return
        time.sleep(0.25)
    raise SystemExit(f"old Dev-Board at {url}/ did not stop within 10s; "
                     f"close its console window and relaunch.")


def _open_when_ready(url):
    for _ in range(60):
        if _health_ok(url):
            webbrowser.open(url + "/")
            return
        time.sleep(0.5)
    print(f"WARNING: server did not answer at {url} within 30s", file=sys.stderr)


def main():
    here = _app_dir()
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--config", default=_default_config(here))
    ap.add_argument("--root", default=None,
                    help="pilOt root (default: auto-detect via AGENTS.md)")
    ap.add_argument("--run-state", default=None,
                    help="process/PID state file (default: run_state.json "
                    "next to the server; $PILOT_RUN_STATE overrides)")
    ap.add_argument("--host", default=None)
    ap.add_argument("--port", type=int, default=None)
    frozen = getattr(sys, "frozen", False)
    ap.add_argument("--open-browser", action=argparse.BooleanOptionalAction,
                    default=frozen,
                    help="open the web UI in the default browser (new tab) once up "
                         "(default: on for dev-board.exe, off for server.py; "
                         "use --no-open-browser to suppress)")
    ap.add_argument("--restart", action=argparse.BooleanOptionalAction,
                    default=frozen,
                    help="if already running on the port, stop the old instance "
                         "and relaunch this one, so a rebuilt .exe takes over "
                         "(default: on for dev-board.exe, off for server.py; "
                         "use --no-restart to keep the old instance)")
    args = ap.parse_args()

    config = json.loads(Path(args.config).read_text(encoding="utf-8"))
    host = args.host or config.get("host", "127.0.0.1")
    port = args.port or int(config.get("port", 8765))
    url = f"http://{host}:{port}"
    if _health_ok(url):
        if not args.restart:
            print(f"Dev-Board already running at {url}/")
            if args.open_browser:
                webbrowser.open(url + "/")
            return
        _stop_running(url, port)
    if args.root:
        root = Path(args.root).resolve()
    elif os.environ.get("PILOT_ROOT"):
        root = Path(os.environ["PILOT_ROOT"]).resolve()
    elif getattr(sys, "frozen", False) and (here / "AGENTS.md").exists() is False and \
            any((d / "AGENTS.md").exists() and (d / "code").exists() for d in [here, *here.parents]):
        root = find_root(here)  # exe copied out of tree: anchor on the .exe location
    else:
        root = find_root(Path(args.config).resolve().parent)
    index = Index(config, root, state_path=args.run_state)
    print(f"Dev-Board: {url}/  ({len(index.all_docs())} docs, "
          f"{len(index.sources)} sources, root={root})")
    handler = make_handler(index)
    retried = False
    while True:
        try:
            srv = ThreadingHTTPServer((host, port), handler)
            break
        except OSError as e:
            if _health_ok(url) and args.restart and not retried:
                retried = True  # raced with another instance: take over
                _stop_running(url, port)
                continue
            if _health_ok(url):
                print(f"Dev-Board already running at {url}/")
                if args.open_browser:
                    webbrowser.open(url + "/")
                return
            raise SystemExit(f"cannot bind {url}: {e}")
    if args.open_browser:
        threading.Thread(target=_open_when_ready, args=(url,), daemon=True).start()
    srv.serve_forever()


if __name__ == "__main__":
    main()
