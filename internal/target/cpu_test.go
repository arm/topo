package target_test

import (
	"testing"

	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCPUProvider(t *testing.T) {
	t.Run("reports each model name, core count and individual features", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: `{"lscpu": [
					{"field": "Model name:", "data": "A"},
					{"field": "Core(s) per cluster:", "data": "2"},
					{"field": "Cluster(s):", "data": "1"},
					{"field": "Flags:", "data": "asimd sve sve2 aes"},
					{"field": "Model name:", "data": "B"},
					{"field": "Cluster(s):", "data": "1"},
					{"field": "Flags:", "data": "asimd"}
				]}`},
			},
		}

		want := []target.CPU{
			{Name: "A", Cores: 2, Features: []string{"asimd", "sve", "sve2", "aes"}},
			{Name: "B", Cores: 1, Features: []string{"asimd"}},
		}

		got, err := (target.CPUProvider{}).Facts(t.Context(), r)

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("returns no processors without detected models", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{"lscpu --json": {Output: `{"lscpu":[]}`}}}

		got, err := (target.CPUProvider{}).Facts(t.Context(), r)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("propagates probe failure", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{"lscpu --json": {Err: assert.AnError}}}

		_, err := (target.CPUProvider{}).Facts(t.Context(), r)

		assert.ErrorIs(t, err, assert.AnError)
	})
}
