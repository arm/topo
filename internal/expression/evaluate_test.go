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
		values := fact.CELValues(&fact.TargetReport{
			CPU: []fact.CPU{
				{Features: []string{"asimd"}},
				{Features: []string{"sve"}},
			},
		})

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
		{`target["cpu"][0]["name"]`, "Cortex-A55"},
		{"target.cpu[1].name", "Neoverse V2"},
		{`target["cpu"][1]["name"]`, "Neoverse V2"},
		{"target.cpu[0].cores", int64(4)},
		{`target["cpu"][0]["cores"]`, int64(4)},
		{"target.cpu[0].features[0]", "sve"},
		{`target["cpu"][0]["features"][0]`, "sve"},
		{"target.cpu[1].features[1]", "sve2"},
		{`target["cpu"][1]["features"][1]`, "sve2"},
		{"target.memory.total", int64(4096)},
		{`target["memory"]["total"]`, int64(4096)},
		{"target.remoteproc[0].name", "m4-control"},
		{`target["remoteproc"][0]["name"]`, "m4-control"},
		{"target.remoteproc[1].name", "dsp-audio"},
		{`target["remoteproc"][1]["name"]`, "dsp-audio"},
		{`"sve" in target.cpu[0].features`, true},
	} {
		t.Run(test.expression, func(t *testing.T) {
			values := fact.CELValues(&fact.TargetReport{
				CPU: []fact.CPU{
					{Name: "Cortex-A55", Cores: 4, Features: []string{"sve"}},
					{Name: "Neoverse V2", Cores: 8, Features: []string{"asimd", "sve2"}},
				},
				Memory: fact.Memory{Total: 4096},
				Remoteproc: []fact.RemoteProcessor{
					{Name: "m4-control"},
					{Name: "dsp-audio"},
				},
			})

			got, err := expression.Evaluate(test.expression, values)

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}
