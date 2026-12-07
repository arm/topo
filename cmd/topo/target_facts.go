package main

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
)

func collectTargetFacts(ctx context.Context, r runner.CommandRunner) (map[string]fact.Report, error) {
	reports := make(map[string]fact.Report)
	for _, name := range slices.Sorted(maps.Keys(fact.BuiltinTargetProviders)) {
		report, err := fact.BuiltinTargetProviders[name].Facts(ctx, r)
		if err != nil {
			return nil, fmt.Errorf("collecting %s facts: %w", name, err)
		}
		if err := report.Validate(); err != nil {
			return nil, fmt.Errorf("validating %s facts: %w", name, err)
		}
		reports[name] = report
	}
	return reports, nil
}
