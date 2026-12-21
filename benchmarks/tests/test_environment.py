import contextlib
import io
import subprocess
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

import bench
import environment as env
from tests.test_bench import fake_monitor


class Setup(unittest.TestCase):
    def test_preflight_without_reset_or_agent(self):
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp) / "report"

            def fake(cmd, cwd, timeout):
                self.assertNotIn("prune", cmd)
                self.assertNotEqual(cmd[:2], ["codex", "exec"])
                if cmd[0] == "sbx":
                    return 0, "[]", ""
                return 0, "Features : sve" if "Features" in cmd[-1] else "", ""

            with (
                patch(
                    "sys.argv",
                    [
                        "bench.py",
                        "--preflight",
                        "--driver",
                        "codex",
                        "--target",
                        "pi",
                        "--output",
                        str(dest),
                    ],
                ),
                patch("capture.execute", fake),
                patch("traffic.measure", fake_monitor),
                patch("environment.reset_cache") as reset,
                contextlib.redirect_stdout(io.StringIO()),
            ):
                self.assertEqual(bench.main(), 0)
            reset.assert_not_called()
            self.assertTrue((dest / "experiment.json").exists())
            self.assertFalse((dest / "results.csv").exists())

    def test_nonempty_builder_stops_trial(self):
        with (
            tempfile.TemporaryDirectory() as tmp,
            patch("environment.reset_cache"),
            patch(
                "environment.inventory",
                return_value=dict(cache='{"ID":"abc"}', images="", registry=""),
            ),
        ):
            with self.assertRaisesRegex(RuntimeError, "builder cache"):
                env.cold_start(None, Path(tmp))
            for stage in ("before", "after"):
                self.assertTrue((Path(tmp) / f"cache-{stage}.json").exists())

    def test_unequal_sandbox_resources(self):
        with tempfile.TemporaryDirectory() as tmp:
            args = SimpleNamespace(
                output=Path(tmp), sandbox="lab", baseline_sandbox="base"
            )
            with (
                patch("environment.checked"),
                patch("environment.policy_snapshot"),
                patch(
                    "environment.probe_machine",
                    side_effect=[dict(docker="4 CPUs"), {}, dict(docker="8 CPUs"), {}],
                ),
            ):
                with self.assertRaisesRegex(RuntimeError, "Unequal host docker"):
                    env.preflight(args, {})

    def test_optional_thermal_sensors(self):
        with patch("capture.remote", side_effect=["temp=63800\nthrottled=0x50000", ""]):
            self.assertEqual(env.thermal("pi"), dict(temp_c=63.8, throttled="0x50000"))
            self.assertEqual(env.thermal("pi"), dict(temp_c=None, throttled=None))

    def test_diff_includes_new_files_without_staging(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp) / "trial"
            repo.mkdir()

            def git(*args):
                return subprocess.check_output(["git", *args], cwd=repo, text=True)

            git("init", "-q")
            (repo / "file").write_text("before")
            git("add", "file")
            git(
                "-c",
                "user.email=test@example.com",
                "-c",
                "user.name=test",
                "commit",
                "--no-gpg-sign",
                "-qm",
                "setup",
            )
            (repo / "file").write_text("changed")
            (repo / "new").write_text("added")
            env.source_diff(None, Path(tmp), "trial", "topo", Path(tmp))
            diff = (Path(tmp) / "source.diff").read_text()
            self.assertIn("+changed", diff)
            self.assertIn("+added", diff)
            self.assertEqual(git("diff", "--cached"), "")
