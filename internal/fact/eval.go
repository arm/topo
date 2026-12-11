package fact

import (
	"context"
	"errors"
	"sync"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/runner"
)

type Evaluator func(ctx context.Context, key string) (any, error)

var ErrNoTarget = errors.New("no target selected")

func NoTargetEvaluator(context.Context, string) (any, error) {
	return nil, ErrNoTarget
}

// NewTargetEvaluator collects and caches a target report for evaluating CEL expressions.
func NewTargetEvaluator(r runner.CommandRunner) Evaluator {
	var lock sync.Mutex
	var targetValues *expression.CELTarget
	return func(ctx context.Context, sourceCELExpression string) (any, error) {
		lock.Lock()
		defer lock.Unlock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if targetValues == nil {
			report, err := CollectTargetReport(ctx, r)
			if err != nil {
				return nil, err
			}
			targetValues = report.ToCEL()
		}

		return expression.Evaluate(sourceCELExpression, targetValues)
	}
}
