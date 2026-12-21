"""Execute and independently verify a single benchmark phase."""

import json
import shlex
import subprocess
import time

import capture
import environment as env
import results
import traffic
from metrics import Metrics
from workloads import WORKLOADS


def agent_args(args, name, workflow, marker, thread):
    route = (
        "Use Topo."
        if workflow == "topo"
        else "SSH in and use Docker Compose directly on the board."
    )
    prompt = WORKLOADS[args.workload].prompt(args.target, route, marker, args.scenario)
    cmd = ["codex", "exec"] + (["resume"] if thread else [])
    cmd += [
        "--json",
        "--skip-git-repo-check",
        "-m",
        args.model,
        "-c",
        f'model_reasoning_effort="{args.effort}"',
    ]
    return cmd + ([thread] if thread else []) + [prompt]


def drive(args, directory, name, workflow, marker, thread, metrics, deadline, events):
    metrics.thread = thread
    agent = args.driver == "codex"
    if agent:
        steps = [(".", agent_args(args, name, workflow, marker, thread))]
    else:
        steps = WORKLOADS[args.workload].scripted(args, name, workflow, marker)
    for subdir, cmd in steps:
        start = time.monotonic()
        code, out, err = capture.execute(
            cmd,
            directory / subdir,
            capture.remaining(deadline),
        )
        events.append(
            dict(cli=cmd[0], seconds=time.monotonic() - start, exit_code=code)
        )
        if agent:
            for line in out.splitlines():
                metrics.event(json.loads(line))
        else:
            metrics.command(
                shlex.join(cmd)
                .replace("echo BENCH_CONFIGURE && ", "")
                .replace("echo BENCH_DEPLOY && ", ""),
                out + "\n" + err,
                code != 0,
            )
        if code:
            raise RuntimeError(f"{cmd[0]} exited {code}: {err[-500:]}")
        if agent and not (metrics.completed and metrics.thread):
            raise RuntimeError("missing Codex thread or completed turn")


def phase(args, directory, pair, workflow, name, iteration, thread, previous):
    folder = args.output / name / (f"edit-{iteration}" if iteration else "initial")
    with capture.recording(folder, getattr(args, "sandbox", None)):
        return measure(
            args, directory, pair, workflow, name, iteration, thread, previous, folder
        )


def measure(args, directory, pair, workflow, name, iteration, thread, previous, folder):
    scenario = args.scenario if iteration else "initial"
    workload = WORKLOADS[args.workload]
    marker = workload.marker(scenario, iteration, args.iterations)
    metrics = Metrics()
    events = []
    row = results.new_row(args, pair, workflow, name, iteration, scenario)
    current = None
    builds = None
    try:
        builds = env.history(args, workflow)
    except OBSERVATION_ERRORS as exc:
        row["history_error"] = str(exc)
    before = None
    monitor_s = 0
    start = time.monotonic()
    try:
        if scenario == "recovery":
            capture.remote(args.target, f"docker rm -f {previous}")
        if args.driver == "codex" and not iteration:
            row["acquire_s"] = env.stage_project(args, directory, name, workflow)
        temperatures(args, row, "before")
        before = env.policy_snapshot(args, folder, "before")
        with traffic.measure(args.target, args.sandbox, folder, row):
            start = time.monotonic()
            deadline = start + args.timeout
            drive(
                args,
                directory,
                name,
                workflow,
                marker,
                thread,
                metrics,
                deadline,
                events,
            )
            row["driver_s"] = time.monotonic() - start
        monitor_s = time.monotonic() - start - row["driver_s"]
        deadline += monitor_s
        current = verify(
            args, workflow, directory, name, marker, previous, deadline, row
        )
    except (TimeoutError, subprocess.TimeoutExpired):
        row.update(status="timeout", error="phase deadline exceeded")
    except (RuntimeError, OSError, ValueError, KeyError) as exc:
        row.update(status="failed", error=str(exc))
    row["wall_s"] = time.monotonic() - start - monitor_s
    row["checkout_revision"] = args.revision
    timings(args, workflow, folder, start, events, marker, row)
    evidence(args, workflow, directory, name, folder, before, row)
    build_metrics(args, workflow, current, marker, builds, row)
    row.update(metrics.fields())
    row["cold_cache_hits"] = (
        None
        if iteration
        else (
            row["cached_steps"]
            if row["cached_steps"] is not None
            else row["buildkit_cached"]
        )
    )
    if row["cold_cache_hits"]:
        print("Warning: cached steps on initial deploy", name, row["cold_cache_hits"])
    results.save(args.output, row, events)
    return current if row["status"] == "ok" else None, metrics.thread


