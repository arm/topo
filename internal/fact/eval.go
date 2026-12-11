package fact

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/runner"
)

type Evaluator func(ctx context.Context, key string) (any, error)

var ErrNoTarget = errors.New("no target selected")

func NoTargetEvaluator(context.Context, string) (any, error) {
	return nil, ErrNoTarget
}

// NewLazyEvaluator reads each Target provider on demand and caches successful results.
func NewLazyEvaluator(r runner.CommandRunner) Evaluator {
	var lock sync.Mutex
	var cached Fact
	loaded := map[string]bool{}
	return func(ctx context.Context, key string) (any, error) {
		name, field, err := targetProviderFor(key)
		if err != nil {
			return nil, err
		}
		lock.Lock()
		defer lock.Unlock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !loaded[name] {
			var err error
			switch name {
			case "cpu":
				cached.CPU, err = (CPUProvider{}).Facts(ctx, r)
			case "memory":
				cached.Memory, err = (MemoryProvider{}).Facts(ctx, r)
			case "remoteproc":
				cached.Remoteproc, err = (RemoteprocProvider{}).Facts(ctx, r)
			default:
				return nil, fmt.Errorf("unknown target provider %q", name)
			}
			if err != nil {
				return nil, fmt.Errorf("failed to read target facts from %q: %w", name, err)
			}
			loaded[name] = true
		}

		component := map[string]any{
			"cpu":        cached.CPU,
			"memory":     cached.Memory,
			"remoteproc": cached.Remoteproc,
		}[name]
		return expression.Evaluate("target.component"+field, map[string]any{"component": component})
	}
}

func targetProviderFor(key string) (string, string, error) {
	path, ok := strings.CutPrefix(key, "target.")
	end := strings.IndexAny(path, ".[")
	if end < 0 {
		end = len(path)
	}
	name, field := path[:end], path[end:]
	if !ok || name == "" {
		return "", "", fmt.Errorf("invalid target fact key %q", key)
	}
	return name, field, nil
}
