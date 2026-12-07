package catalog

import (
	"fmt"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
	"github.com/arm/topo/internal/fact"
)

func evaluateFactExpression(expression string, reports map[string]fact.Report) (bool, error) {
	values, err := compatibilityFactValues(reports)
	if err != nil {
		return false, err
	}
	environment, err := cel.NewEnv(
		ext.Strings(),
		cel.Variable("facts", cel.MapType(cel.StringType, cel.MapType(cel.StringType, cel.DynType))),
	)
	if err != nil {
		return false, fmt.Errorf("create compatibility environment: %w", err)
	}
	return evaluateBooleanExpression(environment, expression, map[string]any{"facts": values})
}

func evaluateBooleanExpression(environment *cel.Env, expression string, variables map[string]any) (bool, error) {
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
	result, _, err := program.Eval(variables)
	if err != nil {
		return false, fmt.Errorf("evaluate requirement %q: %w", expression, err)
	}
	supported, ok := result.Value().(bool)
	if !ok {
		return false, fmt.Errorf("requirement %q returned a non-boolean value", expression)
	}
	return supported, nil
}
