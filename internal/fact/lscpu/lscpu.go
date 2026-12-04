package lscpu

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/arm/topo/internal/runner"
)

type CPU struct {
	Architecture string
	Model        string
	Cores        int
	Features     []string
}

func Read(ctx context.Context, r runner.CommandRunner) ([]CPU, error) {
	out, _, err := r.Run(ctx, "lscpu", "--json")
	if err != nil {
		return nil, err
	}

	var output lscpuJSON
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		return nil, err
	}

	var architecture string
	for _, field := range output.Lscpu {
		if field.Field == "Architecture:" {
			architecture = strings.TrimSpace(field.Data)
			break
		}
	}

	var processors []CPU
	for _, group := range groupByModelName(output.Lscpu) {
		hp, err := newCPU(group.name, group.fields)
		if err != nil {
			return nil, err
		}
		hp.Architecture = architecture
		processors = append(processors, hp)
	}
	return processors, nil
}

type lscpuOutputField struct {
	Field string `json:"field"`
	Data  string `json:"data"`
}

type lscpuJSON struct {
	Lscpu []lscpuOutputField `json:"lscpu"`
}

type modelFields struct {
	name   string
	fields []lscpuOutputField
}

func groupByModelName(fields []lscpuOutputField) []modelFields {
	var groups []modelFields
	for _, f := range fields {
		if f.Field == "Model name:" {
			groups = append(groups, modelFields{name: f.Data})
			continue
		}
		if len(groups) > 0 {
			groups[len(groups)-1].fields = append(groups[len(groups)-1].fields, f)
		}
	}

	// lscpu <v2.37 reported a single processor which doesn't appear before its corresponding fields
	// so we need to assign all the fields to the single processor if there is only one
	if len(groups) == 1 {
		groups[0].fields = fields
	}
	return groups
}

func newCPU(name string, fields []lscpuOutputField) (CPU, error) {
	coresPerUnit := 1
	units := 1
	foundUnits := false
	var features []string

	for _, f := range fields {
		switch f.Field {
		case "Core(s) per socket:", "Core(s) per cluster:":
			v, err := strconv.Atoi(f.Data)
			if err != nil {
				return CPU{}, err
			}
			coresPerUnit = v
		case "Socket(s):", "Cluster(s):":
			v, err := strconv.Atoi(f.Data)
			if err != nil {
				// Some platforms report "-" for sockets when using clusters
				continue
			}
			units = v
			foundUnits = true
		case "Flags:":
			features = strings.Fields(f.Data)
		}
	}

	if !foundUnits {
		return CPU{}, errors.New("could not determine CPU units")
	}

	return CPU{
		Model:    name,
		Cores:    coresPerUnit * units,
		Features: features,
	}, nil
}
