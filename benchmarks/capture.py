"""Serial benchmark subprocess recording, optionally inside a Docker Sandbox."""

import bisect
import json
import os
import re
import selectors
import signal
import subprocess
import time
from contextlib import contextmanager

_archive = None
_sandbox = None


@contextmanager
def recording(path, sandbox=None):
    global _archive, _sandbox
    previous = _archive, _sandbox
    path.mkdir(mode=0o700, parents=True, exist_ok=True)
    _archive, _sandbox = path, sandbox
    try:
        yield
    finally:
        _archive, _sandbox = previous


def execute(argv, cwd, timeout):
    if _sandbox and argv[0] != "sbx":
        work = ["--workdir", str(cwd)] if cwd else []
        argv = ["sbx", "exec", *work, _sandbox, *argv]
        cwd = None
    start = time.monotonic()
    prefix = _archive / str(time.time_ns()) if _archive else None
    meta = dict(argv=argv, cwd=str(cwd), started_ns=time.time_ns())
    if prefix:
        prefix.with_suffix(".json").write_text(json.dumps(meta))
    with subprocess.Popen(
        argv,
        cwd=cwd,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        start_new_session=True,
    ) as proc:
        try:
            output = collect(proc, start + timeout, prefix)
        except BaseException:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
            proc.wait()
            raise
        finally:
            if prefix:
                meta.update(seconds=time.monotonic() - start, exit_code=proc.returncode)
                prefix.with_suffix(".json").write_text(json.dumps(meta))
        return proc.returncode, *output


def collect(proc, deadline, prefix):
    buffers = [bytearray(), bytearray()]
    with selectors.DefaultSelector() as sel:
        sel.register(proc.stdout, selectors.EVENT_READ, 0)
        sel.register(proc.stderr, selectors.EVENT_READ, 1)
        while sel.get_map():
            left = deadline - time.monotonic()
            if left <= 0:
                raise subprocess.TimeoutExpired(proc.args, 0)
            for key, _ in sel.select(left):
                chunk = os.read(key.fd, 65536)
                if not chunk:
                    sel.unregister(key.fd)
                    continue
                data = buffers[key.data]
                data.extend(chunk)
                if prefix:
                    stream = ("stdout", "stderr")[key.data]
                    with prefix.with_suffix("." + stream).open("ab") as f:
                        f.write(chunk)
                    with prefix.with_suffix(".timing").open("a") as f:
                        print(time.monotonic(), stream, len(data), file=f)
        proc.wait(timeout=max(0, deadline - time.monotonic()))
    return [b.decode(errors="replace") for b in buffers]


def boundaries(folder):
    """Timestamp headers as received, retaining the raw byte offsets for replay."""
    marks = []
    for path in folder.glob("*.timing"):
        streams = {}
        for line in path.read_text().splitlines():
            stamp, stream, end = line.split()
            streams.setdefault(stream, []).append((int(end), float(stamp)))
        for stream, offsets in streams.items():
            data = path.with_suffix("." + stream).read_bytes()
            for match in re.finditer(
                "── ([^─\n]+?) ─|^BENCH_(CONFIGURE|DEPLOY)\r?$".encode(), data, re.M
            ):
                index = bisect.bisect_left(offsets, (match.end(),))
                marks.append(
                    (offsets[index][1], (match[1] or match[2]).decode(errors="replace"))
                )
    return sorted(marks, key=lambda m: m[0])


def phase_times(folder, start, end, workflow, edit):
    marks = [(t, n) for t, n in boundaries(folder) if start <= t <= end]
    times = {}
    if workflow == "ssh":
        marks = [(t, n) for t, n in marks if n in ("CONFIGURE", "DEPLOY")]
        if not any(n == "DEPLOY" for _, n in marks):
            return {}
        marks.insert(0, (start, "EDIT" if edit else "ACQUIRE"))
    keys = {
        "ACQUIRE": "acquire",
        "EDIT": "edit",
        "CONFIGURE": "configure",
        "DEPLOY": "compose",
        "Build images": "build_header",
        "Pull images": "pull",
        "Transfer via registry": "transfer",
        "Transfer images": "transfer",
        "Start services": "start",
    }
    for (stamp, label), (stop, _) in zip(marks, marks[1:] + [(end, "")]):
        if label in keys and stop > stamp:
            times[keys[label] + "_s"] = stop - stamp
    return times


def ssh(target, command):
    return ["ssh", "-oBatchMode=yes", "-oConnectTimeout=10", target, command]


def remote(target, command, timeout=30):
    code, out, err = execute(ssh(target, command), None, timeout)
    if code:
        raise RuntimeError(err[-500:] or f"SSH command failed ({code})")
    return out.strip()


def remaining(deadline):
    seconds = deadline - time.monotonic()
    if seconds <= 0:
        raise TimeoutError("phase deadline exceeded")
    return seconds


STRIP_METADATA = "sed -i '/^x-topo:/,$d' compose.yaml"
