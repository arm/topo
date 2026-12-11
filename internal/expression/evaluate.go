package expression

import (
	"fmt"
	"reflect"
	"sync"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
)

var Environment = sync.OnceValues(func() (*cel.Env, error) {
	return cel.NewEnv(
		ext.Strings(),
		ext.NativeTypes(reflect.TypeOf(CELTarget{}), ext.ParseStructTags(true)),
		cel.Variable("target", cel.ObjectType("expression.CELTarget")),
	)
})

func Evaluate(expression string, values *CELTarget) (any, error) {
	syntaxTree, err := compileExpression(expression)
	if err != nil {
		return nil, err
	}
	return evaluateExpression(expression, syntaxTree, values)
}

func EvaluateScalar(expression string, values *CELTarget) (string, error) {
	value, err := Evaluate(expression, values)
	if err != nil {
		return "", err
	}
	switch value.(type) {
	case string, bool, int64, uint64, float64:
		return fmt.Sprint(value), nil
	default:
		return "", fmt.Errorf("CEL expression %q: expected a scalar value (string, boolean, or number), got %T", expression, value)
	}
}

func EvaluateBoolean(expression string, values *CELTarget) (bool, error) {
	syntaxTree, err := compileExpression(expression)
	if err != nil {
		return false, err
	}
	if !syntaxTree.OutputType().IsExactType(cel.BoolType) {
		return false, fmt.Errorf("CEL expression %q must return a boolean", expression)
	}
	value, err := evaluateExpression(expression, syntaxTree, values)
	if err != nil {
		return false, err
	}
	supported, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("CEL expression %q must return a boolean", expression)
	}
	return supported, nil
}

func compileExpression(expression string) (*cel.Ast, error) {
	environment, err := Environment()
	if err != nil {
		return nil, fmt.Errorf("create CEL environment: %w", err)
	}
	syntaxTree, issues := environment.Compile(expression)
	if issues.Err() != nil {
		return nil, fmt.Errorf("compile CEL expression %q: %w", expression, issues.Err())
	}
	return syntaxTree, nil
}

func evaluateExpression(expression string, syntaxTree *cel.Ast, values *CELTarget) (any, error) {
	environment, err := Environment()
	if err != nil {
		return nil, fmt.Errorf("create CEL environment: %w", err)
	}
	program, err := environment.Program(syntaxTree)
	if err != nil {
		return nil, fmt.Errorf("prepare CEL expression %q: %w", expression, err)
	}
	result, _, err := program.Eval(map[string]any{"target": values})
	if err != nil {
		return nil, fmt.Errorf("evaluate CEL expression %q: %w", expression, err)
	}
	return result.Value(), nil
}
