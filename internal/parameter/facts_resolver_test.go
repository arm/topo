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
	t.Run("rejects a whole memory object from the target evaluator", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json":        {Output: `{"lscpu":[{"field":"Model name:","data":"Cortex-A55"},{"field":"Core(s) per cluster:","data":"2"},{"field":"Cluster(s):","data":"1"}]}`},
				"cat '/proc/meminfo'": {Output: "MemTotal: 4096 kB\n"},
			},
			Scripts: map[string]runner.FakeResult{
				"LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name": {},
			},
		}
		resolver := parameter.NewFactsResolver(t.Context(), fact.NewTargetEvaluator(r))
		parameters := []parameter.Parameter{{Name: "MEMORY_OBJECT", Source: new("target.memory")}}

		got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

		require.ErrorContains(t, err, `failed to resolve MEMORY_OBJECT from "target.memory": expected a scalar value`)
		assert.Nil(t, got)
	})

	for _, test := range []struct {
		name  string
		value any
		want  string
	}{
		{"empty string", "", ""},
		{"false", false, "false"},
		{"zero", int64(0), "0"},
		{"negative integer", int64(-4), "-4"},
		{"unsigned integer", uint64(4), "4"},
		{"decimal", 1.5, "1.5"},
	} {
		t.Run("formats scalar "+test.name, func(t *testing.T) {
			evaluate := func(context.Context, string) (any, error) { return test.value, nil }
			resolver := parameter.NewFactsResolver(t.Context(), evaluate)
			parameters := []parameter.Parameter{{Name: "VALUE", Source: new("target.value")}}

			got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

			require.NoError(t, err)
			assert.Equal(t, parameter.Changes{"VALUE": new(test.want)}, got)
		})
	}

	for _, test := range []struct {
		name  string
		value any
	}{
		{"list", []string{"asimd", "sve"}},
		{"struct", fact.Memory{Total: 4096}},
		{"null", nil},
	} {
		t.Run("rejects a "+test.name+" source value", func(t *testing.T) {
			evaluate := func(context.Context, string) (any, error) { return test.value, nil }
			resolver := parameter.NewFactsResolver(t.Context(), evaluate)
			parameters := []parameter.Parameter{{Name: "VALUE", Source: new("target.value")}}

			got, err := resolver.Resolve(parameter.ProjectParameters{Parameters: parameters})

			require.ErrorContains(t, err, `failed to resolve VALUE from "target.value": expected a scalar value`)
			assert.Nil(t, got)
		})
	}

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
		resolver := parameter.NewFactsResolver(t.Context(), fact.NewTargetEvaluator(r))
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
