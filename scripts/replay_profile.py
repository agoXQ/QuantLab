"""External sampler for a dedicated PostgreSQL 16 cgroup and local replay workers.

Open one Monitor for the run. Call dbio(names) before dispatching a sample.
On PRESS begin use probe = monitor.start([worker.pid]); at PRESS readable
call data = probe.stop(). When the Go result arrives, attach the fields from
monitor.finish(data, before, result). Keep the raw read_profile in the JSONL.
Do not run against a shared container. The persistent cgroup reader's small
CPU cost is included on both sides. Database stats are read outside timing.
"""
import ctypes
import errno
import math
import os
import re
import stat
import struct
import subprocess
import sys
import threading
import time
from pathlib import Path

from replay_bench import require


FIELDS = ("cpu", "user", "system", "throttled", "throttled_us", "current",
          "kernel_peak", "anon", "file", "shmem", "swap", "reclaimed",
          "high", "limit", "oom", "kills")
CUMULATIVE = ("cpu", "user", "system", "throttled", "throttled_us",
              "reclaimed", "high", "limit", "oom", "kills")
INTERVAL = .075

# Bash builtins handle the no-spill case without forking. Include parallel
# workers' shared file sets below pgsql_tmp as well as custom tablespaces.
_READER = r"""
set -eu
cd /sys/fs/cgroup
shopt -s nullglob globstar
declare -A cpu mem ev
while read -r cmd; do
  # Capture each dynamic sysfs file in one shot. Never seek the live file
  # between lines or reuse a field from the previous observation.
  for attempt in 1 2 3; do
    cpu=()
    mem=()
    ev=()
    while read -r k v; do
      [[ -n "$k" && "$v" = +([0-9]) ]] || continue
      cpu[$k]=$v
    done <<< "$(<cpu.stat)"
    while read -r k v; do
      [[ -n "$k" && "$v" = +([0-9]) ]] || continue
      mem[$k]=$v
    done <<< "$(<memory.stat)"
    while read -r k v; do
      [[ -n "$k" && "$v" = +([0-9]) ]] || continue
      ev[$k]=$v
    done <<< "$(<memory.events)"
    [[ -v cpu[usage_usec] && -v cpu[user_usec] && -v cpu[system_usec] &&
       -v cpu[nr_throttled] && -v cpu[throttled_usec] &&
       -v mem[anon] && -v mem[file] && -v mem[shmem] && -v mem[pgsteal] &&
       -v ev[high] && -v ev[max] && -v ev[oom] && -v ev[oom_kill] ]] && break
  done
  peak=0
  if [[ -r memory.peak ]]; then peak=$(<memory.peak); fi
  printf '%s ' "${cpu[usage_usec]}" "${cpu[user_usec]}" "${cpu[system_usec]}" \
    "${cpu[nr_throttled]}" "${cpu[throttled_usec]}" "$(<memory.current)" "$peak" \
    "${mem[anon]}" "${mem[file]}" "${mem[shmem]}" "$(<memory.swap.current)" \
    "${mem[pgsteal]}" "${ev[high]}" "${ev[max]}" "${ev[oom]}" "${ev[oom_kill]}"
  for t in "$PGDATA"/base "$PGDATA"/pg_tblspc/*/PG_*; do
    [[ -r "$t" ]] || exit 2
    bytes=0
    files=()
    for f in "$t"/pgsql_tmp/**/*; do
      if [[ -f "$f" ]]; then files+=("$f"); fi
    done
    if (( ${#files[@]} )); then
      while read -r n; do bytes=$((bytes+n)); done < <(stat -c %s "${files[@]}" 2>/dev/null || true)
    fi
    if [[ "$t" = "$PGDATA/base" ]]; then name=base; else name=${t%/*}; name=${name##*/}; fi
    printf '%s=%s ' "$name" "$bytes"
  done
  echo
done
"""


def _darwin(pid, files):
    # 64-bit Darwin proc_info.h, PROC_PIDTASKINFO and PROC_PIDFDVNODEINFO.
    # Reading vinfo_stat works even when the file no longer has a name.
    lib = ctypes.CDLL("/usr/lib/libproc.dylib", use_errno=True)
    buf = ctypes.create_string_buffer(256)
    require(lib.proc_pidinfo(pid, 4, 0, buf, len(buf)) >= 16, "cannot sample worker")
    rss = struct.unpack_from("=Q", buf, 8)[0]
    size = lib.proc_pidinfo(pid, 1, 0, None, 0)
    require(size > 0, "cannot list worker descriptors")
    table = ctypes.create_string_buffer(size + 2048)
    n = lib.proc_pidinfo(pid, 1, 0, table, len(table))
    require(0 < n < len(table), "incomplete worker descriptor list")
    for fd, kind in struct.iter_unpack("=iI", table.raw[:n]):
        if kind != 1:
            continue
        got = lib.proc_pidfdinfo(pid, fd, 1, buf, len(buf))
        if got <= 0 and ctypes.get_errno() in (errno.EBADF, errno.ENOENT):
            continue  # closed during enumeration
        require(got >= 128, "incomplete worker file statistics")
        dev, mode, links, ino = struct.unpack_from("=IHHQ", buf, 24)
        if links == 0 and stat.S_ISREG(mode):
            files[dev, ino] = struct.unpack_from("=qq", buf, 112)
    return rss


