package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCollectTargetReport(t *testing.T) {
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
		want := &fact.TargetReport{
			CPU:        []fact.CPU{{Name: "Cortex-A55", Cores: 2, Features: []string{"asimd", "aes"}}},
			Memory:     fact.Memory{Total: 8192},
			Remoteproc: []fact.RemoteProcessor{{Name: "Cortex M4"}},
		}

		got, err := fact.CollectTargetReport(t.Context(), r)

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

			got, err := fact.CollectTargetReport(t.Context(), r)

			assert.Nil(t, got)
			assert.ErrorIs(t, err, assert.AnError)
			assert.ErrorContains(t, err, "collecting "+test.provider)
		})
	}
}

func TestTargetReport(t *testing.T) {
	t.Run("AsCEL", func(t *testing.T) {
		t.Run("preserves the public target fields and value types", func(t *testing.T) {
			report := &fact.TargetReport{
				CPU:        []fact.CPU{{Name: "Cortex-A55", Cores: 4, Features: []string{"asimd", "sve"}}},
				Memory:     fact.Memory{Total: 4096},
				Remoteproc: []fact.RemoteProcessor{{Name: "m4-control"}},
			}
			want := &expression.CELTarget{
				CPU: []expression.CELCPU{{
					Name:     "Cortex-A55",
					Cores:    4,
					Features: []string{"asimd", "sve"},
				}},
				Memory:     expression.CELMemory{Total: 4096},
				Remoteproc: []expression.CELRemoteProcessor{{Name: "m4-control"}},
			}

			got := report.AsCEL()

			assert.Equal(t, want, got)
		})
	})
}
