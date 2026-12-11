package probe

import (
	"context"
	"fmt"

	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/target"
	"github.com/arm/topo/internal/target/lscpu"
)

type HardwareProfile struct {
	HostProcessors   []HostProcessor   `yaml:"hostProcessors" json:"hostProcessors"`
	RemoteProcessors []RemoteProcessor `yaml:"remoteProcessors" json:"remoteProcessors,omitempty"`
	TotalMemoryKb    int64             `yaml:"totalMemoryKb" json:"totalMemoryKb"`
}

type HostProcessor struct {
	Model    string   `yaml:"model" json:"model"`
	Cores    int      `yaml:"cores" json:"cores"`
	Features []string `yaml:"features" json:"features"`
}

type RemoteProcessor struct {
	Name string `yaml:"name" json:"name"`
}

func Hardware(ctx context.Context, r runner.Runner) (HardwareProfile, error) {
	var hp HardwareProfile

	models, err := lscpu.Read(ctx, r)
	if err != nil {
		return hp, fmt.Errorf("collecting CPU info: %w", err)
	}
	for _, model := range models {
		hp.HostProcessors = append(hp.HostProcessors, HostProcessor{
			Model:    model.Model,
			Cores:    model.Cores,
			Features: model.Features,
		})
	}

	remoteProcessors, err := remoteProcessors(ctx, r)
	if err != nil {
		return hp, fmt.Errorf("collecting remote processors: %w", err)
	}
	hp.RemoteProcessors = remoteProcessors

	memTotal, err := memoryTotal(ctx, r)
	if err != nil {
		return hp, fmt.Errorf("collecting memory info: %w", err)
	}
	hp.TotalMemoryKb = memTotal

	return hp, nil
}

func memoryTotal(ctx context.Context, r runner.Runner) (int64, error) {
	provider := target.MemoryProvider{}
	memory, err := provider.Facts(ctx, r)
	if err != nil {
		return 0, err
	}
	return memory.Total, nil
}

func remoteProcessors(ctx context.Context, r runner.Runner) ([]RemoteProcessor, error) {
	provider := target.RemoteprocProvider{}
	report, err := provider.Facts(ctx, r)
	if err != nil {
		return nil, err
	}

	var remoteProcs []RemoteProcessor
	for _, name := range target.RemoteprocNames(report) {
		remoteProcs = append(remoteProcs, RemoteProcessor{Name: name})
	}
	return remoteProcs, nil
}
