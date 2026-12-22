package deploy_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/arm/topo/internal/deploy"
	"github.com/arm/topo/internal/deploy/docker"
	"github.com/arm/topo/internal/deploy/podman"
	deploytestutil "github.com/arm/topo/internal/deploy/testutil"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/project"
	"github.com/arm/topo/internal/ssh"
	"github.com/arm/topo/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeploy(t *testing.T) {
	t.Run("Docker", func(t *testing.T) {
		testutil.RequireDocker(t)

		t.Run("deploys to localhost", func(t *testing.T) {
			scope, imageName := deploytestutil.DockerDeploymentFixture(t)
			t.Cleanup(func() { deploytestutil.CleanupDockerComposeProject(t, scope) })
			deploytestutil.RequireDockerImageDoesNotExist(t, docker.LocalHost, imageName)
			deployOptions := deploy.Options{Engine: deploy.EngineDocker, TargetHost: ssh.PlainLocalhost}

			err := deploy.Deploy(t.Context(), t.Output(), scope, deployOptions)

			require.NoError(t, err)
			deploytestutil.RequireDockerImageExists(t, docker.LocalHost, imageName)
			deploytestutil.AssertDockerContainersRunning(t, ssh.PlainLocalhost, scope)
		})

		t.Run("transfers images to a remote host via pipe", func(t *testing.T) {
			container := testutil.StartContainer(t, testutil.DinDContainer)
			remoteDockerHost := ssh.NewDestination(container.SSHDestination)
			scope, imageName := deploytestutil.DockerDeploymentFixture(t)
			deploytestutil.RequireDockerImageDoesNotExist(t, docker.NewHostFromDestination(remoteDockerHost), imageName)
			deployOptions := deploy.Options{Engine: deploy.EngineDocker, TargetHost: remoteDockerHost}

			err := deploy.Deploy(t.Context(), t.Output(), scope, deployOptions)

			require.NoError(t, err)
			deploytestutil.RequireDockerImageExists(t, docker.NewHostFromDestination(remoteDockerHost), imageName)
			deploytestutil.AssertDockerContainersRunning(t, remoteDockerHost, scope)
		})

		t.Run("transfers images to a remote host through a registry", func(t *testing.T) {
			registryContainerName := deploytestutil.TestContainerName(t) + "-registry"
			registryPort := "12738"
			deploytestutil.RequireDockerRegistryContainerAbsent(t, registryContainerName)
			container := testutil.StartContainer(t, testutil.DinDContainer)
			remoteDockerHost := ssh.NewDestination(container.SSHDestination)
			remoteCommandHost := docker.NewHostFromDestination(remoteDockerHost)
			scope, imageName := deploytestutil.DockerDeploymentFixture(t)
			deploytestutil.RequireDockerImageDoesNotExist(t, remoteCommandHost, imageName)
			deployOptions := deploy.Options{
				Engine:     deploy.EngineDocker,
				TargetHost: remoteDockerHost,
				Registry: &deploy.RegistryConfig{
					ContainerName:       registryContainerName,
					Port:                registryPort,
					SkipRemotePortCheck: true,
				},
			}

			err := deploy.Deploy(t.Context(), t.Output(), scope, deployOptions)

			require.NoError(t, err)
			deploytestutil.RequireDockerImageExists(t, remoteCommandHost, imageName)
			deploytestutil.AssertDockerContainersRunning(t, remoteDockerHost, scope)
		})
	})

	t.Run("Podman", func(t *testing.T) {
		t.Run("rejects runtime before accessing Podman", func(t *testing.T) {
			composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `
services:
  firmware:
    image: alpine
    runtime: io.containerd.remoteproc.v1
`)

			scope := project.Scope{ComposeFiles: []string{composeFile}}
			options := deploy.Options{Engine: deploy.EnginePodman}

			err := deploy.Deploy(t.Context(), &bytes.Buffer{}, scope, options)

			require.ErrorContains(t, err, `specifying "runtime:" in Compose files is unsupported for Podman deployments`)
		})

		t.Run("deploys to localhost", func(t *testing.T) {
			testutil.RequirePodman(t)
			scope, projectName := deploytestutil.PodmanDeploymentFixture(t)
			t.Cleanup(func() { deploytestutil.CleanupPodmanComposeProject(t, scope) })
			options := deploy.Options{Engine: deploy.EnginePodman, TargetHost: ssh.PlainLocalhost}

			err := deploy.Deploy(t.Context(), t.Output(), scope, options)

			require.NoError(t, err)
			deploytestutil.AssertPodmanContainersInState(t, projectName, podman.LocalSocket, "running")
		})

		t.Run("transfers images to a remote host via pipe", func(t *testing.T) {
			testutil.RequirePodman(t)
			podmanContainer := testutil.StartContainer(t, testutil.PodmanContainer)
			scope, projectName := deploytestutil.PodmanDeploymentFixture(t)
			targetDestination := ssh.NewDestination(podmanContainer.SSHDestination)
			options := deploy.Options{Engine: deploy.EnginePodman, TargetHost: targetDestination}

			err := deploy.Deploy(t.Context(), t.Output(), scope, options)

			require.NoError(t, err)
			tunnel, err := podman.TunnelRemoteSocketPath(context.Background(), t.Output(), targetDestination)
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, tunnel.Close())
			})
			deploytestutil.AssertPodmanContainersInState(t, projectName, podman.NewSocket(tunnel.SocketURL()), "running")
		})

		t.Run("transfers images to a remote host through a registry", func(t *testing.T) {
			testutil.RequirePodman(t)
			registryContainerName := deploytestutil.TestContainerName(t) + "-registry"
			registryPort := "12739"
			deploytestutil.RequirePodmanRegistryContainerAbsent(t, registryContainerName)
			podmanContainer := testutil.StartContainer(t, testutil.PodmanContainer)
			scope, projectName := deploytestutil.PodmanDeploymentFixture(t)
			targetDestination := ssh.NewDestination(podmanContainer.SSHDestination)
			options := deploy.Options{
				Engine:     deploy.EnginePodman,
				TargetHost: targetDestination,
				Registry: &deploy.RegistryConfig{
					ContainerName: registryContainerName,
					Port:          registryPort,
				},
			}

			err := deploy.Deploy(t.Context(), t.Output(), scope, options)

			require.NoError(t, err)
			tunnel, err := podman.TunnelRemoteSocketPath(context.Background(), t.Output(), targetDestination)
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, tunnel.Close())
			})
			deploytestutil.AssertPodmanContainersInState(t, projectName, podman.NewSocket(tunnel.SocketURL()), "running")
		})
	})
}

