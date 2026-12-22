---
sidebar_position: 0
slug: /introduction/what-is-topo
title: What is Topo?
description: Learn where Topo runs, what it deploys, and how to use it with Arm-based Linux devices.
---

import useBaseUrl from "@docusaurus/useBaseUrl";
import ThemedImage from "@theme/ThemedImage";

# What is Topo?

Topo helps you discover, configure, and deploy containerized software to Arm-based Linux devices over SSH. It uses Compose projects, container images, and standard container tools.

Topo provides a command-line interface (CLI). You can also use the [Topo extension for Visual Studio Code](https://github.com/arm/vscode-topo).

You run Topo on a [host](glossary.md#host) and deploy to a [target](glossary.md#target). The host can run Linux, macOS, or Windows. The target must run Linux on AArch64 (`linux/arm64`). The same system can act as both the host and target.

This diagram shows where Topo runs, what it deploys, and how you iterate on a project.

<ThemedImage
  alt="Topo deployment and development loop"
  sources={{
    light: useBaseUrl("/img/topo-overview.svg"),
    dark: useBaseUrl("/img/topo-overview-dark.svg"),
  }}
/>

## Use cases

Use Topo to:

- Evaluate an Arm device by finding projects that match its hardware capabilities
- Use an incremental build and deployment loop between your host and a remote device
- Orchestrate Linux services and [remote processor](glossary.md#remote-processor) firmware in one project on supported [heterogeneous devices](glossary.md#heterogeneous-device)

Topo works with [Remoteproc Runtime](glossary.md#remoteproc-runtime) to package and run firmware through container workflows.

## Projects

A [Topo Project](glossary.md#topo-project) is a Compose project that includes [`x-topo`](glossary.md#x-topo) metadata. The metadata describes the purpose, hardware requirements, and configurable parameters of the project. Topo uses this information to check target compatibility and configure the project for your use case.

The configured project remains a standard Compose project that you can inspect, modify, and use with existing container tools. You can also use Topo to deploy an existing Compose project whose Linux services target `linux/arm64`.

## Typical workflow

A typical Topo workflow has 4 steps:

1. Check the host, SSH connection, target software, and target hardware.
2. [Inspect the target hardware](target-intelligence.md) and check which projects are compatible with it.
3. Copy and configure a project on the host.
4. Build or pull images, transfer them to the target, and start the services.

Later deployments reuse cached image layers where possible. This reduces the work required after you change a project.

## Next steps

- Explore the features of Topo in [Why Topo?](why-topo.mdx)
- [Install Topo](install.mdx) and follow [Getting started](getting-started.md) to deploy a web application to a target.
- Use the [Topo extension for Visual Studio Code](https://github.com/arm/vscode-topo) for editor integration.
- Review the [Topo Project Specification](../project-specification/README.md) to learn how Topo Projects are defined.
