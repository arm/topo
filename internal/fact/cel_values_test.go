package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/stretchr/testify/assert"
)

func TestCELValues(t *testing.T) {
	t.Run("preserves the public target fields and value types", func(t *testing.T) {
		report := &fact.TargetReport{
			CPU:        []fact.CPU{{Name: "Cortex-A55", Cores: 4, Features: []string{"asimd", "sve"}}},
			Memory:     fact.Memory{Total: 4096},
			Remoteproc: []fact.RemoteProcessor{{Name: "m4-control"}},
		}
		want := map[string]any{
			"cpu": []map[string]any{{
				"name":     "Cortex-A55",
				"cores":    int64(4),
				"features": []string{"asimd", "sve"},
			}},
			"memory":     map[string]any{"total": int64(4096)},
			"remoteproc": []map[string]any{{"name": "m4-control"}},
		}

		got := fact.CELValues(report)

		assert.Equal(t, want, got)
	})
}
