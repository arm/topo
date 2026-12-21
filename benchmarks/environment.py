"""Check machine prerequisites and manage trial state outside the timed phases."""

import json
import re
import shlex
import tempfile
import time
from contextlib import contextmanager
from pathlib import Path

import capture
import traffic


def cleanup(target, name):
    # Only remove resources labelled with this unique trial's Compose project.
    if not re.fullmatch("tb[0-9a-f]{12}", name):
        raise ValueError(name)
    label = "label=com.docker.compose.project=" + name
    capture.remote(
        target,
        f"""set -e
ids=$(docker ps -aq --filter {label})
if [ -n "$ids" ]; then docker rm -f $ids; fi
for kind in network volume; do
  ids=$(docker "$kind" ls -q --filter {label})
  if [ -n "$ids" ]; then docker "$kind" rm $ids; fi
done
rm -rf -- "$HOME/{name}" """,
        120,
    )


def docker(args, workflow, *parts):
    cmd = ["docker", *parts]
    if workflow == "ssh":
        return capture.remote(args.target, shlex.join(cmd), 300)
    code, out, err = capture.execute(cmd, None, 300)
    if code:
        raise RuntimeError(err[-500:] or "Docker command failed")
    return out.strip()


def history(args, workflow):
    raw = docker(
        args, workflow, "buildx", "history", "ls", "--format", "json", "--no-trunc"
    )
    try:
        entries = json.loads(raw or "[]") or []
    except json.JSONDecodeError:
        entries = [json.loads(line) for line in raw.splitlines()]
    if isinstance(entries, dict):
        entries = [entries]
    return {item["ID"] for item in entries}


def inspect_builds(args, workflow, before):
    refs = sorted(history(args, workflow) - before)
    records = [
        json.loads(
            docker(
                args, workflow, "buildx", "history", "inspect", "--format", "json", ref
            )
        )
        for ref in refs
    ]
    if not records:
        return {"history_error": "No new build record"}
    return dict(
        build_ids=" ".join(refs),
        build_work_s=sum(r["Duration"] for r in records) / 1e9,
        cached_steps=sum(r["NumCachedSteps"] for r in records),
        total_steps=sum(r["NumTotalSteps"] for r in records),
    )


def reset_cache(args):
    registry = docker(
        args,
        "topo",
        "ps",
        "-aq",
        "--filter",
        "name=^/topo-registry$",
        "--filter",
        "ancestor=registry:2",
    )
    if registry:
        docker(args, "topo", "rm", "-fv", registry)
    if docker(args, "topo", "ps", "-aq", "--filter", "name=^/topo-registry$"):
        raise RuntimeError("unexpected topo-registry container remains after reset")
    for side in ("topo", "ssh"):
        docker(args, side, "buildx", "prune", "--all", "--force")
        docker(args, side, "image", "prune", "--all", "--force")


def policy_snapshot(args, folder, when):
    if getattr(args, "sandbox", None):
        code, out, err = capture.execute(
            ["sbx", "policy", "log", args.sandbox, "--type", "network", "--json"],
            None,
            30,
        )
        if code:
            raise RuntimeError(err or "sbx policy log failed")
        snapshot = json.loads(out)
        (folder / f"network-{when}.json").write_text(json.dumps(snapshot, indent=2))
        traffic.network_events(snapshot)
        return snapshot


@contextmanager
def workspace(args, name):
    if args.sandbox:
        path = Path("/tmp") / name
        code, _, err = capture.execute(["mkdir", str(path)], None, 30)
        if code:
            raise RuntimeError(err)
        try:
            yield path
        finally:
            code, _, err = capture.execute(["rm", "-rf", "--", str(path)], None, 30)
            if code:
                raise RuntimeError(err)
    else:
        with tempfile.TemporaryDirectory(prefix="topobench-") as tmp:
            yield Path(tmp)


