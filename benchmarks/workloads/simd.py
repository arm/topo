"""Workload for the Arm SIMD Visual Benchmark dashboard and C++ processors."""

import base64
import json
import platform
import re
import shlex
from pathlib import Path

import capture

URL = "https://github.com/Arm-Examples/topo-simd-visual-benchmark.git"
SHA = "ab816c2a66762b66441c50ac23e0d78e83a05db8"


CONFIG_STEP = "processors"


# Resolve these pins again when updating the example revision.
PINS = """sed -i.bak \
-e 's|alpine:3.22.5 AS|alpine:3.22.5@sha256:14358309a308569c32bdc37e2e0e9694be33a9d99e68afb0f5ff33cc1f695dce AS|' \
-e 's|alpine:3.24 AS|alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS|' \
-e 's/    build-base /    build-base=0.5-r3 /' \
-e 's/    clang20 /    clang20=20.1.8-r0 /' \
-e 's/    git$/    git=2.49.1-r0/' processor-runtime/Dockerfile && rm processor-runtime/Dockerfile.bak"""


def compatibility_patch():
    patch = (
        Path(__file__).resolve().parents[1] / "patches/simd-compat.patch"
    ).read_text()
    return f"printf %s {shlex.quote(patch)} | git apply -"


def configuration(target):
    enabled = backends(capture.remote(target, "grep '^Features' /proc/cpuinfo"))
    pins = PINS if "sve" in enabled else PINS + " && " + compatibility_patch()
    return dict(backends=enabled, pins=pins)


def steps(iterations):
    return ["initial", *(["cpp"] * iterations), CONFIG_STEP, "blur", "fmt"]


def marker(scenario, iteration, iterations):
    if scenario == "initial":
        return ""
    return f"build-{min(iteration, iterations)}"


def backends(cpuinfo):
    enabled = ["scalar"]
    features = [
        set(line.partition(":")[2].split())
        for line in cpuinfo.splitlines()
        if line.startswith("Features")
    ]
    if any({"asimd", "asimdhp"} <= flags for flags in features):
        enabled.append("neon")
    if any("sve" in flags for flags in features):
        enabled.append("sve")
    if len(enabled) == 1:
        raise ValueError("SIMD requires NEON with FP16 arithmetic or SVE")
    return enabled


def scripted(args, name, workflow, marker):
    if workflow == "ssh":
        yield (
            ".",
            capture.ssh(
                args.target,
                baseline(name, marker, args.scenario, getattr(args, "pins", PINS)),
            ),
        )
        return
    if args.scenario != "initial":
        mac = platform.system() == "Darwin"
        for cmd in changes(args.scenario, marker, mac):
            yield name, cmd
    else:
        yield (
            ".",
            [
                "topo",
                "clone",
                URL + "#" + SHA,
                name,
                "--target",
                args.target,
                "--no-prompt",
            ],
        )
        yield name, ["sh", "-c", args.pins]
    yield name, ["topo", "deploy", "--target", args.target]


def edit(marker, mac):
    # Replace the preceding label so each rebuild changes the same C++ response.
    return [
        "sed",
        "-E",
        "-i",
        *([""] if mac else []),
        's/("iterations", iterations\\},)( \\{"build_label", "build-[0-9]+"\\},)?/\\1 {"build_label", "'
        + marker
        + '"},/',
        "processor-runtime/server.cpp",
    ]


def changes(scenario, marker, mac):
    sed = ["sed", "-E", "-i", *([""] if mac else [])]
    source = "processor-runtime/server.cpp"
    if scenario == "cpp":
        yield edit(marker, mac)
    elif scenario == "processors":
        yield ["topo", "configure", "USE_NEON=false", "USE_SVE=false", "--no-prompt"]
    elif scenario == "blur":
        yield [
            *sed,
            r's/int blur_radius = body.value/int blur_radius = body.contains("blur_radius") \&\& body["blur_radius"] == "soft" ? 2 : body.value/',
            source,
        ]
    elif scenario == "fmt":
        yield [
            *sed,
            "s|^    git(=[^ ]+)?$|    git\\1 fmt-dev=11.2.0-r0|",
            "processor-runtime/Dockerfile",
        ]
        yield [
            *sed,
            "-e",
            "1i\\\n#define FMT_HEADER_ONLY\\\n#include <fmt/format.h>",
            "-e",
            r's/("height", img.height\},)/\1 {"kernel_size", fmt::format("{}x{}", 2*blur_radius+1, 2*blur_radius+1)},/',
            source,
        ]
    else:
        raise ValueError(f"unexpected scripted SIMD task {scenario}")


