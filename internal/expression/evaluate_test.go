package expression_test

import (
	"testing"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvaluateBoolean(t *testing.T) {
	t.Run("resolves only the referenced target component", func(t *testing.T) {
		environment, err := expression.Environment()
		require.NoError(t, err)
		var requested []string
		activation := target.NewCELActivation(func(name string) (any, error) {
			requested = append(requested, name)
			return []target.CPU{
				{Features: []string{"asimd"}},
				{Features: []string{"sve"}},
			}, nil
		}, environment.CELTypeAdapter())

		got, err := expression.EvaluateBoolean(`target["cpu"].exists(cpu, "sve" in cpu["features"])`, activation)

		assert.Equal(t, []string{"cpu"}, requested)
		require.NoError(t, err)
		assert.True(t, got)
	})
}