func TestStop(t *testing.T) {
	t.Run("Docker", func(t *testing.T) {
		testutil.RequireDocker(t)

		container := testutil.StartContainer(t, testutil.DinDContainer)
		remoteDockerHost := ssh.NewDestination(container.SSHDestination)
		temporaryDirectory := t.TempDir()
		dockerFilePath := filepath.Join(temporaryDirectory, "Dockerfile")
		testutil.RequireWriteFile(t, dockerFilePath, `
FROM alpine:latest
CMD ["tail", "-f", "/dev/null"]
`)
		composeFilePath := testutil.RequireWriteComposeFile(t, temporaryDirectory, fmt.Sprintf(`
name: %s
services:
  busybox:
    image: busybox
    command: ["tail", "-f", "/dev/null"]
    stop_grace_period: 1s
  a-service:
    build: .
    stop_grace_period: 1s
`, deploytestutil.TestProjectName(t)))
		scope := project.Scope{ComposeFiles: []string{composeFilePath}}
		t.Cleanup(func() { deploytestutil.CleanupDockerComposeProject(t, scope) })
		deployOptions := deploy.Options{Engine: deploy.EngineDocker, TargetHost: remoteDockerHost}
		require.NoError(t, deploy.Deploy(t.Context(), io.Discard, scope, deployOptions))
		deploytestutil.AssertDockerContainersRunning(t, remoteDockerHost, scope)

		err := deploy.Stop(t.Context(), io.Discard, scope, remoteDockerHost, deploy.EngineDocker)

		require.NoError(t, err)
		deploytestutil.AssertDockerContainersStopped(t, remoteDockerHost, scope)
	})

	t.Run("Podman", func(t *testing.T) {
		testutil.RequirePodman(t)

		t.Run("stops services on localhost", func(t *testing.T) {
			scope, projectName := deploytestutil.PodmanDeploymentFixture(t)
			t.Cleanup(func() { deploytestutil.CleanupPodmanComposeProject(t, scope) })
			options := deploy.Options{Engine: deploy.EnginePodman, TargetHost: ssh.PlainLocalhost}
			require.NoError(t, deploy.Deploy(t.Context(), t.Output(), scope, options))

			err := deploy.Stop(t.Context(), t.Output(), scope, ssh.PlainLocalhost, deploy.EnginePodman)

			require.NoError(t, err)
			deploytestutil.AssertPodmanContainersInState(t, projectName, podman.LocalSocket, "exited")
		})

		t.Run("stops services on a remote target", func(t *testing.T) {
			podmanContainer := testutil.StartContainer(t, testutil.PodmanContainer)
			scope, projectName := deploytestutil.PodmanDeploymentFixture(t)
			target := ssh.NewDestination(podmanContainer.SSHDestination)
			options := deploy.Options{Engine: deploy.EnginePodman, TargetHost: target}
			require.NoError(t, deploy.Deploy(t.Context(), t.Output(), scope, options))

			err := deploy.Stop(t.Context(), t.Output(), scope, target, deploy.EnginePodman)

			require.NoError(t, err)
			tunnel, err := podman.TunnelRemoteSocketPath(context.Background(), io.Discard, target)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, tunnel.Close()) })
			deploytestutil.AssertPodmanContainersInState(t, projectName, podman.NewSocket(tunnel.SocketURL()), "exited")
		})
	})
}

