package parameter

import (
	"context"
	"errors"
	"fmt"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/logger"
)

type FactsResolver struct {
	ctx      context.Context
	evaluate fact.ScalarEvaluator
}

func NewFactsResolver(ctx context.Context, evaluate fact.ScalarEvaluator) *FactsResolver {
	return &FactsResolver{ctx: ctx, evaluate: evaluate}
}

func (r *FactsResolver) Resolve(input ProjectParameters) (Changes, error) {
	changes := Changes{}
	for _, parameter := range input.Parameters {
		if parameter.Suggested == nil {
			continue
		}
		suggested := *parameter.Suggested
		value, err := Substitute(r.ctx, suggested, r.evaluate)
		if errors.Is(err, fact.ErrNoTarget) {
			logger.Warn(fmt.Sprintf("cannot automatically configure parameter %q without a target; "+
				"provide a target or supply this parameter manually", parameter.Name))
			continue
		}
		if err != nil {
			logger.Warn(fmt.Sprintf("failed to resolve %s from %q: %v", parameter.Name, suggested, err))
			continue
		}
		changes[parameter.Name] = new(value)
	}
	return changes, nil
}
