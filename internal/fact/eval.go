package fact

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/arm/topo/internal/runner"
)

// Evaluator looks up the typed value of a fact by its fully qualified key.
type Evaluator func(ctx context.Context, key string) (Value, error)

// ErrNoTarget indicates that no Target was selected for fact lookup.
var ErrNoTarget = errors.New("no target selected")

// NoTargetEvaluator returns ErrNoTarget for any fact lookup.
func NoTargetEvaluator(context.Context, string) (Value, error) {
	return Value{}, ErrNoTarget
}

// NewLazyEvaluator reads each Target provider on demand and caches only successful reports.
func NewLazyEvaluator(r runner.CommandRunner) Evaluator {
	var lock sync.Mutex
	reports := map[string]Report{}
	return func(ctx context.Context, key string) (Value, error) {
		name, localKey, err := targetProviderFor(key)
		if err != nil {
			return Value{}, err
		}

		lock.Lock()
		defer lock.Unlock()
		if err := ctx.Err(); err != nil {
			return Value{}, err
		}
		report, loaded := reports[name]
		if !loaded {
			report, err = BuiltinTargetProviders[name].Facts(ctx, r)
			if err == nil {
				err = report.Validate()
			}
			if err != nil {
				return Value{}, fmt.Errorf("failed to read target facts from %q: %w", name, err)
			}
			reports[name] = report
		}

		entry, found := report[localKey]
		if !found {
			return Value{}, fmt.Errorf("target fact %q not found", key)
		}
		return entry.Value, nil
	}
}

func targetProviderFor(key string) (name, localKey string, err error) {
	for provider := range BuiltinTargetProviders {
		if suffix, matches := strings.CutPrefix(key, provider+"."); matches {
			if name != "" {
				return "", "", fmt.Errorf("multiple fact providers match %q", key)
			}
			name, localKey = provider, suffix
		}
	}
	if name == "" {
		return "", "", fmt.Errorf("no fact provider matches %q", key)
	}
	return name, localKey, nil
}