func TestPrepareRegistry(t *testing.T) {
	config := deploy.RegistryConfig{ContainerName: "test-registry", Port: "12345"}

	t.Run("creates a missing registry with the requested configuration", func(t *testing.T) {
		executor := &registryExecutorFake{}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, nil)

		require.NoError(t, err)
		assert.Equal(t, [][]string{
			{"inspect", "test-registry"},
			{
				"run", "--pull=missing", "-d", "--restart", "always",
				"-p", "127.0.0.1:12345:5000", "--name", "test-registry", "registry:2",
			},
		}, executor.runCalls)
		assert.Empty(t, executor.commandCalls)
	})

	t.Run("starts a stopped registry using its configured port", func(t *testing.T) {
		executor := &registryExecutorFake{
			exists: true,
			inspectOutput: `[{"State":{"Running":false},
				"HostConfig":{"PortBindings":{"5000/tcp":[{"HostPort":"12345"}]}},
				"NetworkSettings":{"Ports":{}}}]`,
		}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, nil)

		require.NoError(t, err)
		assert.Equal(t, [][]string{{"inspect", "test-registry"}, {"start", "test-registry"}}, executor.runCalls)
		assert.Equal(t, [][]string{{"inspect", "test-registry"}}, executor.commandCalls)
	})

	t.Run("reuses a running registry using its engine-assigned port", func(t *testing.T) {
		executor := &registryExecutorFake{
			exists: true,
			inspectOutput: `[{"State":{"Running":true},
				"HostConfig":{"PortBindings":{"5000/tcp":[{"HostPort":"0"}]}},
				"NetworkSettings":{"Ports":{"5000/tcp":[{"HostPort":"12345"}]}}}]`,
		}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, nil)

		require.NoError(t, err)
		assert.Equal(t, [][]string{{"inspect", "test-registry"}, {"start", "test-registry"}}, executor.runCalls)
	})

	t.Run("rejects a mismatched port without starting or creating a registry", func(t *testing.T) {
		executor := &registryExecutorFake{
			exists: true,
			inspectOutput: `[{"State":{"Running":true},
				"NetworkSettings":{"Ports":{"5000/tcp":[{"HostPort":"54321"}]}}}]`,
		}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, nil)

		require.EqualError(t, err,
			"registry port mismatch (running: 54321, requested: 12345)\n"+
				"you may need to remove the existing registry container test-registry")
		assert.Equal(t, [][]string{{"inspect", "test-registry"}}, executor.runCalls)
	})

	t.Run("reports an inspection command failure without starting the registry", func(t *testing.T) {
		executor := &registryExecutorFake{exists: true, inspectExitCode: 1}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, nil)

		require.ErrorContains(t, err, "failed to execute")
		var exitError *exec.ExitError
		assert.ErrorAs(t, err, &exitError)
		assert.Equal(t, [][]string{{"inspect", "test-registry"}}, executor.runCalls)
	})

	t.Run("rejects invalid inspection data without starting the registry", func(t *testing.T) {
		tests := []struct {
			name          string
			inspectOutput string
			wantError     string
		}{
			{"malformed JSON", "not JSON", "failed to inspect existing registry test-registry: decode registry inspect output"},
			{"no containers", "[]", "expected one inspected container, got 0"},
			{"multiple containers", "[{},{}]", "expected one inspected container, got 2"},
			{"missing binding", "[{}]", "container port 5000 is not published"},
			{
				"empty bindings",
				`[{"HostConfig":{"PortBindings":{"5000/tcp":[]}}}]`,
				"container port 5000 is not published",
			},
			{
				"empty host port",
				`[{"HostConfig":{"PortBindings":{"5000/tcp":[{"HostPort":""}]}}}]`,
				"container port 5000 is not published",
			},
			{
				"running registry without an assigned port",
				`[{"State":{"Running":true},
					"HostConfig":{"PortBindings":{"5000/tcp":[{"HostPort":"12345"}]}}}]`,
				"container port 5000 is not published",
			},
		}
		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				executor := &registryExecutorFake{exists: true, inspectOutput: test.inspectOutput}
				progress := term.NewProgress(io.Discard)

				err := deploy.PrepareRegistry(t.Context(), progress, config, executor, nil)

				require.ErrorContains(t, err, test.wantError)
				assert.Equal(t, [][]string{{"inspect", "test-registry"}}, executor.runCalls)
			})
		}
	})

	t.Run("propagates a registry start failure", func(t *testing.T) {
		startError := errors.New("cannot start registry")
		executor := &registryExecutorFake{
			exists:        true,
			inspectOutput: `[{"HostConfig":{"PortBindings":{"5000/tcp":[{"HostPort":"12345"}]}}}]`,
			runError:      startError,
		}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, nil)

		assert.ErrorIs(t, err, startError)
	})

	t.Run("adds a diagnostic for a known port conflict and preserves engine output", func(t *testing.T) {
		runError := errors.New("registry run failed")
		executor := &registryExecutorFake{runError: runError, runOutput: "Error: Address ALREADY in use\n"}
		var output bytes.Buffer
		progress := term.NewProgress(&output)
		portConflictMessages := []string{"already in use", "already allocated"}

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, portConflictMessages)

		require.ErrorIs(t, err, runError)
		assert.ErrorContains(t, err, "port is already in use, this could be an existing test-registry or another process")
		assert.Contains(t, output.String(), executor.runOutput)
	})

	t.Run("propagates an unrecognised creation failure without a port conflict diagnostic", func(t *testing.T) {
		runError := errors.New("registry run failed")
		executor := &registryExecutorFake{runError: runError, runOutput: "permission denied\n"}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, []string{"address already in use"})

		assert.Same(t, runError, err)
	})

	t.Run("does not diagnose a port conflict when the command succeeds", func(t *testing.T) {
		executor := &registryExecutorFake{runOutput: "address already in use\n"}
		progress := term.NewProgress(io.Discard)

		err := deploy.PrepareRegistry(t.Context(), progress, config, executor, []string{"address already in use"})

		assert.NoError(t, err)
	})
}

