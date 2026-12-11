package fact

import (
	"context"
	"errors"
	"sync"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/runner"
)

type Evaluator func(ctx context.Context, key string) (string, error)

var ErrNoTarget = errors.New("no target selected")

func NoTargetEvaluator(context.Context, string) (string, error) {
	return "", ErrNoTarget
}

// NewTargetEvaluator caches a target report or collection error for evaluating CEL expressions.
func NewTargetEvaluator(r runner.CommandRunner) Evaluator {
	var lock sync.Mutex
	var targetValues *expression.CELTarget
	var collectionErr error
	return func(ctx context.Context, sourceCELExpression string) (string, error) {
		lock.Lock()
		defer lock.Unlock()
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if collectionErr != nil {
			return "", collectionErr
		}
		if targetValues == nil {
			report, err := CollectTargetReport(ctx, r)
			if err != nil {
				collectionErr = err
				return "", err
			}
			targetValues = report.AsCEL()
		}

		return expression.EvaluateScalar(sourceCELExpression, targetValues)
	}
}
