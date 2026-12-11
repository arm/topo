package lscpu_test

import (
	"context"
	"os/exec"
	"testing"

	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/target/lscpu"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lscpuJSON(fields string) string {
	return `{"lscpu": [` + fields + `]}`
}

func TestRead(t *testing.T) {
	t.Run("parses lscpu with clusters", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: lscpuJSON(`
					{"field": "Vendor ID:", "data": "ARM"},
					{"field": "Model name:", "data": "Cortex-A55"},
					{"field": "Core(s) per cluster:", "data": "2"},
					{"field": "Socket(s):", "data": "-"},
					{"field": "Cluster(s):", "data": "1"},
					{"field": "Flags:", "data": "fp asimd"}
				`)},
			},
		}

		got, err := lscpu.Read(context.Background(), r)

		require.NoError(t, err)
		want := []lscpu.CPU{
			{
				Model:    "Cortex-A55",
				Cores:    2,
				Features: []string{"fp", "asimd"},
			},
		}
		assert.Equal(t, want, got)
	})

	t.Run("parses lscpu with sockets", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: lscpuJSON(`
					{"field": "Vendor ID:", "data": "ARM"},
					{"field": "Model name:", "data": "Cortex-A72"},
					{"field": "Core(s) per socket:", "data": "4"},
					{"field": "Socket(s):", "data": "2"},
					{"field": "Flags:", "data": "fp asimd evtstrm"}
				`)},
			},
		}

		got, err := lscpu.Read(context.Background(), r)

		require.NoError(t, err)
		require.Len(t, got, 1)
		want := lscpu.CPU{
			Model:    "Cortex-A72",
			Cores:    8,
			Features: []string{"fp", "asimd", "evtstrm"},
		}
		assert.Equal(t, want, got[0])
	})

	t.Run("parses multiple processors", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: lscpuJSON(`
					{"field": "Vendor ID:", "data": "ARM"},
					{"field": "Model name:", "data": "Cortex-A55"},
					{"field": "Core(s) per socket:", "data": "4"},
					{"field": "Socket(s):", "data": "1"},
					{"field": "Flags:", "data": "fp asimd"},
					{"field": "Model name:", "data": "Cortex-A78"},
					{"field": "Core(s) per socket:", "data": "2"},
					{"field": "Socket(s):", "data": "1"},
					{"field": "Flags:", "data": "fp asimd sve"}
				`)},
			},
		}

		got, err := lscpu.Read(context.Background(), r)

		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, "Cortex-A55", got[0].Model)
		assert.Equal(t, 4, got[0].Cores)
		assert.Equal(t, "Cortex-A78", got[1].Model)
		assert.Equal(t, 2, got[1].Cores)
	})

	t.Run("handles out-of-order results for a single processor", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: lscpuJSON(`
					{"field": "Core(s) per socket:", "data": "4"},
					{"field": "Socket(s):", "data": "1"},
					{"field": "Flags:", "data": "fp asimd"},
					{"field": "Model name:", "data": "Cortex-A55"}
				`)},
			},
		}

		got, err := lscpu.Read(context.Background(), r)

		require.NoError(t, err)
		want := []lscpu.CPU{
			{
				Model:    "Cortex-A55",
				Cores:    4,
				Features: []string{"fp", "asimd"},
			},
		}
		assert.Equal(t, want, got)
	})

	t.Run("returns empty when no model name field", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: lscpuJSON(`
					{"field": "Architecture:", "data": "aarch64"}
				`)},
			},
		}

		got, err := lscpu.Read(context.Background(), r)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("returns error when cores per socket is not a number", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: lscpuJSON(`
					{"field": "Model name:", "data": "Cortex-A55"},
					{"field": "Core(s) per socket:", "data": "abc"},
					{"field": "Socket(s):", "data": "1"}
				`)},
			},
		}

		_, err := lscpu.Read(context.Background(), r)

		assert.Error(t, err)
	})

	t.Run("returns error when lscpu not found", func(t *testing.T) {
		r := &runner.Fake{Commands: map[string]runner.FakeResult{
			"lscpu --json": {Err: exec.ErrNotFound},
		}}

		_, err := lscpu.Read(context.Background(), r)

		assert.ErrorIs(t, err, exec.ErrNotFound)
	})

	t.Run("returns error when lscpu output is invalid JSON", func(t *testing.T) {
		r := &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: "not json"},
			},
		}

		_, err := lscpu.Read(context.Background(), r)

		assert.Error(t, err)
	})
}
