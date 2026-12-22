---
sidebar_position: 1
title: Authoring Topo Projects
description: Create a Topo Project with Compose services and the metadata required by Topo.
---

# Authoring Topo Projects

This guide details how to create [Topo Projects](../introduction/glossary.md#topo-project) for the Topo ecosystem.

## File Structure

```
my-project/
├── compose.yaml   # Required Compose file (compose.yml is also supported)
├── Dockerfile     # Optional, but typical for Projects defining custom images
└── ...            # Any other files supporting the service, e.g. source code
```

## The compose.yaml

You must extend the standard [Compose Spec](https://compose-spec.io) with [`x-topo`](../introduction/glossary.md#x-topo) metadata. In addition, all Project services must explicitly set `platform: linux/arm64` so Implementations target Arm64. The only exception is for services deployed via [remoteproc](../introduction/glossary.md#remoteproc-runtime).

```yaml
services:
  hello:
    platform: linux/arm64
    build:
      context: .
      # Use the fallback when GREETING is unset or empty.
      args:
        GREETING: "${GREETING:-Hello, World}"

x-topo:
  name: "hello-world"
  description: |
    A simple Hello World service with a customizable greeting.
  # PROJECT PARAMETER DEFINITIONS
  # These enable interactive prompting behavior.
  parameters:
    GREETING:
      description: "The greeting message to display"
      example: "Hello from Arm!"
```

## The Dockerfile

Implementations pass arguments via standard Docker `ARG` directives.

```Dockerfile
FROM nginx:alpine

# 1. Consume the arg
ARG GREETING

# 2. Enforce requirement (Best Practice)
RUN test -n "$GREETING" || (echo "ERROR: GREETING project parameter is required" && exit 1)

# 3. Use the arg to create a simple HTML page
RUN echo "<h1>$GREETING</h1>" > /usr/share/nginx/html/index.html
```

---

## 3. The x-topo Schema Reference

The `x-topo` block must be placed at the root of your YAML file.

```yaml
x-topo:
  name: string # Required
  description: string # Optional
  requirements: # Optional
    - description: string # Optional
      condition: string # Required for each requirement
  deployment_success_message: string # Optional
  parameters: # Optional
    <PARAMETER_NAME>:
      description: string # Optional
      example: string # Optional
      suggested: string # Optional, also accepts numbers and booleans
      browser_picker: string # Optional
```

### Project requirements

Use `requirements` to specify which capabilities the target must have to run your Project. Topo checks the requirements when you run `topo projects` with a target.

Run `topo describe --target [user@]host` to see which facts you can use in a condition. The output shows the fact name next to each value, for example `target.memory.total_kib`.

This Project requires SVE and at least 4 GiB of memory:

```yaml
x-topo:
  name: "SVE benchmark"
  requirements:
    - description: "SVE support"
      condition: "{{ target.cpu.exists(cpu, 'sve' in cpu.features) }}"
    - description: "At least 4 GiB of memory"
      condition: "{{ target.memory.total_kib >= 4194304 }}"
```

Each `condition` is a [target expression](target-expressions.md) that must evaluate to `true` or `false`. All conditions must be true for the target to meet the Project's requirements. If the Project can use either of two capabilities, combine the alternatives in one condition with `||`.

Use `description` to explain the requirement to users. If you omit it, `topo projects` displays the condition instead. See [Check project requirements](../introduction/target-intelligence.md#check-project-requirements) for example output.

For details of `suggested` and `browser_picker`, see [Project configuration](02-project-configuration.md).

### Deployment success message

`deployment_success_message` supports standard Compose interpolation. Topo provides these additional variables when it displays the message:

- `TOPO_TARGET`: The complete SSH destination in URI form, such as `ssh://user@board.local`.
- `TOPO_TARGET_HOSTNAME`: The Target hostname resolved from the SSH configuration, such as `board.local`.

```yaml
x-topo:
  name: "web-app"
  deployment_success_message: |
    Open http://${TOPO_TARGET_HOSTNAME:-localhost}:8080
```

---

## 4. Testing Your Project

Use the Topo CLI to verify your Projects locally.

```sh
# Verify build success
topo deploy --target [user@]host
```
