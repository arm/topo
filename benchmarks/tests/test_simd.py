import base64
import json
import platform
import tempfile
import unittest
from pathlib import Path

import capture
from workloads import simd


def blur_response(build, *, scalar=False, container=None, radius=1, fmt=False):
    data = bytes([90]) * (96 * 96 * 3)
    result = dict(
        width=96,
        height=96,
        iterations=1,
        status="success",
        original_image_data=base64.b64encode(data).decode(),
        image_data=base64.b64encode(bytes([40]) + data[1:]).decode(),
    )
    if build:
        result["build_label"] = f"build-{build}"
    if fmt:
        result["kernel_size"] = "5x5" if radius == 2 else "3x3"
    names = ["scalar"] if scalar else ["scalar", "neon"]
    return (
        (container or f"abc{build}")
        + "\n"
        + json.dumps({"results": [dict(result, backend=b) for b in names]})
    )


class SimdTests(unittest.TestCase):
    def test_compatibility_only_changes_two_cpu_flags(self):
        patch = simd.compatibility_patch()
        changes = [line for line in patch.splitlines() if line.startswith(("+ ", "- "))]
        self.assertEqual(len(changes), 4)
        self.assertTrue(
            all("BUILD_MARCH" in line and "+sve" not in line for line in changes)
        )
        self.assertIn('"armv8-a+fp16"', patch)
        self.assertIn('"armv8-a+simd+fp16"', patch)

    def test_probe_retries_dashboard_startup_resets(self):
        probe = simd.probe("trial")
        self.assertIn("--retry-all-errors", probe)
        self.assertIn("--retry 8", probe)

    def test_cpu_features(self):
        self.assertEqual(simd.backends("Features : sve asimd"), ["scalar", "sve"])
        with self.assertRaises(ValueError):
            simd.backends("Features : asimd")

    def test_dashboard_only_change_keeps_processor(self):
        response = blur_response(1, scalar=True)
        self.assertEqual(
            simd.verify(response, ["scalar"], "build-1", "abc1", "processors"), "abc1"
        )
        with self.assertRaisesRegex(ValueError, "stale"):
            simd.verify(response, ["scalar"], "build-1", "abc1", "recovery")

    def test_wrong_kernel_size(self):
        with self.assertRaisesRegex(ValueError, "kernel size"):
            simd.verify(
                blur_response(1, scalar=True, fmt=True),
                ["scalar"],
                "build-1",
                "abc0",
                "fmt",
                2,
            )

    def test_soft_requires_five_by_five(self):
        result = json.loads(blur_response(1).splitlines()[1])["results"][0]
        pixels = bytearray(base64.b64decode(result["original_image_data"]))
        pixels[(32 * 96 + 61) * 3] = 240
        result["original_image_data"] = base64.b64encode(pixels)
        simd.check_blur(result, 1)
        with self.assertRaisesRegex(ValueError, "incorrect"):
            simd.check_blur(result, 2)

    def test_scripted_changes_accumulate(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp) / "processor-runtime"
            folder.mkdir()
            source = folder / "server.cpp"
            source.write_text(
                'int blur_radius = body.value("blur_radius", 10);\n{"iterations", iterations},\n{"height", img.height},\n'
            )
            dockerfile = folder / "Dockerfile"
            dockerfile.write_text(
                "FROM alpine:3.22.5 AS builder\n    git\nFROM alpine:3.24 AS app\n"
            )
            code, _, err = capture.execute(["sh", "-c", simd.PINS], tmp, 5)
            self.assertEqual(code, 0, err)
            self.assertEqual(dockerfile.read_text().count("@sha256:"), 2)
            for task in ["cpp", "blur", "fmt"]:
                for cmd in simd.changes(task, "build-1", platform.system() == "Darwin"):
                    code, _, err = capture.execute(cmd, tmp, 5)
                    self.assertEqual(code, 0, err)
            self.assertIn("git=2.49.1-r0 fmt-dev=11.2.0-r0", dockerfile.read_text())
            self.assertIn("fmt::format", source.read_text())
            self.assertIn('&& body["blur_radius"] == "soft" ? 2', source.read_text())
            self.assertIn("build-1", source.read_text())

    def test_missing_backend(self):
        with self.assertRaisesRegex(ValueError, "backends"):
            simd.verify(blur_response(0), ["scalar", "sve"], "", None)

    def test_stale_build(self):
        with self.assertRaisesRegex(ValueError, "stale"):
            simd.verify(blur_response(1), ["scalar", "neon"], "build-2", "abc0")

    def test_wrong_pixels(self):
        result = json.loads(blur_response(0).splitlines()[1])["results"][0]
        result["image_data"] = base64.b64encode(bytes(96 * 96 * 3))
        with self.assertRaisesRegex(ValueError, "incorrect"):
            simd.check_blur(result)

    def test_recompile_replaces_label(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / "processor-runtime/server.cpp"
            source.parent.mkdir()
            source.write_text('{"iterations", iterations},\n')
            for label in ["build-1", "build-2"]:
                code, _, err = capture.execute(
                    simd.edit(label, platform.system() == "Darwin"), tmp, 5
                )
                self.assertEqual(code, 0, err)
            self.assertEqual(
                source.read_text(),
                '{"iterations", iterations}, {"build_label", "build-2"},\n',
            )
