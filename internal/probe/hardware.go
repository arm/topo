package probe

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
)

type HardwareProfile struct {
	HostProcessors   []HostProcessor   `yaml:"hostProcessors" json:"hostProcessors"`
	RemoteProcessors []RemoteProcessor `yaml:"remoteProcessors" json:"remoteProcessors,omitempty"`
	TotalMemoryKb    int64             `yaml:"totalMemoryKb" json:"totalMemoryKb"`
}

type HostProcessor struct {
	Architecture string   `yaml:"architecture" json:"architecture"`
	Model        string   `yaml:"model" json:"model"`
	Cores        int      `yaml:"cores" json:"cores"`
	Features     []string `yaml:"features" json:"features"`
}

type RemoteProcessor struct {
	Name string `yaml:"name" json:"name"`
}

func Hardware(ctx context.Context, r runner.Runner) (HardwareProfile, error) {
	provider := fact.CPUProvider{}
	report, err := provider.Facts(ctx, r)
	var hp HardwareProfile
	if err != nil {
		return hp, fmt.Errorf("collecting CPU facts: %w", err)
	}

	keys := slices.Sorted(maps.Keys(report))
	for i := 0; ; i++ {
		prefix := fmt.Sprintf("cpu%d.", i)
		name, exists := report[prefix+"name"]
		if !exists {
			break
		}
		processor := HostProcessor{
			Architecture: report[prefix+"architecture"].Value.Text,
			Model:        name.Value.Text,
			Cores:        int(report[prefix+"cores"].Value.Integer),
		}
		for _, key := range keys {
			if feature, found := strings.CutPrefix(key, prefix+"features."); found && report[key].Value.Boolean {
				processor.Features = append(processor.Features, feature)
			}
		}
		hp.HostProcessors = append(hp.HostProcessors, processor)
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
	provider := fact.MemoryProvider{}
	report, err := provider.Facts(ctx, r)
	if err != nil {
		return 0, err
	}
	memory, ok := report[fact.FactMemoryTotal]
	if !ok || memory.Value.Type != "integer" {
		return 0, fmt.Errorf("memory provider did not return an integer %s fact", fact.FactMemoryTotal)
	}
	return memory.Value.Integer, nil
}

func remoteProcessors(ctx context.Context, r runner.Runner) ([]RemoteProcessor, error) {
	provider := fact.RemoteprocProvider{}
	report, err := provider.Facts(ctx, r)
	if err != nil {
		return nil, err
	}

	var remoteProcs []RemoteProcessor
	for _, name := range fact.RemoteprocNames(report) {
		remoteProcs = append(remoteProcs, RemoteProcessor{Name: name})
	}
	return remoteProcs, nil
}
