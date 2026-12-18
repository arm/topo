package parameter_test

import (
	"context"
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

	for _, test := range []struct{ name, suggested string }{
		{"returns no changes when a suggestion evaluates to a non-scalar value", "{{ target.memory }}"},
		{"returns no changes when a suggestion fails to evaluate", "{{ target. }}"},
	} {
		t.Run(test.name, func(t *testing.T) {
			evaluate := fact.NewReportEvaluator(&fact.TargetReport{})
			resolver := parameter.NewFactsResolver(t.Context(), fact.FormatScalar(evaluate))
			parameters := []parameter.Parameter{{Name: "MEMORY", Suggested: &test.suggested}}

			got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

			require.NoError(t, err)
			assert.Empty(t, got)
		})
	}

	t.Run("resolves a suggestion through the expression and scalar evaluators", func(t *testing.T) {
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
