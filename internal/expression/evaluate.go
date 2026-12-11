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
		cel.Variable("target", cel.MapType(cel.StringType, cel.DynType)),
	)
})

func Evaluate(expression string, values map[string]any) (any, error) {
	environment, err := Environment()
	if err != nil {
		return nil, fmt.Errorf("create compatibility environment: %w", err)
	}
	nativeTypes := []any{ext.ParseStructTags(true)}
	for _, value := range values {
		valueType := reflect.TypeOf(value)
		if valueType == nil {
			continue
		}
		for valueType.Kind() == reflect.Slice || valueType.Kind() == reflect.Pointer {
			valueType = valueType.Elem()
		}
		if valueType.Kind() == reflect.Struct {
			nativeTypes = append(nativeTypes, valueType)
		}
	}
	environment, err = environment.Extend(ext.NativeTypes(nativeTypes...))
	if err != nil {
		return nil, fmt.Errorf("register expression types: %w", err)
	}
	syntaxTree, issues := environment.Compile(expression)
	if issues.Err() != nil {
		return nil, fmt.Errorf("compile requirement %q: %w", expression, issues.Err())
	}
	program, err := environment.Program(syntaxTree)
	if err != nil {
		return nil, fmt.Errorf("prepare requirement %q: %w", expression, err)
	}
	result, _, err := program.Eval(map[string]any{"target": values})
	if err != nil {
		return nil, fmt.Errorf("evaluate requirement %q: %w", expression, err)
	}
	return result.Value(), nil
}

func EvaluateBoolean(expression string, values map[string]any) (bool, error) {
	value, err := Evaluate(expression, values)
	if err != nil {
		return false, err
	}
	supported, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("requirement %q must return a boolean", expression)
	}
	return supported, nil
}
