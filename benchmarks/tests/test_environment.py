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
                return_value=dict(cache='{"ID":"abc"}', images="", containers=""),
            ),
        ):
            with self.assertRaisesRegex(RuntimeError, "builder cache"):
                env.cold_start(None, Path(tmp))
            for stage in ("before", "after"):
                self.assertTrue((Path(tmp) / f"cache-{stage}.json").exists())

    def test_retained_images_or_containers_stop_trial(self):
        clean = dict(cache="", images="", containers="")
        for field in ("images", "containers"):
            with (
                self.subTest(field=field),
                tempfile.TemporaryDirectory() as tmp,
                patch("environment.reset_cache"),
                patch(
                    "environment.inventory",
                    side_effect=[clean, clean, clean, {**clean, field: "abc"}],
                ),
            ):
                with self.assertRaisesRegex(RuntimeError, f"{field} on the target"):
                    env.cold_start(None, Path(tmp))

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


@patch.dict("os.environ", TOPO_PORT="18737")
class RegistryPort(unittest.TestCase):
    def test_unrelated_host_listener_stops_preflight(self):
        with patch("environment.checked", side_effect=["busy", ""]):
            with self.assertRaisesRegex(RuntimeError, "Host registry port 18737"):
                env.check_registry_port(SimpleNamespace(target="pi"))

    def test_own_registry_can_be_reset(self):
        with patch(
            "environment.checked",
            side_effect=["busy", "127.0.0.1:18737->5000/tcp", ""],
        ):
            self.assertEqual(
                env.check_registry_port(SimpleNamespace(target="pi")), 18737
            )

    def test_busy_reverse_tunnel_port(self):
        with patch("environment.checked", side_effect=["", "LISTEN"]):
            with self.assertRaisesRegex(RuntimeError, "Target registry port 18737"):
                env.check_registry_port(SimpleNamespace(target="pi"))

    def test_bad_port_is_rejected(self):
        with patch.dict("os.environ", TOPO_PORT="66000"):
            with self.assertRaises(ValueError):
                env.check_registry_port(SimpleNamespace(target="pi"))
