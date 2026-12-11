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
	environment, err := Environment()
	if err != nil {
		return nil, fmt.Errorf("create CEL environment: %w", err)
	}
	syntaxTree, issues := environment.Compile(expression)
	if issues.Err() != nil {
		return nil, fmt.Errorf("compile CEL expression %q: %w", expression, issues.Err())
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

func EvaluateBoolean(expression string, values *CELTarget) (bool, error) {
	value, err := Evaluate(expression, values)
	if err != nil {
		return false, err
	}
	supported, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("CEL expression %q must return a boolean", expression)
	}
	return supported, nil
}
