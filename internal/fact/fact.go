package fact

import (
	"context"
	"fmt"

	"github.com/arm/topo/internal/runner"
)

type Fact struct {
	CPU        []CPU             `cel:"cpu"`
	Memory     Memory            `cel:"memory"`
	Remoteproc []RemoteProcessor `cel:"remoteproc"`
}

func CollectTarget(ctx context.Context, r runner.CommandRunner) (*Fact, error) {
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
	return &Fact{
		CPU:        processors,
		Memory:     memory,
		Remoteproc: remoteProcessors,
	}, nil
}
