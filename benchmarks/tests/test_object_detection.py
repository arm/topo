import argparse
import platform
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import capture
from workloads import object_detection


class ObjectDetectionTests(unittest.TestCase):
    def test_stale_marker(self):
        self.assertFalse(
            object_detection.ready("old result topic=results detections=none", "new")
        )

    def test_formatted_results_preserve_count_and_camera(self):
        line = "Detections: [Camera 1] result topic=r count=1 detections=car 95%"
        self.assertTrue(object_detection.ready(line, "Detections:", "[Camera 1]"))
        self.assertFalse(object_detection.ready(line, "Detections:", "[Camera 2]"))
        self.assertFalse(
            object_detection.ready(
                line.replace("count=1", "count=0"), "Detections:", "[Camera 1]"
            )
        )

    def test_empty_detections(self):
        self.assertTrue(
            object_detection.ready("new result topic=results detections=none", "new")
        )

    def test_reused_container(self):
        with (
            patch(
                "capture.remote",
                side_effect=["aaa", "bbb", "new result topic=r detections=none"],
            ),
            patch("workloads.object_detection.time.sleep"),
        ):
            self.assertEqual(
                object_detection.verify("pi", "proj", "new", "aaa", float("inf")), "bbb"
            )

    def test_edit_replaces_previous_marker(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / "main.py"
            source.write_text('f"result topic=foo"\n')
            for marker in ("[Camera 1]", "[Camera 2]"):
                _, cmd = next(
                    object_detection.scripted(
                        argparse.Namespace(target="pi", scenario="label", sandbox=None),
                        "trial",
                        "topo",
                        marker,
                    )
                )
                code, _, err = capture.execute(cmd, tmp, 5)
                self.assertEqual(code, 0, err)
            self.assertEqual(source.read_text(), 'f"[Camera 2] result topic=foo"\n')

    def test_scripted_source_changes_compose(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / "main.py"
            dockerfile = Path(tmp) / "Dockerfile"
            source.write_text(
                'import asyncio\nif True:\n        print(\n            f"result topic={topic} detections={detections}",\n            flush=True,\n        )\n'
            )
            dockerfile.write_text("RUN uv sync --locked\n")
            for task in ("label", "count", "rich"):
                for command in object_detection.edits(
                    task, "[Camera 1]", platform.system() == "Darwin"
                ):
                    code, _, err = capture.execute(command, tmp, 5)
                    self.assertEqual(code, 0, err)
            compile(source.read_text(), "main.py", "exec")
            self.assertIn(
                "Detections: [Camera 1] result topic={topic} count={len(detections)}",
                source.read_text(),
            )
            self.assertIn("rich==14.2.0 && uv sync --locked", dockerfile.read_text())

    def test_inference_clock(self):
        with patch(
            "capture.remote",
            return_value="2026-01-01T11:10:11.250000000Z\n2026-01-01T11:10:13Z result topic=r detections=none",
        ):
            self.assertEqual(object_detection.startup_seconds("pi", "aaa", ""), 1.75)

    def test_count_matches_log(self):
        line = "result topic=r detections=car 96%, person 90% count="
        self.assertTrue(object_detection.ready(line + "2", "count="))
        self.assertFalse(object_detection.ready(line + "1", "count="))

    def test_missing_model_fails(self):
        args = argparse.Namespace(scenario="model", target="pi")
        with patch(
            "capture.remote", return_value="wrong  /models/detection_model/model.onnx"
        ):
            with self.assertRaisesRegex(RuntimeError, "artifact missing"):
                object_detection.check_artifact(args, "abc", float("inf"))

    def test_rich_requires_new_format(self):
        self.assertFalse(
            object_detection.ready("result topic=r detections=none", "Detections:")
        )
        self.assertTrue(
            object_detection.ready(
                "Detections: result topic=r count=0 detections=none", "Detections:"
            )
        )
