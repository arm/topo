package parameter

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/logger"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/parameter/browser_picker"
)

// InteractiveResolver resolves parameter definitions to changes by prompting for values.
type InteractiveResolver struct {
	ctx                  context.Context
	readPrompt           func(term.Prompt) (string, error)
	palette              term.Palette
	prefillResolver      Resolver
	evaluate             fact.ScalarEvaluator
	experimentalFeatures bool
}

func NewInteractiveResolverForTerminal(
	ctx context.Context, in, out *os.File, prefillResolver Resolver, evaluate fact.ScalarEvaluator, experimentalFeatures bool,
) *InteractiveResolver {
	readPrompt := func(prompt term.Prompt) (string, error) {
		return term.ReadPrompt(in, out, prompt)
	}
	return NewInteractiveResolver(ctx, readPrompt, term.NewPaletteFor(out), prefillResolver, evaluate, experimentalFeatures)
}

func NewInteractiveResolver(
	ctx context.Context, readPrompt func(term.Prompt) (string, error), palette term.Palette,
	prefillResolver Resolver, evaluate fact.ScalarEvaluator, experimentalFeatures bool,
) *InteractiveResolver {
	return &InteractiveResolver{
		ctx:                  ctx,
		readPrompt:           readPrompt,
		palette:              palette,
		prefillResolver:      prefillResolver,
		evaluate:             evaluate,
		experimentalFeatures: experimentalFeatures,
	}
}

func (r *InteractiveResolver) Resolve(input ProjectParameters) (Changes, error) {
	var detected Changes
	if r.prefillResolver != nil {
		var err error
		detected, err = r.prefillResolver.Resolve(input)
		if err != nil {
			return nil, err
		}
	}

	changes := Changes{}
	for i, parameter := range input.Parameters {
		detectedValue := detected[parameter.Name]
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
		offerBrowser := false
		if picker := parameter.BrowserPicker; r.experimentalFeatures && picker != nil {
			destination, err := Substitute(r.ctx, *picker, r.evaluate)
			if err != nil {
				if r.ctx.Err() != nil {
					return nil, r.ctx.Err()
				}
				logger.Warn(fmt.Sprintf("browser_picker unavailable for %s: %v", parameter.Name, err))
			} else {
				offerBrowser = true
				actions = append(actions, term.NewBackgroundAction(term.CtrlO, func(ctx context.Context) (string, error) {
					return browser_picker.Pick(ctx, destination, input.ProjectName)
				}))
			}
		}
		value, err := r.readPrompt(term.Prompt{
			Validate: validate,
			Content:  formatParameterPromptContent(parameter, i+1, len(input.Parameters), detectedValue, r.palette),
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

func formatParameterPromptContent(
	parameter Parameter, number, total int, detectedValue *string, palette term.Palette,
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
	if detectedValue != nil {
		lines = append(lines, "   "+palette.Color(term.Blue, "i")+" Detected on target: "+*detectedValue)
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
