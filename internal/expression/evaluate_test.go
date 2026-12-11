package expression_test

import (
	"testing"

	"cel.dev/cel-go/cel"
	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvironment(t *testing.T) {
	t.Run("compiles a typed requirement without target data", func(t *testing.T) {
		environment, err := expression.Environment()
		require.NoError(t, err)

		syntaxTree, issues := environment.Compile(`target.memory.total > 4096 && target.cpu.exists(cpu, "sve" in cpu.features)`)

		require.NoError(t, issues.Err())
		assert.Equal(t, cel.BoolType, syntaxTree.OutputType())
	})

	for _, source := range []string{
		"target.memory.missing",
		`target.memory.total + "KiB"`,
		"target.cpu.exists(cpu, cpu.missing > 0)",
		"target.cpu.exists(cpu, cpu.features > 0)",
	} {
		t.Run("rejects invalid fields or types during compilation: "+source, func(t *testing.T) {
			environment, err := expression.Environment()
			require.NoError(t, err)

			_, issues := environment.Compile(source)

			assert.Error(t, issues.Err())
		})
	}
}

func TestEvaluateScalar(t *testing.T) {
	for _, test := range []struct {
		expression string
		want       string
	}{
		{`""`, ""},
		{`"hello"`, "hello"},
		{"false", "false"},
		{"true", "true"},
		{"0", "0"},
		{"-4", "-4"},
		{"4u", "4"},
		{"1.5", "1.5"},
		{"target.memory.total / 2", "2048"},
	} {
		t.Run("formats scalar expression "+test.expression, func(t *testing.T) {
			values := &expression.CELTarget{Memory: expression.CELMemory{Total: 4096}}

			got, err := expression.EvaluateScalar(test.expression, values)

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}

	for _, source := range []string{"target.memory", "[]", "{}", "null"} {
		t.Run("rejects non-scalar expression "+source, func(t *testing.T) {
			values := &expression.CELTarget{}

			got, err := expression.EvaluateScalar(source, values)

			assert.ErrorContains(t, err, "expected a scalar value")
			assert.ErrorContains(t, err, source)
			assert.Empty(t, got)
		})
	}

	for _, test := range []struct {
		expression string
		wantError  string
	}{
		{"target.memory.missing", "compile CEL expression"},
		{"target.cpu[0].name", "evaluate CEL expression"},
	} {
		t.Run("reports errors for "+test.expression, func(t *testing.T) {
			values := &expression.CELTarget{}

			got, err := expression.EvaluateScalar(test.expression, values)

			assert.ErrorContains(t, err, test.wantError)
			assert.Empty(t, got)
		})
	}
}

func TestEvaluateBoolean(t *testing.T) {
	for _, test := range []struct {
		name string
		cpu  []expression.CELCPU
	}{
		{"no CPUs", nil},
		{"one CPU", []expression.CELCPU{{Name: "Cortex-A55"}}},
	} {
		t.Run("rejects a dynamic result type with "+test.name, func(t *testing.T) {
			values := &expression.CELTarget{CPU: test.cpu}

			got, err := expression.EvaluateBoolean("target.cpu.size() == 0 ? true : dyn(1)", values)

			assert.ErrorContains(t, err, "must return a boolean")
			assert.False(t, got)
		})
	}

	t.Run("rejects a non-boolean type before accessing target data", func(t *testing.T) {
		got, err := expression.EvaluateBoolean("target.cpu[0].cores", &expression.CELTarget{})

		assert.ErrorContains(t, err, "must return a boolean")
		assert.False(t, got)
	})

	t.Run("supports a feature present on at least one collected CPU", func(t *testing.T) {
		values := (&fact.TargetReport{
			CPU: []fact.CPU{
				{Features: []string{"asimd"}},
				{Features: []string{"sve"}},
			},
		}).AsCEL()

		got, err := expression.EvaluateBoolean(`target.cpu.exists(cpu, "sve" in cpu.features)`, values)

		require.NoError(t, err)
		assert.True(t, got)
	})
}

func TestEvaluate(t *testing.T) {
	for _, test := range []struct {
		expression string
		want       any
	}{
		{"target.cpu[0].name", "Cortex-A55"},
		{"target.cpu[1].name", "Neoverse V2"},
		{"target.cpu[0].cores", int64(4)},
		{"target.cpu[0].features[0]", "sve"},
		{"target.cpu[1].features[1]", "sve2"},
		{"target.memory.total", int64(4096)},
		{"target.remoteproc[0].name", "m4-control"},
		{"target.remoteproc[1].name", "dsp-audio"},
		{`"sve" in target.cpu[0].features`, true},
		{"target.cpu.size() == 0 ? true : dyn(1)", int64(1)},
	} {
		t.Run(test.expression, func(t *testing.T) {
			values := (&fact.TargetReport{
				CPU: []fact.CPU{
					{Name: "Cortex-A55", Cores: 4, Features: []string{"sve"}},
					{Name: "Neoverse V2", Cores: 8, Features: []string{"asimd", "sve2"}},
				},
				Memory: fact.Memory{Total: 4096},
				Remoteproc: []fact.RemoteProcessor{
					{Name: "m4-control"},
					{Name: "dsp-audio"},
				},
			}).AsCEL()

			got, err := expression.Evaluate(test.expression, values)

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}