OBSERVATION_ERRORS = (
    OSError,
    RuntimeError,
    ValueError,
    KeyError,
    TypeError,
    subprocess.TimeoutExpired,
)


def temperatures(args, row, when):
    try:
        for key, value in env.thermal(args.target).items():
            row[f"{key}_{when}"] = value
    except OBSERVATION_ERRORS as exc:
        row["thermal_error"] = str(exc)


def evidence(args, workflow, directory, name, folder, before, row):
    try:
        if before is not None:
            after = env.policy_snapshot(args, folder, "after")
            row.update(traffic.network_delta(before, after))
    except OBSERVATION_ERRORS as exc:
        row["network_error"] = str(exc)
    if before is None and args.driver == "codex" and row["driver_s"] is None:
        return
    temperatures(args, row, "after")
    try:
        env.source_diff(args, directory, name, workflow, folder)
    except OBSERVATION_ERRORS as exc:
        row["diff_error"] = str(exc)
        if row["status"] == "ok":
            row.update(status="failed", error=f"Source evidence missing: {exc}")


def verify(args, workflow, directory, name, marker, previous, deadline, row):
    workload = WORKLOADS[args.workload]
    if not row["ssh_sent_bytes"] or not row["ssh_received_bytes"]:
        raise RuntimeError("no bidirectional SSH traffic observed during deployment")
    if workflow == "topo":
        code, revision, err = capture.execute(
            ["git", "rev-parse", "HEAD"],
            directory / name,
            capture.remaining(deadline),
        )
        if code:
            raise RuntimeError(err[-500:])
    else:
        revision = capture.remote(
            args.target,
            f"git -C {name} rev-parse HEAD",
            capture.remaining(deadline),
        )
    if revision.strip() != args.revision:
        raise RuntimeError("unexpected project revision")
    return workload.verify_deployment(
        args, name, marker, previous, directory, workflow, deadline
    )


def timings(args, workflow, folder, start, events, marker, row):
    workload = WORKLOADS[args.workload]
    scenario = row["scenario"]
    if row["driver_s"] is not None:
        row["verify_s"] = row["wall_s"] - row["driver_s"]
        if args.driver == "scripted":
            row.update(
                capture.phase_times(
                    folder, start, start + row["driver_s"], workflow, bool(marker)
                )
            )
            if workflow == "topo":
                key = {
                    workload.CONFIG_STEP: "configure_s",
                    "initial": "clone_configure_s",
                }.get(scenario, "edit_s")
                row[key] = sum(event["seconds"] for event in events[:-1])
                row["deploy_s"] = events[-1]["seconds"]
    if scenario == workload.CONFIG_STEP and workflow == "ssh":
        row["configure_s"], row["edit_s"] = row["edit_s"], None


def build_metrics(args, workflow, current, marker, builds, row):
    workload = WORKLOADS[args.workload]
    if current and hasattr(workload, "startup_seconds"):
        try:
            row["inference_startup_s"] = workload.startup_seconds(
                args.target, current, marker
            )
        except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired) as exc:
            row["startup_error"] = str(exc)
    if builds is not None:
        try:
            row.update(env.inspect_builds(args, workflow, builds))
        except OBSERVATION_ERRORS as exc:
            row["history_error"] = str(exc)
