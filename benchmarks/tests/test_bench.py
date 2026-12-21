import argparse
import contextlib
import csv
import io
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import bench
import capture
import environment
import results
import runner
import traffic
from capture import STRIP_METADATA
from tests.test_simd import blur_response
from workloads import object_detection, simd


class RunnerTests(unittest.TestCase):
    def test_cleanup_scope(self):
        with self.assertRaises(ValueError):
            environment.cleanup("pi", "../app")

    def test_timeout(self):
        with self.assertRaises(subprocess.TimeoutExpired):
            capture.execute(["sleep", "5"], None, 0.02)


@contextlib.contextmanager
def fake_monitor(target, folder, row):
    yield
    row.update(dict.fromkeys(traffic.FIELDS, 123))


class OfflineSuite(unittest.TestCase):
    def fake(self, cmd, cwd, timeout):
        if "ls-remote" in " ".join(cmd):
            return 0, "", ""
        if simd.URL in " ".join(cmd):
            self.simd = True
            self.build = 0
        if object_detection.URL in " ".join(cmd):
            self.simd = False
        if cmd[:2] == ["codex", "exec"]:
            self.assertEqual(cmd[2:4], ["--sandbox", "danger-full-access"])
            self.assertEqual(cmd[cmd.index("-m") + 1], "gpt-6.2-sol")
            self.assertEqual(
                cmd[cmd.index("-c") + 1], 'model_reasoning_effort="medium"'
            )
            self.assertEqual(
                "resume" in cmd,
                (self.build > 0 if self.simd else self.counter % self.width != 0),
            )
            return (
                0,
                '{"type":"thread.started","thread_id":"abc"}\n{"type":"turn.completed","usage":{"input_tokens":5}}',
                "",
            )
        if cmd[0] == "git" or "rev-parse" in cmd[-1]:
            return 0, simd.SHA if self.simd else object_detection.SHA, ""
        if cmd[0] == "ssh":
            text = cmd[-1]
            if "grep '^Features'" in text:
                return 0, "Features : asimd asimdhp", ""
            if "/api/process" in text:
                soft = '"soft"' in text
                if not soft:
                    self.build += 1
                stage = self.build - 1
                response = blur_response(
                    min(stage, self.iterations),
                    scalar=stage > self.iterations,
                    container=f"abc{stage}",
                    radius=2 if soft else 1,
                    fmt=stage >= self.iterations + 3,
                )
                return 0, response, ""

            if text.startswith("docker ps -q"):
                self.name = text.split("project=")[1].split()[0]
                self.counter += 1
                return 0, format(self.counter, "x"), ""
            if "sha256sum" in text:
                return (
                    0,
                    object_detection.MODEL_SHA256
                    + "  /models/detection_model/example.onnx",
                    "",
                )
            if text.startswith("docker logs"):
                return (
                    0,
                    f"Detections: [Camera {min(self.iterations, (self.counter - 1) % self.width)}] result topic=r count=0 detections=none",
                    "",
                )
        return 0, "", ""

    def run_suite(self, driver, iterations=1):
        self.iterations = iterations
        self.width = iterations + (5 if driver == "codex" else 4)
        self.counter = 0
        self.simd = False
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp) / "data"
            argv = [
                "bench.py",
                "--target",
                "pi",
                "--repeat",
                "2",
                "--output",
                str(dest),
                *(["--iterations", str(iterations)] if iterations != 1 else []),
                "--driver",
                driver,
            ]
            with (
                patch("sys.argv", argv),
                patch("capture.execute", self.fake),
                patch("traffic.measure", fake_monitor),
                contextlib.redirect_stdout(io.StringIO()),
            ):
                self.assertEqual(bench.main(), 0)
                results.summary(dest)
            with (dest / "results.csv").open() as f:
                rows = list(csv.DictReader(f))
            self.assertEqual(len(rows), 8 * self.width)
            self.assertEqual(
                [r["scenario"] for r in rows if r["workload"] == "simd"],
                (
                    ["initial"]
                    + ["cpp"] * iterations
                    + ["processors", "blur", "fmt"]
                    + (["recovery"] if driver == "codex" else [])
                )
                * 4,
            )
            self.assertTrue(all(r["status"] == "ok" for r in rows))
            self.assertEqual(rows[0]["workflow"], rows[-1]["workflow"])
            self.assertEqual(
                len((dest / "events.jsonl").read_text().splitlines()), len(rows)
            )
            return [r for r in rows if r["workload"] == "detection"]

    def test_reset_once_per_workflow(self):
        with patch("environment.reset_cache") as reset:
            self.run_suite("scripted", 3)
        self.assertEqual(reset.call_count, 8)

    def test_codex_iterations(self):
        rows = self.run_suite("codex", 3)
        self.assertEqual({r["workflow"] for r in rows}, {"topo", "ssh"})
        self.assertEqual([r["iteration"] for r in rows], list(map(str, range(8))) * 4)

    def test_full_suite_defaults(self):
        expected = ["initial", "label", "model", "count", "rich"]
        for driver, steps in (
            ("scripted", expected),
            ("codex", expected + ["recovery"]),
        ):
            with self.subTest(driver=driver):
                rows = self.run_suite(driver)
                self.assertEqual([r["scenario"] for r in rows], steps * 4)

    def test_codex(self):
        self.assertEqual(self.run_suite("codex")[1]["input_tokens"], "5")

    def test_scripted(self):
        rows = self.run_suite("scripted")
        self.assertIn("docker", next(r for r in rows if r["workflow"] == "ssh")["clis"])


