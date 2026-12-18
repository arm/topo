package parameter

import (
	"context"
	"errors"
	"fmt"
	"os"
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
		detectedValue, sourceErr := r.substitute(parameter.Source)
		initial := ""
		if parameter.ExistingValue != nil {
			initial = *parameter.ExistingValue
		} else if detectedValue != nil {
			initial = *detectedValue
		}

		valueFromInput := func(input string) *string {
			if detectedValue != nil && input == *detectedValue {
				return detectedValue
			}
			return contentfulStringOrNil(input)
		}
		validate := func(input string) error {
			if err := parameter.AssertSatisfiedBy(valueFromInput(input)); err != nil {
				return fmt.Errorf("%s is required, enter a value to continue", parameter.Name)
			}
			return nil
		}
		value, err := term.ReadPrompt(r.in, r.out, term.Prompt{
			Validate: validate,
			Content:  formatParameterPromptContent(parameter, i+1, len(input.Parameters), detectedValue, sourceErr, r.palette),
			Hint: func(input, errorMsg string) string {
				canSubmit := errorMsg == "" && validate(input) == nil
				return formatParameterPromptHint(errorMsg, canSubmit, r.palette)
			},
			Initial: initial,
			Prefix:  "   " + r.palette.Color(term.Magenta, ">") + " ",
		})
		if err != nil {
			return nil, err
		}

		if parameter.ExistingValue != nil && value == *parameter.ExistingValue {
			continue
		}
		if parameter.ExistingValue == nil && detectedValue == nil && value == "" {
			continue
		}
		changes[parameter.Name] = valueFromInput(value)
	}
	return changes, nil
}

func (r *InteractiveResolver) substitute(input *string) (*string, error) {
	if !r.experimentalFeatures || input == nil {
		return nil, nil
	}
	value, err := Substitute(r.ctx, *input, r.evaluate)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func formatParameterPromptContent(
	parameter Parameter, number, total int, detectedValue *string, sourceErr error, palette term.Palette,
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
		lines = append(lines, info+"Select a target to detect a value automatically.")
	}
	if detectedValue != nil {
		lines = append(lines, info+"Detected on target: "+*detectedValue)
	}
	if number > 1 {
		lines = append([]string{""}, lines...)
	}
	return lines
}

func formatParameterPromptHint(errorMsg string, canSubmit bool, palette term.Palette) string {
	var message string
	switch {
	case errorMsg != "":
		message = palette.Color(term.Red, "✗") + " " + errorMsg
	case canSubmit:
		message = palette.Color(term.Dim, "Press Enter to continue")
	default:
		message = palette.Color(term.Dim, "Enter a value to continue")
	}
	return "   " + message + palette.Color(term.Dim, " · Ctrl+C to cancel")
}

func contentfulStringOrNil(input string) *string {
	if input == "" {
		return nil
	}
	return &input
}
