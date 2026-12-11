"""One local, read-only resource sample for the web and postgres Compose roles."""
import argparse
import json
from pathlib import Path
import re
import subprocess
import time

ROLES = ("web", "postgres")
DOCKER = ["/usr/bin/docker", "--host", "unix:///var/run/docker.sock"]
CGROOT = Path("/sys/fs/cgroup")
CONTAINER_ID = re.compile(r"[a-f0-9]{64}")
IMAGE_ID = re.compile(r"sha256:[a-f0-9]{64}")


def run(*args):
    try:
        result = subprocess.run(args, text=True, capture_output=True, timeout=5, check=False)
        return result.stdout.strip() if result.returncode == 0 else None
    except (OSError, subprocess.TimeoutExpired):
        return None


def inspect(project, role):
    output = run(*DOCKER, "ps", "-aq", "--no-trunc", "--filter",
                 f"label=com.docker.compose.project={project}", "--filter",
                 f"label=com.docker.compose.service={role}")
    ids = output.splitlines() if output else []
    if len(ids) != 1 or not CONTAINER_ID.fullmatch(ids[0]):
        return None
    cid = ids[0]
    row = run(*DOCKER, "inspect", "--type", "container", "--format",
              "{{.State.Status}} {{.State.Pid}} {{.State.ExitCode}} {{.State.OOMKilled}} {{.RestartCount}} {{.Image}}", cid)
    if not row or len(row.split()) != 6:
        return None
    status, pid, exit_code, oom, restarts, build = row.split()
    try:
        return {
            "id": cid, "pid": int(pid), "running": status == "running",
            "exitCode": int(exit_code) if status in ("exited", "dead") else None,
            "oomKilled": (oom == "true") if status in ("exited", "dead") and oom in ("true", "false") else None,
            "restartCount": int(restarts),
            "buildId": build if IMAGE_ID.fullmatch(build) else None,
        }
    except ValueError:
        return None


def process_cgroup(pid):
    if pid <= 0:
        return None
    try:
        for row in Path(f"/proc/{pid}/cgroup").read_text().splitlines():
            if row.startswith("0::/"):
                path = (CGROOT / row[4:]).resolve()
                return path if path.is_relative_to(CGROOT) else None
    except OSError:
        pass
    return None


def resources(state):
    if not state or not state["running"]:
        return None
    path = process_cgroup(state["pid"])
    cid = state["id"]
    if path is None or path.name not in (cid, f"docker-{cid}.scope"):
        return None
    try:
        identity = path.stat().st_ino
    except OSError:
        return None
    cpu, peak = None, None
    try:
        cpu = next(int(row.split()[1]) for row in (path / "cpu.stat").read_text().splitlines()
                   if row.startswith("usage_usec "))
    except (OSError, ValueError, StopIteration, IndexError):
        pass
    try:
        peak = int((path / "memory.peak").read_text().strip())
    except (OSError, ValueError):
        pass
    return identity, time.monotonic(), cpu, peak


def summary(before, first, after, last):
    row = {key: (after or {}).get(key) for key in ("buildId", "running", "restartCount", "exitCode", "oomKilled")}
    row.update(cpuAvgPctOfOneCore=None, memoryPeakMiB=None)
    if last and last[3] is not None:
        row["memoryPeakMiB"] = round(last[3] / 1048576, 2)
    if (before and after and before["id"] == after["id"] and before["pid"] == after["pid"]
            and first and last and first[0] == last[0] and last[1] > first[1]
            and first[2] is not None and last[2] is not None and last[2] >= first[2]):
        row["cpuAvgPctOfOneCore"] = round((last[2] - first[2]) / (last[1] - first[1]) / 10000, 2)
    return row


def collect(project, roles, seconds):
    if run("/usr/bin/systemctl", "is-active", "docker.service") != "active":
        return {"schemaVersion": 1, "sourceStatus": "docker_unavailable",
                "services": {role: summary(None, None, None, None) for role in roles}}
    before = {role: inspect(project, role) for role in roles}
    start = {role: resources(before[role]) for role in roles}
    if any(start.values()):
        time.sleep(seconds)
    # Do not intentionally activate the Docker socket on a stopped daemon.
    active = run("/usr/bin/systemctl", "is-active", "docker.service") == "active"
    after = {role: inspect(project, role) if active else None for role in roles}
    end = {role: resources(after[role]) for role in roles}
    return {"schemaVersion": 1,
            "sourceStatus": "available" if any(after.values()) else "no_container_data",
            "services": {role: summary(before[role], start[role], after[role], end[role]) for role in roles}}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", default="reimplementation", help="Docker Compose project label")
    parser.add_argument("--role", choices=ROLES, action="append", help="role to sample; repeat to select both")
    parser.add_argument("--seconds", type=int, default=2, choices=range(1, 61), metavar="1-60")
    parser.add_argument("--samples", type=int, default=1, metavar="COUNT")
    parser.add_argument("--every", type=int, default=60, metavar="SECONDS", help="minimum gap between sample starts")
    args = parser.parse_args()
    if not re.fullmatch(r"[a-z0-9][a-z0-9_-]{0,79}", args.project):
        parser.error("invalid Compose project label")
    if not 1 <= args.samples <= 1440 or not args.seconds <= args.every <= 86400:
        parser.error("samples must be 1-1440; every must be between seconds and 86400")
    roles = tuple(dict.fromkeys(args.role or ROLES))
    for n in range(args.samples):
        started = time.monotonic()
        report = collect(args.project, roles, args.seconds)
        print(json.dumps(report, indent=2 if args.samples == 1 else None), flush=True)
        if n + 1 < args.samples:
            time.sleep(max(0, args.every - (time.monotonic() - started)))


if __name__ == "__main__":
    main()
