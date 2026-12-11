package parameter_test

import (
	"context"
	"errors"
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/parameter"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFactsResolver(t *testing.T) {
	t.Run("resolves memory total as a scalar through the lazy evaluator", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{
			"cat '/proc/meminfo'": {Output: "MemTotal: 4096 kB\n"},
		}}
		resolver := parameter.NewFactsResolver(t.Context(), fact.NewLazyEvaluator(r))
		parameters := []parameter.Parameter{
			{Name: "MEMORY", Source: new("target.memory.total")},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"MEMORY": new("4096")}, got)
	})

	t.Run("resolves direct sources from the evaluator", func(t *testing.T) {
		facts := map[string]any{
			"target.cpu[0].cores": int64(4),
			"target.cpu[0].name":  "Cortex-A72",
		}
		evaluate := func(_ context.Context, key string) (any, error) {
			require.Contains(t, facts, key)
			return facts[key], nil
		}
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{
			{Name: "CORES", Source: new("target.cpu[0].cores")},
			{Name: "CPU", Source: new("target.cpu[0].name")},
			{Name: "MANUAL"},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CORES": new("4"), "CPU": new("Cortex-A72")}, got)
	})

	t.Run("reports a missing fact with the parameter name", func(t *testing.T) {
		missing := errors.New("fact not found")
		evaluate := func(context.Context, string) (any, error) { return nil, missing }
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{{Name: "CORES", Source: new("target.cpu[0].cores")}}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.ErrorContains(t, err, `failed to resolve CORES from "target.cpu[0].cores"`)
		assert.ErrorIs(t, err, missing)
		assert.Nil(t, got)
	})

	t.Run("leaves direct sources unset without a target", func(t *testing.T) {
		parameters := []parameter.Parameter{{Name: "CORES", Source: new("target.cpu[0].cores")}}
		resolver := parameter.NewFactsResolver(t.Context(), fact.NoTargetEvaluator)

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("CLI assignments and removals override fact sources", func(t *testing.T) {
		cliResolver, err := parameter.NewCLIResolver([]string{"OVERRIDE=manual"}, []string{"REMOVE"})
		require.NoError(t, err)
		evaluate := func(_ context.Context, key string) (any, error) {
			t.Fatalf("unexpected lookup of %q", key)
			return nil, nil
		}
		factsResolver := parameter.NewFactsResolver(t.Context(), evaluate)
		resolver := parameter.NewStrictResolverChain(cliResolver, factsResolver)
		parameters := []parameter.Parameter{
			{Name: "OVERRIDE", Source: new("target.cpu[0].cores")},
			{Name: "REMOVE", Source: new("target.cpu[0].cores")},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"OVERRIDE": new("manual"), "REMOVE": nil}, got)
	})
}
