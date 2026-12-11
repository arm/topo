package target

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/arm/topo/internal/runner"
)

const FactMemoryTotal = "total"

type MemoryProvider struct{}

type Memory struct {
	Total int64 `cel:"total"` // KiB
}

func (MemoryProvider) Facts(ctx context.Context, r runner.CommandRunner) (Memory, error) {
	path := "/proc/meminfo"
	out, _, err := r.Run(ctx, "cat", path)
	if err != nil {
		return Memory{}, err
	}

	value, err := findKeyValue("MemTotal", out)
	if err != nil {
		return Memory{}, fmt.Errorf("failed to read %s: %w", path, err)
	}
	return Memory{Total: value}, nil
}

func findKeyValue(key, text string) (int64, error) {
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == key+":" {
			return strconv.ParseInt(fields[1], 10, 64)
		}
	}
	return 0, fmt.Errorf("field %s not found", key)
}