type registryExecutorFake struct {
	exists          bool
	inspectOutput   string
	inspectExitCode int
	runError        error
	runOutput       string
	runCalls        [][]string
	commandCalls    [][]string
}

func (fake *registryExecutorFake) Command(_ context.Context, args ...string) *exec.Cmd {
	fake.commandCalls = append(fake.commandCalls, args)
	return testutil.CmdWithOutput(fake.inspectOutput, fake.inspectExitCode)
}

func (fake *registryExecutorFake) RunCommand(_ context.Context, output io.Writer, args ...string) error {
	fake.runCalls = append(fake.runCalls, args)
	if args[0] == "inspect" {
		if !fake.exists {
			return errors.New("container does not exist")
		}
		return nil
	}
	if _, err := io.WriteString(output, fake.runOutput); err != nil {
		return err
	}
	return fake.runError
}

func TestRegistryImageName(t *testing.T) {
	images := []string{
		"app",
		"app:latest",
		"app:latest@sha256:aaa",
		"app:latest@sha256:bbb",
		"registry.local:5000/team/app:v1",
		"mirror.example.com/team/app:v1",
	}

	var names []string
	for _, image := range images {
		name := deploy.RegistryImageName("12345", image)

		assert.Regexp(t, "^localhost:12345/app:[a-f0-9]{64}$", name)
		assert.NotContains(t, names, name, image)
		names = append(names, name)
	}
}

