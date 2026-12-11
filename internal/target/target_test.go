package target_test

import (
	"testing"

	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCollectTarget(t *testing.T) {
	const remoteprocCommand = "LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name"
	newRunner := func() *runner.Fake {
		return &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: `{"lscpu": [
					{"field": "Model name:", "data": "Cortex-A55"},
					{"field": "Core(s) per cluster:", "data": "2"},
					{"field": "Cluster(s):", "data": "1"},
					{"field": "Flags:", "data": "asimd aes"}
				]}`},
				"cat '/proc/meminfo'": {Output: "MemTotal: 8192 kB\n"},
			},
			Scripts: map[string]runner.FakeResult{
				remoteprocCommand: {Output: "/sys/class/remoteproc/remoteproc0/name:Cortex M4\n"},
			},
		}
	}

	t.Run("combines provider results into a typed target", func(t *testing.T) {
		r := newRunner()
		want := &target.Target{
			CPU:        []target.CPU{{Name: "Cortex-A55", Cores: 2, Features: []string{"asimd", "aes"}}},
			Memory:     target.Memory{Total: 8192},
			Remoteproc: []target.RemoteProcessor{{Name: "Cortex M4"}},
		}

		got, err := target.CollectTarget(t.Context(), r)

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	for _, test := range []struct {
		provider string
		command  string
		shell    bool
	}{
		{provider: "target.cpu", command: "lscpu --json"},
		{provider: "target.memory", command: "cat '/proc/meminfo'"},
		{provider: "target.remoteproc", command: remoteprocCommand, shell: true},
	} {
		t.Run("returns no target when "+test.provider+" fails", func(t *testing.T) {
			r := newRunner()
			responses := r.Commands
			if test.shell {
				responses = r.Scripts
			}
			responses[test.command] = runner.FakeResult{Err: assert.AnError}

			got, err := target.CollectTarget(t.Context(), r)

			assert.Nil(t, got)
			assert.ErrorIs(t, err, assert.AnError)
			assert.ErrorContains(t, err, "collecting "+test.provider)
		})
	}
}
