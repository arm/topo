package parameter_test

import (
	"context"
	"errors"
	"testing"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/parameter"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFactsResolver(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		want   string
	}{
		{"evaluates wrapped CEL arithmetic", "{{ target.cpu[0].cores * 2 }}", "8"},
		{"substitutes multiple expressions in text", "cores={{target.cpu[0].cores}}, doubled={{ target.cpu[0].cores * 2 }}", "cores=4, doubled=8"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := schema.NewTarget([]schema.CPU{{Cores: 4}}, schema.Memory{}, nil)
			evaluate := fact.FormatScalar(func(_ context.Context, source string) (any, error) {
				return expression.Evaluate(source, target)
			})
			resolver := parameter.NewFactsResolver(t.Context(), evaluate)
			input := parameter.ProjectParameters{Parameters: []parameter.Parameter{{Name: "VALUE", Source: &test.source}}}

			got, err := resolver.Resolve(input)

			require.NoError(t, err)
			assert.Equal(t, parameter.Changes{"VALUE": new(test.want)}, got)
		})
	}

	for _, test := range []struct {
		name   string
		source string
		error  string
	}{
		{"rejects an unclosed placeholder", "{{ target.memory", "unclosed fact placeholder"},
		{"rejects invalid CEL", "{{ target. }}", "compile CEL expression"},
		{"rejects an empty placeholder", "{{ }}", "compile CEL expression"},
		{"rejects non scalar results", "{{ target.memory }}", "expected a scalar value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			evaluate := fact.FormatScalar(func(_ context.Context, source string) (any, error) {
				return expression.Evaluate(source, schema.NewTarget(nil, schema.Memory{}, nil))
			})
			resolver := parameter.NewFactsResolver(t.Context(), evaluate)
			input := parameter.ProjectParameters{Parameters: []parameter.Parameter{{Name: "VALUE", Source: &test.source}}}

			got, err := resolver.Resolve(input)

			require.ErrorContains(t, err, "failed to resolve VALUE")
			assert.ErrorContains(t, err, test.error)
			assert.Nil(t, got)
		})
	}

	t.Run("leaves wrapped sources unset without a target", func(t *testing.T) {
		resolver := parameter.NewFactsResolver(t.Context(), fact.FormatScalar(fact.NoTargetEvaluator))
		input := parameter.ProjectParameters{Parameters: []parameter.Parameter{{Name: "CORES", Source: new("{{ target.cpu[0].cores }}")}}}

		got, err := resolver.Resolve(input)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("reports a scalar validation error with the parameter name and source", func(t *testing.T) {
		scalarError := errors.New("expected a scalar value")
		evaluate := func(_ context.Context, key string) (string, error) {
			require.Equal(t, "target.memory", key)
			return "", scalarError
		}
		resolver := parameter.NewFactsResolver(t.Context(), evaluate)
		parameters := []parameter.Parameter{{Name: "MEMORY_OBJECT", Source: new("{{ target.memory }}")}}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.ErrorContains(t, err, `failed to resolve MEMORY_OBJECT from "{{ target.memory }}"`)
		assert.ErrorIs(t, err, scalarError)
		assert.Nil(t, got)
	})

	t.Run("resolves memory total as a scalar through the target evaluator", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json":        {Output: `{"lscpu":[{"field":"Model name:","data":"Cortex-A55"},{"field":"Core(s) per cluster:","data":"2"},{"field":"Cluster(s):","data":"1"}]}`},
				"cat '/proc/meminfo'": {Output: "MemTotal: 4096 kB\n"},
			},
			Scripts: map[string]runner.FakeResult{
				"LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name": {},
			},
		}
		resolver := parameter.NewFactsResolver(t.Context(), fact.FormatScalar(fact.NewTargetEvaluator(r)))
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

	for _, source := range []string{"target.cpu[0].cores", "target.cpu[0].cores * 2", "hello", "", "  literal text  "} {
		t.Run("preserves literal source without evaluating "+source, func(t *testing.T) {
			evaluate := func(context.Context, string) (string, error) {
				t.Fatal("literal sources must not evaluate or require a target")
				return "", nil
			}
			resolver := parameter.NewFactsResolver(t.Context(), evaluate)
			input := parameter.ProjectParameters{Parameters: []parameter.Parameter{{Name: "VALUE", Source: &source}}}

			got, err := resolver.Resolve(input)

			require.NoError(t, err)
			assert.Equal(t, parameter.Changes{"VALUE": new(source)}, got)
		})
	}

	t.Run("CLI assignments and removals override fact sources", func(t *testing.T) {
		cliResolver, err := parameter.NewCLIResolver([]string{"OVERRIDE=manual"}, []string{"REMOVE"})
		require.NoError(t, err)
		evaluate := func(_ context.Context, key string) (string, error) {
			t.Fatalf("unexpected lookup of %q", key)
			return "", nil
		}
		factsResolver := parameter.NewFactsResolver(t.Context(), evaluate)
		resolver := parameter.NewStrictResolverChain(cliResolver, factsResolver)
		parameters := []parameter.Parameter{
			{Name: "OVERRIDE", Source: new("{{ target.cpu[0].cores }}")},
			{Name: "REMOVE", Source: new("{{ target.cpu[0].cores }}")},
		}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"OVERRIDE": new("manual"), "REMOVE": nil}, got)
	})
}