func TestTransferImagesViaRegistry(t *testing.T) {
	t.Run("transfers every image by digest and restores its original name on the target", func(t *testing.T) {
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `
name: transfer
services:
  built:
    build: .
  duplicate:
    image: team/web:latest
  pulled:
    image: team/web:latest
`)
		scope := project.Scope{ComposeFiles: []string{composeFile}}
		webTag := deploy.RegistryImageName("12345", "team/web:latest")
		builtTag := deploy.RegistryImageName("12345", "transfer-built")
		var calls registryCalls
		source := &registryTransferFake{
			name:  "source",
			calls: &calls,
			digests: map[string]string{
				webTag:   "localhost:12345/web@sha256:abc",
				builtTag: "localhost:12345/transfer-built@sha256:def",
			},
		}
		target := &registryTransferFake{name: "target", calls: &calls}
		progress := term.NewProgress(io.Discard)

		err := deploy.TransferImagesViaRegistry(t.Context(), progress, scope, "12345", source, target)

		require.NoError(t, err)
		web := [][]string{
			{"source", "tag", "team/web:latest", webTag},
			{"source", "push", webTag},
			{"target", "pull", "localhost:12345/web@sha256:abc"},
			{"target", "tag", "localhost:12345/web@sha256:abc", "team/web:latest"},
		}
		built := [][]string{
			{"source", "tag", "transfer-built", builtTag},
			{"source", "push", builtTag},
			{"target", "pull", "localhost:12345/transfer-built@sha256:def"},
			{"target", "tag", "localhost:12345/transfer-built@sha256:def", "transfer-built"},
		}
		assert.ElementsMatch(t, slices.Concat(web, web, built), calls.entries)
	})

	t.Run("cancels in-flight transfers when a push fails", func(t *testing.T) {
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    image: app
  worker:
    image: worker
`)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		var calls registryCalls
		failure := errors.New("push failed")
		var pushes atomic.Int32
		source := &registryTransferFake{calls: &calls, push: func(ctx context.Context) error {
			if pushes.Add(1) == 2 {
				return failure
			}
			<-ctx.Done()
			return ctx.Err()
		}}
		target := &registryTransferFake{calls: &calls}
		scope := project.Scope{ComposeFiles: []string{composeFile}}

		err := deploy.TransferImagesViaRegistry(ctx, term.NewProgress(io.Discard), scope, "12345", source, target)

		require.ErrorIs(t, err, failure)
		require.NoError(t, ctx.Err())
	})

	t.Run("restores a pinned image using its original tag", func(t *testing.T) {
		const pin = "@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		const image = "busybox:1.37" + pin
		const digest = "localhost:12345/busybox" + pin
		tag := deploy.RegistryImageName("12345", image)
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    image: `+image)
		var calls registryCalls
		source := &registryTransferFake{
			name:    "source",
			calls:   &calls,
			digests: map[string]string{tag: digest},
		}
		target := &registryTransferFake{name: "target", calls: &calls}

		err := deploy.TransferImagesViaRegistry(t.Context(), term.NewProgress(io.Discard), project.Scope{ComposeFiles: []string{composeFile}}, "12345", source, target)

		require.NoError(t, err)
		assert.Equal(t, [][]string{
			{"target", preservesDigestOnTag},
			{"source", "tag", image, tag},
			{"source", "push", tag},
			{"target", "pull", digest},
			{"target", "tag", digest, "busybox:1.37"},
		}, calls.entries)
	})

	t.Run("rejects a changed digest before pulling on the target", func(t *testing.T) {
		const image = "busybox:1.37@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		tag := deploy.RegistryImageName("12345", image)
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    image: `+image)
		var calls registryCalls
		source := &registryTransferFake{
			name:    "source",
			calls:   &calls,
			digests: map[string]string{tag: "localhost:12345/busybox@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		}
		target := &registryTransferFake{name: "target", calls: &calls}

		err := deploy.TransferImagesViaRegistry(t.Context(), term.NewProgress(io.Discard), project.Scope{ComposeFiles: []string{composeFile}}, "12345", source, target)

		require.ErrorContains(t, err, "pin the linux/arm64 image manifest digest")
		require.Len(t, calls.entries, 3)
		assert.Equal(t, []string{"source", "push", tag}, calls.entries[2])
	})

	t.Run("propagates target capability errors before transferring", func(t *testing.T) {
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    image: busybox:1.37@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
`)
		var calls registryCalls
		source := &registryTransferFake{calls: &calls}
		target := &registryTransferFake{name: "target", calls: &calls, digestPreservationError: errors.New("legacy image store")}

		err := deploy.TransferImagesViaRegistry(t.Context(), term.NewProgress(io.Discard), project.Scope{ComposeFiles: []string{composeFile}}, "12345", source, target)

		require.ErrorIs(t, err, target.digestPreservationError)
		assert.Equal(t, [][]string{{"target", preservesDigestOnTag}}, calls.entries)
	})
}

