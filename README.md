# Topo

Discover, configure, and deploy containerised software to Arm hardware over SSH.

**Discover** - Point Topo at any Arm-based Linux device to discover [Topo Projects](docs/project-specification/README.md) that showcase its capabilities.

```console
$ topo projects --target [user@]host
...
Topo llama.cpp WebUI Chat

LLM chat application with Arm CPU inference provided by llama.cpp.

Clone:
  topo clone https://github.com/Arm-Examples/topo-llama-web-ui.git
...
```

**Configure** - Topo Projects extend Docker Compose with additional metadata, allowing Topo to configure Projects for your use case.

```console
$ topo clone --target [user@]host https://github.com/Arm-Examples/topo-llama-web-ui.git
...
── Configure project ───────────────────────────────────────
   1/4 MODEL

       GGUF repository; defaults to Qwen3-30B-A3B-Instruct-2507 (MoE).
       Example: "bartowski/Qwen_Qwen3-30B-A3B-Instruct-2507-GGUF"
       References:
         services.llama-server.build.args.MODEL: "${MODEL:-bartowski/Qwen_Qwen3-30B-A3B-Instruct-2507-GGUF}"

   > microsoft/Phi-3-mini-4k-instruct-gguf
```

**Deploy** - One command to build your project, transfer it over SSH to your Linux target, and launch it.

```console
$ topo deploy --target [user@]host
...
── Deployment Success ──────────────────────────────────────
Topo llama.cpp WebUI Chat is starting.

Run `topo ps` and wait until the llama-server service reports a healthy status.
Then open http://<target-ip>:8080 in your browser to start chatting.
```

## Who is this for?

**You just got a board and want to see what it can do.** Topo scans your target and finds [Topo Projects](docs/project-specification/README.md) that showcase its capabilities, from running an LLM to comparing SIMD performance. Each one deploys in minutes and is a real Compose project you can learn from or build on.

**You want a faster edit-build-deploy loop.** Build on your laptop and deploy to a Pi or Jetson over SSH. Rebuilds are incremental, so after the first deploy you're often iterating in seconds.

**You have a heterogeneous device and want to use all of it.** Your board has remote processors like a Cortex-M that normally need separate toolchains and manual firmware loading. Topo and [Remoteproc Runtime](https://github.com/arm/remoteproc-runtime) let you orchestrate the whole device as one Docker Compose project.

Not sure what these terms mean? The [glossary](docs/introduction/glossary.md) defines Topo's core concepts.

## Highlights

- **Target intelligence** matches projects to your hardware and automatically suggests project parameters based on device capabilities
- **Topo Project Catalog** provides ready-to-run examples you can clone, configure, and adapt
- **Fast, incremental deploys** over SSH, with layer caching to keep rebuilds quick
- **Tools, configuration, and coding agents stay on your host** so you can switch targets without setting up your development environment again
- **Standard container tooling** with Compose files, Docker or Podman, container images, and OCI registries
- **Whole-device orchestration** of Linux services and remote processor firmware in a single Compose project

Learn more in [Why Topo?](https://developer.arm.com/dev-docs/topo/introduction/why-topo)

## Installation

### Prerequisites

**Host machine** (where you run `topo`):

- [Docker or Podman](#install-a-container-engine)
- OpenSSH Client

**Target machine** (the remote Arm system):

- Reachable with SSH
- Linux on ARM64
- [Docker or Podman](#install-a-container-engine)

The host and target can be the same system. If you're working directly on an Arm Linux system, use `--target localhost`.

### Install a Container Engine

See [Install a container engine for Topo](docs/introduction/container-engines.md) for Docker and Podman setup and verification steps.

Docker is the default. To use Podman, pass set `TOPO_ENGINE=podman` or pass `--engine podman` to any command which uses the container engine. See the [Podman setup guide](docs/introduction/container-engines.md#podman), especially the target API socket requirement.

### Linux and macOS

Using [Homebrew](https://github.com/arm/homebrew-topo):

```sh
brew install arm/topo/topo
```

Or use the install script:

```sh
curl -fsSL https://raw.githubusercontent.com/arm/topo/refs/heads/main/scripts/install.sh | sh
```

### Windows

```sh
irm https://raw.githubusercontent.com/arm/topo/refs/heads/main/scripts/install.ps1 | iex
```

Alternatively, manually add the appropriate binary from [GitHub Releases](https://github.com/arm/topo/releases/latest) to your `PATH`.

## Getting Started

### 1. Check that everything is ready

```sh
topo health --target [user@]host
```

### 2. Find a Topo Project

List the available Topo Projects:

```sh
topo projects --target [user@]host
```

When you specify a target, Topo [checks each project's requirements](docs/introduction/target-intelligence.md#check-project-requirements) and marks which ones the target meets.

### 3. Clone your chosen Topo Project

Choose a Topo Project you wish to try, then clone it:

```sh
topo clone --target [user@]host https://github.com/Arm-Examples/topo-welcome.git
```

Topo prompts for project parameters during cloning and can [suggest values based on the target hardware](docs/introduction/target-intelligence.md#configure-a-project-for-the-target). To change parameter values later, run `topo configure` in the cloned project directory.

### 4. Deploy to your target

```sh
cd topo-welcome/
topo deploy --target [user@]host
```

Topo builds the container images on your host, transfers them to the target over SSH, and starts the services.

### 5. Review the deployment

Your project is now running on your target. See the project README for details.

View recent logs from all services in the project, or follow new output:

```sh
topo logs --target [user@]host
topo logs --target [user@]host --follow
```

To select specific services, append their Compose service names to either command.

### 6. Stop the deployment

When you're done, stop the running services:

```sh
topo stop --target [user@]host
```

## Other Commands

Run `topo <command> --help` for full usage details.

## Project Authoring Skills

This repository includes public agent skills that help authors create and validate Topo Projects.

- `topo-project-context`: provides Topo and Topo Project reference context for questions about `x-topo` metadata, schema, docs, and CLI Project behavior.
- `topo-project-bootstrap`: converts a repository into a Topo Project by adding or improving `compose.yaml` and `x-topo` metadata.
- `topo-project-lint`: reviews an existing Topo Project for correctness, consistency, and authoring best practices.
- `topo-project-optimize-deployment`: optimizes `topo deploy` or Docker build performance for initial deployment and iteration workflows.

### Installing Skills

You can install the skills with [`npx skills`](https://github.com/vercel-labs/skills):

```sh
npx skills add arm/topo
```

Or install the skills manually by copying or symlinking the directories under `skills/` into your agent's skills directory.

Restart your agent after installing or updating skills.
