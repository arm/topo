package expression

import (
	"fmt"
	"reflect"
	"sync"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
	"github.com/arm/topo/internal/fact"
)

var Environment = sync.OnceValues(func() (*cel.Env, error) {
	return cel.NewEnv(
		ext.Strings(),
		ext.NativeTypes(reflect.TypeOf(fact.Fact{}), ext.ParseStructTags(true)),
		cel.Variable("target", cel.MapType(cel.StringType, cel.DynType)),
	)
})

func EvaluateBoolean(expression string, values map[string]any) (bool, error) {
	environment, err := Environment()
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
	result, _, err := program.Eval(map[string]any{"target": values})
	if err != nil {
		return false, fmt.Errorf("evaluate requirement %q: %w", expression, err)
	}
	supported, ok := result.Value().(bool)
	if !ok {
		return false, fmt.Errorf("requirement %q returned a non-boolean value", expression)
	}
	return supported, nil
}
