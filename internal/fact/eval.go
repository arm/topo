package fact

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/runner"
)

type (
	Evaluator       func(ctx context.Context, key string) (any, error)
	ScalarEvaluator func(ctx context.Context, source string) (string, error)
)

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

func NewReportEvaluator(report *TargetReport) func(string) (any, error) {
	values := report.AsCEL()
	return func(source string) (any, error) {
		return expression.Evaluate(source, values)
	}
}

func NewReportBooleanEvaluator(report *TargetReport) func(string) (bool, error) {
	values := report.AsCEL()
	return func(source string) (bool, error) {
		return expression.EvaluateBoolean(source, values)
	}
}

func NewTargetEvaluator(r runner.CommandRunner) Evaluator {
	var lock sync.Mutex
	var evaluate func(string) (any, error)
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
		if evaluate == nil {
			report, err := CollectTargetReport(ctx, r)
			if err != nil {
				collectionErr = err
				return nil, err
			}
			evaluate = NewReportEvaluator(report)
		}

		return evaluate(sourceCELExpression)
	}
}
