"""Project manager: one consistent launch interface for every
computer-runnable pilOt sub-project.

Convention (see code/docs/07-project-manager.md): each project is
declared in config.json `projects` with a base `command`, named
`presets` (published, ready-to-run argument sets), and a typed `args`
schema mirroring the program's own flags. The manager turns
{preset, args} into an argv list — never a shell string — validates
every value against the schema, spawns the process (no shell),
captures output to logs/<id>.log, and reports status
(running / running-external via health URL / stopped / exited).

Only projects declared in the trusted local config can be launched;
clients can never supply arbitrary commands.
"""
import json
import os
import re
import shlex
import shutil
import socket
import ssl
import subprocess
import sys
import threading
import time
import urllib.parse
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

LOCK = threading.Lock()
HERE = Path(sys.executable).resolve().parent if getattr(sys, "frozen", False) \
    else Path(__file__).resolve().parent


class ProjectError(ValueError):
    """400 — bad project/args from the client."""


class AlreadyRunning(ProjectError):
    """409 — the project is already running."""


class NotFound(KeyError):
    """404 — unknown project id."""


def _now():
    return datetime.now().astimezone().isoformat(timespec="seconds")  # system local time (GMT+8 here)


def _preview(argv):
    return subprocess.list2cmdline(argv) if os.name == "nt" else shlex.join(argv)


APP_TYPES = ("app-be", "app-fe", "app-desktop", "job", "firmware")


def _url_port(url):
    if not url:
        return None
    try:
        u = urllib.parse.urlparse(str(url))
        return u.port or (443 if u.scheme == "https" else 80 if u.scheme == "http" else None)
    except ValueError:
        return None


def _os_proc_metrics(os_pid):
    """Best-effort per-process CPU / memory / IO counters (Windows ctypes)."""
    out = {"cpu_s": None, "created_epoch": None, "rss_bytes": None, "peak_rss_bytes": None,
           "virt_bytes": None, "io_read_bytes": None, "io_write_bytes": None,
           "io_read_ops": None, "io_write_ops": None}
    if os.name != "nt":
        return out
    import ctypes
    import ctypes.wintypes as wt
    k32 = ctypes.WinDLL("kernel32", use_last_error=True)
    psapi = ctypes.WinDLL("psapi", use_last_error=True)
    h = k32.OpenProcess(0x1000 | 0x0010, False, int(os_pid))  # QUERY_LIMITED_INFORMATION | VM_READ
    if not h:
        return out
    try:
        class FILETIME(ctypes.Structure):
            _fields_ = [("lo", wt.DWORD), ("hi", wt.DWORD)]

        def ft64(ft):
            return (ft.hi << 32) | ft.lo

        c, e, k, u = FILETIME(), FILETIME(), FILETIME(), FILETIME()
        if k32.GetProcessTimes(h, ctypes.byref(c), ctypes.byref(e), ctypes.byref(k), ctypes.byref(u)):
            out["cpu_s"] = (ft64(k) + ft64(u)) / 1e7
            out["created_epoch"] = ft64(c) / 1e7 - 11644473600.0

        class PMC(ctypes.Structure):
            _fields_ = [("cb", wt.DWORD), ("PageFaultCount", wt.DWORD),
                        ("PeakWorkingSetSize", ctypes.c_size_t), ("WorkingSetSize", ctypes.c_size_t),
                        ("QuotaPeakPagedPoolUsage", ctypes.c_size_t), ("QuotaPagedPoolUsage", ctypes.c_size_t),
                        ("QuotaPeakNonPagedPoolUsage", ctypes.c_size_t), ("QuotaNonPagedPoolUsage", ctypes.c_size_t),
                        ("PagefileUsage", ctypes.c_size_t), ("PeakPagefileUsage", ctypes.c_size_t)]
        pmc = PMC()
        pmc.cb = ctypes.sizeof(PMC)
        if psapi.GetProcessMemoryInfo(h, ctypes.byref(pmc), ctypes.sizeof(PMC)):
            out["rss_bytes"] = int(pmc.WorkingSetSize)
            out["peak_rss_bytes"] = int(pmc.PeakWorkingSetSize)
            out["virt_bytes"] = int(pmc.PagefileUsage)

        class IO(ctypes.Structure):
            _fields_ = [(n, ctypes.c_ulonglong) for n in
                        ("ReadOperationCount", "WriteOperationCount", "OtherOperationCount",
                         "ReadTransferCount", "WriteTransferCount", "OtherTransferCount")]
        io = IO()
        if k32.GetProcessIoCounters(h, ctypes.byref(io)):
            out["io_read_ops"] = int(io.ReadOperationCount)
            out["io_write_ops"] = int(io.WriteOperationCount)
            out["io_read_bytes"] = int(io.ReadTransferCount)
            out["io_write_bytes"] = int(io.WriteTransferCount)
    finally:
        k32.CloseHandle(h)
    return out


STATS_WINDOW_S = 3600
STATS_MAX_POINTS = 360


def _percentile(sorted_vals, p):
    """Linear-interpolated percentile of a sorted non-empty list."""
    if not sorted_vals:
        return None
    if len(sorted_vals) == 1:
        return sorted_vals[0]
    rank = (p / 100.0) * (len(sorted_vals) - 1)
    lo = int(rank)
    hi = min(lo + 1, len(sorted_vals) - 1)
    frac = rank - lo
    return sorted_vals[lo] * (1 - frac) + sorted_vals[hi] * frac


def _summarize(values):
    """Summary stats for one metric series (cur/avg/p50/p95/p99/max/min)."""
    vals = sorted(v for v in values if v is not None)
    if not vals:
        return {"cur": None, "avg": None, "p50": None, "p95": None,
                "p99": None, "max": None, "min": None, "count": 0}
    last = next((v for v in reversed(values) if v is not None), None)
    return {"cur": round(last, 3) if last is not None else None,
            "avg": round(sum(vals) / len(vals), 3),
            "p50": round(_percentile(vals, 50), 3),
            "p95": round(_percentile(vals, 95), 3),
            "p99": round(_percentile(vals, 99), 3),
            "max": round(vals[-1], 3), "min": round(vals[0], 3),
            "count": len(vals)}