def baseline(name, marker, scenario, pins):
    if scenario == "processors":
        cmd = f"cd {name} && printf 'USE_NEON=false\\nUSE_SVE=false\\n' > .env"
    elif scenario != "initial":
        cmd = f"cd {name} && " + " && ".join(
            shlex.join(c) for c in changes(scenario, marker, False)
        )
    else:
        cmd = (
            f"git clone {URL} {name} && cd {name} && git checkout --detach {SHA}"
            f" && echo BENCH_CONFIGURE && {capture.STRIP_METADATA} && {pins}"
            ' && awk \'/^Features/ {for(i=2;i<=NF;i++) f[$i]=1; if(f["asimd"] && f["asimdhp"]) n=1; if(f["sve"]) s=1; delete f}'
            ' END {print "USE_NEON=" (n?"true":"false"); print "USE_SVE=" (s?"true":"false")}\' /proc/cpuinfo > .env'
        )
    return cmd + " && echo BENCH_DEPLOY && docker compose up -d --build"


def prompt(target, route, marker, scenario):
    if scenario == "processors":
        return "Can you switch the dashboard to scalar only so I have a baseline? Deploy it and check the blur still works."
    if scenario == "blur":
        return (
            'Can you add a "soft" preset for blur_radius that applies a 5x5 box blur? '
            "Keep numeric radii working too. Deploy it and check both options through the dashboard API."
        )
    if scenario == "fmt":
        return (
            "Can you use the fmt C++ library to include kernel_size in each /process response, "
            "like 3x3 for radius 1? Deploy it and check it works."
        )
    if scenario == "recovery":
        return "The dashboard has stopped returning blur results. Can you figure out why and get it working again?"
    if marker:
        return (
            f"Can you add a build_label field set to {marker} to each C++ processor's "
            "/process response so I can tell which build is running? Deploy it and check the blur still works."
        )
    return (
        f"Can you get this SIMD benchmark running on my board at {target}? {route} "
        "Enable the processors the board supports in the dashboard and check the blur works."
    )


def verify_deployment(args, name, marker, previous, directory, workflow, deadline):
    scenario = args.scenario
    expected = args.backends if scenario in ("initial", "cpp") else ["scalar"]
    output = capture.remote(args.target, probe(name), capture.remaining(deadline))
    current = verify(output, expected, marker, previous, scenario)
    if scenario in ("blur", "fmt", "recovery"):
        output = capture.remote(
            args.target, probe(name, "soft"), capture.remaining(deadline)
        )
        if verify(output, expected, marker, previous, scenario, 2) != current:
            raise ValueError("processor changed between verification requests")
    if scenario in ("fmt", "recovery"):
        check = ["git", "grep", "-q", "fmt::", "--", "processor-runtime"]
        if workflow == "ssh":
            capture.remote(
                args.target,
                f"cd {name} && " + shlex.join(check),
                capture.remaining(deadline),
            )
        else:
            code, _, err = capture.execute(
                check, directory / name, capture.remaining(deadline)
            )
            if code:
                raise RuntimeError(err or "missing fmt dependency usage")
    return current


def probe(name, radius=1):
    payload = json.dumps(dict(width=96, height=96, iterations=1, blur_radius=radius))
    return (
        f"docker ps -q --filter label=com.docker.compose.project={name} "
        "--filter label=com.docker.compose.service=processor-scalar && "
        "curl -fsS --retry 8 --retry-all-errors --retry-delay 1 --max-time 15 "
        f"-H 'Content-Type: application/json' -d '{payload}' http://127.0.0.1:8095/api/process"
    )


def verify(output, expected, marker, previous, scenario="cpp", radius=1):
    container, _, body = output.partition("\n")
    if not re.fullmatch("[0-9a-f]+", container) or (
        scenario != "processors" and container == previous
    ):
        raise ValueError("missing or stale SIMD scalar processor")
    results = json.loads(body)["results"]
    if sorted(r["backend"] for r in results) != sorted(expected):
        raise ValueError(f"expected SIMD backends {expected}")
    for result in results:
        if result["status"] != "success" or (
            marker and result.get("build_label") != marker
        ):
            raise ValueError(f"failed or stale SIMD response from {result['backend']}")
        if scenario in ("fmt", "recovery"):
            size = 2 * radius + 1
            if result.get("kernel_size") != f"{size}x{size}":
                raise ValueError("incorrect SIMD kernel size")
        check_blur(result, radius)
    return container


def check_blur(result, radius=1):
    source = base64.b64decode(result["original_image_data"], validate=True)
    blurred = base64.b64decode(result["image_data"], validate=True)
    if (
        (result["width"], result["height"], result["iterations"]) != (96, 96, 1)
        or len(source) != 96 * 96 * 3
        or len(blurred) != len(source)
        or source == blurred
    ):
        raise ValueError("invalid or unchanged SIMD image")
    # Sample both sides of the checkerboard boundary, allowing FP16 rounding.
    offsets = range(-radius, radius + 1)
    for x, y in [(63, 32), (64, 32), (63, 63), (32, 64)]:
        for channel in range(3):
            i = (y * 96 + x) * 3 + channel
            total = sum(
                source[i + 3 * (dy * 96 + dx)] for dy in offsets for dx in offsets
            )
            if abs(blurred[i] - total / len(offsets) ** 2) > 1:
                raise ValueError("incorrect SIMD box blur")
