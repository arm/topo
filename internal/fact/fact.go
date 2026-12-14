package fact

import (
	"context"
	"fmt"

	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/runner"
)

type TargetReport struct {
	CPU        []CPU
	Memory     Memory
	Remoteproc []RemoteProcessor
}

func (report *TargetReport) AsTarget() *schema.Target {
	processors := make([]schema.CPU, len(report.CPU))
	for i, processor := range report.CPU {
		features := processor.Features
		if features == nil {
			features = []string{}
		}
		processors[i] = schema.CPU{
			Name:     processor.Name,
			Cores:    int64(processor.Cores),
			Features: features,
		}
	}
	remoteProcessors := make([]schema.RemoteProcessor, len(report.Remoteproc))
	for i, processor := range report.Remoteproc {
		remoteProcessors[i] = schema.RemoteProcessor{Name: processor.Name}
	}
	return &schema.Target{
		CPU:        processors,
		Memory:     schema.Memory{Total: report.Memory.Total},
		Remoteproc: remoteProcessors,
	}
}

func CollectTargetReport(ctx context.Context, r runner.CommandRunner) (*TargetReport, error) {
	processors, err := CollectCPU(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting cpu: %w", err)
	}
	memory, err := CollectMemory(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting memory: %w", err)
	}
	remoteProcessors, err := CollectRemoteproc(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting remoteproc: %w", err)
	}
	return &TargetReport{
		CPU:        processors,
		Memory:     memory,
		Remoteproc: remoteProcessors,
	}, nil
}