def _downsample(samples, max_points=STATS_MAX_POINTS):
    """Bucket (t, v) samples to at most max_points averaged [t, v] points."""
    pts = [(t, v) for t, v in samples if v is not None]
    if len(pts) <= max_points or not pts:
        return [[round(t, 1), round(v, 3)] for t, v in pts]
    t0, t1 = pts[0][0], pts[-1][0]
    span = max(t1 - t0, 1e-9)
    buckets = {}
    for t, v in pts:
        i = min(int((t - t0) / span * max_points), max_points - 1)
        buckets.setdefault(i, []).append((t, v))
    out = []
    for i in sorted(buckets):
        vs = buckets[i]
        out.append([round(sum(t for t, _ in vs) / len(vs), 1),
                    round(sum(v for _, v in vs) / len(vs), 3)])
    return out


def _pid_alive(os_pid):
    """True while `os_pid` refers to a live process (no handle retained)."""
    try:
        os_pid = int(os_pid)
    except (TypeError, ValueError):
        return False
    if os_pid <= 0:
        return False
    if os.name == "nt":
        import ctypes
        k32 = ctypes.WinDLL("kernel32", use_last_error=True)
        h = k32.OpenProcess(0x1000, False, os_pid)  # QUERY_LIMITED_INFORMATION
        if not h:
            return False
        try:
            code = ctypes.c_ulong(0)
            if not k32.GetExitCodeProcess(h, ctypes.byref(code)):
                return False
            return code.value == 259  # STILL_ACTIVE
        finally:
            k32.CloseHandle(h)
    try:
        os.kill(os_pid, 0)
        return True
    except OSError:
        return False


class _PidHandle:
    """Poll/wait handle for a process spawned by a previous server instance.

    Keeps a SYNCHRONIZE handle so the real exit code is still available
    after the process ends under us. poll() -> None while running, the
    exit code when finished, or -1 when finished with unknown code.
    """

    def __init__(self, pid, exit_code=None):
        self.pid = int(pid)
        self._exit_code = exit_code
        self._finished = False
        self._handle = None
        if os.name == "nt":
            import ctypes
            self._k32 = ctypes.WinDLL("kernel32", use_last_error=True)
            self._handle = self._k32.OpenProcess(
                0x00100000 | 0x1000, False, self.pid)  # SYNCHRONIZE | QUERY_LIMITED
            if not self._handle:
                self._handle = None

    def poll(self):
        if self._finished:
            return self._exit_code if self._exit_code is not None else -1
        if self._handle:
            import ctypes
            r = self._k32.WaitForSingleObject(self._handle, 0)
            if r == 258:  # WAIT_TIMEOUT: still running
                return None
            if r == 0:  # WAIT_OBJECT_0: finished
                code = ctypes.c_ulong(0)
                if self._k32.GetExitCodeProcess(self._handle, ctypes.byref(code)):
                    self._exit_code = code.value
                self._finish()
                return self._exit_code if self._exit_code is not None else -1
        # no handle (already dead at attach, or non-Windows): liveness only
        if _pid_alive(self.pid):
            return None
        self._finish()
        return self._exit_code if self._exit_code is not None else -1

    def _finish(self):
        self._finished = True
        if self._handle:
            self._k32.CloseHandle(self._handle)
            self._handle = None

    def wait(self, timeout=None):
        deadline = None if timeout is None else time.time() + timeout
        while True:
            rc = self.poll()
            if rc is not None:
                return rc
            if deadline is not None and time.time() >= deadline:
                raise subprocess.TimeoutExpired(str(self.pid), timeout)
            time.sleep(0.05)

    def terminate(self):
        try:
            os.kill(self.pid, 15)
        except OSError:
            pass

    def kill(self):
        try:
            os.kill(self.pid, 9)
        except OSError:
            pass


def _net_conns(os_pid):
    """Network socket count for a PID (netstat on Windows, ss on Linux)."""
    try:
        if os.name == "nt":
            r1 = subprocess.run(["netstat", "-ano", "-p", "TCP"], capture_output=True, text=True, timeout=3)
            r2 = subprocess.run(["netstat", "-ano", "-p", "UDP"], capture_output=True, text=True, timeout=3)
            lines = r1.stdout.splitlines() + r2.stdout.splitlines()
            n = listen = 0
            for ln in lines:
                parts = ln.split()
                if len(parts) >= 4 and parts[-1] == str(os_pid):
                    n += 1
                    if len(parts) >= 4 and "LISTEN" in parts[3].upper():
                        listen += 1
            return {"net_conns": n, "net_listening": listen}
        r = subprocess.run(["ss", "-tunap"], capture_output=True, text=True, timeout=3)
        return {"net_conns": sum(1 for l in r.stdout.splitlines() if f"pid={os_pid}" in l), "net_listening": None}
    except Exception:
        return {"net_conns": None, "net_listening": None}


