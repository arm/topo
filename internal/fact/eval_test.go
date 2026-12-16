package fact_test

import (
	"context"
	"sync"
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewReportEvaluator(t *testing.T) {
	t.Run("evaluates an expression using an existing report", func(t *testing.T) {
		report := &fact.TargetReport{Memory: fact.Memory{TotalKiB: 4096}}
		evaluate := fact.NewReportEvaluator(report)
		want := int64(2048)

		got, err := evaluate(t.Context(), "target.memory.total_kib / 2")

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})
}

func TestNewReportBooleanEvaluator(t *testing.T) {
	for _, test := range []struct {
		name       string
		expression string
		want       bool
		wantError  string
	}{
		{"returns true for a satisfied requirement", "target.memory.total_kib >= 4096", true, ""},
		{"returns false for an unsatisfied requirement", "target.memory.total_kib > 4096", false, ""},
		{"rejects a dynamic type even when its value would be boolean", "target.cpu.size() == 0 ? true : dyn(1)", false, "must return a boolean"},
		{"reports compile errors", "target.memory.missing > 0", false, "compile CEL expression"},
		{"reports evaluation errors", "target.cpu[0].cores > 0", false, "evaluate CEL expression"},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := &fact.TargetReport{Memory: fact.Memory{TotalKiB: 4096}}
			evaluate := fact.NewReportBooleanEvaluator(report)

			got, err := evaluate(test.expression)

			if test.wantError != "" {
				require.ErrorContains(t, err, test.wantError)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, test.want, got)
		})
	}
}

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
		want := int64(2048)

		got, err := evaluate(t.Context(), "target.memory.total_kib / target.cpu[0].cores")

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("supports concurrent evaluations", func(t *testing.T) {
		evaluate := fact.NewTargetEvaluator(newRunner())
		ctx := t.Context()
		var results [8]struct {
			value any
			err   error
		}
		var group sync.WaitGroup

		for i := range results {
			group.Go(func() {
				results[i].value, results[i].err = evaluate(ctx, "target.memory.total_kib")
			})
		}
		group.Wait()

		for _, result := range results {
			require.NoError(t, result.err)
			assert.Equal(t, int64(4096), result.value)
		}
	})

	t.Run("reuses the collected target for later expressions", func(t *testing.T) {
		const memoryKey = "target.memory.total_kib"
		want := int64(4096)
		r := newRunner()
		evaluate := fact.NewTargetEvaluator(r)

		first, firstErr := evaluate(t.Context(), memoryKey)
		clear(r.Commands)
		clear(r.Scripts)
		second, secondErr := evaluate(t.Context(), "target.memory.total_kib / target.cpu[0].cores")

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

		first, firstErr := evaluate(t.Context(), "target.memory.total_kib")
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

		got, err := evaluate(ctx, "target.memory.total_kib")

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

			got, err := evaluate(t.Context(), "target.memory.total_kib")

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}

	for _, test := range []struct {
		name  string
		value any
	}{
		{"object", &schema.Memory{TotalKiB: 4096}},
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
		source := "target.memory.total_kib"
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
