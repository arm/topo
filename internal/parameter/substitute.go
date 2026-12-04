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
		value, err := evaluate(ctx, strings.TrimSpace(body))
		if err != nil {
			return "", err
		}
		rendered.WriteString(value.String())
		input = remaining
	}
}
