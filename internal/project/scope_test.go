package project_test

import (
	"fmt"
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
}
