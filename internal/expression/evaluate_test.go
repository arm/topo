package expression_test

import (
	"testing"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvaluateBoolean(t *testing.T) {
	t.Run("supports a feature present on at least one collected CPU", func(t *testing.T) {
		values := map[string]any{
			"cpu": []fact.CPU{
				{Features: []string{"asimd"}},
				{Features: []string{"sve"}},
			},
		}

		got, err := expression.EvaluateBoolean(`target["cpu"].exists(cpu, "sve" in cpu["features"])`, values)

		require.NoError(t, err)
		assert.True(t, got)
	})
}

func TestEvaluate(t *testing.T) {
	for _, test := range []struct {
		expression string
		want       any
	}{
		{"target.cpu[0].name", "Cortex-A55"},
		{"target.memory.total", int64(4096)},
		{`"sve" in target.cpu[0].features`, true},
	} {
		t.Run(test.expression, func(t *testing.T) {
			values := map[string]any{
				"cpu":    []fact.CPU{{Name: "Cortex-A55", Features: []string{"sve"}}},
				"memory": fact.Memory{Total: 4096},
			}

			got, err := expression.Evaluate(test.expression, values)

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}