def stage_project(args, directory, name, workflow):
    # Both agents start with a pinned checkout. Keep baseline preparation
    # outside the agent timer and commit it so git diff does not reveal removed text.
    start = time.monotonic()
    clone = f"git clone {args.url} {name} && cd {name} && git checkout --detach {args.revision}"
    if getattr(args, "pins", None):
        clone += " && " + args.pins
    if workflow == "topo":
        code, _, err = capture.execute(["sh", "-c", clone], directory, args.timeout)
        if code:
            raise RuntimeError(err or "project checkout failed")
    else:
        capture.remote(args.target, clone, args.timeout)
    elapsed = time.monotonic() - start
    if workflow == "ssh":
        patch = (
            Path(__file__).parent / "patches" / f"{args.workload}.patch"
        ).read_text()
        args.revision = capture.remote(
            args.target,
            f'cd {name} && test "$(git rev-parse HEAD)" = {args.revision} && '
            f"printf %s {shlex.quote(patch)} | git apply --index - && "
            "GIT_AUTHOR_DATE=2000-01-01T00:00:00Z GIT_COMMITTER_DATE=2000-01-01T00:00:00Z git -c user.name=Benchmark -c user.email=bench@example.invalid "
            "commit --quiet --no-gpg-sign -m 'Prepare baseline checkout' && git rev-parse HEAD",
        )
        if not re.fullmatch("[a-f0-9]{40}", args.revision):
            raise RuntimeError("could not verify patched baseline commit")
    return elapsed


def project_instructions(directory, name, workflow):
    path = f"./{name}" if workflow == "topo" else f"~/{name} on the SSH target"
    rules = (
        f"Use the existing checkout at {path} with Compose project name {name}. "
        "Keep the project running. Leave other projects and caches untouched. "
        "Use the available tools only. Do not install system tools or use sudo."
    )
    code, _, err = capture.execute(
        ["sh", "-c", 'printf "%s\\n" "$1" > AGENTS.md', "sh", rules], directory, 30
    )
    if code:
        raise RuntimeError(err or "Failed to prepare trial instructions")


def check_baseline(args):
    # Keep the installed host CLI untouched. Both baseline execution sites must be clean.
    check = "if command -v topo; then exit 1; fi"
    with capture.recording(args.output / "baseline-preflight", args.baseline_sandbox):
        for cmd in (["sh", "-c", check], capture.ssh(args.target, check)):
            code, out, err = capture.execute(cmd, None, 30)
            if code:
                raise RuntimeError(
                    f"Baseline needs a sandbox and target without Topo on PATH. {out} {err}"
                )


def check_traffic(args, sandbox):
    folder = args.output / "preflight" / (sandbox or "host")
    stats = {}
    with (
        capture.recording(folder, sandbox),
        traffic.measure(args.target, sandbox, folder, stats),
    ):
        start = time.monotonic()
        capture.remote(args.target, "true")
        stats["ssh_probe_s"] = time.monotonic() - start
    if not stats.get("ssh_sent_bytes") or not stats.get("ssh_received_bytes"):
        raise RuntimeError("nftables did not observe the SSH preflight probe")
    (folder / "probe.json").write_text(json.dumps(stats, indent=2))


HARDWARE = """
set -e
uname -srm
if [ "$(uname -s)" = Darwin ]; then
  sysctl machdep.cpu.brand_string hw.logicalcpu hw.memsize
  sw_vers
else
  grep -m1 -E 'model name|Model|Hardware|CPU part' /proc/cpuinfo || true
  getconf _NPROCESSORS_ONLN
  grep MemTotal /proc/meminfo
  cat /etc/os-release
  for file in /sys/fs/cgroup/cpu.max /sys/fs/cgroup/memory.max; do
    if test -r "$file"; then echo "$file $(cat "$file")"; fi
  done
fi
"""
TARGET_CHECK = """
set -e
test "$(uname -m)" = aarch64 || { echo 'Expected Arm64 target' >&2; exit 1; }
for tool in git curl awk sed sha256sum nft ip; do command -v "$tool"; done
ls /dev/video* 2>/dev/null || ls /dev/media* 2>/dev/null || { echo 'No camera devices found' >&2; exit 1; }
ip route get ${SSH_CONNECTION%% *}
ip -brief link
docker compose version
git --version
"""


def checked(cmd, cwd=None):
    code, out, err = capture.execute(cmd, cwd, 60)
    if code:
        raise RuntimeError(f"{cmd[0]} failed: {err or out}")
    return (out or err).strip()


def inventory(args, side):
    return dict(
        cache=docker(args, side, "buildx", "du", "--format", "json"),
        images=docker(
            args, side, "image", "ls", "--no-trunc", "--digests", "--format", "json"
        ),
        registry=docker(args, side, "ps", "-aq", "--filter", "name=^/topo-registry$"),
    )


