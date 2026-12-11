package target

import (
	"context"

	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/target/lscpu"
)

type CPUProvider struct{}

type CPU struct {
	Name     string   `cel:"name"`
	Cores    int64    `cel:"cores"`
	Features []string `cel:"features"`
}

func (CPUProvider) Facts(ctx context.Context, r runner.CommandRunner) ([]CPU, error) {
	models, err := lscpu.Read(ctx, r)
	if err != nil {
		return nil, err
	}
	processors := make([]CPU, len(models))
	for i, model := range models {
		processors[i] = CPU{
			Name:     model.Model,
			Cores:    int64(model.Cores),
			Features: model.Features,
		}
	}
	return processors, nil
}