class ProjectManager:
    def __init__(self, projects, root, manifest_globs=None, ports=None,
                 state_path=None):
        self.root = Path(root)
        self._inline = projects or []
        self.manifest_globs = manifest_globs or []
        self.port_registry = dict(ports or {})  # master port settings (config.json "ports")
        self.projects = {}
        self.manifest_errors = []
        self.port_conflicts = {}
        self.port_map = {}
        self.log_dir = HERE / "logs"
        self.log_dir.mkdir(exist_ok=True)
        self.procs = {}    # id -> tracked run process
        self.builds = {}   # id -> tracked build process
        self.flashes = {}  # id -> tracked flash process
        self.preset_results = {}  # (id, preset_id) -> last {state, exit_code, started_at}
        self._stat_prev = {}      # os pid -> (cpu_seconds, wall_time) for current CPU%
        self._io_prev = {}        # os pid -> (t, read_bytes, write_bytes, read_ops, write_ops)
        self._history = {}        # os pid -> {metric: [(t, v), ...]} last-hour ring buffers
        self._hist_project = {}   # os pid -> project id (for last-session snapshots)
        self._last_sessions = {}  # project id -> finalized previous-session stats
        self._hist_lock = threading.Lock()
        self._sample_tick = 0
        # Persisted run state (run_state.json): survives server restarts so
        # processes spawned by a previous instance can be re-attached
        # (status / logs / stop) instead of being orphaned. Logs themselves
        # are files under logs/ and already survive; this records the PIDs.
        # Override with state_path or $PILOT_RUN_STATE (tests use a temp file).
        self.state_path = Path(state_path or os.environ.get("PILOT_RUN_STATE")
                               or HERE / "run_state.json")
        self.reload_manifests()
        self._restore_state()
        self._load_last_sessions()
        threading.Thread(target=self._stats_sampler, daemon=True,
                         name="pilOt-stats-sampler").start()

    # -- last-hour timeseries + previous-session snapshots --------------------
    def _stats_last_path(self):
        return Path(self.state_path).with_name("stats_last.json")

    def _load_last_sessions(self):
        try:
            data = json.loads(self._stats_last_path().read_text(encoding="utf-8"))
            if isinstance(data, dict):
                self._last_sessions = data
        except Exception:
            self._last_sessions = {}

    def _save_last_sessions(self):
        path = self._stats_last_path()
        try:
            tmp = path.with_suffix(".tmp")
            tmp.write_text(json.dumps(self._last_sessions), encoding="utf-8")
            tmp.replace(path)
        except Exception:
            pass

    def _history_payload(self, os_pid, now=None):
        now = time.time() if now is None else now
        cutoff = now - STATS_WINDOW_S
        with self._hist_lock:
            raw = {k: [(t, v) for t, v in vs if t >= cutoff]
                   for k, vs in self._history.get(os_pid, {}).items()}
        series = {k: _downsample(vs) for k, vs in raw.items() if vs}
        summary = {}
        for k, vs in raw.items():
            if vs:
                summary[k] = _summarize([v for _, v in vs])
        samples = max((len(vs) for vs in raw.values()), default=0)
        return {"series": series, "summary": summary,
                "window_s": STATS_WINDOW_S, "samples": samples}

    def _snapshot_session(self, project_id, os_pid, ended_at):
        """Finalize a dead process's history as the project's previous session."""
        payload = self._history_payload(os_pid, now=ended_at)
        if not payload["series"]:
            return
        snap = {"project_id": project_id, "os_pid": os_pid,
                "ended_at": ended_at, "window_s": STATS_WINDOW_S,
                "samples": payload["samples"], "series": payload["series"],
                "summary": payload["summary"]}
        with self._hist_lock:
            self._last_sessions[project_id] = snap
        self._save_last_sessions()

    def _previous_payload(self, project_id):
        snap = self._last_sessions.get(project_id)
        if not snap:
            return None
        return {"series": snap.get("series", {}), "summary": snap.get("summary", {}),
                "window_s": snap.get("window_s", STATS_WINDOW_S),
                "samples": snap.get("samples", 0), "ended_at": snap.get("ended_at"),
                "os_pid": snap.get("os_pid")}

    def _sample_pid(self, os_pid, now, with_net):
        m = _os_proc_metrics(os_pid)
        vals = {}
        with self._hist_lock:
            cpu = m.get("cpu_s")
            prev = self._stat_prev.get(os_pid)
            if cpu is not None:
                if prev and now > prev[1]:
                    vals["cpu_pct"] = max(0.0, 100.0 * (cpu - prev[0]) / (now - prev[1]))
                self._stat_prev[os_pid] = (cpu, now)
            ioprev = self._io_prev.get(os_pid)
            rb, wb = m.get("io_read_bytes"), m.get("io_write_bytes")
            ro, wo = m.get("io_read_ops"), m.get("io_write_ops")
            if ioprev and now > ioprev[0] and None not in (rb, wb, ro, wo):
                dt = now - ioprev[0]
                if rb >= ioprev[1] and wb >= ioprev[2]:
                    vals["io_read_Bps"] = (rb - ioprev[1]) / dt
                    vals["io_write_Bps"] = (wb - ioprev[2]) / dt
                if ro >= ioprev[3] and wo >= ioprev[4]:
                    vals["io_read_ops_s"] = (ro - ioprev[3]) / dt
                    vals["io_write_ops_s"] = (wo - ioprev[4]) / dt
            if None not in (rb, wb, ro, wo):
                self._io_prev[os_pid] = (now, rb, wb, ro, wo)
            def mb(v):
                return None if v is None else v / 1048576.0
            for k, v in (("mem_mb", mb(m.get("rss_bytes"))),
                         ("virt_mb", mb(m.get("virt_bytes")))):
                if v is not None:
                    vals[k] = v
        if with_net:
            net = _net_conns(os_pid)
            if net.get("net_conns") is not None:
                vals["net_conns"] = float(net["net_conns"])
            if net.get("net_listening") is not None:
                vals["net_listening"] = float(net["net_listening"])
        if not vals:
            return
        cutoff = now - STATS_WINDOW_S
        with self._hist_lock:
            hist = self._history.setdefault(os_pid, {})
            for k, v in vals.items():
                lst = hist.setdefault(k, [])
                lst.append((now, float(v)))
                while lst and lst[0][0] < cutoff:
                    lst.pop(0)

    def _sample_all(self):
        now = time.time()
        self._sample_tick += 1
        with_net = (self._sample_tick % 5 == 0)
        seen = {}
        for store in (self.procs, self.builds, self.flashes):
            for pid, rec in list(store.items()):
                if self._proc_state(rec)[0] == "running":
                    seen[rec["proc"].pid] = pid
        for os_pid, project_id in seen.items():
            with self._hist_lock:
                self._hist_project[os_pid] = project_id
            self._sample_pid(os_pid, now, with_net)
        with self._hist_lock:
            dead = [p for p in self._history if p not in seen]
        for os_pid in dead:
            project_id = self._hist_project.get(os_pid)
            if project_id:
                self._snapshot_session(project_id, os_pid, now)
            with self._hist_lock:
                self._history.pop(os_pid, None)
                self._hist_project.pop(os_pid, None)
                self._stat_prev.pop(os_pid, None)
                self._io_prev.pop(os_pid, None)

    def _stats_sampler(self):
        while True:
            try:
                self._sample_all()
            except Exception:
                pass
            time.sleep(1.0)

    def reload_manifests(self):
        """(Re)load the standard per-project pilOt.project.json manifests
        plus inline config overrides. Tracked processes are preserved."""
        found = {}
        self.manifest_errors = []
        for pattern in self.manifest_globs:
            for path in sorted(self.root.glob(pattern)):
                try:
                    rel_parts = path.relative_to(self.root).parts
                except ValueError:
                    rel_parts = path.parts
                if any(seg in ("templates", ".git", "node_modules", "__pycache__")
                       for seg in rel_parts):
                    continue  # templates are examples, not live projects
                try:
                    data = json.loads(path.read_text(encoding="utf-8"))
                    if not data.get("schema") or not data.get("id"):
                        raise ValueError("manifest needs 'schema' and 'id'")
                    try:
                        rel = path.parent.relative_to(self.root).as_posix()
                    except ValueError:
                        rel = str(path.parent)
                    data["dir"] = rel
                    data["_manifest"] = str(path)
                    found[data["id"]] = data
                except Exception as e:
                    self.manifest_errors.append({"path": str(path), "error": str(e)})
        for p in self._inline:  # inline config overrides/adds
            found[p["id"]] = p
        with LOCK:
            self.projects = found
        self._recompute_ports()

    def _recompute_ports(self):
        """Master port map: config.json `ports` (project id -> port) merged
        with manifest `port` fields and ports parsed from url/health_url.
        Any port claimed by more than one project is flagged in
        self.port_conflicts and surfaced by /api/ports + the UI."""
        by_project, conflicts = {}, {}
        for pid, p in self.projects.items():
            port = p.get("port")
            src = "manifest.port" if port else None
            if not port and pid in self.port_registry:
                port, src = self.port_registry[pid], "config.ports"
            if not port:
                port = _url_port(p.get("url")) or _url_port(p.get("health_url"))
                src = "url" if port else None
            if not port:
                for a in p.get("args", []):
                    if a.get("name") in ("port", "serve") and \
                            isinstance(a.get("default"), int) and \
                            a.get("default") > 1024:
                        port, src = a["default"], "args." + a["name"]
                        break
            if port:
                by_project[pid] = {"port": int(port), "source": src,
                                   "label": p.get("label", pid)}
        seen = {}
        for pid, info in by_project.items():
            seen.setdefault(info["port"], []).append(pid)
        for port, pids in seen.items():
            if len(pids) > 1:
                for pid in pids:
                    conflicts[pid] = [x for x in pids if x != pid]
        self.port_map = by_project
        self.port_conflicts = conflicts

    def app_type(self, p):
        """app-be: backend server that must be running before its UI opens;
        app-fe: frontend-only (no server); others: app-desktop/job/firmware."""
        if p.get("app") in APP_TYPES:
            return p["app"]
        kind = p.get("kind", "server")
        if kind == "server":
            return "app-be"
        if kind == "desktop":
            return "app-desktop"
        return kind if kind in APP_TYPES else "job"

    # -- lookup ------------------------------------------------------------
    def get(self, pid):
        try:
            return self.projects[pid]
        except KeyError:
            raise NotFound(pid)

    def _dir(self, p):
        d = Path(p.get("dir", "."))
        return d if d.is_absolute() else (self.root / d)

    # -- command construction ----------------------------------------------
    def _candidate(self, p, cand, for_preview=False):
        """Resolve one exe candidate: env:VAR | absolute | relative | bare name."""
        if cand.startswith("env:"):
            v = os.environ.get(cand[4:])
            if v and Path(v).exists():
                return v
            return (v or cand) if for_preview else None
        pp = Path(cand)
        if pp.is_absolute():
            return str(pp) if (pp.exists() or for_preview) else None
        if "/" in cand or "\\" in cand:
            full = self._dir(p) / cand
            return str(full) if (full.exists() or for_preview) else None
        found = shutil.which(cand)
        return found or (cand if for_preview else None)

    def _resolve_exe(self, p, for_preview=False):
        cands = p.get("exe_candidates") or []
        for c in cands:
            got = self._candidate(p, c, for_preview)
            if got:
                return got
        if cands:
            if for_preview:
                return cands[0]
            hint = ""
            if p.get("build_command"):
                hint = f" Build it first: {_preview(p['build_command'])}"
            raise ProjectError(f"executable not found (tried {', '.join(cands)}).{hint}")
        return None

    def _resolve_argv0(self, argv):
        if argv and "/" not in argv[0] and "\\" not in argv[0] and argv[0] != "{exe}":
            found = shutil.which(argv[0])
            if found:
                argv = [found] + list(argv[1:])
        return argv

    def _substitute(self, token, p, values=None, for_preview=False):
        values = values or {}
        schema = {s["name"]: s for s in p.get("args", [])}

        def arg_repl(m):
            name = m.group(1)
            if name in values:
                return str(values[name])
            return str(schema.get(name, {}).get("default") or "")

        token = re.sub(r"\{arg:([\w\-]+)\}", arg_repl, str(token))
        token = token.replace("{root}", str(self.root))
        token = token.replace("{dir}", str(self._dir(p)))
        if "{exe}" in token:
            token = token.replace("{exe}", self._resolve_exe(p, for_preview) or token)
        return token

    def _base_argv(self, p, for_preview=False, values=None, preset=None):
        raw = list((preset or {}).get("command") or p.get("command", []))
        argv = [self._substitute(t, p, values, for_preview) for t in raw]
        return self._resolve_argv0(argv)

    def _preset(self, p, preset_id):
        for pr in p.get("presets", []):
            if pr["id"] == preset_id:
                return pr
        raise ProjectError(f"unknown preset '{preset_id}' for {p['id']}")

    @staticmethod
    def _validate_value(spec, value):
        name, typ = spec["name"], spec.get("type", "string")
        if typ == "bool":
            if isinstance(value, bool):
                return value
            if isinstance(value, str) and value.lower() in ("true", "false", "1", "0"):
                return value.lower() in ("true", "1")
            raise ProjectError(f"arg '{name}' must be true/false")
        if typ == "number":
            if isinstance(value, bool):
                raise ProjectError(f"arg '{name}' must be a number")
            try:
                num = float(value)
            except (TypeError, ValueError):
                raise ProjectError(f"arg '{name}' must be a number")
            if "min" in spec and num < spec["min"]:
                raise ProjectError(f"arg '{name}' must be >= {spec['min']}")
            if "max" in spec and num > spec["max"]:
                raise ProjectError(f"arg '{name}' must be <= {spec['max']}")
            return int(num) if float(num).is_integer() else num
        # string / enum
        value = "" if value is None else str(value)
        if any(c in value for c in "\r\n\x00") or len(value) > 512:
            raise ProjectError(f"arg '{name}' has illegal characters")
        if typ == "enum" and value not in spec.get("choices", []):
            raise ProjectError(
                f"arg '{name}' must be one of {spec.get('choices')}, got '{value}'")
        if value.startswith("-"):
            raise ProjectError(f"arg '{name}' must not start with '-'")
        return value

    def _validated(self, p, values):
        values = values or {}
        schema = {s["name"]: s for s in p.get("args", [])}
        for key in values:
            if key not in schema:
                raise ProjectError(f"unknown arg '{key}' for {p['id']}")
        return {k: self._validate_value(schema[k], v) for k, v in values.items()}

    def build_argv(self, p, preset_id=None, values=None, for_preview=False):
        preset = self._preset(p, preset_id) if preset_id else None
        vals = self._validated(p, values)
        argv = self._base_argv(p, for_preview, vals, preset)
        if preset:
            argv += list(preset.get("extra", []))
        positional, flags = [], []
        for spec in p.get("args", []):
            name = spec["name"]
            if name not in vals:
                if spec.get("positional") and spec.get("required") \
                        and spec.get("default") in (None, ""):
                    raise ProjectError(f"missing required positional arg '{name}'")
                continue
            val = vals[name]
            if spec.get("positional"):
                if val != "" and val is not None:
                    positional.append(str(val))
                elif spec.get("required"):
                    raise ProjectError(f"missing required positional arg '{name}'")
                continue
            if spec.get("type") == "bool":
                if val and spec.get("flag"):
                    flags.append(spec["flag"])
                continue
            if val == spec.get("default") or val == "" or not spec.get("flag"):
                continue  # flagless args exist only for {arg:name} substitution
            flags += [spec["flag"], str(val)]
        return argv + positional + flags

    def _effective_url(self, p, values):
        values = values or {}
        addr = str(values.get("addr", "") or "")
        base = p.get("url")
        if addr and ":" in addr:
            port = addr.rsplit(":", 1)[-1]
            scheme = "https" if values.get("tls-cert") else "http"
            path = "/"
            if base:
                try:
                    path = urllib.parse.urlparse(base).path or "/"
                except Exception:
                    pass
            return f"{scheme}://127.0.0.1:{port}{path}"
        return base

    # -- process lifecycle ---------------------------------------------------
    def _log_path(self, pid, slot):
        suffix = f".{slot}" if slot in ("build", "flash") else ""
        return self.log_dir / f"{pid}{suffix}.log"

    def _env_for(self, p):
        env = dict(os.environ)
        for k, v in (p.get("env") or {}).items():
            env[k] = self._substitute(str(v), p, {})
        return env

    # -- persisted run state (re-attach after a server restart) ----------
    def _proc_state(self, rec):
        """(state, exit_code) for a Popen or a re-attached _PidHandle.

        A finished handle with unknown code polls -1, reported here as
        exit_code None (state is still "exited").
        """
        if not rec:
            return ("stopped", None)
        rc = rec["proc"].poll()
        if rc is None:
            return ("running", None)
        return ("exited", None if rc == -1 else rc)

    def _persist(self):
        """Atomically snapshot tracked processes + preset results.

        Called on spawn/stop/supersede and on first sight of a process
        exiting. Failures are swallowed: persistence must never break
        process management itself.
        """
        try:
            data = {"version": 1, "updated_at": _now(), "projects": {}}
            by_slot = (("run", self.procs), ("build", self.builds),
                       ("flash", self.flashes))
            for pid in {p for _, store in by_slot for p in store} | \
                    {pid for (pid, _) in self.preset_results}:
                entry = {"slots": {}, "preset_results": {}}
                for slot, store in by_slot:
                    rec = store.get(pid)
                    if not rec:
                        continue
                    state, code = self._proc_state(rec)
                    entry["slots"][slot] = {
                        "os_pid": rec["proc"].pid,
                        "preset": rec.get("preset"),
                        "name": rec.get("name") or "",
                        "started_at": rec.get("started_at"),
                        "log": rec.get("log"),
                        "argv_preview": rec.get("argv_preview")
                            or _preview(rec.get("argv") or []),
                        "url": rec.get("url"),
                        "created_epoch": rec.get("created_epoch"),
                        "state": state,
                        "exit_code": code if state == "exited" else None,
                    }
                for (pp, preset), res in self.preset_results.items():
                    if pp == pid:
                        entry["preset_results"][preset] = dict(res)
                data["projects"][pid] = entry
            tmp = self.state_path.with_name(self.state_path.name + ".tmp")
            tmp.parent.mkdir(parents=True, exist_ok=True)
            tmp.write_text(json.dumps(data, indent=1), encoding="utf-8")
            os.replace(tmp, self.state_path)
        except Exception:
            pass

    def _restore_state(self):
        """Re-attach processes recorded by a previous server instance.

        A slot is re-attached only when the recorded PID is still the
        same process (creation-time match when both are known), so a
        recycled PID is never adopted. Dead slots come back as exited
        so the last result (and its log file) stays visible.
        """
        try:
            data = json.loads(self.state_path.read_text(encoding="utf-8"))
        except Exception:
            return
        stores = {"run": self.procs, "build": self.builds, "flash": self.flashes}
        for pid, entry in (data.get("projects") or {}).items():
            if pid not in self.projects:
                continue
            for preset, res in (entry.get("preset_results") or {}).items():
                self.preset_results[(pid, preset)] = {
                    "state": res.get("state"), "exit_code": res.get("exit_code"),
                    "started_at": res.get("started_at")}
            for slot, s in (entry.get("slots") or {}).items():
                store = stores.get(slot)
                if store is None or pid in store:
                    continue
                try:
                    os_pid = int(s.get("os_pid") or 0)
                except (TypeError, ValueError):
                    continue
                if os_pid <= 0:
                    continue
                created_now = _os_proc_metrics(os_pid).get("created_epoch") \
                    if _pid_alive(os_pid) else None
                stored_created = s.get("created_epoch")
                if stored_created and created_now and \
                        abs(float(stored_created) - float(created_now)) > 2.0:
                    continue  # PID recycled by an unrelated process
                rec = {"proc": _PidHandle(os_pid, exit_code=s.get("exit_code")),
                       "argv": [], "argv_preview": s.get("argv_preview") or "",
                       "started_at": s.get("started_at"), "log": s.get("log"),
                       "preset": s.get("preset"), "name": s.get("name") or "",
                       "url": s.get("url"),
                       "created_epoch": created_now or stored_created,
                       "detached": True,
                       "_exit_logged": s.get("state") == "exited"}
                store[pid] = rec

    def _spawn(self, pid, argv, cwd, slot="run", p=None, name=None):
        log_path = self._log_path(pid, slot)
        # fresh log per run: the console starts empty on every new run
        logf = open(log_path, "wb")
        label = f" [{name}]" if name else ""
        logf.write(f"=== {slot}{label} {_now()}  $ {_preview(argv)}  (cwd={cwd})\n".encode())
        logf.flush()
        # CREATE_NO_WINDOW: the child gets its own hidden console, NOT the
        # server's console, so closing/killing the server does not take it
        # down; the persisted PID in run_state.json lets the next instance
        # adopt it. (DETACHED_PROCESS is wrong here: Windows PowerShell 5.1
        # needs a console and exits silently when launched detached.)
        flags = (subprocess.CREATE_NEW_PROCESS_GROUP
                 | subprocess.CREATE_NO_WINDOW) if os.name == "nt" else 0
        try:
            proc = subprocess.Popen(argv, cwd=str(cwd), stdin=subprocess.DEVNULL,
                                    stdout=logf, stderr=subprocess.STDOUT,
                                    creationflags=flags,
                                    env=self._env_for(p) if p else None)
        except OSError as e:
            logf.write(f"!!! spawn failed: {e}\n".encode())
            logf.close()
            raise ProjectError(f"could not start: {e}")
        return {"proc": proc, "argv": argv, "started_at": _now(),
                "log": str(log_path), "_logf": logf,
                "created_epoch": _os_proc_metrics(proc.pid).get("created_epoch")}

    def _note_preset(self, pid, rec, state, exit_code=None):
        """Remember the last result of a preset run for status()/public()."""
        if rec and rec.get("preset"):
            new = {"state": state, "exit_code": exit_code,
                   "started_at": rec.get("started_at")}
            if self.preset_results.get((pid, rec["preset"])) != new:
                self.preset_results[(pid, rec["preset"])] = new
                self._persist()

    def _kill_rec(self, rec):
        """Terminate a tracked process record (tree-kill on Windows)."""
        if not rec or self._proc_state(rec)[0] != "running":
            return
        proc = rec["proc"]
        if os.name == "nt":
            subprocess.run(["taskkill", "/PID", str(proc.pid), "/T", "/F"],
                           capture_output=True)
        else:
            proc.terminate()
        try:
            proc.wait(timeout=6)
        except subprocess.TimeoutExpired:
            proc.kill()

    def _kill_all_slots(self, pid):
        """Auto-stop: a new command for a project supersedes whatever is
        running for it (run/build/flash) instead of erroring. Killed
        presets keep their last result (exited + exit code) for the UI."""
        for store in (self.procs, self.builds, self.flashes):
            with LOCK:
                rec = store.pop(pid, None)
            if rec:
                self._kill_rec(rec)
                self._note_preset(pid, rec, "exited",
                                  self._proc_state(rec)[1])
        self._persist()

    def start(self, pid, preset_id=None, values=None, name=None):
        p = self.get(pid)
        if p.get("self"):
            raise PermissionError("the doc server itself cannot be stopped/restarted from here")
        self._kill_all_slots(pid)
        with LOCK:
            argv = self.build_argv(p, preset_id, values)
            rec = self._spawn(pid, argv, self._dir(p), p=p, name=name)
            rec["preset"] = preset_id
            rec["name"] = name or ""
            rec["url"] = self._effective_url(p, values or {})
            self.procs[pid] = rec
        self._persist()
        time.sleep(0.35)
        return self.status(pid)

    def _run_slot(self, pid, slot, values=None):
        p = self.get(pid)
        cmd = p.get(f"{slot}_command")
        if not cmd:
            raise ProjectError(f"{pid} has no {slot}_command configured")
        vals = self._validated(p, values)
        argv = self._resolve_argv0(
            [self._substitute(t, p, vals) for t in cmd])
        store = self.builds if slot == "build" else self.flashes
        self._kill_all_slots(pid)   # supersede any running command for this project
        with LOCK:
            rec = self._spawn(pid, argv, self._dir(p), slot=slot, p=p)
            store[pid] = rec
        self._persist()
        time.sleep(0.2)
        return self.status(pid)

    def build(self, pid, values=None):
        return self._run_slot(pid, "build", values)

    def flash(self, pid, values=None):
        return self._run_slot(pid, "flash", values)

    def _launch_file_manager(self, path):
        if os.name == "nt":
            os.startfile(str(path))  # explorer / default app
        elif sys.platform == "darwin":
            subprocess.Popen(["open", str(path)])
        else:
            subprocess.Popen(["xdg-open", str(path)])

    def open_path(self, pid, target="dir"):
        """Open the project folder (or a path inside it) in the file manager."""
        p = self.get(pid)
        base = self._dir(p).resolve()
        if target in (None, "", "dir"):
            dest = base
        elif target == "manifest":
            dest = Path(p.get("_manifest") or base / "pilOt.project.json").resolve()
        else:
            rel = str(target)
            if rel.startswith("file:"):
                rel = rel[5:]
            dest = (base / rel).resolve()
            if not dest.is_relative_to(base):
                raise ProjectError(f"path '{target}' escapes the project directory")
        if not dest.exists():
            raise ProjectError(f"path does not exist: {dest}")
        self._launch_file_manager(dest)
        return {"id": pid, "path": str(dest), "target": target or "dir"}

    def stop(self, pid):
        p = self.get(pid)
        if p.get("self"):
            raise PermissionError("the doc server itself cannot be stopped from here")
        # Kill run+build+flash but keep the records so status reports
        # "exited" (with exit code) instead of forgetting the run.
        for store in (self.procs, self.builds, self.flashes):
            with LOCK:
                rec = store.get(pid)
            if rec:
                self._kill_rec(rec)
                self._note_preset(pid, rec, "exited",
                                  self._proc_state(rec)[1])
        self._persist()
        return self.status(pid)

    # -- observability: per-process CPU / memory / IO / network ---------------
    def proc_stats(self, pid, mode=None):
        """Live stats for the project's running process (run/build/flash).

        mode: None = everything; 'proc'/'io' skip the netstat call;
        'net' skips the process counters. Keeps the fast poll fast.
        """
        self.get(pid)
        rec = slot = None
        for nm, store in (("run", self.procs), ("build", self.builds), ("flash", self.flashes)):
            r = store.get(pid)
            if r and self._proc_state(r)[0] == "running":
                rec, slot = r, nm
                break
        if rec is None:
            for nm, store in (("run", self.procs), ("build", self.builds), ("flash", self.flashes)):
                r = store.get(pid)
                if r:
                    st = self._slot_status(r)
                    out = {"id": pid, "state": st["state"], "slot": nm, "pid": r["proc"].pid,
                           "name": r.get("name") or "", "exit_code": st.get("exit_code"),
                           "at": _now()}
                    prev = self._previous_payload(pid)
                    if prev:
                        out.update(prev)
                        out["session"] = "previous"
                    return out
            out = {"id": pid, "state": "stopped", "at": _now()}
            prev = self._previous_payload(pid)
            if prev:
                out.update(prev)
                out["session"] = "previous"
            return out
        os_pid = rec["proc"].pid
        m = _os_proc_metrics(os_pid) if mode in (None, "proc", "io") else {}
        now_wall = time.time()
        cpu = m.get("cpu_s")
        cur = avg = elapsed = None
        if m.get("created_epoch"):
            elapsed = max(0.0, now_wall - m["created_epoch"])
        prev = self._stat_prev.get(os_pid)
        if cpu is not None:
            if prev and now_wall > prev[1]:
                cur = max(0.0, 100.0 * (cpu - prev[0]) / (now_wall - prev[1]))
            self._stat_prev[os_pid] = (cpu, now_wall)
            if elapsed and elapsed > 0:
                avg = 100.0 * cpu / elapsed
        net = _net_conns(os_pid) if mode in (None, "net") else \
            {"net_conns": None, "net_listening": None}

        def mb(v):
            return None if v is None else round(v / 1048576.0, 2)

        out = {"id": pid, "state": "running", "slot": slot, "pid": os_pid,
               "name": rec.get("name") or "", "elapsed_s": None if elapsed is None else round(elapsed, 1),
               "cpu_pct": None if cur is None else round(cur, 1),
               "cpu_avg_pct": None if avg is None else round(avg, 1),
               "mem_mb": mb(m.get("rss_bytes")), "mem_peak_mb": mb(m.get("peak_rss_bytes")),
               "virt_mb": mb(m.get("virt_bytes")),
               "io_read_mb": mb(m.get("io_read_bytes")), "io_write_mb": mb(m.get("io_write_bytes")),
               "io_read_ops": m.get("io_read_ops"), "io_write_ops": m.get("io_write_ops"),
               "net_conns": net.get("net_conns"), "net_listening": net.get("net_listening"),
               "at": _now()}
        # Last-hour timeseries (sampler-fed) + previous-session fallback for
        # fresh runs with too few samples yet.
        out.update(self._history_payload(os_pid, now=now_wall))
        prev = self._previous_payload(pid)
        if prev and prev.get("os_pid") != os_pid:
            out["previous"] = prev
        return out

    # -- status / logs ---------------------------------------------------------
    def _slot_status(self, rec):
        if not rec:
            return {"state": "stopped"}
        state, code = self._proc_state(rec)
        if state == "running":
            out = {"state": "running", "pid": rec["proc"].pid,
                   "started_at": rec["started_at"], "preset": rec.get("preset")}
            if rec.get("detached"):
                out["detached"] = True  # re-attached after a server restart
            return out
        if not rec.get("_exit_logged"):
            # Record completion in the log file itself (once), so the file
            # stays truthful across restarts, not just in the web UI.
            rec["_exit_logged"] = True
            rec["exit_code"] = code
            try:
                suffix = " (completed)" if code == 0 else ""
                line = (f"=== process exited with code {code}{suffix} ===\n"
                        if code is not None else "=== process exited ===\n")
                with open(rec["log"], "a", encoding="utf-8") as f:
                    f.write(line)
            except Exception:
                pass
            self._persist()
        return {"state": "exited", "pid": rec["proc"].pid, "exit_code": code,
                "started_at": rec["started_at"], "preset": rec.get("preset")}

    def _health_ok(self, url):
        try:
            kwargs = {"timeout": 0.8}
            if str(url).startswith("https://"):
                # Workshop self-signed certs (e.g. control-plane): liveness
                # probe only, certificate pinning stays an operator/UI check.
                kwargs["context"] = ssl._create_unverified_context()
            with urllib.request.urlopen(url, **kwargs) as r:
                return 200 <= r.status < 400
        except Exception:
            return False

    def _health_ok_cached(self, url):
        """_health_ok with a 3 s cache: a closed localhost port takes ~0.8 s
        to fail on Windows, and status() is polled for every project."""
        if not url:
            return False
        cache = getattr(self, "_health_cache", None)
        if cache is None:
            cache = self._health_cache = {}
        now = time.time()
        hit = cache.get(url)
        if hit and now - hit[0] < 3.0:
            return hit[1]
        ok = self._health_ok(url)
        cache[url] = (now, ok)
        return ok

    def status(self, pid):
        p = self.get(pid)
        rec = self.procs.get(pid)
        st = self._slot_status(rec)
        if st["state"] == "stopped" and p.get("health_url") \
                and self._health_ok_cached(p["health_url"]):
            st = {"state": "running-external"}
        out = {"id": pid, "state": st["state"]}
        for k in ("pid", "exit_code", "started_at", "preset", "detached"):
            if k in st:
                out[k] = st[k]
        if rec and rec.get("name"):
            out["name"] = rec["name"]
        out["url"] = (rec or {}).get("url") if rec and st["state"] == "running" \
            else (p.get("url") if st["state"] == "running-external" else None)
        if rec:
            out["command"] = (_preview(rec["argv"]) if rec.get("argv")
                              else (rec.get("argv_preview") or ""))
        b = self._slot_status(self.builds.get(pid))
        out["build_state"] = b["state"]
        if "exit_code" in b:
            out["build_exit_code"] = b["exit_code"]
        f = self._slot_status(self.flashes.get(pid))
        out["flash_state"] = f["state"]
        if "exit_code" in f:
            out["flash_exit_code"] = f["exit_code"]
        # per-preset last-run results (for runner pill states in the UI)
        rec = self.procs.get(pid)
        if rec and rec.get("preset"):
            cur = self._slot_status(rec)
            self._note_preset(pid, rec, cur["state"], cur.get("exit_code"))
        out["presets"] = {
            pr.get("id"): self.preset_results.get((pid, pr.get("id")), {})
            for pr in p.get("presets", [])}
        return out

    def logs(self, pid, tail=120, slot="run"):
        self.get(pid)
        path = self._log_path(pid, slot if slot in ("build", "flash") else "run")
        if not path.exists():
            return ""
        lines = path.read_text(encoding="utf-8", errors="replace").splitlines()
        return "\n".join(lines[-max(1, int(tail)):])

    def public(self, p):
        presets = []
        for pr in p.get("presets", []):
            try:
                argv = self.build_argv(p, pr["id"], for_preview=True)
                cmd, err = _preview(argv), None
            except ProjectError as e:
                cmd, err = None, str(e)
            last = self.preset_results.get((p["id"], pr.get("id")), {})
            presets.append({**{k: pr.get(k) for k in ("id", "label", "description")},
                            "command": cmd, "error": err, "url": pr.get("url") or p.get("url"),
                            "last_state": last.get("state"),
                            "last_exit_code": last.get("exit_code"),
                            "last_started_at": last.get("started_at")})
        def slot_preview(key):
            cmd = p.get(key)
            if not cmd:
                return None
            try:
                return _preview(self._resolve_argv0(
                    [self._substitute(t, p, {}, for_preview=True) for t in cmd]))
            except ProjectError:
                return _preview(cmd)
        return {
            "id": p["id"], "label": p.get("label", p["id"]),
            "description": p.get("description", ""), "dir": p.get("dir", ""),
            "kind": p.get("kind", "server"), "self": bool(p.get("self")),
            "app": self.app_type(p),
            "port": (self.port_map.get(p["id"]) or {}).get("port"),
            "port_source": (self.port_map.get(p["id"]) or {}).get("source"),
            "port_conflict": self.port_conflicts.get(p["id"], []),
            "url": p.get("url"), "health_url": p.get("health_url"),
            "cwd_note": str(self._dir(p)), "abs_dir": str(self._dir(p).resolve()),
            "page": f"/project/{p['id']}",
            "manifest": p.get("_manifest"),
            "toolchain": p.get("toolchain", []),
            "docs": p.get("docs", []),
            "env": p.get("env", {}),
            "presets": presets,
            "command_preview": (slot_preview("command") or "").strip() or None,
            "build_command": slot_preview("build_command"),
            "flash_command": slot_preview("flash_command"),
            "args": p.get("args", []), "preflight": self.preflight(p),
            "status": self.status(p["id"]),
        }

    def preflight(self, p):
        """Evaluate manifest-declared environment checks."""
        out = []
        base_dir, root = self._dir(p), self.root
        for chk in p.get("preflight", []):
            typ, val = chk.get("type", "exe"), str(chk.get("value", ""))
            ok, detail = False, ""
            if typ == "exe":
                got = self._candidate(p, val)
                if got is None and p.get("exe_candidates"):
                    try:
                        got = self._resolve_exe(p)
                    except ProjectError:
                        got = None
                ok, detail = got is not None, (got or "not found")
            elif typ == "file":
                pp = Path(val)
                cands = [pp] if pp.is_absolute() else [base_dir / val, root / val]
                hit = next((c for c in cands if c.exists()), None)
                ok, detail = hit is not None, (str(hit) if hit else val)
            elif typ == "env":
                in_env = val in os.environ or val in (p.get("env") or {})
                ok, detail = in_env, ("set" if val in os.environ else
                                      "set by project env" if val in (p.get("env") or {})
                                      else "not set")
            elif typ == "port":
                try:
                    with socket.create_connection(("127.0.0.1", int(val)), timeout=0.4):
                        ok, detail = True, f"port {val} answering"
                except OSError:
                    ok, detail = False, f"port {val} free / nothing listening"
            elif typ == "http":
                ok = self._health_ok(val)
                detail = val
            else:
                detail = f"unknown check type {typ}"
            out.append({**{k: chk.get(k) for k in ("label", "type", "value", "hint")},
                        "ok": ok, "detail": detail})
        return out

    def all_public(self):
        return [self.public(p) for p in self.projects.values()]

    def light_public(self, pid):
        """Poll-friendly subset: id + label + live status (no preflight
        probes, no preset command previews)."""
        p = self.get(pid)
        return {"id": p["id"], "label": p.get("label", p["id"]),
                "status": self.status(pid)}