const preservesDigestOnTag = "assert preserves digest on tag"

type registryCalls struct {
	mu      sync.Mutex
	entries [][]string
}

func (calls *registryCalls) record(entry []string) {
	calls.mu.Lock()
	defer calls.mu.Unlock()
	calls.entries = append(calls.entries, entry)
}

type registryTransferFake struct {
	name                    string
	calls                   *registryCalls
	push                    func(context.Context) error
	digests                 map[string]string
	digestPreservationError error
}

func (fake *registryTransferFake) TagImage(_ context.Context, _ io.Writer, image, tag string) error {
	fake.calls.record([]string{fake.name, "tag", image, tag})
	return nil
}

func (fake *registryTransferFake) PushImage(ctx context.Context, _ io.Writer, image string) (string, error) {
	fake.calls.record([]string{fake.name, "push", image})
	if fake.push != nil {
		return "", fake.push(ctx)
	}
	return fake.digests[image], nil
}

func (fake *registryTransferFake) PullImage(_ context.Context, _ io.Writer, digest string) error {
	fake.calls.record([]string{fake.name, "pull", digest})
	return nil
}

func (fake *registryTransferFake) AssertPreservesDigestOnTag(context.Context) error {
	fake.calls.record([]string{fake.name, preservesDigestOnTag})
	return fake.digestPreservationError
}
