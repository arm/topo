package parameter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/parameter/browser_picker"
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
		suggested, suggestedErr := r.resolveTemplate(parameter.Suggested)
		destination, pickerErr := r.resolveTemplate(parameter.BrowserPicker)

		validate := func(value string) error {
			if err := parameter.AssertSatisfiedBy(contentfulStringOrNil(value)); err != nil {
				return fmt.Errorf("%s is required, enter a value to continue", parameter.Name)
			}
			return nil
		}
		var choices []term.Choice
		if parameter.ExistingValue != nil && *parameter.ExistingValue != "" {
			choices = append(choices, term.NewFixedChoice("Current:", *parameter.ExistingValue))
		}
		if suggested != "" {
			choices = append(choices, term.NewFixedChoice("Suggested:", suggested))
		}
		if destination != "" {
			choices = append(choices, term.NewPickerChoice("Choose in browser…", func(ctx context.Context) (string, error) {
				return browser_picker.Pick(ctx, destination, input.ProjectName)
			}))
		}
		hasChoices := len(choices) > 0
		customLabel := ">"
		if hasChoices {
			customLabel = "Custom:"
		}
		prompt := term.Prompt{
			Choices:       choices,
			EditableLabel: customLabel,
			Validate:      validate,
			Content:       formatParameterPromptContent(parameter, i+1, len(input.Parameters), suggestedErr, pickerErr, r.palette),
			Hint: func(value string, errorMsg string) string {
				canSubmit := errorMsg == "" && validate(value) == nil
				return formatParameterPromptHint(errorMsg, canSubmit, hasChoices, r.palette)
			},
		}

		submitted, err := term.ReadPrompt(r.ctx, r.in, r.out, prompt)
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

func (r *InteractiveResolver) resolveTemplate(template *string) (string, error) {
	if !r.experimentalFeatures || template == nil {
		return "", nil
	}
	return Substitute(r.ctx, *template, r.evaluate)
}

func contentfulStringOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func formatParameterPromptContent(
	parameter Parameter, number, total int, suggestedErr, pickerErr error, palette term.Palette,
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
	noSuggestedTarget := errors.Is(suggestedErr, fact.ErrNoTarget)
	noPickerTarget := errors.Is(pickerErr, fact.ErrNoTarget)
	for _, feedback := range []struct {
		err     error
		message string
	}{
		{suggestedErr, "Unable to detect a value from the target:"},
		{pickerErr, "Browser picker unavailable:"},
	} {
		if feedback.err == nil || errors.Is(feedback.err, fact.ErrNoTarget) {
			continue
		}
		lines = append(lines, "   "+palette.Color(term.Yellow, "!")+" "+feedback.message)
		for line := range strings.SplitSeq(feedback.err.Error(), "\n") {
			lines = append(lines, "       "+line)
		}
		lines = append(lines, "")
	}
	info := "   " + palette.Color(term.Blue, "i") + " "
	switch {
	case noSuggestedTarget && noPickerTarget:
		lines = append(lines, info+"Select a target to detect a value automatically or use the browser picker.", "")
	case noSuggestedTarget:
		lines = append(lines, info+"Select a target to detect a value automatically.", "")
	case noPickerTarget:
		lines = append(lines, info+"Select a target to use the browser picker.", "")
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
