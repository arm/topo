"""Cairn camera object detection workload."""

import platform
import re
import shlex
import time
from datetime import datetime

import capture

URL = "https://github.com/Arm-Examples/composable-ai-perception-object-detection.git"
SHA = "642d23cc097078631cd27bc5c2c5200e1d8edc59"
MODEL = "Arm/yolo26n-320-int8-onnx-raspberrypi5"
SETTING = "OPK_HF_DETECTION_MODEL=" + MODEL


ALTERNATE_MODEL = "Arm/ultraface-rfb-320-onnx-raspberry"
MODEL_SHA256 = "0d8e17c3ff0de020607a8460241f45ff6b08a8ff38c86c48becb665d9b265e01"


CONFIG_STEP = "model"


def configuration(target):
    return dict(
        setting=SETTING, alternate_model=ALTERNATE_MODEL, model_sha256=MODEL_SHA256
    )


def steps(iterations):
    return ["initial", *(["label"] * iterations), CONFIG_STEP, "count", "rich"]


def marker(scenario, iteration, iterations):
    return {
        "label": f"[Camera {iteration}]",
        "model": f"[Camera {iterations}]",
        "count": "count=",
        "rich": "Detections:",
        "recovery": "Detections:",
    }.get(scenario, "")


def prompt(target, route, marker, scenario):
    if scenario == "recovery":
        return "The application has stopped producing results. Can you figure out why and get it working again?"
    elif scenario == "model":
        return f"Can you switch the detector to {ALTERNATE_MODEL}? Deploy it and check that it's working."
    elif scenario == "count":
        return (
            "Can you add the number of objects to each result line, like count=2? "
            "Keep the existing details, deploy it and check it works."
        )
    elif scenario == "rich":
        return (
            "Can you use Rich to make the logs easier to scan? Start each result line with "
            "'Detections:' and keep the existing details on the same line. Deploy it and check it works."
        )
    elif marker:
        return (
            f"Can you label each detection result in the logs with {marker} so I can tell "
            "which camera it's from? Replace the old label if there is one. "
            "Deploy the change and check it's working."
        )
    else:
        return (
            f"Can you get this object detection example running on my board at {target}? "
            f"I've got a camera connected. {route} Make sure it's working."
        )


def edits(scenario, marker, mac):
    sed = ["sed", "-E", "-i"] + ([""] if mac else [])
    if scenario == "label":
        yield [
            *sed,
            f"s/(\\[Camera [0-9]+\\] )?result topic=/{marker} result topic=/",
            "main.py",
        ]
    elif scenario == "count":
        yield [
            *sed,
            "s/detections=\\{/count={len(detections)} detections={/",
            "main.py",
        ]
    elif scenario == "rich":
        yield [
            *sed,
            "s/^RUN uv sync/RUN uv add --no-sync rich==14.2.0 \\&\\& uv sync/",
            "Dockerfile",
        ]
        yield [
            *sed,
            "-e",
            "s/^import asyncio$/import asyncio, rich.console/",
            "-e",
            r"s/^        print\($/        rich.console.Console().print(/",
            "-e",
            's/f"\\[Camera /f"Detections: [Camera /',
            "-e",
            "s/flush=True/markup=False, highlight=False, soft_wrap=True/",
            "main.py",
        ]


def scripted(args, name, workflow, marker):
    target, scenario, sandbox = args.target, args.scenario, args.sandbox
    local = workflow == "topo"
    setting = "OPK_HF_DETECTION_MODEL=" + ALTERNATE_MODEL
    changes = list(
        edits(scenario, marker, local and not sandbox and platform.system() == "Darwin")
    )
    if local:
        if scenario == "initial":
            yield ".", ["topo", "clone", URL + "#" + SHA, name, SETTING, "--no-prompt"]
        elif scenario == "model":
            yield name, ["topo", "configure", setting, "--no-prompt"]
        else:
            for command in changes:
                yield name, command
        yield name, ["topo", "deploy", "--target", target]
        return
    if scenario == "initial":
        cmd = (
            f"git clone {URL} {name} && cd {name} && git checkout --detach {SHA}"
            f" && echo BENCH_CONFIGURE && {capture.STRIP_METADATA} && printf '%s\\n' {SETTING} > .env"
        )
    elif scenario == "model":
        cmd = f"cd {name} && printf '%s\\n' {setting} > .env"
    else:
        cmd = f"cd {name} && " + " && ".join(map(shlex.join, changes))
    yield (
        ".",
        capture.ssh(
            target, cmd + " && echo BENCH_DEPLOY && docker compose up -d --build"
        ),
    )


def verify_deployment(args, name, marker, previous, directory, workflow, deadline):
    label = (
        f"[Camera {args.iterations}]"
        if args.scenario in ("count", "rich", "recovery")
        else ""
    )
    current = verify(args.target, name, marker, previous, deadline, label)
    check_artifact(args, current, deadline)
    return current


def ready(logs, marker, label=""):
    for line in logs.splitlines():
        if (
            label not in line
            or marker not in line
            or "result topic=" not in line
            or "detections=" not in line
        ):
            continue
        if marker in ("count=", "Detections:"):
            count = len(re.findall(r"\b[0-9]+%", line))
            if not re.search(rf"\bcount={count}\b", line):
                continue
        if marker == "Detections:" and not line.startswith(marker):
            continue
        return True
    return False


def check_artifact(args, current, deadline):
    if args.scenario in ("model", "count", "rich", "recovery"):
        hashes = capture.remote(
            args.target,
            f"docker exec {current} sh -c 'sha256sum /models/detection_model/*'",
            capture.remaining(deadline),
        )
        if not any(line.startswith(MODEL_SHA256 + " ") for line in hashes.splitlines()):
            raise RuntimeError("expected detector artifact missing")
    if args.scenario in ("rich", "recovery"):
        capture.remote(
            args.target,
            f"docker exec {current} /app/.venv/bin/python -c 'import rich' && docker exec {current} grep -w rich /app/main.py",
            capture.remaining(deadline),
        )


def verify(target, name, marker, previous, deadline, label=""):
    query = (
        f"docker ps -q --filter label=com.docker.compose.project={name} "
        "--filter label=com.docker.compose.service=perception-example"
    )
    while True:
        current = capture.remote(target, query, capture.remaining(deadline))
        if re.fullmatch("[a-f0-9]+", current) and current != previous:
            logs = capture.remote(
                target,
                f"docker logs --tail 50 {current} 2>&1",
                capture.remaining(deadline),
            )
            if ready(logs, marker, label):
                return current
        time.sleep(min(1, capture.remaining(deadline)))


def startup_seconds(target, container, marker):
    prefix = marker or "result topic="
    output = capture.remote(
        target,
        "docker inspect --format '{{.State.StartedAt}}' "
        + container
        + f" && docker logs --timestamps {container} 2>&1 | grep -F -m1 '{prefix}'",
    )
    start, line = output.splitlines()

    def parse(stamp):
        return datetime.fromisoformat(stamp.replace("Z", "+00:00"))

    return (parse(line.split()[0]) - parse(start)).total_seconds()
