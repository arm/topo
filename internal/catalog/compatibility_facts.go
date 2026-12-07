package catalog

import (
	"fmt"

	"github.com/arm/topo/internal/fact"
)

func compatibilityFactValues(reports map[string]fact.Report) (map[string]map[string]any, error) {
	values := make(map[string]map[string]any, len(reports))
	for provider, report := range reports {
		if err := report.Validate(); err != nil {
			return nil, fmt.Errorf("invalid %s facts: %w", provider, err)
		}
		providerValues := make(map[string]any, len(report))
		for name, entry := range report {
			switch entry.Value.Type {
			case "boolean":
				providerValues[name] = entry.Value.Boolean
			case "integer":
				providerValues[name] = entry.Value.Integer
			case "string":
				providerValues[name] = entry.Value.Text
			}
		}
		values[provider] = providerValues
	}
	return values, nil
}
