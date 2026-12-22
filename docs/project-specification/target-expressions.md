---
sidebar_position: 6
title: Target expressions
description: Reference target facts in project requirements and suggestions.
---

# Target expressions

Use [Common Expression Language (CEL)](https://cel.dev/) to reference [facts](../introduction/glossary.md#fact) in `x-topo` metadata. Enclose each expression in `{{ ... }}` and quote the YAML string.

For example, a project can require at least 4 GiB of memory and suggest using a quarter of the target's total memory for a cache:

```yaml
x-topo:
  name: "Image server"
  requirements:
    - description: "At least 4 GiB of memory"
      condition: "{{ target.memory.total_kib >= 4194304 }}"
  parameters:
    CACHE_MIB:
      description: "Cache size in MiB"
      suggested: "{{ target.memory.total_kib / 1024 / 4 }}"
```

On a target with 8 GiB of memory, the condition is `true` and the suggested value for `CACHE_MIB` is `2048`.

- A [requirement](01-authoring-projects.md#project-requirements) uses a single expression that must return a boolean.
- A [suggestion](02-project-configuration.md#suggestions) can include text and multiple expressions. Each expression must return a string, number, or boolean.

Topo evaluates `{{ ... }}` in the metadata during discovery or configuration. Compose uses its own [variable interpolation](https://docs.docker.com/reference/compose-file/interpolation/) syntax, such as `${CACHE_MIB:-512}`, to use the configured value in a service.

## Available facts

Run `topo describe --target [user@]host --all` to see the [facts for your target](../introduction/target-intelligence.md). In JSON output, `cpu`, `memory`, `remoteproc`, and `vulkan_device` are top-level fields. In expressions, prefix each field with `target.`.

| Fact | Type | Description |
| --- | --- | --- |
| `target.cpu[0].name` | String | Name of the first CPU model |
| `target.cpu[0].cores` | Integer | Number of cores for this CPU model |
| `target.cpu[0].features` | List of strings | CPU feature names, such as `asimd` and `sve` |
| `target.memory.total_kib` | Integer | Total memory in KiB, not free memory |
| `target.remoteproc[0].name` | String | Name of the first remote processor |
| `target.vulkan_device[0].name` | String | Name of the first Vulkan device |
| `target.vulkan_device[0].type` | String | Device type, such as `integrated_gpu` or `cpu` |
| `target.vulkan_device[0].vendor_id` | Integer | Vulkan vendor ID |
| `target.vulkan_device[0].device_id` | Integer | Vulkan device ID |

If Topo cannot collect Vulkan information, `vulkan_device` is omitted from the JSON output. An empty list means that the query returned no devices.

## Work with lists

The index `[0]` selects the first item in a list. A target can have more than one CPU model. To check whether any CPU supports SVE, use `exists` instead of checking only the first CPU:

```yaml
condition: "{{ target.cpu.exists(cpu, 'sve' in cpu.features) }}"
```

Accessing an item that does not exist causes an evaluation error. To check that a target has at least one remote processor, use the size of the list:

```yaml
condition: "{{ target.remoteproc.size() > 0 }}"
```

To use the name of the remote processor when there is exactly one, or `auto` otherwise, use a conditional expression:

```yaml
suggested: "{{ target.remoteproc.size() == 1 ? target.remoteproc[0].name : 'auto' }}"
```
