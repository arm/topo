package expression

import (
	"sync"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
)

// Environment returns the shared CEL environment for expressions using facts.
var Environment = sync.OnceValues(func() (*cel.Env, error) {
	return cel.NewEnv(
		ext.Strings(),
		cel.Variable("facts", cel.MapType(cel.StringType, cel.MapType(cel.StringType, cel.DynType))),
	)
})
