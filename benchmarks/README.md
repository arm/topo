# Topo benchmarks

Compare building on the host with Topo against building on the target over SSH with Docker Compose.

**Use dedicated machines.** Before each workflow, the runner force-removes **all running and stopped containers** on the active Docker context and SSH target, then prunes images and build caches. This deletes container filesystems and the Topo registry’s anonymous storage. Other volumes are preserved. A nonempty reset stops the run.

## Setup

- **Host** — macOS or Linux, Python 3.10+, OpenSSH, Topo with `topo clone --target` enabled (`TOPO_EXPERIMENTAL_FEATURES=1` on development builds) and Docker with Linux arm64 support.
- **Target** — Arm64 Linux, a USB or Pi camera, NEON with FP16 or SVE, curl, awk, iproute2 and nftables. The SSH user needs permission to run `nft` directly (typically root).
- **Both** — Git, sed, Buildx with history and JSON disk usage support, internet access and Docker Compose with image mounts. Enable noninteractive SSH, port forwarding and Docker access without sudo.
- **Codex only** — Sign in on the host. Keep Topo off the target. The benchmark requests full host access for Codex, including Docker and SSH. Only use trusted projects. Codex defaults to `gpt-6.2-sol` with medium reasoning effort. Override these with `--model` and `--effort`.

Both drivers use the current Docker context. Preflight checks host access without starting a Codex turn. Managed agent permissions may still restrict Docker or SSH.

## Run

Replace `root@board` with your SSH destination. Omit `--repeat 10` for a single trial.

```sh
# Check setup without pruning caches or running an agent
python3 bench.py --target root@board --preflight
python3 bench.py --target root@board --driver codex --preflight

# Scripted
python3 bench.py --target root@board --repeat 10

# Codex (four potentially billable sessions per repetition)
python3 bench.py --target root@board --driver codex --repeat 10
```

On NEON-only boards such as Pi 5, both routes apply `patches/simd-compat.patch` to the scalar and NEON compiler flags. Compose still starts the SVE service. Set `TOPO_PORT` to a free port if another registry owns 12737.

Tests run serially. Each column starts cold and retains caches across subsequent steps.

| Step | Object detection | SIMD |
|---|---|---|
| Deploy | Start camera inference | Compile C++ processors |
| Edit | Label camera results | Label processor builds |
| Configure | Switch to UltraFace | Select scalar only |
| Change behaviour | Count objects | Add a blur preset |
| Add dependency | Rich | fmt |
| Recover (Codex only) | Restore detection container | Restore scalar processor |

## Results

The SSH columns count IP bytes sent and received from the host’s perspective. A dedicated monitoring connection excludes itself. Target download and upload counters cover target-initiated traffic to other peers on the same interface, including background activity. Keep the board idle.

Compare routes within each driver. Scripted timing includes checkout. Codex starts with a prepared checkout. Positive paired savings favour Topo. Check completion rates and failed time alongside medians.

- `experiment.json` records setup and versions. `results.csv` contains phase measurements.
- Review cache inventories, cold hits, temperature and throttling before pooling runs. Sensor readings are optional snapshots. SIMD image and build package pins live in `workloads/simd.py`. External repositories can still change.
- `source.diff` shows cumulative checkout edits, including new non-ignored files. The runner fails SSH trials if parsed Codex commands invoke Topo.
- `web_hosts` comes from Codex web actions. `command_url_hosts` lists URL references in shell commands. Neither provides a complete network trace.

**Keep raw logs and diffs private.**

```sh
python3 bench.py --summary results/RUN_DIRECTORY
```

## Layout

`bench.py` schedules trials. `environment.py` prepares machines. `runner.py` measures each step. Each module in `workloads/` defines one project's steps, prompts, commands and checks. `patches/` removes Topo hints from baseline projects.

Run `python3 -m unittest -q` here for offline tests.
