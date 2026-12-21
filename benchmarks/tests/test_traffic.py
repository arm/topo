import argparse
import contextlib
import json
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import bench
import traffic


class TrafficMeasurement(unittest.TestCase):
    def test_missing_counters_fail(self):
        with self.assertRaisesRegex(ValueError, "missing"):
            traffic.totals('{"nftables":[]}', "example")

    def test_preflight_requires_bidirectional_traffic(self):
        with tempfile.TemporaryDirectory() as tmp:
            args = argparse.Namespace(
                target="pi", output=Path(tmp) / "run", driver="scripted"
            )
            with (
                patch("traffic.measure", return_value=contextlib.nullcontext()),
                patch("capture.remote"),
                patch("environment.reset_cache") as reset,
            ):
                with self.assertRaisesRegex(RuntimeError, "preflight"):
                    bench.run(args)
                reset.assert_not_called()

    def test_cleanup_and_counters_survive_driver_failure(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            counters = [
                {"counter": {"name": key, "table": "bench_test", "bytes": i}}
                for i, key in enumerate(traffic.FIELDS)
            ]
            scripts = {
                "ssh": 'for cmd do :; done; SSH_CONNECTION="192.0.2.1 4567 192.0.2.2 2222" exec sh -c "$cmd"',
                "ip": "echo 192.0.2.1 dev eth0",
                "nft": f"""case "$1" in
                -f) cat > "{root}/rules";;
                -j) echo '{json.dumps({"nftables": counters})}';;
                delete) echo "$@" > "{root}/cleanup";;
                esac""",
            }
            for tool, script in scripts.items():
                path = root / tool
                path.write_text("#!/bin/sh\n" + script + "\n")
                path.chmod(0o700)
            row = {}
            with (
                patch.dict(os.environ, PATH=f"{root}:/usr/bin:/bin"),
                patch(
                    "traffic.uuid.uuid4",
                    return_value=argparse.Namespace(hex="test"),
                ),
            ):
                with self.assertRaisesRegex(RuntimeError, "driver failed"):
                    with traffic.measure("pi", root, row):
                        raise RuntimeError("driver failed")
            self.assertEqual(
                (root / "cleanup").read_text().strip(), "delete table inet bench_test"
            )
            rules = (root / "rules").read_text()
            self.assertIn("tcp dport 2222 tcp sport != 4567", rules)
            self.assertIn("tcp sport 2222 tcp dport != 4567", rules)
            self.assertEqual(row, dict(zip(traffic.FIELDS, range(4))))
