package fact

import "github.com/arm/topo/internal/expression"

func CELValues(report *TargetReport) *expression.Target {
	processors := make([]expression.CPU, len(report.CPU))
	for i, processor := range report.CPU {
		processors[i] = expression.CPU{
			Name:     processor.Name,
			Cores:    processor.Cores,
			Features: processor.Features,
		}
	}
	remoteProcessors := make([]expression.RemoteProcessor, len(report.Remoteproc))
	for i, processor := range report.Remoteproc {
		remoteProcessors[i] = expression.RemoteProcessor{Name: processor.Name}
	}
	return &expression.Target{
		CPU:        processors,
		Memory:     expression.Memory{Total: report.Memory.Total},
		Remoteproc: remoteProcessors,
	}
}
