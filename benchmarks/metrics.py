"""Summarise observable commands and Codex JSONL without storing session text."""

import re
import shlex
from collections import Counter
from urllib.parse import urlsplit


def commands(line):
    """Best effort for simple commands, pipelines and SSH/shell wrappers."""
    try:
        lexer = shlex.shlex(line, posix=True, punctuation_chars=";&|")
        lexer.whitespace_split = True
        words = list(lexer)
    except ValueError:
        return []
    result, part = [], []
    for word in words + [";"]:
        if not re.fullmatch(r"[;&|]+", word):
            part.append(word)
            continue
        while part and re.match(r"^\w+=", part[0]):
            part.pop(0)
        if part:
            name = part[0].split("/")[-1]
            if name not in {"cd", "export", "set", "exit"}:
                result.append(name)
            if name in {"bash", "sh", "zsh"} and len(part) == 3 and "c" in part[1]:
                result.extend(commands(part[2]))
            if name == "ssh" and len(part) >= 3:
                result.extend(
                    commands(part[-1] if " " in part[-1] else shlex.join(part[2:]))
                )
        part = []
    return result


def url_hosts(text):
    """Only URL references in the command itself, never output or inferred DNS."""
    for url in re.findall(r"""(?:https?|ssh|git)://[^\s'"<>]+""", text, re.I):
        try:
            host = urlsplit(url).hostname
        except ValueError:
            continue
        if host and "$" not in host:
            yield host


class Metrics:
    def __init__(self):
        self.tools = Counter()
        self.clis = []
        self.sites = set()
        self.command_hosts = set()
        self.tokens = Counter()
        self.errors = self.failed = self.cached = self.steps = 0
        self.thread = None
        self.completed = False
        self.commands = 0

    def command(self, line, output, failed):
        self.commands += 1
        self.command_hosts.update(url_hosts(line))
        self.clis.extend(commands(line))
        self.failed += int(failed)
        self.cached += len(re.findall(r"^#\d+ CACHED\b", output, re.M))
        self.steps += len(re.findall(r"^#\d+ (?:CACHED|DONE)\b", output, re.M))

    def event(self, event):
        kind = event.get("type")
        if kind == "thread.started":
            self.thread = event["thread_id"]
        elif kind == "turn.completed":
            self.completed = True
            for key, value in (event.get("usage") or {}).items():
                if key.endswith("_tokens") and isinstance(value, int):
                    self.tokens[key] += value
        elif kind in {"error", "turn.failed"}:
            self.errors += 1
        elif kind == "item.completed":
            item = event["item"]
            tool = item["type"]
            if tool in {"agent_message", "reasoning", "todo_list"}:
                return
            self.tools[item.get("tool") or tool] += 1
            if tool == "command_execution":
                self.command(
                    item["command"],
                    item.get("aggregated_output") or "",
                    bool(item.get("exit_code")) or item.get("status") == "failed",
                )
            else:
                self.failed += int(item.get("status") == "failed")
            action = item.get("action") or {}
            if tool == "web_search" and action.get("url"):
                self.sites.update(url_hosts(action["url"]))

    def fields(self):
        return dict(
            shell_calls=self.commands,
            command_count=len(self.clis),
            cli_count=len(set(self.clis)),
            clis=" ".join(sorted(set(self.clis))),
            failed_calls=self.failed,
            error_events=self.errors,
            buildkit_cached=self.cached if self.steps else None,
            buildkit_observed=self.steps or None,
            agent_tools=dict(self.tools),
            command_url_hosts=sorted(self.command_hosts),
            web_hosts=sorted(self.sites),
            web_host_count=len(self.sites),
            **{
                k: self.tokens.get(k)
                for k in (
                    "input_tokens",
                    "cached_input_tokens",
                    "output_tokens",
                    "reasoning_output_tokens",
                )
            },
        )
