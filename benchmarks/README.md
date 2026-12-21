# Topo benchmarks

Compare building on the host with Topo against building on the target over SSH with Docker Compose.

**Use dedicated machines.** Before each workflow, the runner removes the host’s Topo registry and its storage, prunes both Docker build caches and deletes unused images on both machines.

## Setup

- **Host** — macOS or Linux, Python 3.10+, OpenSSH, Topo and Docker with Linux arm64 support.
- **Target** — Arm64 Linux, a USB or Pi camera, NEON with FP16 or SVE, curl, awk, iproute2 and nftables. The SSH user needs permission to run `nft` directly (typically root).
- **Both** — Git, sed, Buildx with history and JSON disk usage support, internet access and Docker Compose with image mounts. Enable noninteractive SSH, port forwarding and Docker access without sudo.
- **Codex only** — Install `sbx` and prepare two matching Docker Sandboxes with authenticated Codex, Docker, Git and SSH access to the target. Install Topo in `lab` only. Keep `base` and the target free of Topo.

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
- `source.diff` shows cumulative checkout edits, including new non-ignored files. Sandbox host categories are estimates from policy logs. Check blocked hosts, unparsed entries and log rotation.

**Keep raw logs and diffs private.**

```sh
python3 bench.py --summary results/RUN_DIRECTORY
```

## Layout

`bench.py` schedules trials. `environment.py` prepares machines. `runner.py` measures each step. Each module in `workloads/` defines one project's steps, prompts, commands and checks. `patches/` removes Topo hints from baseline projects.

Run `python3 -m unittest -q` here for offline tests.