class Reporting(unittest.TestCase):
    def test_paired_interval(self):
        self.assertEqual(results.median_interval([3] * 12), (3, 3))

    def test_failed_phase_saved(self):
        with tempfile.TemporaryDirectory() as tmp:
            args = argparse.Namespace(
                output=Path(tmp),
                target="pi",
                revision=object_detection.SHA,
                driver="scripted",
                workload="detection",
                iterations=1,
                scenario="initial",
                timeout=10,
            )
            with (
                patch("traffic.measure", fake_monitor),
                patch("capture.execute", return_value=(1, "", "clone failed")),
                contextlib.redirect_stdout(io.StringIO()),
            ):
                current, _ = runner.phase(
                    args, Path(tmp), 1, "topo", "trial", 0, None, None
                )
            self.assertIsNone(current)
            with (Path(tmp) / "results.csv").open() as f:
                row = next(csv.DictReader(f))
            self.assertEqual(row["status"], "failed")
            self.assertIn("clone failed", row["error"])


class Instrumentation(unittest.TestCase):
    def test_history_excludes_old_builds(self):
        records = [
            '[{"ID":"old"},{"ID":"new"}]',
            '{"Duration":1500000000,"NumTotalSteps":8,"NumCachedSteps":5}',
        ]
        with patch("environment.docker", side_effect=records):
            result = environment.inspect_builds(None, "ssh", {"old"})
        self.assertEqual(
            result,
            dict(build_ids="new", build_work_s=1.5, cached_steps=5, total_steps=8),
        )

    def test_buildx_json_lines(self):
        raw = '{"ref":"old"}\n{"ref":"default/default/new","created_at":"2026-01-01T00:00:00.000000001Z","completed_at":"2026-01-01T00:00:01.500000001Z","cached_steps":2,"total_steps":4}'
        with patch("environment.docker", return_value=raw):
            metrics = environment.inspect_builds(None, "ssh", {"old"})
        self.assertEqual(
            metrics,
            dict(
                build_ids="default/default/new",
                build_work_s=1.5,
                cached_steps=2,
                total_steps=4,
            ),
        )

    def test_no_build_is_unknown(self):
        with patch("environment.docker", return_value="[]"):
            self.assertIn(
                "history_error", environment.inspect_builds(None, "ssh", set())
            )

    def test_prunes_both_machines(self):
        with patch(
            "environment.docker",
            side_effect=["abc", "", "123\n456", "", "", "", "789", "", "", ""],
        ) as docker:
            environment.reset_cache(None)
        self.assertEqual(
            docker.call_args_list[1].args, (None, "topo", "rm", "-fv", "abc")
        )
        self.assertEqual(
            [c.args[1:] for c in docker.call_args_list[2:]],
            [
                ("topo", "ps", "-aq"),
                ("topo", "rm", "-f", "123", "456"),
                ("topo", "buildx", "prune", "--all", "--force"),
                ("topo", "image", "prune", "--all", "--force"),
                ("ssh", "ps", "-aq"),
                ("ssh", "rm", "-f", "789"),
                ("ssh", "buildx", "prune", "--all", "--force"),
                ("ssh", "image", "prune", "--all", "--force"),
            ],
        )

    def test_empty_machine_skips_container_removal(self):
        with patch("environment.docker", return_value="") as docker:
            environment.reset_cache(None)
        self.assertFalse(any("rm" in c.args for c in docker.call_args_list))

    def test_raw_streams_and_timing(self):
        import capture

        with tempfile.TemporaryDirectory() as tmp, capture.recording(Path(tmp)):
            capture.execute(["sh", "-c", "echo one; echo two >&2"], None, 2)
            self.assertEqual(next(Path(tmp).glob("*.stdout")).read_text(), "one\n")
            self.assertEqual(next(Path(tmp).glob("*.stderr")).read_text(), "two\n")
            self.assertEqual(
                len(next(Path(tmp).glob("*.timing")).read_text().splitlines()), 2
            )

    def test_split_headers(self):
        import capture

        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            first = "── Transfer via registry ──\n".encode()
            data = first + "── Start services ──\n".encode()
            (folder / "1.stdout").write_bytes(data)
            (folder / "1.timing").write_text(
                f"1 stdout 3\n2 stdout {len(first)}\n5 stdout {len(data)}\n"
            )
            self.assertEqual(
                capture.phase_times(folder, 0, 6, "topo", False),
                {"transfer_s": 3, "start_s": 1},
            )

    def test_ssh_stages(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path / "1.stdout").write_text("BENCH_CONFIGURE\nBENCH_DEPLOY\n")
            (path / "1.timing").write_text("2 stdout 16\n3 stdout 29\n")
            self.assertEqual(
                capture.phase_times(path, 0, 6, "ssh", False),
                {"acquire_s": 2, "configure_s": 1, "compose_s": 3},
            )


