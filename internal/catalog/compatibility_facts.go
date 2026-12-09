package catalog

import "github.com/arm/topo/internal/fact"

func compatibilityFactValues(reports map[string]fact.Report) map[string]map[string]any {
	values := make(map[string]map[string]any, len(reports))
	for provider, report := range reports {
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
	return values
}
