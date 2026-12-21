import unittest
from contextlib import redirect_stdout
from io import StringIO

import results


class Reporting(unittest.TestCase):
    def test_failures_do_not_disappear_from_later_steps(self):
        rows = [
            dict(
                iteration="0", pair="1", workflow="ssh", status="timeout", wall_s="10"
            ),
            dict(
                iteration="0",
                pair="1",
                workflow="topo",
                status="ok",
                wall_s="3",
                driver_s="2",
                verify_s="1",
            ),
        ]
        with redirect_stdout(StringIO()) as out:
            results.summarize_workload(rows, ["initial", "edit"], 1)
        self.assertIn("1 failed (10.00s)", out.getvalue())
        self.assertIn("edit ssh: reached 0/1", out.getvalue())
        self.assertIn("driver 2.00s, verify 1.00s", out.getvalue())
        self.assertNotIn("SSH minus Topo", out.getvalue())

    def test_paired_saving_excludes_unmatched_success(self):
        rows = [
            dict(iteration="0", pair=pair, workflow=route, status="ok", wall_s=seconds)
            for pair, route, seconds in [
                (1, "ssh", 20),
                (1, "topo", 12),
                (2, "ssh", 100),
            ]
        ]
        with redirect_stdout(StringIO()) as out:
            results.summarize_workload(rows, ["initial"], 2)
        self.assertIn("SSH minus Topo: 8.00s (1 pairs)", out.getvalue())
        self.assertIn("topo completed 1/2", out.getvalue())
