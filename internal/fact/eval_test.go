package fact_test

import (
	"context"
	"testing"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTargetEvaluator(t *testing.T) {
	newRunner := func() *runner.Fake {
		return &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"cat '/proc/meminfo'": {Output: "MemTotal: 4096 kB\n"},
				"lscpu --json": {Output: `{"lscpu":[
				{"field":"Model name:","data":"Cortex-A55"},
				{"field":"Core(s) per cluster:","data":"2"},
				{"field":"Cluster(s):","data":"1"},
				{"field":"Flags:","data":"asimd sve"}]}`},
			},
			Scripts: map[string]runner.FakeResult{
				"LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name": {Output: "/sys/class/remoteproc/remoteproc7/name:Cortex M4\n"},
			},
		}
	}

	t.Run("evaluates CEL expressions against the collected target report", func(t *testing.T) {
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)
		for _, test := range []struct {
			key  string
			want any
		}{
			{"target.cpu[0].name", "Cortex-A55"},
			{"target.cpu[0].cores", int64(2)},
			{"target.cpu[0].features[1]", "sve"},
			{"target.remoteproc[0].name", "Cortex M4"},
			{"target.memory.total / target.cpu[0].cores", int64(2048)},
			{`target.cpu.exists(cpu, "sve" in cpu.features)`, true},
			{"(target.memory.total)", int64(4096)},
			{"target.memory", &expression.CELMemory{Total: 4096}},
			{"target.cpu[0].features", []string{"asimd", "sve"}},
		} {
			t.Run(test.key, func(t *testing.T) {
				got, err := evaluate(t.Context(), test.key)

				require.NoError(t, err)
				assert.Equal(t, test.want, got)
			})
		}
	})

	t.Run("reuses the collected target for later expressions", func(t *testing.T) {
		const memoryKey = "target.memory.total"
		want := int64(4096)
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		first, firstErr := evaluate(t.Context(), memoryKey)
		clear(r.Commands)
		clear(r.Scripts)
		second, secondErr := evaluate(t.Context(), "target.memory.total / target.cpu[0].cores")

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Equal(t, want, first)
		assert.Equal(t, int64(2048), second)
	})

	t.Run("rejects an unknown component", func(t *testing.T) {
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		_, err := evaluate(t.Context(), "target.missing")

		assert.ErrorContains(t, err, "missing")
	})

	t.Run("reuses a collection error without retrying on the next evaluation", func(t *testing.T) {
		r := newRunner()
		memory := r.Commands["cat '/proc/meminfo'"]
		r.Commands["cat '/proc/meminfo'"] = runner.FakeResult{Err: assert.AnError}
		evaluate := fact.NewTargetEvaluator(r)

		first, firstErr := evaluate(t.Context(), "target.memory.total")
		r.Commands["cat '/proc/meminfo'"] = memory
		second, secondErr := evaluate(t.Context(), "target.cpu[0].name")

		assert.Nil(t, first)
		assert.ErrorIs(t, firstErr, assert.AnError)
		assert.ErrorContains(t, firstErr, "collecting memory")
		assert.Nil(t, second)
		assert.ErrorIs(t, secondErr, firstErr)
	})

	t.Run("rejects evaluation with a cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		evaluate := fact.NewTargetEvaluator(newRunner())

		got, err := evaluate(ctx, "target.memory.total")

		assert.Nil(t, got)
		assert.ErrorIs(t, err, context.Canceled)
	})

	for _, test := range []struct {
		key       string
		wantError string
	}{
		{"target.remoteproc[0].missing", "undefined field 'missing'"},
		{"target.remoteproc[1].name", "index out of bounds: 1"},
		{"target.remoteproc[-1].name", "index out of bounds: -1"},
		{"target.remoteproc[invalid].name", "undeclared reference to 'invalid'"},
		{"target.remoteproc[0", "Syntax error: missing ']' at '<EOF>'"},
		{"remoteproc[0].name", "undeclared reference to 'remoteproc'"},
	} {
		t.Run("rejects invalid expression "+test.key, func(t *testing.T) {
			r := newRunner()
			evaluate := fact.NewTargetEvaluator(r)

			got, err := evaluate(t.Context(), test.key)

			assert.ErrorContains(t, err, test.wantError)
			assert.ErrorContains(t, err, `CEL expression "`+test.key+`"`)
			assert.Nil(t, got)
		})
	}
}

func TestFormatScalar(t *testing.T) {
	for _, test := range []struct {
		name  string
		value any
		want  string
	}{
		{"empty string", "", ""},
		{"string", "hello", "hello"},
		{"false", false, "false"},
		{"true", true, "true"},
		{"zero", int64(0), "0"},
		{"negative integer", int64(-4), "-4"},
		{"unsigned integer", uint64(4), "4"},
		{"decimal", 1.5, "1.5"},
	} {
		t.Run("formats "+test.name, func(t *testing.T) {
			evaluate := fact.FormatScalar(func(context.Context, string) (any, error) {
				return test.value, nil
			})

			got, err := evaluate(t.Context(), "target.memory.total")

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}

	for _, test := range []struct {
		name  string
		value any
	}{
		{"object", &expression.CELMemory{Total: 4096}},
		{"list", []string{"sve"}},
		{"map", map[string]any{}},
		{"null", nil},
	} {
		t.Run("rejects "+test.name, func(t *testing.T) {
			evaluate := fact.FormatScalar(func(context.Context, string) (any, error) {
				return test.value, nil
			})

			got, err := evaluate(t.Context(), "target.memory")

			assert.ErrorContains(t, err, "expected a scalar value")
			assert.Empty(t, got)
		})
	}

	t.Run("forwards context and source and preserves evaluation errors", func(t *testing.T) {
		ctx := t.Context()
		source := "target.memory.total"
		var gotContext context.Context
		var gotSource string
		evaluate := fact.FormatScalar(func(ctx context.Context, source string) (any, error) {
			gotContext, gotSource = ctx, source
			return nil, assert.AnError
		})

		got, err := evaluate(ctx, source)

		assert.Equal(t, ctx, gotContext)
		assert.Equal(t, source, gotSource)
		assert.ErrorIs(t, err, assert.AnError)
		assert.Empty(t, got)
	})
}
