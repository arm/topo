package runner_test

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/arm/topo/internal/command"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocal(t *testing.T) {
	t.Run("Run", func(t *testing.T) {
		t.Run("cancelled context returns timeout error", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			r := runner.NewLocal()

			_, _, err := r.Run(ctx, "sleep", "10")

			require.ErrorIs(t, err, runner.ErrTimeout)
		})

		t.Run("expired deadline returns timeout error", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
			defer cancel()
			time.Sleep(5 * time.Millisecond)
			r := runner.NewLocal()

			_, _, err := r.Run(ctx, "sleep", "10")

			require.ErrorIs(t, err, runner.ErrTimeout)
		})

		t.Run("executes binary directly without shell interpretation", func(t *testing.T) {
			r := runner.NewLocal()
			got, _, err := r.Run(context.Background(), "echo", "hello", "&&", "echo", "world")

			assert.NoError(t, err)
			assert.Equal(t, "hello && echo world\n", got)
		})

		t.Run("returns structured error for command failure", func(t *testing.T) {
			r := runner.NewLocal()

			stdout, stderr, err := r.Run(context.Background(), "sh", "-c", "echo stdout-output; echo stderr-output >&2; exit 1")

			var commandErr *command.Error
			require.ErrorAs(t, err, &commandErr)
			assert.Equal(t, "stdout-output\n", stdout)
			assert.Equal(t, "stderr-output\n", stderr)
			assert.Equal(t, "sh -c 'echo stdout-output; echo stderr-output >&2; exit 1'", commandErr.Command)
			assert.Equal(t, "stderr-output\n", commandErr.Stderr)

			var exitErr *exec.ExitError
			assert.ErrorAs(t, err, &exitErr)
		})
	})

	t.Run("RunShell", func(t *testing.T) {
		t.Run("returns stdout and stderr separately", func(t *testing.T) {
			r := runner.NewLocal()

			stdout, stderr, err := r.RunShell(context.Background(), "echo stdout-output; echo stderr-output >&2")

			assert.NoError(t, err)
			assert.Equal(t, "stdout-output\n", stdout)
			assert.Equal(t, "stderr-output\n", stderr)
		})

		t.Run("returns an error when sh is unavailable", func(t *testing.T) {
			t.Setenv("PATH", t.TempDir())
			r := runner.NewLocal()

			stdout, stderr, err := r.RunShell(t.Context(), "exit 0")

			require.ErrorIs(t, err, exec.ErrNotFound)
			assert.Empty(t, stdout)
			assert.Empty(t, stderr)
		})
	})

	t.Run("RunWithStdin", func(t *testing.T) {
		r := runner.NewLocal()

		stdout, stderr, err := r.RunWithStdin(
			context.Background(),
			[]byte("input\n"),
			"sh", "-c", "read input; echo stdout-$input; echo stderr-$input >&2",
		)

		assert.NoError(t, err)
		assert.Equal(t, "stdout-input\n", stdout)
		assert.Equal(t, "stderr-input\n", stderr)
	})

	t.Run("BinaryExists", func(t *testing.T) {
		t.Run("returns nil for a binary that exists", func(t *testing.T) {
			r := runner.NewLocal()

			err := r.BinaryExists(context.Background(), "ls")

			assert.NoError(t, err)
		})

		t.Run("returns error mentioning binary name when not found", func(t *testing.T) {
			r := runner.NewLocal()

			err := r.BinaryExists(context.Background(), "definitely-not-a-real-binary")

			assert.EqualError(t, err, `"definitely-not-a-real-binary" not found in $PATH`)
		})
	})
}
