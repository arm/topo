import unittest

from metrics import Metrics, commands


class Measurements(unittest.TestCase):
    def test_nested_ssh(self):
        self.assertEqual(
            commands("ssh pi 'cd app && git pull && docker compose up'"),
            ["ssh", "git", "docker"],
        )

    def test_agent_usage(self):
        m = Metrics()
        m.event(
            {
                "type": "turn.completed",
                "usage": {
                    "input_tokens": 12,
                    "cached_input_tokens": 7,
                    "output_tokens": 4,
                    "reasoning_output_tokens": 2,
                },
            }
        )
        self.assertEqual(
            m.tokens,
            dict(
                input_tokens=12,
                cached_input_tokens=7,
                output_tokens=4,
                reasoning_output_tokens=2,
            ),
        )

    def test_errors_and_tools(self):
        m = Metrics()
        m.event(
            {
                "type": "item.completed",
                "item": {
                    "type": "command_execution",
                    "command": "git status",
                    "exit_code": 1,
                },
            }
        )
        self.assertEqual(m.failed, 1)
        self.assertEqual(m.tools, {"command_execution": 1})

    def test_command_references_are_separate_from_web_visits(self):
        m = Metrics()
        m.command(
            "git clone https://user@github.com/group/project && curl https://docs.example.org:443/help",
            "see https://unrelated.example",
            False,
        )
        self.assertEqual(
            m.fields()["command_url_hosts"], ["docs.example.org", "github.com"]
        )
        self.assertEqual(m.fields()["web_hosts"], [])

    def test_unique_sites(self):
        m = Metrics()
        for path in ("a", "b"):
            m.event(
                {
                    "type": "item.completed",
                    "item": {
                        "type": "web_search",
                        "action": {"url": "https://docs.example.org/" + path},
                    },
                }
            )
        self.assertEqual(m.fields()["web_hosts"], ["docs.example.org"])

    def test_no_cache_evidence(self):
        self.assertIsNone(Metrics().fields()["buildkit_cached"])

    def test_cache(self):
        m = Metrics()
        m.command("docker build .", "#1 CACHED\n#2 DONE 0.2s", False)
        self.assertEqual((m.cached, m.steps), (1, 2))
