package project_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/arm/topo/internal/env"
	"github.com/arm/topo/internal/project"
	"github.com/arm/topo/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestScope(t *testing.T) {
	t.Run("sets target env vars", func(t *testing.T) {
		target := "ssh://user@hostname:8080"
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), "services: {}\n")

		scope, err := project.BuildScope([]string{path}, target, nil)

		require.NoError(t, err)
		require.ElementsMatch(t, scope.Env, []string{
			fmt.Sprintf("%s=%s", env.TargetHostnameVariable, "hostname"),
			fmt.Sprintf("%s=%s", env.TargetVariable, target),
		})
	})

	t.Run("accepts arbitrary env files", func(t *testing.T) {
		envFiles := []string{"custom.env"}
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), "services: {}\n")

		scope, err := project.BuildScope([]string{path}, "ssh://user@hostname:8080", envFiles)

		require.NoError(t, err)
		require.ElementsMatch(t, scope.EnvFiles, envFiles)
	})

	t.Run("reports missing files", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.yaml")

		got, err := project.Read(project.Scope{ComposeFiles: []string{path}})

		require.ErrorIs(t, err, os.ErrNotExist)
		require.Nil(t, got)
	})

	t.Run("collects environment files in Compose file order", func(t *testing.T) {
		baseDir, overrideDir := t.TempDir(), t.TempDir()
		base := testutil.RequireWriteComposeFile(t, baseDir, "services:\n  app:\n    image: alpine\n")
		override := testutil.RequireWriteComposeFile(t, overrideDir, "services:\n  app:\n    command: [echo, override]\n")
		baseEnv := filepath.Join(baseDir, ".env")
		overrideEnv := filepath.Join(overrideDir, ".env.topo")
		testutil.RequireWriteFile(t, baseEnv, "GREETING=hello\n")
		testutil.RequireWriteFile(t, overrideEnv, "GREETING=override\n")
		scope := project.Scope{ComposeFiles: []string{base, override}}

		got, err := scope.CollectEnvironmentFiles()

		require.NoError(t, err)
		require.Equal(t, []string{baseEnv, overrideEnv}, got)
	})

	t.Run("reports invalid YAML", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), "x-topo: [")

		got, err := project.Read(project.Scope{ComposeFiles: []string{path}})

		require.Error(t, err)
		require.Nil(t, got)
	})

	t.Run("excludes environment defaults from nested includes", func(t *testing.T) {
		baseDir, overrideDir := t.TempDir(), t.TempDir()
		base := testutil.RequireWriteComposeFile(t, baseDir, "services:\n  app:\n    image: alpine\n")
		override := testutil.RequireWriteComposeFile(t, overrideDir, "include: [./child/compose.yaml]\n")
		childDir := filepath.Join(baseDir, "child")
		require.NoError(t, os.Mkdir(childDir, 0o755))
		testutil.RequireWriteComposeFile(t, childDir, "services:\n  worker:\n    image: alpine\n")
		childEnv := filepath.Join(childDir, ".env")
		testutil.RequireWriteFile(t, childEnv, "GREETING=hello\n")
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), fmt.Sprintf("include:\n  - path: [%q, %q]\n", base, override))
		scope, err := project.BuildScope([]string{path}, "", nil)
		require.NoError(t, err)

		got, err := scope.CollectEnvironmentFiles()

		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("excludes environment defaults from shared includes", func(t *testing.T) {
		root := t.TempDir()
		sharedDir := filepath.Join(root, "shared")
		require.NoError(t, os.Mkdir(sharedDir, 0o755))
		testutil.RequireWriteComposeFile(t, sharedDir, "services: {}\n")
		sharedEnv := filepath.Join(sharedDir, ".env")
		testutil.RequireWriteFile(t, sharedEnv, "GREETING=hello\n")
		testutil.RequireWriteFile(t, filepath.Join(root, "first.yaml"), "include: [./shared/compose.yaml]\n")
		testutil.RequireWriteFile(t, filepath.Join(root, "second.yaml"), "include: [./shared/compose.yaml]\n")
		path := testutil.RequireWriteComposeFile(t, root, "include: [./first.yaml, ./second.yaml]\n")
		scope, err := project.BuildScope([]string{path}, "", nil)
		require.NoError(t, err)

		got, err := scope.CollectEnvironmentFiles()

		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("rejects an include cycle between two files", func(t *testing.T) {
		root := t.TempDir()
		path := testutil.RequireWriteComposeFile(t, root, "include: [./child.yaml]\n")
		testutil.RequireWriteFile(t, filepath.Join(root, "child.yaml"), "include: [./compose.yaml]\n")

		got, err := project.Read(project.Scope{ComposeFiles: []string{path}})

		require.ErrorContains(t, err, "include cycle")
		require.Nil(t, got)
	})
}
