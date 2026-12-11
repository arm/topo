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

	t.Run("evaluates CEL expressions against the collected target report", func(t *testing.T) {
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)
		for _, test := range []struct {
			key  string
			want string
		}{
			{"target.cpu[0].name", "Cortex-A55"},
			{"target.cpu[0].cores", "2"},
			{"target.cpu[0].features[1]", "sve"},
			{"target.remoteproc[0].name", "Cortex M4"},
			{"target.memory.total / target.cpu[0].cores", "2048"},
			{`target.cpu.exists(cpu, "sve" in cpu.features)`, "true"},
			{"(target.memory.total)", "4096"},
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
		want := "4096"
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		first, firstErr := evaluate(t.Context(), memoryKey)
		clear(r.Commands)
		clear(r.Scripts)
		second, secondErr := evaluate(t.Context(), "target.memory.total / target.cpu[0].cores")

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Equal(t, want, first)
		assert.Equal(t, "2048", second)
	})

	t.Run("rejects an unknown component", func(t *testing.T) {
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		_, err := evaluate(t.Context(), "target.missing")

		assert.ErrorContains(t, err, "missing")
	})

	t.Run("reuses a collection error without retrying on the next evaluation", func(t *testing.T) {
		r := newRunner()
		memory := r.Commands["cat '/proc/meminfo'"]
		r.Commands["cat '/proc/meminfo'"] = runner.FakeResult{Err: assert.AnError}
		evaluate := fact.NewTargetEvaluator(r)

		first, firstErr := evaluate(t.Context(), "target.memory.total")
		r.Commands["cat '/proc/meminfo'"] = memory
		second, secondErr := evaluate(t.Context(), "target.cpu[0].name")

		assert.Empty(t, first)
		assert.ErrorIs(t, firstErr, assert.AnError)
		assert.ErrorContains(t, firstErr, "collecting target.memory")
		assert.Empty(t, second)
		assert.ErrorIs(t, secondErr, firstErr)
	})

	t.Run("rejects evaluation with a cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		evaluate := fact.NewTargetEvaluator(newRunner())

		got, err := evaluate(ctx, "target.memory.total")

		assert.Empty(t, got)
		assert.ErrorIs(t, err, context.Canceled)
	})

	for _, test := range []struct {
		key       string
		wantError string
	}{
		{"target.remoteproc[0].missing", "undefined field 'missing'"},
		{"target.remoteproc[1].name", "index out of bounds: 1"},
		{"target.remoteproc[-1].name", "index out of bounds: -1"},
		{"target.remoteproc[invalid].name", "undeclared reference to 'invalid'"},
		{"target.remoteproc[0", "Syntax error: missing ']' at '<EOF>'"},
		{"remoteproc[0].name", "undeclared reference to 'remoteproc'"},
	} {
		t.Run("rejects invalid expression "+test.key, func(t *testing.T) {
			r := newRunner()
			evaluate := fact.NewTargetEvaluator(r)

			got, err := evaluate(t.Context(), test.key)

			assert.ErrorContains(t, err, test.wantError)
			assert.ErrorContains(t, err, `CEL expression "`+test.key+`"`)
			assert.Empty(t, got)
		})
	}
}
