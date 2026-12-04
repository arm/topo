package catalog

import (
	"fmt"
	"reflect"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
	"github.com/arm/topo/internal/probe"
)

func evaluateCompatibilityExpression(expression string, profile probe.HardwareProfile) (bool, error) {
	environment, err := cel.NewEnv(
		ext.NativeTypes(reflect.TypeOf(probe.HardwareProfile{})),
		cel.Variable("profile", cel.ObjectType("probe.HardwareProfile")),
	)
	if err != nil {
		return false, fmt.Errorf("create compatibility environment: %w", err)
	}

	syntaxTree, issues := environment.Compile(expression)
	if issues.Err() != nil {
		return false, fmt.Errorf("compile requirement %q: %w", expression, issues.Err())
	}
	if !syntaxTree.OutputType().IsExactType(cel.BoolType) {
		return false, fmt.Errorf("requirement %q must return a boolean", expression)
	}
	program, err := environment.Program(syntaxTree)
	if err != nil {
		return false, fmt.Errorf("prepare requirement %q: %w", expression, err)
	}
	result, _, err := program.Eval(map[string]any{"profile": profile})
	if err != nil {
		return false, fmt.Errorf("evaluate requirement %q: %w", expression, err)
	}
	supported, ok := result.Value().(bool)
	if !ok {
		return false, fmt.Errorf("requirement %q returned a non-boolean value", expression)
	}
	return supported, nil
}
