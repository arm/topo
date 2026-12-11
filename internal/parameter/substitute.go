package parameter

import (
	"context"
	"fmt"
	"strings"

	"github.com/arm/topo/internal/fact"
)

// Substitute replaces each {{ key }} with the fact value as text, without escaping it.
func Substitute(ctx context.Context, input string, evaluate fact.Evaluator) (string, error) {
	if !strings.Contains(input, "{{") {
		return input, nil
	}

	var rendered strings.Builder
	for {
		literal, remaining, found := strings.Cut(input, "{{")
		rendered.WriteString(literal)
		if !found {
			return rendered.String(), nil
		}
		body, remaining, found := strings.Cut(remaining, "}}")
		if !found {
			return "", fmt.Errorf("unclosed fact placeholder (expected }})")
		}
		key := strings.TrimSpace(body)
		value, err := evaluate(ctx, key)
		if err != nil {
			return "", fmt.Errorf("couldn't substitute %q: %w", key, err)
		}
		formatted, err := formatScalar(value)
		if err != nil {
			return "", fmt.Errorf("couldn't substitute %q: %w", key, err)
		}
		rendered.WriteString(formatted)
		input = remaining
	}
}
