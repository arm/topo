package target

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/arm/topo/internal/runner"
)

type Evaluator func(ctx context.Context, key string) (any, error)

var ErrNoTarget = errors.New("no target selected")

func NoTargetEvaluator(context.Context, string) (any, error) {
	return nil, ErrNoTarget
}

// NewLazyCELEvaluator binds a context to a cached target evaluator.
func NewLazyCELEvaluator(ctx context.Context, r runner.CommandRunner) func(string) (any, error) {
	evaluate := NewLazyEvaluator(r)
	return func(name string) (any, error) {
		return evaluate(ctx, name)
	}
}

// NewLazyEvaluator reads each Target provider on demand and caches successful results.
func NewLazyEvaluator(r runner.CommandRunner) Evaluator {
	var lock sync.Mutex
	var cached Target
	loaded := map[string]bool{}
	return func(ctx context.Context, name string) (any, error) {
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

		return map[string]any{
			"cpu":        cached.CPU,
			"memory":     cached.Memory,
			"remoteproc": cached.Remoteproc,
		}[name], nil
	}
}
