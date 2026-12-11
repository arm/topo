package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLazyEvaluator(t *testing.T) {
	t.Run("returns scalar values for nested provider fields", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{"lscpu --json": {Output: `{"lscpu":[
				{"field":"Model name:","data":"Cortex-A55"},
				{"field":"Core(s) per cluster:","data":"2"},
				{"field":"Cluster(s):","data":"1"},
				{"field":"Flags:","data":"asimd sve"}]}`}},
			Scripts: map[string]runner.FakeResult{
				"LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name": {Output: "/sys/class/remoteproc/remoteproc7/name:Cortex M4\n"},
			},
		}
		evaluate := fact.NewLazyEvaluator(r)
		for _, test := range []struct {
			key  string
			want any
		}{
			{"target.cpu[0].name", "Cortex-A55"},
			{"target.cpu[0].cores", int64(2)},
			{"target.cpu[0].features[1]", "sve"},
			{"target.remoteproc[0].name", "Cortex M4"},
		} {
			t.Run(test.key, func(t *testing.T) {
				got, err := evaluate(t.Context(), test.key)

				require.NoError(t, err)
				assert.Equal(t, test.want, got)
			})
		}
	})

	t.Run("returns memory total and reuses the cached provider", func(t *testing.T) {
		const memoryProbe = "cat '/proc/meminfo'"
		const memoryKey = "target.memory.total"
		want := int64(4096)
		r := &runner.Fake{Commands: map[string]runner.FakeResult{}}
		evaluate := fact.NewLazyEvaluator(r)
		r.Commands[memoryProbe] = runner.FakeResult{Output: "MemTotal: 4096 kB\n"}

		first, firstErr := evaluate(t.Context(), memoryKey)
		delete(r.Commands, memoryProbe)
		second, secondErr := evaluate(t.Context(), memoryKey)

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Equal(t, want, first)
		assert.Equal(t, want, second)
	})

	t.Run("rejects an unknown memory field", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{"cat '/proc/meminfo'": {Output: "MemTotal: 4096 kB\n"}}}
		evaluate := fact.NewLazyEvaluator(r)

		_, err := evaluate(t.Context(), "target.memory.missing")

		assert.ErrorContains(t, err, "missing")
	})

	t.Run("rejects an unknown component", func(t *testing.T) {
		r := &runner.Fake{}
		evaluate := fact.NewLazyEvaluator(r)

		_, err := evaluate(t.Context(), "target.missing")

		assert.ErrorContains(t, err, `unknown target provider "missing"`)
	})

	for _, key := range []string{
		"target.remoteproc[0].missing",
		"target.remoteproc[1].name",
		"target.remoteproc[-1].name",
		"target.remoteproc[invalid].name",
		"target.remoteproc[0",
		"remoteproc[0].name",
	} {
		t.Run("rejects invalid path "+key, func(t *testing.T) {
			r := &runner.Fake{Scripts: map[string]runner.FakeResult{
				"LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name": {Output: "/sys/class/remoteproc/remoteproc7/name:Cortex M4\n"},
			}}
			evaluate := fact.NewLazyEvaluator(r)

			got, err := evaluate(t.Context(), key)

			assert.Error(t, err)
			assert.Nil(t, got)
		})
	}
}
