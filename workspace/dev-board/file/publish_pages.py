#!/usr/bin/env python3
"""Rebuild and publish the static docs mirror to GitHub Pages.

Runs export_static.py into a fresh work folder, commits the generated site
as a single commit on main and force-pushes it to the public GitHub repo
(default pointflick/docs-server -> https://pointflick.github.io/docs-server/).
The GitHub credential is read in-process from pointflick-key.txt at the
pilOt root (never printed, never stored in the target repo or its git config).

Usage (from code/dev-board):
  python publish_pages.py                       # export + push
  python publish_pages.py --export-only         # just build ./public
  python publish_pages.py --repo pointflick/docs-server --base /docs-server/
Once Pages is enabled for the repo (Settings -> Pages -> Deploy from a
branch: main / (root)), GitHub rebuilds the site on every push (~1 min).
"""
import argparse
import os
import pathlib
import shutil
import stat
import subprocess
import sys
import tempfile
import time
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent


def _rmtree(path):
    """Remove path, clearing read-only files (git objects on Windows)."""
    def retry(func, p, _exc):
        try:
            os.chmod(p, stat.S_IWRITE)
        except OSError:
            pass
        func(p)

    if sys.version_info >= (3, 12):
        shutil.rmtree(path, onexc=retry)
    else:
        shutil.rmtree(path, onerror=lambda func, p, exc_info: retry(func, p, exc_info))


def main():
    ap = argparse.ArgumentParser(description="Export + publish the dev-board docs mirror to GitHub Pages")
    ap.add_argument("--repo", default="pointflick/docs-server", help="GitHub owner/repo (public)")
    ap.add_argument("--base", default=None,
                    help="URL path prefix (default: /<repo-name>/ for a project Pages site)")
    ap.add_argument("--work", default=str(HERE / "pages_publish"),
                    help="local work folder for the exported git repo (default: code/dev-board/pages_publish)")
    ap.add_argument("--export-only", action="store_true", help="export only, no git push")
    args = ap.parse_args()
    owner, _, repo_name = args.repo.partition("/")
    base = args.base or f"/{repo_name}/"
    work = pathlib.Path(args.work)
    if work.exists():
        _rmtree(work)
    work.mkdir(parents=True)

    build = str(int(time.time()))
    env = dict(os.environ)
    env["PILOT_PAGES_BUILD"] = build
    print(f"[publish] exporting static docs mirror (base {base}) -> {work}", flush=True)
    r = subprocess.run([sys.executable, "-u", str(HERE / "export_static.py"),
                        "--out", str(work), "--base", base], env=env)
    if r.returncode != 0:
        sys.exit(r.returncode)
    (work / ".nojekyll").write_text("", encoding="utf-8")   # serve as-is (no Jekyll)
    if args.export_only:
        print(f"exported to {work}")
        return

    key_path = ROOT / "pointflick-key.txt"
    if not key_path.exists():
        sys.exit(f"missing {key_path} (GitHub credential for the push)")
    helper = pathlib.Path(tempfile.mkdtemp(prefix="pilOt_cred_")) / "cred_helper.py"
    helper.write_text(
        "import sys, pathlib\n"
        "op = sys.argv[1] if len(sys.argv) > 1 else 'get'\n"
        "for line in sys.stdin:\n"
        "    if not line.strip(): break\n"
        "if op == 'get':\n"
        f"    key = pathlib.Path({str(key_path)!r}).read_text(encoding='utf-8').strip()\n"
        "    sys.stdout.write('username=x-access-token\\npassword=' + key + '\\n')\n",
        encoding="utf-8")
    try:
        def git(*a, check=True):
            res = subprocess.run(["git", "-C", str(work), *a], capture_output=True, text=True)
            if check and res.returncode != 0:
                sys.stderr.write((res.stderr or res.stdout)[-1200:] + "\n")
                sys.exit(1)
            return res

        git("init", "-b", "main")
        git("config", "user.name", "OpenCode")
        git("config", "user.email", "opencode@local")
        git("remote", "add", "origin", f"https://github.com/{args.repo}.git")
        git("add", "-A")
        git("commit", "-q", "-m", "static docs mirror: dev-board read-only site (docs, minimap, search, gallery, 3D viewer, mobile layout)")
        print(f"[publish] pushing to github.com/{args.repo} (main)…", flush=True)
        res = git("-c", f"credential.helper=!python \"{helper}\"",
                  "push", "--force", "-u", "origin", "HEAD:main")
        print((res.stderr or "").strip().splitlines()[-1:], flush=True)
    finally:
        shutil.rmtree(helper.parent, ignore_errors=True)

    # GitHub Pages rebuilds asynchronously (~30-60s) and caches HTML for
    # 10 min; poll the live site with a build token + cache-busting query
    # so the button only reports success once the published site is live.
    if repo_name.lower() == f"{owner.lower()}.github.io":
        live_root = f"https://{owner.lower()}.github.io/"
    else:
        live_root = f"https://{owner.lower()}.github.io/{repo_name}/"
    probe = f"{live_root}?v={build}"
    print("[publish] waiting for GitHub Pages deployment…", flush=True)
    deadline = time.time() + 180
    live = False
    while time.time() < deadline:
        try:
            req = urllib.request.Request(probe, headers={
                "Cache-Control": "no-cache", "User-Agent": "pilOt-publish"})
            with urllib.request.urlopen(req, timeout=10) as resp:
                body = resp.read().decode("utf-8", "replace")
            if build in body:
                live = True
                break
        except Exception:
            pass
        time.sleep(3)
    if live:
        print(f"[publish] GitHub Pages live (build {build}): {live_root}", flush=True)
    else:
        print("[publish] warning: GitHub Pages has not refreshed yet — hard-refresh the site shortly", flush=True)
    print(f"published: {live_root}  (base={base}, build={build})", flush=True)


if __name__ == "__main__":
    main()
