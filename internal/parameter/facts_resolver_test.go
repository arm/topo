package parameter_test

import (
	"context"
	"errors"
	"testing"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/parameter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFactsResolver(t *testing.T) {
	t.Run("leaves wrapped sources unset without a target", func(t *testing.T) {
		resolver := parameter.NewFactsResolver(t.Context(), fact.FormatScalar(fact.NoTargetEvaluator))
		input := parameter.ProjectParameters{Parameters: []parameter.Parameter{{Name: "CORES", Source: new("{{ target.cpu[0].cores }}")}}}

		got, err := resolver.Resolve(input)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("wraps evaluator errors with the parameter name and source", func(t *testing.T) {
		evaluationError := errors.New("evaluation failed")
		evaluate := func(_ context.Context, key string) (string, error) {
			require.Equal(t, "target.memory", key)
			return "", evaluationError
		}
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{{Name: "MEMORY_OBJECT", Source: new("{{ target.memory }}")}}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.ErrorContains(t, err, `failed to resolve MEMORY_OBJECT from "{{ target.memory }}"`)
		assert.ErrorIs(t, err, evaluationError)
		assert.Nil(t, got)
	})

	t.Run("resolves a source through the expression and scalar evaluators", func(t *testing.T) {
		target := schema.NewTarget(nil, schema.Memory{TotalKiB: 4096}, nil, nil)
		evaluate := fact.FormatScalar(func(_ context.Context, source string) (any, error) {
			return expression.Evaluate(source, target)
		})
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{
			{Name: "MEMORY", Source: new("{{ target.memory.total_kib }}")},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"MEMORY": new("4096")}, got)
	})

	t.Run("resolves wrapped sources from the evaluator", func(t *testing.T) {
		facts := map[string]string{
			"target.cpu[0].cores": "4",
			"target.cpu[0].name":  "Cortex-A72",
		}
		evaluate := func(_ context.Context, key string) (string, error) {
			require.Contains(t, facts, key)
			return facts[key], nil
		}
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{
			{Name: "CORES", Source: new("{{ target.cpu[0].cores }}")},
			{Name: "CPU", Source: new("{{ target.cpu[0].name }}")},
			{Name: "MANUAL"},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CORES": new("4"), "CPU": new("Cortex-A72")}, got)
	})
}