class AgentComparison(unittest.TestCase):
    def setUp(self):
        self.args = argparse.Namespace(
            target="pi",
            model="test",
            effort="medium",
            workload="detection",
            scenario="label",
        )

    def test_baseline_prompt_leaves_tool_discovery_open(self):
        prompt = runner.agent_args(self.args, "trial", "ssh", "", None)[-1]
        self.assertIn("Docker Compose", prompt)
        for detail in (
            "topo",
            object_detection.SHA,
            "main.py",
            object_detection.SETTING,
        ):
            self.assertNotIn(detail.lower(), prompt.lower())

    def test_followup_matches_for_both_workflows(self):
        for scenario in ("label", "rich", "model", "count", "recovery"):
            self.args.scenario = scenario
            prompts = [
                runner.agent_args(self.args, "trial", workflow, "[Camera 1]", "abc")[-1]
                for workflow in ("ssh", "topo")
            ]
            self.assertEqual(prompts[0], prompts[1])
            self.assertNotIn("main.py", prompts[0])

    def test_rejects_topo_in_baseline_before_reset(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.args.output = Path(tmp) / "run"
            self.args.driver = "codex"
            with (
                patch("capture.execute", return_value=(1, "/bin/topo", "")),
                patch("environment.reset_cache") as reset,
            ):
                with self.assertRaisesRegex(RuntimeError, "without Topo"):
                    bench.run(self.args)
                reset.assert_not_called()

    def test_baseline_fails_when_agent_uses_local_topo(self):
        event = '{"type":"item.completed","item":{"type":"command_execution","command":"topo deploy"}}'
        self.args.driver = "codex"
        from metrics import Metrics

        with patch("capture.execute", return_value=(0, event, "")):
            with self.assertRaisesRegex(RuntimeError, "invoked Topo"):
                runner.drive(
                    self.args,
                    Path("."),
                    "trial",
                    "ssh",
                    "",
                    None,
                    Metrics(),
                    float("inf"),
                    [],
                )

    def test_model_override(self):
        cmd = runner.agent_args(self.args, "trial", "topo", "", None)
        self.assertEqual(cmd[cmd.index("-m") + 1], "test")


class BaselinePatches(unittest.TestCase):
    def test_scripted_baselines_strip_metadata_before_compose(self):
        args = argparse.Namespace(target="pi", scenario="initial")
        for steps in (
            object_detection.scripted(args, "trial", "ssh", ""),
            simd.scripted(args, "trial", "ssh", ""),
        ):
            _, cmd = next(steps)
            self.assertLess(
                cmd[-1].index(STRIP_METADATA), cmd[-1].index("docker compose up")
            )

    def test_patch_scope(self):
        for project in ("simd", "detection"):
            data = (
                Path(bench.__file__).parent / "patches" / f"{project}.patch"
            ).read_text()
            paths = [
                line[6:] for line in data.splitlines() if line.startswith("+++ b/")
            ]
            self.assertIn("README.md", paths)
            self.assertIn("compose.yaml", paths)
            self.assertTrue(
                set(paths) <= {"README.md", "CONTRIBUTING.md", "compose.yaml"}
            )
            compose = data.split("+++ b/compose.yaml\n")[1].splitlines()
            removed = [line for line in compose if line.startswith("-") and line != "-"]
            self.assertEqual(removed[0], "-x-topo:")
            self.assertTrue(all(line.startswith("-  ") for line in removed[1:]))
            self.assertFalse(any(line.startswith("+") for line in compose))
            self.assertNotIn(
                "topo",
                "".join(
                    line for line in data.splitlines() if line.startswith("+")
                ).lower(),
            )

    def test_patch_failure_prevents_agent_start(self):
        args = argparse.Namespace(
            driver="codex",
            workload="simd",
            iterations=1,
            target="pi",
            revision=simd.SHA,
            url=simd.URL,
            timeout=60,
        )
        with tempfile.TemporaryDirectory() as tmp:
            args.output = Path(tmp)
            with (
                patch("capture.remote", side_effect=["", RuntimeError("patch failed")]),
                patch("environment.history", return_value={}),
                patch("runner.evidence"),
                patch("runner.drive") as drive,
                contextlib.redirect_stdout(io.StringIO()),
            ):
                current, _ = runner.phase(
                    args, args.output, 1, "ssh", "trial", 0, None, None
                )
            drive.assert_not_called()
            self.assertIsNone(current)
