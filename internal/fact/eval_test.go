package fact_test

import (
	"context"
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTargetEvaluator(t *testing.T) {
	newRunner := func() *runner.Fake {
		return &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"cat '/proc/meminfo'": {Output: "MemTotal: 4096 kB\n"},
				"lscpu --json": {Output: `{"lscpu":[
				{"field":"Model name:","data":"Cortex-A55"},
				{"field":"Core(s) per cluster:","data":"2"},
				{"field":"Cluster(s):","data":"1"},
				{"field":"Flags:","data":"asimd sve"}]}`},
			},
			Scripts: map[string]runner.FakeResult{
				"LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name": {Output: "/sys/class/remoteproc/remoteproc7/name:Cortex M4\n"},
			},
		}
	}

	t.Run("evaluates CEL expressions against the collected target", func(t *testing.T) {
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)
		for _, test := range []struct {
			key  string
			want any
		}{
			{"target.cpu[0].name", "Cortex-A55"},
			{"target.cpu[0].cores", int64(2)},
			{"target.cpu[0].features[1]", "sve"},
			{"target.remoteproc[0].name", "Cortex M4"},
			{"target.memory.total / target.cpu[0].cores", int64(2048)},
			{`target.cpu.exists(cpu, "sve" in cpu.features)`, true},
			{"(target.memory.total)", int64(4096)},
		} {
			t.Run(test.key, func(t *testing.T) {
				got, err := evaluate(t.Context(), test.key)

				require.NoError(t, err)
				assert.Equal(t, test.want, got)
			})
		}
	})

	t.Run("reuses the collected target for later expressions", func(t *testing.T) {
		const memoryKey = "target.memory.total"
		want := int64(4096)
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		first, firstErr := evaluate(t.Context(), memoryKey)
		clear(r.Commands)
		clear(r.Scripts)
		second, secondErr := evaluate(t.Context(), "target.memory.total / target.cpu[0].cores")

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Equal(t, want, first)
		assert.Equal(t, int64(2048), second)
	})

	t.Run("rejects an unknown memory field", func(t *testing.T) {
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		_, err := evaluate(t.Context(), "target.memory.missing")

		assert.ErrorContains(t, err, "missing")
	})

	t.Run("rejects an unknown component", func(t *testing.T) {
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		_, err := evaluate(t.Context(), "target.missing")

		assert.ErrorContains(t, err, "missing")
	})

	t.Run("returns collection errors and retries on the next evaluation", func(t *testing.T) {
		r := newRunner()
		memory := r.Commands["cat '/proc/meminfo'"]
		r.Commands["cat '/proc/meminfo'"] = runner.FakeResult{Err: assert.AnError}
		evaluate := fact.NewTargetEvaluator(r)

		got, err := evaluate(t.Context(), "target.memory.total")

		assert.Nil(t, got)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "collecting target.memory")

		r.Commands["cat '/proc/meminfo'"] = memory

		got, err = evaluate(t.Context(), "target.memory.total")

		require.NoError(t, err)
		assert.Equal(t, int64(4096), got)
	})

	t.Run("rejects evaluation with a cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		evaluate := fact.NewTargetEvaluator(newRunner())

		got, err := evaluate(ctx, "target.memory.total")

		assert.Nil(t, got)
		assert.ErrorIs(t, err, context.Canceled)
	})

	for _, key := range []string{
		"target.remoteproc[0].missing",
		"target.remoteproc[1].name",
		"target.remoteproc[-1].name",
		"target.remoteproc[invalid].name",
		"target.remoteproc[0",
		"remoteproc[0].name",
	} {
		t.Run("rejects invalid expression "+key, func(t *testing.T) {
			r := newRunner()
			evaluate := fact.NewTargetEvaluator(r)

			got, err := evaluate(t.Context(), key)

			assert.Error(t, err)
			assert.Nil(t, got)
		})
	}
}
