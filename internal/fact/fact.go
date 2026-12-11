package fact

import (
	"context"
	"fmt"

	"github.com/arm/topo/internal/runner"
)

type TargetReport struct {
	CPU        []CPU             `cel:"cpu"`
	Memory     Memory            `cel:"memory"`
	Remoteproc []RemoteProcessor `cel:"remoteproc"`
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
