package fact

import (
	"context"
	"fmt"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/runner"
)

type TargetReport struct {
	CPU        []CPU
	Memory     Memory
	Remoteproc []RemoteProcessor
}

func (report *TargetReport) AsCEL() *expression.CELTarget {
	processors := make([]expression.CELCPU, len(report.CPU))
	for i, processor := range report.CPU {
		processors[i] = expression.CELCPU{
			Name:     processor.Name,
			Cores:    processor.Cores,
			Features: processor.Features,
		}
	}
	remoteProcessors := make([]expression.CELRemoteProcessor, len(report.Remoteproc))
	for i, processor := range report.Remoteproc {
		remoteProcessors[i] = expression.CELRemoteProcessor{Name: processor.Name}
	}
	return &expression.CELTarget{
		CPU:        processors,
		Memory:     expression.CELMemory{Total: report.Memory.Total},
		Remoteproc: remoteProcessors,
	}
}

func CollectTargetReport(ctx context.Context, r runner.CommandRunner) (*TargetReport, error) {
	processors, err := (CPUProvider{}).Facts(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting target.cpu: %w", err)
	}
	memory, err := (MemoryProvider{}).Facts(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting target.memory: %w", err)
	}
	remoteProcessors, err := (RemoteprocProvider{}).Facts(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting target.remoteproc: %w", err)
	}
	return &TargetReport{
		CPU:        processors,
		Memory:     memory,
		Remoteproc: remoteProcessors,
	}, nil
}
