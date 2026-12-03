package fact

import (
	"context"
	"fmt"
	"strings"

	"github.com/arm/topo/internal/fact/lscpu"
	"github.com/arm/topo/internal/runner"
)

type CPUProvider struct{}

func (CPUProvider) Facts(ctx context.Context, r runner.CommandRunner) (Report, error) {
	models, err := lscpu.Read(ctx, r)
	if err != nil {
		return nil, err
	}
	report := Report{}
	for i, model := range models {
		prefix := fmt.Sprintf("cpu%d.", i)
		report[prefix+"name"] = Fact{
			Value:       Value{Type: "string", Text: model.Model},
			Label:       "CPU model name",
			Description: "Model name reported by the target",
		}
		report[prefix+"cores"] = Fact{
			Value:       Value{Type: "integer", Integer: int64(model.Cores)},
			Label:       "Core count",
			Description: "Number of cores of this model",
		}
		report[prefix+"features"] = Fact{
			Value:       Value{Type: "string", Text: strings.Join(model.Features, " ")},
			Label:       "CPU features",
			Description: "Space-separated feature flags reported for this CPU model",
		}
	}
	return report, nil
}
