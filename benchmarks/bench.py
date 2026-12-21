"""Standalone object detection and SIMD benchmarks. See README.md for prerequisites."""

import argparse
import json
import platform
import random
import re
import subprocess
import time
import uuid
from pathlib import Path

import capture
import environment as env
import results
import runner
from workloads import WORKLOADS


def suite(driver, iterations, workload):
    steps = WORKLOADS[workload].steps(iterations)
    if driver == "codex":
        steps.append("recovery")
    return steps


def trial(args, pair, workflow):
    args = argparse.Namespace(**vars(args))
    if workflow == "ssh" and args.baseline_sandbox:
        args.sandbox = args.baseline_sandbox
    name = "tb" + uuid.uuid4().hex[:12]
    with (
        capture.recording(args.output / name, args.sandbox),
        env.workspace(args, name) as tmp,
    ):
        if args.driver == "codex":
            env.project_instructions(tmp, name, workflow)
        env.cold_start(args, args.output / name)
        current = thread = None
        try:
            for iteration, scenario in enumerate(args.steps):
                step = argparse.Namespace(**vars(args), scenario=scenario)
                current, thread = runner.phase(
                    step, tmp, pair, workflow, name, iteration, thread, current
                )
                if not current:
                    return False
                args.revision = step.revision
            return True
        finally:
            env.cleanup(args.target, name)


def run(args):
    args.output.mkdir(parents=True, exist_ok=False, mode=0o700)
    if args.driver == "codex":
        env.check_baseline(args)
    env.check_traffic(args, args.sandbox)
    if args.baseline_sandbox:
        env.check_traffic(args, args.baseline_sandbox)
    if args.sandbox:
        with capture.recording(args.output / "preflight" / "physical-host"):
            (args.output / "preflight" / "physical-host" / "hardware.txt").write_text(
                env.checked(["sh", "-c", env.HARDWARE])
            )
    with capture.recording(args.output / "preflight", args.sandbox):
        return experiment(args)


def experiment(args):
    profiles = env.preflight(args, WORKLOADS)
    workloads = {
        name: dict(
            url=project.URL,
            revision=project.SHA,
            steps=suite(args.driver, args.iterations, name),
            **project.configuration(args.target),
        )
        for name, project in WORKLOADS.items()
    }
    order = ["topo", "ssh"]
    random.Random(args.seed).shuffle(order)
    manifest = dict(
        vars(args),
        host=platform.platform(),
        profiles=profiles,
        topo_version=env.checked(["topo", "--version"]),
        first_pair=order,
        workloads=workloads,
    )
    (args.output / "experiment.json").write_text(
        json.dumps(manifest, indent=2, default=str)
    )
    print("Results:", args.output, flush=True)
    if args.preflight:
        print("Preflight passed. No trials started.")
        return 0
    failed = False
    # Always run serially. Trials share a board and Docker caches, and each
    # follow-up depends on the previous deployment and Codex session.
    for pair in range(1, args.repeat + 1):
        for workload, config in workloads.items():
            run_args = argparse.Namespace(**vars(args), workload=workload, **config)
            for workflow in order:
                if not trial(run_args, pair, workflow):
                    failed = True
        order.reverse()
    results.summary(args.output)
    return int(failed)


def main():
    parser = argparse.ArgumentParser(
        description=__doc__
        + " Each workflow removes the host Topo registry and prunes both builders and unused images."
    )
    parser.add_argument(
        "--summary", type=Path, help="recompute summary from a results directory"
    )
    parser.add_argument(
        "--preflight",
        action="store_true",
        help="check setup without pruning or running trials",
    )
    parser.add_argument("--target", help="SSH destination or alias")
    parser.add_argument("--driver", choices=["scripted", "codex"], default="scripted")
    parser.add_argument(
        "--sandbox", help="run host commands in an existing, prepared Docker Sandbox"
    )
    parser.add_argument(
        "--baseline-sandbox", help="existing sandbox without Topo for the SSH workflow"
    )
    parser.add_argument(
        "--iterations",
        type=int,
        default=1,
        help="warm camera label edits and C++ rebuilds per workflow (default 1)",
    )
    parser.add_argument(
        "--model", default="gpt-6.2-sol", help="Codex model (default gpt-6.2-sol)"
    )
    parser.add_argument("--effort", choices=["low", "medium", "high"], default="medium")
    parser.add_argument("--timeout", type=int, default=1200, help="seconds per phase")
    parser.add_argument("--repeat", type=int, default=1, help="number of paired runs")
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument(
        "--output", type=Path, default=Path("results") / time.strftime("%Y%m%d-%H%M%S")
    )
    args = parser.parse_args()
    if args.summary:
        results.summary(args.summary)
        return 0
    if not re.fullmatch(r"[a-zA-Z0-9_][\w.@:-]*", args.target or ""):
        parser.error("provide --target user@host or an SSH alias")
    if args.driver == "codex":
        args.sandbox = args.sandbox or "lab"
        args.baseline_sandbox = args.baseline_sandbox or "base"
    for sandbox in (args.sandbox, args.baseline_sandbox):
        if sandbox and not re.fullmatch(r"[a-zA-Z0-9][\w.-]*", sandbox):
            parser.error("invalid sandbox name")
    if args.driver == "codex" or args.baseline_sandbox:
        if (
            not args.sandbox
            or not args.baseline_sandbox
            or args.sandbox == args.baseline_sandbox
        ):
            parser.error(
                "use distinct --sandbox and --baseline-sandbox environments for an isolated comparison"
            )
    if args.iterations < 1 or args.repeat < 1 or args.timeout < 1:
        parser.error("iterations, repeat and timeout must be positive")
    return run(args)


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (
        OSError,
        ValueError,
        RuntimeError,
        subprocess.TimeoutExpired,
        TimeoutError,
    ) as exc:
        raise SystemExit(str(exc))
