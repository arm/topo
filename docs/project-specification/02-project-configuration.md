---
sidebar_position: 2
title: Project configuration
description: Define project parameters and reference them through environment variables.
---

# Project Configuration

## Overview

[Topo Projects](../introduction/glossary.md#topo-project) support configuration through project parameters:

- [`x-topo.parameters`](../introduction/glossary.md#x-topo) defines parameter metadata (descriptions, examples, suggestions, browser pickers, and advisory hints)
- Compose environment variable references connect parameter names to their uses in the project
- `topo configure` saves parameter values in `.env.topo` without rewriting the Compose file
- When a project parameter is used during an image build, its value is passed through standard Compose `build.args` and consumed by the Dockerfile as an `ARG`

## How Project Parameters Work

Projects extend [compose-spec](https://compose-spec.io/) with `x-topo.parameters` to define and document user-configurable project parameters.
Unless a service is intended for a [remote processor](../introduction/glossary.md#remote-processor), every service definition in these examples (and in compliant Projects) must include `platform: linux/arm64`. For a firmware service that uses [Remoteproc Runtime](../introduction/glossary.md#remoteproc-runtime), `platform` is optional. Select the runtime in the Compose file:

```yaml
services:
  firmware:
    build: ./firmware
    runtime: io.containerd.remoteproc.v1
```

To install the runtime and its containerd shim on a Docker target, run `topo install remoteproc-runtime --target [user@]host`.

**compose.yaml**

```yaml
services:
  welcome:
    platform: linux/arm64
    build:
      context: .
      # The fallback allows running without a configured value.
      args:
        GREETING: "${GREETING:-Hello, World}"

x-topo:
  name: "Topo Welcome"

  # Project parameter metadata for interactive prompting
  parameters:
    # Implementations prompt users to provide these values
    GREETING:
      description: |
        The greeting message to display in the container
      example: "Hello from Arm SME"
```

These project parameters are then passed to the service's Dockerfile as standard Docker `ARG` values when the service uses Compose `build.args`.

### Example Dockerfile

**Dockerfile**

```Dockerfile
FROM nginx:alpine

ARG GREETING

# Docker files cannot require an arg - it is necessary to force failure if the value is not specified
RUN test -n "$GREETING" || (echo "ERROR: GREETING project parameter is required" && exit 1)
...
```

## Configure parameter values

From the project directory, run:

```sh
topo configure GREETING="Hello from Arm SME"
```

Topo saves the value in `.env.topo`. The Compose file continues to reference `${GREETING:-Hello, World}`.
To use the saved values with Docker Compose directly, specify the environment file:

```sh
docker compose --env-file .env.topo up --build
```

Parameter names must match their environment variable references.

### Required and defaulted parameters

Topo derives which parameters are required or have defaults from [environment variable interpolation](https://docs.docker.com/reference/compose-file/interpolation/) in the Project's compose file.

- `${GREETING:-Hello, World}` provides a fallback when the variable is unset or empty. Users can skip this parameter during configuration.
- `${GREETING?Set GREETING}` requires the variable to be set.
- `${GREETING:?Set GREETING}` requires a non-empty value.

If a parameter has a required reference and no current value, Topo requires a value during configuration.

## Suggestions

Use `suggested` to suggest a value for a parameter. For example, to suggest a cache size based on the target's total memory, add the following parameter to `x-topo.parameters`:

```yaml
CACHE_MIB:
  description: "Cache size in MiB"
  suggested: "{{ target.memory.total_kib / 1024 / 4 }}"
```

Reference the parameter in your service, for example as a build argument:

```yaml
build:
  context: .
  args:
    CACHE_MIB: "${CACHE_MIB:-512}"
```

The [target expression](target-expressions.md) suggests a quarter of the target's memory in MiB. If the user leaves the parameter unset, Compose uses `512`. Unlike `suggested`, an `example` only shows the user what to enter.

Topo treats suggested values as strings. You can specify a literal string, number, or boolean. For example, `suggested: 512` is equivalent to `suggested: "512"`. Use `null` to leave the suggestion unset.

To include units in a value, combine text with an expression, for example `suggested: "{{ target.memory.total_kib / 1024 / 4 }}MiB"`.

### Review suggested values

Specify the target when you run `topo clone` or `topo configure`, or set `TOPO_TARGET`. From the project directory, run:

```sh
topo configure --target [user@]host
```

Topo prompts for parameters in the order you declare them. Where available, select **Current** to keep the saved value or **Suggested** to accept the suggestion. Select **Custom** to enter a different value. If Topo cannot evaluate the expression, you can still enter a value manually.

### Configure without prompts

Use `--no-prompt` to apply suggestions without reviewing them:

```sh
topo configure --target [user@]host --no-prompt
```

A suggestion can replace a previously saved value. Values supplied on the command line take precedence. For example, to set the cache size explicitly and use suggestions for the remaining parameters, run:

```sh
topo configure --target [user@]host --no-prompt CACHE_MIB=1024
```

Literal suggestions work without a target. If an expression needs a target and none is selected, or if evaluation fails, Topo warns you and skips that suggestion. Configuration fails if a required parameter still has no suitable value.

## Browser pickers

Use `browser_picker` to specify a web page where users can choose a parameter value. For example, a model picker can use the amount of memory on the target to suggest models that fit:

```yaml
x-topo:
  name: "Model server"
  parameters:
    MODEL:
      description: "Model to run on the target"
      browser_picker: "https://example.com/models?memory_kib={{ target.memory.total_kib }}"
```

Use an absolute HTTP or HTTPS URL. A static URL does not require a target. Any facts included in the URL are shared with the website. Only include information the picker needs and do not include credentials.

### Return a value from a picker

The picker receives two additional query parameters:

- `topoProjectName` identifies the Project.
- `topoCallback` is a temporary callback URL on the host running Topo.

Check that `topoCallback` is an HTTP URL on `127.0.0.1`. When the user selects a value, send a `GET` request from the browser to that URL. Preserve the port and path supplied by Topo and append the URL-encoded selection as the `value` query parameter.

For example, if the user selects `example/model`, append `?value=example%2Fmodel` to the callback URL. The callback is only available on the host, so the website's server cannot submit the selection on the user's behalf.

## Parameter Hints

Parameter definitions may include `hints`, which Implementations can use to discover, filter, or suggest suitable parameter values. Hints do not define validation constraints, and Implementations may ignore hints they do not understand.

Hint keys must use lowercase dotted namespaces to avoid collisions, such as `model.task` and `meta.type`. Hint values may be strings, numbers, booleans, or arrays of those scalar values.

```yaml
x-topo:
  parameters:
    MODEL:
      description: "Model artifact reference"
      example: "bartowski/Qwen_Qwen3.5-0.8B-GGUF:SmolLM2-135M-Instruct-Q4_K_M.gguf"
      hints:
        meta.type:
          - huggingface.repo-id
        model.task: text-generation
        model.format: gguf
```

Recommended hint key conventions include:

- `meta.type` — suggests a type or set of types to identify valid values for this parameter, such as `huggingface.repo-id` or `git.uri`
- `model.task` — suggests a Hugging Face task or pipeline filter, such as `text-generation`
- `model.format` — suggests a desired artifact or file format, such as `gguf`
