"""Per-phase IP byte counters on a dedicated Linux target."""

import json
import os
import selectors
import signal
import subprocess
import uuid
from contextlib import contextmanager

FIELDS = (
    "ssh_sent_bytes",
    "ssh_received_bytes",
    "target_download_bytes",
    "target_upload_bytes",
)

# The SSH server supplies the monitor's address/port tuple. Measure before DNAT
# and after SNAT to include Docker bridge traffic once on the physical link.
MONITOR = r"""
set -eu
set -- ${SSH_CONNECTION:?missing SSH connection details}
peer=$1
port=$2
address=$3
server_port=$4
case "$peer" in *:*) family=ip6 ;; *) family=ip ;; esac
dev=$(ip route get "$peer" | awk 'NR==1 {for(i=1;i<NF;i++) if($i=="dev") print $(i+1)}')
test -n "$dev" || { echo 'Cannot determine SSH network interface' >&2; exit 1; }
table=TABLE_NAME
nft -f - <<EOF
create table inet $table
add counter inet $table ssh_sent_bytes
add counter inet $table ssh_received_bytes
add counter inet $table target_download_bytes
add counter inet $table target_upload_bytes
add chain inet $table incoming { type filter hook prerouting priority -150; policy accept; }
add chain inet $table outgoing { type filter hook postrouting priority 110; policy accept; }
add rule inet $table incoming iifname "$dev" $family saddr $peer $family daddr $address tcp dport $server_port tcp sport != $port counter name "ssh_sent_bytes"
add rule inet $table outgoing oifname "$dev" $family saddr $address $family daddr $peer tcp sport $server_port tcp dport != $port counter name "ssh_received_bytes"
add rule inet $table incoming $family saddr $peer return
add rule inet $table outgoing $family daddr $peer return
add rule inet $table incoming iifname "$dev" ct direction reply counter name "target_download_bytes"
add rule inet $table outgoing oifname "$dev" ct direction original counter name "target_upload_bytes"
EOF
trap 'nft delete table inet "$table" || exit 1' EXIT
echo READY
read -r stop
nft -j list table inet "$table"
"""


def totals(raw, table):
    counters = {}
    for entry in json.loads(raw)["nftables"]:
        counter = entry.get("counter", {})
        if counter.get("table") == table and counter.get("name") in FIELDS:
            counters[counter["name"]] = counter["bytes"]
    if set(counters) != set(FIELDS) or any(
        type(v) is not int or v < 0 for v in counters.values()
    ):
        raise ValueError("invalid or missing nftables counters")
    return counters


@contextmanager
def measure(target, sandbox, folder, row):
    table = "bench_" + uuid.uuid4().hex
    command = [
        "ssh",
        "-T",
        "-S",
        "none",
        "-oBatchMode=yes",
        "-oConnectTimeout=10",
        target,
        MONITOR.replace("TABLE_NAME", table),
    ]
    if sandbox:
        command = ["sbx", "exec", "-i", sandbox, *command]
    errors = folder / "nft.stderr"
    with (
        errors.open("wb") as err,
        subprocess.Popen(
            command,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=err,
            start_new_session=True,
        ) as proc,
    ):
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(proc.stdout, selectors.EVENT_READ)
                if not selector.select(30) or proc.stdout.readline() != b"READY\n":
                    raise RuntimeError(
                        f"Cannot start nftables monitor {table}: {errors.read_text()}"
                    )
            try:
                yield
            finally:
                raw, _ = proc.communicate(b"stop\n", timeout=30)
                (folder / "nft.json").write_bytes(raw)
                if proc.returncode:
                    raise RuntimeError(
                        f"Check target nftables table {table}: {errors.read_text()}"
                    )
                row.update(totals(raw, table))
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()


def network_events(snapshot):
    if isinstance(snapshot, dict):
        snapshot = {k.lower(): v for k, v in snapshot.items()}
        if "allowed" in snapshot or "blocked" in snapshot:
            return [
                dict(e, policy=key)
                for key in ("allowed", "blocked")
                for e in network_events(snapshot.get(key) or [])
            ]
        for key in ("network", "events", "logs", "entries", "records"):
            if key in snapshot:
                return network_events(snapshot[key])
    if not isinstance(snapshot, list) or not all(isinstance(e, dict) for e in snapshot):
        raise ValueError("Unrecognised sandbox network log")
    return [{k.lower(): v for k, v in event.items()} for event in snapshot]


def destination(event):
    from urllib.parse import urlsplit

    for key in (
        "hostname",
        "host",
        "domain",
        "sni",
        "url",
        "destination",
        "dest",
        "address",
        "target",
        "remote_addr",
        "network",
        "request",
    ):
        value = event.get(key)
        if isinstance(value, dict):
            host = destination(value)
            if host:
                return host
        if isinstance(value, str) and value:
            try:
                return urlsplit(value if "://" in value else "//" + value).hostname
            except ValueError:
                continue
    return None


def category(host):
    if host in {"api.openai.com", "chatgpt.com", "auth.openai.com"}:
        return "model_or_auth"
    if (
        host.startswith(("docs.", "documentation.", "developer."))
        or host == "developers.openai.com"
    ):
        return "documentation"
    if any(
        host == d or host.endswith("." + d)
        for d in (
            "pypi.org",
            "pythonhosted.org",
            "huggingface.co",
            "alpinelinux.org",
            "debian.org",
            "docker.io",
            "ghcr.io",
            "ecr.aws",
        )
    ):
        return "dependencies"
    if host in {
        "github.com",
        "raw.githubusercontent.com",
        "objects.githubusercontent.com",
    }:
        return "source"
    return "other"


def network_delta(before, after):
    from collections import Counter

    def counts(snapshot):
        totals = Counter()
        for event in network_events(snapshot):
            count = event.pop("count", event.pop("request_count", 1))
            if type(count) is not int or count < 0:
                raise ValueError("Invalid request count")
            totals[json.dumps(event, sort_keys=True)] += count
        return totals

    prior, current = counts(before), counts(after)
    added = current - prior
    hosts = set()
    blocked = set()
    unknown = 0
    for record, count in added.items():
        event = json.loads(record)
        host = destination(event)
        if host and event.get("policy", event.get("action")) in (
            "blocked",
            "deny",
            "denied",
        ):
            blocked.add(host)
            continue
        if host:
            hosts.add(host)
        else:
            unknown += count
    groups = {}
    for host in sorted(hosts):
        groups.setdefault(category(host), []).append(host)
    return dict(
        blocked_hosts=sorted(blocked),
        network_hosts=sorted(hosts),
        network_categories=groups,
        network_unparsed=unknown,
        network_log_rotated=bool(prior - current),
    )
