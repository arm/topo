---
title: llama.cpp benchmark methodology and results
slug: /introduction/iteration-benchmark
description: How we compared rebuild and deployment times for llama.cpp on a Raspberry Pi 5 using Topo, SSH with Compose, and Docker -H.
unlisted: true
sidebar: docsSidebar
displayed_sidebar: null
---

# llama.cpp benchmark methodology and results

We measured how long it took to rebuild and redeploy the same llama.cpp server to a Raspberry Pi 5 after a change. The [iteration speed chart](why-topo.mdx#iteration-speed) shows the mean deployment time, including the build, across three changes. Each workflow ran once per scenario.

## Workflows

All three workflows ran the server on the Pi. The main difference was where Docker built the image and cached the layers.

| Operation | SSH with Compose | Docker `-H` | Topo |
| --- | --- | --- | --- |
| Check out and edit source | Pi | Mac | Mac |
| Build and cache images | Pi | Pi | Mac |
| Deploy to the Pi | Remote shell | Remote Docker daemon | Registry over SSH |

## Test environment

| Setting | Host | Target |
| --- | --- | --- |
| Hardware | Apple M4 Pro Mac | Raspberry Pi 5 |
| Architecture | Arm64 | Arm64 |
| CPU cores | 12 | 4 |
| System memory | 24 GB | 16 GB |
| Operating system | macOS 26.7.3 | Debian 13.7 (Trixie) |
| Docker environment | Colima | Native Linux |
| CPUs allocated to Docker | 2 | 4 |
| Memory available to Docker | 15.6 GiB | 15.8 GiB |
| Docker Engine | 29.10.2 | 29.10.2 |
| Docker Compose | 5.5.1 | 5.5.1 |
| Git | 2.54.0 | 2.47.3 |

## Test procedure

We used [llama.cpp release b6000](https://github.com/ggml-org/llama.cpp/tree/4762ad7316dcdec20016ab5985fb46a27902204d) and the unmodified [upstream CPU Dockerfile](https://github.com/ggml-org/llama.cpp/blob/b6000/.devops/cpu.Dockerfile). We adapted the [upstream Compose example](https://github.com/ggml-org/llama.cpp/blob/b6000/tools/server/README.md?plain=1#L207-L224) to build the `server` target from source for `linux/arm64`. All workflows used the same Compose configuration, Ubuntu 22.04 base image pinned by digest, and `stories260K.gguf` model with a context size of 4096 tokens.

1. Start each workflow with empty Docker image and build caches.
2. Build and deploy the server, then redeploy it without changes.
3. Rebuild and redeploy after each of three changes to the C++ source, configuration, and a shared header. Retain the caches throughout the workflow.
4. After each deployment, check the HTTP API and verify that the server generates tokens.

All 15 deployments passed verification. The Dockerfile copies the entire build context before compilation, so even the configuration change triggered a rebuild.

## Deployment times

Times include the build. The average excludes the cold deployment and unchanged redeployment because neither measures the wait after an edit.

| Scenario | SSH with Compose | Docker `-H` | Topo |
| --- | ---: | ---: | ---: |
| Cold deployment | 273.51 s | 281.19 s | 163.69 s |
| Unchanged redeployment | 2.33 s | 10.28 s | 4.23 s |
| C++ source edit | 216.25 s | 223.53 s | 80.22 s |
| Configuration change | 211.61 s | 224.17 s | 80.17 s |
| Shared header edit | 212.42 s | 221.05 s | 80.67 s |
| **Average after a change** | **213.43 s** | **222.92 s** | **80.35 s** |

## What affected the results

Compilation accounted for most of the difference. Across the three changes, builds alone averaged 210.84 seconds with SSH, 215.88 seconds with Docker `-H`, and 74.79 seconds with Topo. All workflows reused the same number of cached steps for each change.

The benchmark used one scripted run on one pair of devices. It does not measure run-to-run variation. The Pi reported historical throttling flags, but we observed no active throttling at the measurement boundaries. We used a development build of Topo and did not record its commit.
