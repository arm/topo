---
sidebar_position: 4
title: Target intelligence
description: Inspect target hardware, check project requirements, and configure a project for your target.
---

# Target intelligence

Topo connects to your [target](glossary.md#target) over SSH to collect information about its hardware. Each piece of information, such as the amount of memory on the target, is a [fact](glossary.md#fact). Topo uses these facts to check project requirements and suggest configuration values.

## Inspect the target hardware

Use `topo health` to check that the host and target are ready for deployment. To find out what hardware is available on the target, run:

```sh
topo describe --target [user@]host
```

Topo lists the CPUs and their features, total memory, remote processors, and Vulkan devices. The output shows each value alongside the name you can use to reference it in a Topo Project. For example:

```text
 Total memory (KiB): 8388608  target.memory.total_kib
```

This target has 8 GiB of memory. A project can use `target.memory.total_kib` to check that the target has enough memory to run an application or to suggest a cache size.

To see all CPU features, add `--all` (`-a`). JSON output always includes the full list of CPU features.

```sh
topo describe --target [user@]host --all
topo describe --target [user@]host --output json
```

If Vulkan devices are listed as unavailable, check that `vulkaninfo` is installed and works on the target. This is different from a target that reports zero Vulkan devices.

## Check project requirements

Run `topo projects` without a target to list projects and their requirements. To check each requirement against your target, specify the SSH destination with `--target` or set `TOPO_TARGET`:

```sh
topo projects --target [user@]host
```

For example, a project that requires both 4 GiB of memory and Scalable Vector Extension (SVE) support might show:

```text
Requirements:
   ✓ At least 4 GiB of memory
   ✗ SVE support
```

The target has enough memory but does not support SVE. The project is still listed so you can see which requirement the target does not meet. A `?` indicates that Topo could not evaluate the requirement. The error appears below it.

A target must meet all the requirements for a project to be marked as supported. A project with no requirements is marked as supported when you specify a target.

For scripts, use `topo projects --target [user@]host --output json`. The `compatibility` field gives the overall result (`supported`, `unsupported`, or `error`). The `checked_requirements` list gives the result for each requirement. Without a target, Topo omits the check results.

## Configure a project for the target

Pass the target to `topo clone` to see suggested values for parameters that use target facts. For example:

```sh
topo clone --target [user@]host https://github.com/Arm-Examples/topo-welcome.git
```

To review the configuration for a different target, run the following command from the project directory:

```sh
topo configure --target [user@]host
```

You can keep a current value, select a suggested value when available, or enter your own. Deploy the project to apply the configuration.

If you are authoring a project, see [Target expressions](../project-specification/target-expressions.md) for the available facts and how to use them in your Compose file.