def cold_start(args, folder):
    for stage in ("before", "after"):
        if stage == "after":
            reset_cache(args)
        snapshot = {side: inventory(args, side) for side in ("topo", "ssh")}
        (folder / f"cache-{stage}.json").write_text(json.dumps(snapshot, indent=2))
    for side, data in snapshot.items():
        if data["cache"].strip() not in ("", "[]", "null") or data["registry"]:
            raise RuntimeError(
                f"{side} still has builder cache or a Topo registry after reset"
            )
        if data["images"]:
            print(
                f"Warning: retained images on {side}. Check {folder}/cache-after.json"
            )


def probe_machine(args, side):
    remote = side == "ssh"

    def run(script):
        return (
            capture.remote(args.target, script, 60)
            if remote
            else checked(["sh", "-c", script])
        )

    info = dict(
        hardware=run(HARDWARE),
        tools=run(
            TARGET_CHECK
            if remote
            else "set -e; command -v ssh; command -v sed; git --version; docker compose version; docker buildx version"
        ),
        docker=docker(
            args,
            side,
            "info",
            "--format",
            "{{.ServerVersion}} {{.Architecture}} {{.NCPU}} {{.MemTotal}}",
        ),
    )
    history(args, side)
    inventory(args, side)
    if not remote and args.driver == "codex":
        info["codex"] = checked(["codex", "--version"])
        checked(["codex", "login", "status"])
        info["authenticated"] = True
        info["available_tools"] = run(
            'for tool in python3 make cmake gcc curl wget jq rg; do command -v "$tool" || true; done'
        )
    return info


def preflight(args, projects):
    from copy import copy

    profiles = {}
    for route, sandbox in [
        ("topo", args.sandbox),
        ("ssh", args.baseline_sandbox or args.sandbox),
    ]:
        profile = copy(args)
        profile.sandbox = sandbox
        folder = args.output / "preflight" / route
        with capture.recording(folder, sandbox):
            policy_snapshot(profile, folder, "preflight")
            host = probe_machine(profile, "topo")
            target = probe_machine(profile, "ssh")
            profiles[route] = dict(host=host, target=target)

            for project in projects.values():
                cmd = ["git", "ls-remote", "--exit-code", project.URL, "HEAD"]
                checked(
                    cmd
                    if route == "topo"
                    else capture.ssh(args.target, shlex.join(cmd))
                )
            (folder / "profile.json").write_text(json.dumps(profiles[route], indent=2))
    for location in ("host", "target"):
        left, right = (profiles[route][location] for route in ("topo", "ssh"))
        for key in left:
            if left[key] != right[key] and not (
                location == "target" and key == "tools"
            ):
                raise RuntimeError(
                    f"Unequal {location} {key}. Compare preflight profiles"
                )
    return profiles


def thermal(target):
    output = capture.remote(
        target,
        """
if test -r /sys/class/thermal/thermal_zone0/temp; then
  echo temp=$(cat /sys/class/thermal/thermal_zone0/temp)
fi
if command -v vcgencmd >/dev/null; then vcgencmd get_throttled; fi
""",
    )
    readings = dict(line.split("=", 1) for line in output.splitlines() if "=" in line)
    return dict(
        temp_c=int(readings["temp"]) / 1000 if "temp" in readings else None,
        throttled=readings.get("throttled"),
    )


def source_diff(args, directory, name, workflow, folder):
    # A temporary index includes new non-ignored files without staging agent work.
    script = """set -e
tmp=$(mktemp -d)
trap 'rm -f "$tmp/index" "$tmp/index.lock"; rmdir "$tmp"' EXIT
export GIT_INDEX_FILE="$tmp/index"
git read-tree HEAD
git add -N -- .
git diff --no-ext-diff --no-color HEAD -- .
"""
    if workflow == "ssh":
        cmd = capture.ssh(args.target, f"cd {name} && (\n{script}\n)")
        cwd = None
    else:
        cmd = ["sh", "-c", script]
        cwd = directory / name
    code, out, err = capture.execute(cmd, cwd, 60)
    if code:
        raise RuntimeError(err or "Could not capture project changes")
    (folder / "source.diff").write_text(out)
