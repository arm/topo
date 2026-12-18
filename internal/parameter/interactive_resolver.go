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
	readPrompt           func(term.Prompt) (string, error)
	palette              term.Palette
	evaluate             fact.ScalarEvaluator
	experimentalFeatures bool
}

func NewInteractiveResolverForTerminal(
	ctx context.Context, in, out *os.File, evaluate fact.ScalarEvaluator, experimentalFeatures bool,
) *InteractiveResolver {
	readPrompt := func(prompt term.Prompt) (string, error) {
		return term.ReadPrompt(in, out, prompt)
	}
	return NewInteractiveResolver(ctx, readPrompt, term.NewPaletteFor(out), evaluate, experimentalFeatures)
}

func NewInteractiveResolver(
	ctx context.Context, readPrompt func(term.Prompt) (string, error), palette term.Palette,
	evaluate fact.ScalarEvaluator, experimentalFeatures bool,
) *InteractiveResolver {
	return &InteractiveResolver{
		ctx:                  ctx,
		readPrompt:           readPrompt,
		palette:              palette,
		evaluate:             evaluate,
		experimentalFeatures: experimentalFeatures,
	}
}

func (r *InteractiveResolver) Resolve(input ProjectParameters) (Changes, error) {
	changes := Changes{}
	for i, parameter := range input.Parameters {
		detectedValue, sourceErr := r.substitute(parameter.Source)
		destination, pickerErr := r.substitute(parameter.BrowserPicker)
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
		var actions []term.PromptAction
		hasPrefill := parameter.ExistingValue != nil || detectedValue != nil
		if hasPrefill {
			actions = append(actions, term.NewForegroundAction(term.CtrlR, initial))
		}
		offerBrowser := destination != nil
		if offerBrowser {
			actions = append(actions, term.NewBackgroundAction(term.CtrlO, func(ctx context.Context) (string, error) {
				return browser_picker.Pick(ctx, *destination, input.ProjectName)
			}))
		}
		value, err := r.readPrompt(term.Prompt{
			Validate: validate,
			Content:  formatParameterPromptContent(parameter, i+1, len(input.Parameters), detectedValue, sourceErr, pickerErr, r.palette),
			Hint: func(input, errorMsg string) string {
				offerRestore := hasPrefill && input != initial
				canSubmit := errorMsg == "" && validate(input) == nil
				return formatParameterPromptHint(errorMsg, canSubmit, offerRestore, offerBrowser, r.palette)
			},
			Initial: initial,
			Prefix:  "   " + r.palette.Color(term.Magenta, ">") + " ",
			Actions: actions,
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
	parameter Parameter, number, total int, detectedValue *string, sourceErr, pickerErr error, palette term.Palette,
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
	noPickerTarget := errors.Is(pickerErr, fact.ErrNoTarget)
	hasWarnings := false
	warning := "   " + palette.Color(term.Yellow, "!")
	if sourceErr != nil && !noSourceTarget {
		hasWarnings = true
		lines = append(lines, warning+" Unable to detect a value from the target:")
		for line := range strings.SplitSeq(sourceErr.Error(), "\n") {
			lines = append(lines, "       "+line)
		}
	}
	if pickerErr != nil && !noPickerTarget {
		hasWarnings = true
		lines = append(lines, warning+" Browser picker unavailable:")
		for line := range strings.SplitSeq(pickerErr.Error(), "\n") {
			lines = append(lines, "       "+line)
		}
	}
	if hasWarnings {
		lines = append(lines, "")
	}
	info := "   " + palette.Color(term.Blue, "i") + " "
	switch {
	case noSourceTarget && noPickerTarget:
		lines = append(lines, info+"Select a target to detect a value automatically or use the browser picker.")
	case noSourceTarget:
		lines = append(lines, info+"Select a target to detect a value automatically.")
	case noPickerTarget:
		lines = append(lines, info+"Select a target to use the browser picker.")
	}
	if detectedValue != nil {
		lines = append(lines, info+"Detected on target: "+*detectedValue)
	}
	if number > 1 {
		lines = append([]string{""}, lines...)
	}
	return lines
}

func formatParameterPromptHint(
	errorMsg string, canSubmit, offerRestore, offerBrowser bool, palette term.Palette,
) string {
	var message string
	switch {
	case errorMsg != "":
		message = palette.Color(term.Red, "✗") + " " + errorMsg
	case canSubmit:
		message = palette.Color(term.Dim, "Press Enter to continue")
	default:
		message = palette.Color(term.Dim, "Enter a value to continue")
	}
	if offerRestore {
		message += palette.Color(term.Dim, " · Ctrl+R to restore initial value")
	}
	if offerBrowser {
		message += palette.Color(term.Dim, " · Ctrl+O to choose in browser")
	}
	return "   " + message + palette.Color(term.Dim, " · Ctrl+C to cancel")
}

func contentfulStringOrNil(input string) *string {
	if input == "" {
		return nil
	}
	return &input
}
