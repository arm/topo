package parameter

import (
	"context"
	"errors"
	"fmt"

	"github.com/arm/topo/internal/output/logger"
	"github.com/arm/topo/internal/target"
)

type FactsResolver struct {
	ctx      context.Context
	evaluate target.Evaluator
}

func NewFactsResolver(ctx context.Context, evaluate target.Evaluator) *FactsResolver {
	return &FactsResolver{ctx: ctx, evaluate: evaluate}
}

func (r *FactsResolver) Resolve(input ProjectParameters) (Changes, error) {
	changes := Changes{}
	for _, parameter := range input.Parameters {
		if parameter.Source == nil {
			continue
		}
		source := *parameter.Source
		value, err := r.evaluate(r.ctx, source)
		if errors.Is(err, target.ErrNoTarget) {
			logger.Warn(fmt.Sprintf("cannot automatically configure parameter %q without a target; "+
				"provide a target or supply this parameter manually", parameter.Name))
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("failed to resolve %s from %q: %w", parameter.Name, source, err)
		}
		changes[parameter.Name] = new(fmt.Sprint(value))
	}
	return changes, nil
}
