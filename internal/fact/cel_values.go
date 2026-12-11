package fact

func CELValues(report *TargetReport) map[string]any {
	processors := make([]map[string]any, len(report.CPU))
	for i, processor := range report.CPU {
		processors[i] = map[string]any{
			"name":     processor.Name,
			"cores":    processor.Cores,
			"features": processor.Features,
		}
	}
	remoteProcessors := make([]map[string]any, len(report.Remoteproc))
	for i, processor := range report.Remoteproc {
		remoteProcessors[i] = map[string]any{"name": processor.Name}
	}
	return map[string]any{
		"cpu":        processors,
		"memory":     map[string]any{"total": report.Memory.Total},
		"remoteproc": remoteProcessors,
	}
}
