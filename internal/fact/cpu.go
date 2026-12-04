package fact

import (
	"context"
	"fmt"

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
		report[prefix+"architecture"] = Fact{
			Value:       Value{Type: "string", Text: model.Architecture},
			Label:       "CPU architecture",
			Description: "Architecture reported by the target",
		}
		for _, feature := range model.Features {
			report[prefix+"features."+feature] = Fact{
				Value: Value{Type: "boolean", Boolean: true},
				Label: feature,
			}
		}
	}
	return report, nil
}