def _linux(pid, files):
    proc = Path("/proc") / str(pid)
    rss = int((proc / "statm").read_text().split()[1]) * os.sysconf("SC_PAGESIZE")
    for fd in (proc / "fd").iterdir():
        try:
            s = fd.stat()
        except FileNotFoundError:
            continue
        if s.st_nlink == 0 and stat.S_ISREG(s.st_mode):
            files[s.st_dev, s.st_ino] = s.st_size, s.st_blocks
    return rss


def application(pids):
    """One RSS per PID and one size per live unlinked regular file."""
    files = {}
    reader = _darwin if sys.platform == "darwin" else _linux
    rss = {str(pid): reader(pid, files) for pid in set(pids)}
    return dict(rss=rss, anonymous=sum(size for size, _ in files.values()),
                anonymous_blocks=sum(blocks * 512 for _, blocks in files.values()))


def measure(profile, sample):
    """Recompute from simultaneous observations. Keep invalid series for diagnosis."""
    points = profile["points"]
    require(len(points) >= 2, "incomplete sampler endpoints")
    a, z = points[0], points[-1]
    span = z["ns"] - a["ns"]
    elapsed = sample["elapsed_ns"]
    require(span > 0 and type(elapsed) is int and elapsed > 0, "invalid elapsed time")
    issues = []

    def check(ok, reason):
        if not ok and reason not in issues:
            issues.append(reason)

    def delta(k):
        return z[k] - a[k]

    def peak(k):
        return max(p[k] for p in points)

    before, after = profile["before"], profile["after"]
    check(profile["settled"] is True, "database counters not settled")
    check(bool(before) and before.keys() == after.keys(), "database coverage changed")
    files, writes = 0, 0
    for name in before.keys() & after.keys():
        b, f = before[name], after[name]
        require(len(b) == len(f) == 3 and all(type(i) is int and i >= 0 for i in b + f),
                "invalid database statistics")
        check(f[0] >= b[0] and f[1] >= b[1] and f[2] == b[2], "database counter reset")
        files += f[0] - b[0]
        writes += f[1] - b[1]

    for p in points:
        require(all(type(p[k]) is int and p[k] >= 0 for k in (*FIELDS, "ns", "anonymous", "anonymous_blocks")),
                "invalid cgroup or file sample")
        check(bool(p["rss"]) and p["rss"].keys() == a["rss"].keys()
              and all(type(n) is int and n > 0 for n in p["rss"].values()), "missing worker")
        check("base" in p["temp"] and p["temp"].keys() == a["temp"].keys()
              and all(type(n) is int and n >= 0 for n in p["temp"].values()), "missing tablespace")
    gaps, cores = [], []
    for p, q in zip(points, points[1:]):
        gap = q["ns"] - p["ns"]
        gaps.append(gap)
        check(0 < gap <= 500_000_000, "sampling gap")
        check(all(q[k] >= p[k] for k in CUMULATIVE), "counter reset")
        if gap > 0:
            cores.append((q["cpu"] - p["cpu"]) * 1000 / gap)
    check(len(points) >= 3, "missing interior samples")
    check(abs(span - elapsed) * 1000 <= 35 * elapsed, "unmatched interval")
    check(peak("swap") == 0, "swap in use")
    oom = bool(delta("oom") or delta("kills"))
    check(not oom, "OOM")
    check(z["anonymous"] == 0, "anonymous files still live")
    cut = min(points, key=lambda p: abs(p["ns"] - a["ns"] - sample["stages"]["preparation"]))
    cores.sort()
    return dict(read_profile=profile, db_samples=len(points), db_gap_s=max(gaps)/1e9,
                db_elapsed_ns=span, db_meter_vs_app=span/elapsed, db_cpu_ns=delta("cpu")*1000,
                db_user_ns=delta("user")*1000, db_system_ns=delta("system")*1000,
                db_preparation_cpu_ns=(cut["cpu"] - a["cpu"])*1000,
                db_execution_cpu_ns=(z["cpu"] - cut["cpu"])*1000,
                db_mean_cores=delta("cpu")*1000/span, db_high_cores=cores[-1],
                db_p95_cores=cores[math.ceil(.95*len(cores))-1],
                db_throttle_count=delta("throttled"), db_throttle_ns=delta("throttled_us")*1000,
                db_peak_bytes=peak("current"), db_kernel_peak=peak("kernel_peak"),
                db_anon_peak=peak("anon"), db_shmem_peak=peak("shmem"),
                db_file_peak=peak("file"), db_swap_peak=peak("swap"),
                db_anon_shmem_peak=max(p["anon"] + p["shmem"] for p in points),
                db_events={k: delta(k) for k in ("high", "limit", "oom", "kills", "reclaimed")},
                temp_peak_bytes=max(sum(p["temp"].values()) for p in points),
                temp_files=files, temp_written_bytes=writes,
                app_sampled_rss_bytes=max(sum(p["rss"].values()) for p in points),
                app_anonymous_peak=peak("anonymous"), app_anonymous_blocks_peak=peak("anonymous_blocks"),
                oom=oom, sampling_complete=not issues, sampling_issues=issues)


