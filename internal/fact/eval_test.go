package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLazyEvaluator(t *testing.T) {
	t.Run("returns and reuses a typed fact by caching", func(t *testing.T) {
		const memoryProbe = "cat '/proc/meminfo'"
		const memoryKey = "target.memory.total"
		want := fact.Value{Type: "integer", Integer: 4096}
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

	t.Run("reports a missing fact", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{
			"cat '/proc/meminfo'": {Output: "MemTotal: 4096 kB\n"},
		}}
		evaluate := fact.NewLazyEvaluator(r)

		_, err := evaluate(t.Context(), "target.memory.missing")

		assert.ErrorContains(t, err, `target fact "target.memory.missing" not found`)
	})
}
