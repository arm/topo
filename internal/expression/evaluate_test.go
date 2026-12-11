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
