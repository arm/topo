package target

import (
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/interpreter"
)

func NewCELActivation(evaluate func(string) (any, error), adapter types.Adapter) interpreter.Activation {
	return &celActivation{evaluate: evaluate, adapter: adapter}
}

type celActivation struct {
	evaluate func(string) (any, error)
	adapter  types.Adapter
}

func (a *celActivation) ResolveName(name string) (any, bool) {
	if name != "target" {
		return nil, false
	}
	components := make(map[string]any)
	for _, component := range []string{"cpu", "memory", "remoteproc"} {
		components[component] = func() (any, error) {
			return a.evaluate(component)
		}
	}
	return types.NewStringInterfaceMap(lazyComponentAdapter{a.adapter}, components), true
}

func (a *celActivation) Parent() interpreter.Activation {
	return nil
}

type lazyComponentAdapter struct {
	types.Adapter
}

func (a lazyComponentAdapter) NativeToValue(value any) ref.Val {
	if load, ok := value.(func() (any, error)); ok {
		var err error
		value, err = load()
		if err != nil {
			return types.NewErr("%v", err)
		}
	}
	return a.Adapter.NativeToValue(value)
}