class _Probe:
    def __init__(self, point):
        self.point = point
        self.done = threading.Event()
        self.points = [point()]
        self.error = None
        self.thread = threading.Thread(target=self._sample, daemon=True)
        self.thread.start()

    def _sample(self):
        try:
            while not self.done.wait(INTERVAL):
                self.points.append(self.point())
        except Exception as exc:
            self.error = exc

    def stop(self):
        self.done.set()
        self.thread.join()
        if self.error:
            raise self.error
        self.points.append(self.point())
        return self.points


class Monitor:
    """One sampler per isolated container. Measure concurrent workers together."""
    def __init__(self, container, user="postgres"):
        require(re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]*", container), "invalid container")
        self.container = container
        self.user = user
        self.pending = None

    def __enter__(self):
        self.proc = subprocess.Popen(["docker", "exec", "-i", self.container, "bash", "-c", _READER],
                                     text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE, bufsize=1)
        try:
            self._point([os.getpid()])
        except Exception:
            self.__exit__(None, None, None)
            raise
        return self

    def __exit__(self, *_):
        try:
            if self.pending and self.pending.thread.is_alive():
                self.pending.stop()
        finally:
            self.proc.stdin.close()
            self.proc.stdout.close()
            self.proc.wait(timeout=10)

    def _point(self, pids):
        self.proc.stdin.write("sample\n")
        self.proc.stdin.flush()
        values = self.proc.stdout.readline().split()
        require(len(values) > len(FIELDS), "missing cgroup data")
        point = dict(zip(FIELDS, map(int, values[:len(FIELDS)])))
        point["ns"] = time.monotonic_ns()
        point["temp"] = {s: int(n) for s, n in (x.split("=") for x in values[len(FIELDS):])}
        point.update(application(pids))
        return point

    def dbio(self, names):
        names = set(names)
        require(names and all(re.fullmatch(r"[a-zA-Z0-9_]+", s) for s in names), "bad database names")
        quoted = ",".join("'" + name + "'" for name in sorted(names))
        stmt = ("SELECT datname, temp_files, temp_bytes, "
                "coalesce((extract(epoch from stats_reset)*1000000)::bigint,0) "
                f"FROM pg_stat_database WHERE datname IN ({quoted})")
        text = subprocess.check_output(["docker", "exec", self.container, "psql", "-X", "-U",
                                        self.user, "-d", "postgres", "-At", "-v", "ON_ERROR_STOP=1",
                                        "-c", stmt], text=True, timeout=20)
        rows = {k: list(map(int, v)) for k, *v in (line.split("|") for line in text.splitlines())}
        require(rows.keys() == names, "missing database statistics")
        return rows

    def start(self, pids):
        require(pids and (not self.pending or not self.pending.thread.is_alive()), "sampler already active")
        self.pending = _Probe(lambda: self._point(pids))
        return self.pending

    def finish(self, data, first, sample):
        # pg_stat_database can lag active sessions. Allow a full flush interval
        # after readability, then verify stability using independent snapshots.
        delay = 1.1 - (time.monotonic_ns() - data[-1]["ns"]) / 1e9
        if delay > 0:
            time.sleep(delay)
        last = self.dbio(first)
        settled = False
        for _ in range(3):
            time.sleep(.1)
            after = self.dbio(first)
            if after == last:
                settled = True
                break
            last = after
        return measure(dict(points=data, before=first, after=after, settled=settled), sample)
