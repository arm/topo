package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/stretchr/testify/assert"
)

func TestReportsToValuesExtractsTypedValuesWithoutMetadata(t *testing.T) {
	reports := map[string]fact.Report{
		"target.cpu": {
			"cpu0.features.sve": {Value: fact.Value{Type: "boolean", Boolean: true}, Label: "SVE", Description: "Scalable Vector Extension"},
			"cpu0.cores":        {Value: fact.Value{Type: "integer", Integer: 4}},
			"cpu0.name":         {Value: fact.Value{Type: "string", Text: "Neoverse V2"}},
		},
	}
	want := map[string]map[string]any{
		"target.cpu": {
			"cpu0.features.sve": true,
			"cpu0.cores":        int64(4),
			"cpu0.name":         "Neoverse V2",
		},
	}

	got := fact.ReportsToValues(reports)

	assert.Equal(t, want, got)
}
