package parameter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/parameter/urlsource"
)

// InteractiveResolver resolves parameter definitions to changes by prompting for values.
type InteractiveResolver struct {
	ctx                  context.Context
	readPrompt           func(term.Prompt) (string, error)
	palette              term.Palette
	prefillResolver      Resolver
	evaluate             fact.Evaluator
	experimentalFeatures bool
}

func NewInteractiveResolverForTerminal(
	ctx context.Context, in, out *os.File, prefillResolver Resolver, evaluate fact.Evaluator, experimentalFeatures bool,
) *InteractiveResolver {
	readPrompt := func(prompt term.Prompt) (string, error) {
		return term.ReadPrompt(in, out, prompt)
	}
	return NewInteractiveResolver(ctx, readPrompt, term.NewPaletteFor(out), prefillResolver, evaluate, experimentalFeatures)
}

func NewInteractiveResolver(
	ctx context.Context, readPrompt func(term.Prompt) (string, error), palette term.Palette,
	prefillResolver Resolver, evaluate fact.Evaluator, experimentalFeatures bool,
) *InteractiveResolver {
	if evaluate == nil {
		evaluate = func(context.Context, string) (fact.Value, error) {
			return fact.Value{}, errors.New("no target selected")
		}
	}
	return &InteractiveResolver{
		ctx:                  ctx,
		readPrompt:           readPrompt,
		palette:              palette,
		prefillResolver:      prefillResolver,
		evaluate:             evaluate,
		experimentalFeatures: experimentalFeatures,
	}
}

func (r *InteractiveResolver) Resolve(parameters []Parameter) (Changes, error) {
	var detected Changes
	if r.prefillResolver != nil {
		var err error
		detected, err = r.prefillResolver.Resolve(parameters)
		if err != nil {
			return nil, err
		}
	}

	changes := Changes{}
	for i, parameter := range parameters {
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
		if detectedValue != nil {
			actions = append(actions, term.NewForegroundAction(term.CtrlR, *detectedValue))
		}
		source, hasURLSource := parameter.Source.(URLSource)
		offerBrowser := false
		if r.experimentalFeatures && hasURLSource {
			destination, err := Substitute(r.ctx, string(source), r.evaluate)
			if err == nil {
				offerBrowser = true
				actions = append(actions, term.NewBackgroundAction(term.CtrlO, func(ctx context.Context) (string, error) {
					return urlsource.Pick(ctx, destination)
				}))
			}
		}
		value, err := r.readPrompt(term.Prompt{
			Validate: validate,
			Content:  formatParameterPromptContent(parameter, i+1, len(parameters), detectedValue, r.palette),
			Hint: func(input, errorMsg string) string {
				offerDetectedValue := detectedValue != nil && input != *detectedValue
				canSubmit := errorMsg == "" && validate(input) == nil
				return formatParameterPromptHint(errorMsg, canSubmit, offerDetectedValue, offerBrowser, r.palette)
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
	errorMsg string, canSubmit, offerDetectedValue, offerBrowser bool, palette term.Palette,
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
	if offerDetectedValue {
		message += palette.Color(term.Dim, " · Ctrl+R to use detected value")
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
