package fact

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/runner"
)

type Evaluator func(ctx context.Context, key string) (any, error)
type ScalarEvaluator func(ctx context.Context, source string) (string, error)

func FormatScalar(next Evaluator) ScalarEvaluator {
	return func(ctx context.Context, source string) (string, error) {
		value, err := next(ctx, source)
		if err != nil {
			return "", err
		}
		switch value.(type) {
		case string, bool, int64, uint64, float64:
			return fmt.Sprint(value), nil
		default:
			return "", fmt.Errorf("expected a scalar value (string, boolean, or number), got %T", value)
		}
	}
}

var ErrNoTarget = errors.New("no target selected")

func NoTargetEvaluator(context.Context, string) (any, error) {
	return nil, ErrNoTarget
}

func NewTargetEvaluator(r runner.CommandRunner) Evaluator {
	var lock sync.Mutex
	var targetValues *expression.CELTarget
	var collectionErr error
	return func(ctx context.Context, sourceCELExpression string) (any, error) {
		lock.Lock()
		defer lock.Unlock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if collectionErr != nil {
			return nil, collectionErr
		}
		if targetValues == nil {
			report, err := CollectTargetReport(ctx, r)
			if err != nil {
				collectionErr = err
				return nil, err
			}
			targetValues = report.AsCEL()
		}

		return expression.Evaluate(sourceCELExpression, targetValues)
	}
}
