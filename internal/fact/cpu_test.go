package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCPUProvider(t *testing.T) {
	t.Run("reports each model name, core count and individual features", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: `{"lscpu": [
					{"field": "Architecture:", "data": "aarch64"},
					{"field": "Model name:", "data": "A"},
					{"field": "Core(s) per cluster:", "data": "2"},
					{"field": "Cluster(s):", "data": "1"},
					{"field": "Flags:", "data": "asimd sve sve2 aes"},
					{"field": "Model name:", "data": "B"},
					{"field": "Cluster(s):", "data": "1"},
					{"field": "Flags:", "data": "asimd"}
				]}`},
			},
		}

		report, err := (fact.CPUProvider{}).Facts(t.Context(), r)

		require.NoError(t, err)
		require.NoError(t, report.Validate())
		present := fact.Value{Type: "boolean", Boolean: true}
		want := fact.Report{
			"cpu0.architecture": {
				Value:       fact.Value{Type: "string", Text: "aarch64"},
				Label:       "CPU architecture",
				Description: "Architecture reported by the target",
			},
			"cpu1.architecture": {
				Value:       fact.Value{Type: "string", Text: "aarch64"},
				Label:       "CPU architecture",
				Description: "Architecture reported by the target",
			},
			"cpu0.name": {
				Value:       fact.Value{Type: "string", Text: "A"},
				Label:       "CPU model name",
				Description: "Model name reported by the target",
			},
			"cpu0.cores": {
				Value:       fact.Value{Type: "integer", Integer: 2},
				Label:       "Core count",
				Description: "Number of cores of this model",
			},
			"cpu0.features.asimd": {Value: present, Label: "asimd"},
			"cpu0.features.sve":   {Value: present, Label: "sve"},
			"cpu0.features.sve2":  {Value: present, Label: "sve2"},
			"cpu0.features.aes":   {Value: present, Label: "aes"},
			"cpu1.name": {
				Value:       fact.Value{Type: "string", Text: "B"},
				Label:       "CPU model name",
				Description: "Model name reported by the target",
			},
			"cpu1.cores": {
				Value:       fact.Value{Type: "integer", Integer: 1},
				Label:       "Core count",
				Description: "Number of cores of this model",
			},
			"cpu1.features.asimd": {Value: present, Label: "asimd"},
		}
		assert.Equal(t, want, report)
	})

	t.Run("returns an empty report without detected models", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{"lscpu --json": {Output: `{"lscpu":[]}`}}}

		report, err := (fact.CPUProvider{}).Facts(t.Context(), r)

		require.NoError(t, err)
		assert.Empty(t, report)
	})

	t.Run("propagates probe failure", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{"lscpu --json": {Err: assert.AnError}}}

		_, err := (fact.CPUProvider{}).Facts(t.Context(), r)

		assert.ErrorIs(t, err, assert.AnError)
	})
}
