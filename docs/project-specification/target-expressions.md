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

Run `topo describe --target [user@]host --all` to see the [facts for your target](../introduction/target-intelligence.md). The output shows each value alongside the fact name you can use in an expression.

## CEL support

Topo uses the [Common Expression Language (CEL)](https://github.com/google/cel-spec/blob/master/doc/langdef.md) with the [string extensions](https://pkg.go.dev/cel.dev/cel-go/ext#Strings). Target facts are available through the `target` variable.
