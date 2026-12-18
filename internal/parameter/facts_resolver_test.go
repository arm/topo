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
	t.Run("resolves a literal suggestion without a target", func(t *testing.T) {
		resolver := parameter.NewFactsResolver(t.Context(), fact.FormatScalar(fact.NoTargetEvaluator))
		input := parameter.ProjectParameters{Parameters: []parameter.Parameter{{Name: "MODE", Suggested: new("fast")}}}

		got, err := resolver.Resolve(input)

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"MODE": new("fast")}, got)
	})

	t.Run("leaves suggested expressions unset without a target", func(t *testing.T) {
		resolver := parameter.NewFactsResolver(t.Context(), fact.FormatScalar(fact.NoTargetEvaluator))
		input := parameter.ProjectParameters{Parameters: []parameter.Parameter{{Name: "CORES", Suggested: new("{{ target.cpu[0].cores }}")}}}

		got, err := resolver.Resolve(input)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("wraps evaluator errors with the parameter name and suggested", func(t *testing.T) {
		evaluationError := errors.New("evaluation failed")
		evaluate := func(_ context.Context, key string) (string, error) {
			require.Equal(t, "target.memory", key)
			return "", evaluationError
		}
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{{Name: "MEMORY_OBJECT", Suggested: new("{{ target.memory }}")}}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.ErrorContains(t, err, `failed to resolve MEMORY_OBJECT from "{{ target.memory }}"`)
		assert.ErrorIs(t, err, evaluationError)
		assert.Nil(t, got)
	})

	t.Run("resolves a suggested through the expression and scalar evaluators", func(t *testing.T) {
		target := schema.NewTarget(nil, schema.Memory{TotalKiB: 4096}, nil, nil)
		evaluate := fact.FormatScalar(func(_ context.Context, suggested string) (any, error) {
			return expression.Evaluate(suggested, target)
		})
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{
			{Name: "MEMORY", Suggested: new("{{ target.memory.total_kib }}")},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"MEMORY": new("4096")}, got)
	})

	t.Run("resolves suggested expressions from the evaluator", func(t *testing.T) {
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
			{Name: "CORES", Suggested: new("{{ target.cpu[0].cores }}")},
			{Name: "CPU", Suggested: new("{{ target.cpu[0].name }}")},
			{Name: "MANUAL"},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CORES": new("4"), "CPU": new("Cortex-A72")}, got)
	})
}
