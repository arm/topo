package target_test

import (
	"testing"

	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLazyEvaluator(t *testing.T) {
	t.Run("returns and reuses a typed component by caching", func(t *testing.T) {
		const memoryProbe = "cat '/proc/meminfo'"
		const memoryKey = "memory"
		want := target.Memory{Total: 4096}
		r := &runner.Fake{Commands: map[string]runner.FakeResult{}}
		evaluate := target.NewLazyEvaluator(r)
		r.Commands[memoryProbe] = runner.FakeResult{Output: "MemTotal: 4096 kB\n"}

		first, firstErr := evaluate(t.Context(), memoryKey)
		delete(r.Commands, memoryProbe)
		second, secondErr := evaluate(t.Context(), memoryKey)

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Equal(t, want, first)
		assert.Equal(t, want, second)
	})

	t.Run("rejects an unknown component", func(t *testing.T) {
		r := &runner.Fake{}
		evaluate := target.NewLazyEvaluator(r)

		_, err := evaluate(t.Context(), "missing")

		assert.ErrorContains(t, err, `unknown target provider "missing"`)
	})
}
