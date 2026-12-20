package parameter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/term"
)

// InteractiveResolver resolves parameter definitions to changes by prompting for values.
type InteractiveResolver struct {
	ctx                  context.Context
	in, out              *os.File
	palette              term.Palette
	evaluate             fact.ScalarEvaluator
	experimentalFeatures bool
}

func NewInteractiveResolver(
	ctx context.Context, in, out *os.File, evaluate fact.ScalarEvaluator, experimentalFeatures bool,
) *InteractiveResolver {
	return &InteractiveResolver{
		ctx:                  ctx,
		in:                   in,
		out:                  out,
		palette:              term.NewPaletteFor(out),
		evaluate:             evaluate,
		experimentalFeatures: experimentalFeatures,
	}
}

func (r *InteractiveResolver) Resolve(input ProjectParameters) (Changes, error) {
	changes := Changes{}
	for i, parameter := range input.Parameters {
		suggested, sourceErr := r.resolveSuggestedValue(parameter.Source)
		hasExistingValue := parameter.ExistingValue != nil && *parameter.ExistingValue != ""
		hasPresets := suggested != "" || hasExistingValue

		validate := func(value string) error {
			if err := parameter.AssertSatisfiedBy(contentfulStringOrNil(value)); err != nil {
				return fmt.Errorf("%s is required, enter a value to continue", parameter.Name)
			}
			return nil
		}
		var suggestedChoices, existingChoices []term.Choice
		if suggested != "" {
			suggestedChoices = []term.Choice{term.NewChoice("Suggested:", suggested)}
		}
		if hasExistingValue {
			existingChoices = []term.Choice{term.NewChoice("Existing:", *parameter.ExistingValue)}
		}
		customLabel := ">"
		if hasPresets {
			customLabel = "Custom:"
		}
		prompt := term.Prompt{
			Choices:  slices.Concat(suggestedChoices, existingChoices, []term.Choice{term.NewEditableChoice(customLabel)}),
			Validate: validate,
			Content:  formatParameterPromptContent(parameter, i+1, len(input.Parameters), sourceErr, r.palette),
			Hint: func(value string, errorMsg string) string {
				canSubmit := errorMsg == "" && validate(value) == nil
				return formatParameterPromptHint(errorMsg, canSubmit, hasPresets, r.palette)
			},
		}

		submitted, err := term.ReadPrompt(r.in, r.out, prompt)
		if err != nil {
			return nil, err
		}

		value := contentfulStringOrNil(submitted)
		existing := parameter.ExistingValue
		if (value == nil && existing == nil) || (value != nil && existing != nil && *value == *existing) {
			continue
		}
		changes[parameter.Name] = value
	}
	return changes, nil
}

func (r *InteractiveResolver) resolveSuggestedValue(source *string) (string, error) {
	if !r.experimentalFeatures || source == nil {
		return "", nil
	}
	return Substitute(r.ctx, *source, func(ctx context.Context, expression string) (string, error) {
		return r.evaluate(ctx, expression)
	})
}

func contentfulStringOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func formatParameterPromptContent(
	parameter Parameter, number, total int, sourceErr error, palette term.Palette,
) []string {
	progress := palette.Color(term.Dim, fmt.Sprintf("%d/%d", number, total))
	lines := []string{fmt.Sprintf("   %s %s", progress, parameter.Name), ""}
	if description := strings.TrimSpace(parameter.Description); description != "" {
		for line := range strings.SplitSeq(description, "\n") {
			lines = append(lines, fmt.Sprintf("       %s", line))
		}
	}
	if example := strings.TrimSpace(parameter.Example); example != "" {
		lines = append(lines, fmt.Sprintf("       %s %q", palette.Color(term.Dim, "Example:"), example))
	}
	if len(parameter.References) > 0 {
		lines = append(lines, "       "+palette.Color(term.Dim, "References:"))
		for _, reference := range parameter.References {
			pathLabel := palette.Color(term.Magenta, reference.Path+":")
			lines = append(lines, fmt.Sprintf("         %s %q", pathLabel, reference.Expression))
		}
	}
	if len(lines) > 2 {
		lines = append(lines, "")
	}
	noSourceTarget := errors.Is(sourceErr, fact.ErrNoTarget)
	if sourceErr != nil && !noSourceTarget {
		warning := "   " + palette.Color(term.Yellow, "!")
		lines = append(lines, warning+" Unable to detect a value from the target:")
		for line := range strings.SplitSeq(sourceErr.Error(), "\n") {
			lines = append(lines, "       "+line)
		}
		lines = append(lines, "")
	}
	info := "   " + palette.Color(term.Blue, "i") + " "
	if noSourceTarget {
		lines = append(lines, info+"Select a target to detect a value automatically.", "")
	}
	if number > 1 {
		lines = append([]string{""}, lines...)
	}
	return lines
}

func formatParameterPromptHint(errorMsg string, canSubmit, hasChoices bool, palette term.Palette) string {
	var message string
	switch {
	case errorMsg != "":
		message = palette.Color(term.Red, "✗") + " " + errorMsg
	case canSubmit:
		message = palette.Color(term.Dim, "Enter to confirm")
	default:
		message = palette.Color(term.Dim, "Enter a value to continue")
	}
	if hasChoices {
		message += palette.Color(term.Dim, " · ↑/↓ choose")
	}
	return "   " + message + palette.Color(term.Dim, " · Ctrl+C cancel")
}
