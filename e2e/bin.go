package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	binName := "topo"
	if runtime.GOOS == "windows" {
		binName = "topo.exe"
	}
	bin := filepath.Join(tmp, binName)

	args := []string{"build", "-o", bin}
	if coverDir := os.Getenv("E2E_COVER_DIR"); coverDir != "" {
		// Tests run the CLI from different working directories.
		require.True(t, filepath.IsAbs(coverDir), "E2E_COVER_DIR must be an absolute path")
		require.NoError(t, os.MkdirAll(coverDir, 0o700)) // #nosec G703 -- The test runner selects the coverage directory.
		t.Setenv("GOCOVERDIR", coverDir)
		args = append(args, "-cover")
	}

	// #nosec G204 -- ignore as its a test helper
	cmd := exec.Command("go", append(args, "../cmd/topo")...)
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "build failed: %s", out)
	return bin
}
