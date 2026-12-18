package expression_test

import (
	"testing"

	"cel.dev/cel-go/cel"
	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/fact/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvironment(t *testing.T) {
	t.Run("compiles a typed requirement without target data", func(t *testing.T) {
		environment, err := expression.Environment()
		require.NoError(t, err)

		syntaxTree, issues := environment.Compile(`target.memory.total_kib > 4096 && target.cpu.exists(cpu, "sve" in cpu.features)`)

		require.NoError(t, issues.Err())
		assert.Equal(t, cel.BoolType, syntaxTree.OutputType())
	})

	for _, source := range []string{
		"target.memory.missing",
		`target.memory.total_kib + "KiB"`,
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

func TestEvaluateBoolean(t *testing.T) {
	t.Run("unavailable Vulkan devices are absent but support list operations", func(t *testing.T) {
		values := (&fact.TargetReport{}).AsTarget()

		got, err := expression.EvaluateBoolean("!has(target.vulkan_device) && target.vulkan_device.size() == 0", values)

		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("an empty Vulkan device list is present", func(t *testing.T) {
		values := (&fact.TargetReport{Vulkan: []fact.VulkanDevice{}}).AsTarget()

		got, err := expression.EvaluateBoolean("has(target.vulkan_device)", values)

		require.NoError(t, err)
		assert.True(t, got)
	})

	for _, test := range []struct {
		name string
		cpu  []schema.CPU
	}{
		{"no CPUs", nil},
		{"one CPU", []schema.CPU{{Name: "Cortex-A55"}}},
	} {
		t.Run("rejects a dynamic result type with "+test.name, func(t *testing.T) {
			values := &schema.Target{CPU: test.cpu}

			got, err := expression.EvaluateBoolean("target.cpu.size() == 0 ? true : dyn(1)", values)

			assert.ErrorContains(t, err, "must return a boolean")
			assert.False(t, got)
		})
	}

	t.Run("rejects a non-boolean type before accessing target data", func(t *testing.T) {
		got, err := expression.EvaluateBoolean("target.cpu[0].cores", &schema.Target{})

		assert.ErrorContains(t, err, "must return a boolean")
		assert.False(t, got)
	})

	t.Run("an empty CPU features list is present", func(t *testing.T) {
		values := (&fact.TargetReport{CPU: []fact.CPU{{}}}).AsTarget()

		got, err := expression.EvaluateBoolean("target.cpu.exists(cpu, has(cpu.features) && cpu.features.size() == 0)", values)

		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("supports a feature present on at least one collected CPU", func(t *testing.T) {
		values := (&fact.TargetReport{
			CPU: []fact.CPU{
				{Features: []string{"asimd"}},
				{Features: []string{"sve"}},
			},
		}).AsTarget()

		got, err := expression.EvaluateBoolean(`target.cpu.exists(cpu, "sve" in cpu.features)`, values)

		require.NoError(t, err)
		assert.True(t, got)
	})
}

func TestEvaluate(t *testing.T) {
	for _, source := range []string{"target.", ""} {
		t.Run("rejects invalid CEL: "+source, func(t *testing.T) {
			target := schema.NewTarget(nil, schema.Memory{}, nil, nil)

			got, err := expression.Evaluate(source, target)

			assert.ErrorContains(t, err, "compile CEL expression")
			assert.Nil(t, got)
		})
	}

	for _, test := range []struct {
		expression string
		want       any
	}{
		{"target.cpu[0].name", "Cortex-A55"},
		{"target.cpu[1].name", "Neoverse V2"},
		{"target.cpu[0].cores", int64(4)},
		{"target.cpu[0].cores * 2", int64(8)},
		{"target.cpu[0].features[0]", "sve"},
		{"target.cpu[1].features[1]", "sve2"},
		{"target.memory.total_kib", int64(4096)},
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
				Memory: fact.Memory{TotalKiB: 4096},
				Remoteproc: []fact.RemoteProcessor{
					{Name: "m4-control"},
					{Name: "dsp-audio"},
				},
			}).AsTarget()

			got, err := expression.Evaluate(test.expression, values)

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}
