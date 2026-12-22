---
sidebar_position: 3
title: Deploy your first project
description: Check a target, discover a compatible Topo Project, and deploy the Project.
---

# Deploy your first project

After you [install Topo](install.mdx), use this guide to check a [target](glossary.md#target), discover a compatible [Topo Project](glossary.md#topo-project), and deploy the project.

:::note

Replace `[user@]host` with your target's SSH destination. The username is optional. You can use an SSH alias, `user@hostname`, or `ssh://user@hostname:2222`.

:::

## Check the host and target

Run the health checks:

```sh
topo health --target [user@]host
```

Topo checks the required [host](glossary.md#host) tools, SSH connection, target container engine, and target hardware. Resolve all errors and review each warning. When available, the report includes commands to correct problems.

If the target's SSH host key is unknown, confirm the target identity. Then run the suggested command to accept the key. If public-key authentication is not configured, run the following command after you accept the host key:

```sh
topo setup-keys --target [user@]host
```

This command creates a dedicated key, copies the public key to the target, and updates your SSH configuration. The target must permit password authentication for the initial key transfer. If it does not, configure a public key through your existing device management process.

Run `topo health --target [user@]host` again and confirm that no checks report an error. You can ignore a [Remoteproc Runtime](glossary.md#remoteproc-runtime) warning if you do not plan to deploy firmware to a [remote processor](glossary.md#remote-processor).

## Find a compatible Topo Project

List the available projects and check their compatibility with the target hardware:

```sh
topo projects --target [user@]host
```

The output includes a clone command for each project. A check mark next to a requirement means the target meets it. See [Target intelligence](target-intelligence.md) for help interpreting the results.

## Clone and configure a project

Clone the project:

```sh
topo clone --target [user@]host https://github.com/Arm-Examples/topo-welcome.git
```

Topo prompts for project parameters during cloning. Specifying a target allows Topo to suggest values for parameters that use target facts. To change the welcome message later, run the following command from the cloned project directory:

```sh
topo configure GREETING_NAME="World"
```

Run `topo configure` without arguments to review the parameters interactively. Deploy again to apply changes to a running project.

## Deploy the project

Change to the project directory and deploy it:

```sh
cd topo-welcome
topo deploy --target [user@]host
```

Topo builds or pulls the images on the host, transfers them to the target, and starts the services. Run commands that manage the deployment from the project directory. By default, Topo looks for `compose.yaml` in the current directory, then `compose.yml`.

## Verify the deployment

List the running containers for the project:

```sh
topo ps --target [user@]host
```

Check the `Address` column in the `topo ps` output for accessible service endpoints.

After you change the project, run `topo deploy --target [user@]host` again. Docker and Topo reuse cached layers where possible to reduce deployment time.

## View service logs

Show the last 100 log lines from each container for all services in the project, including stopped containers:

```sh
topo logs --target [user@]host
```

Add `--follow` to continue showing new log output from all services:

```sh
topo logs --target [user@]host --follow
```

Press Ctrl+C to stop following logs. The services keep running.

To select specific services, append one or more names from the Compose file. Service selection works with or without `--follow`:

```sh
topo logs --target [user@]host <service>
```

As with `topo ps`, use `-f` for a different Compose file and `--env-file` for its configuration. `-f` selects the file; use the full `--follow` option to follow new log output.

Log output is text, including when the global `--output json` option is set.

## Stop the deployment

From the project directory, stop the services:

```sh
topo stop --target [user@]host
```

This command stops the services but does not remove their containers.

## Next steps

- Run `topo <command> --help` for command options.
- Review the [Topo glossary](glossary.md) for core terms.
- Read the [Topo Project Specification](../project-specification/README.md) to create or adapt a project.
