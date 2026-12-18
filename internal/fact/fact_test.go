package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCollectTargetReport(t *testing.T) {
	const remoteprocCommand = "LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name"
	const vulkanInfoCommand = "vulkaninfo -o '/dev/stdout' --vkconfig_output"
	newRunner := func() *runner.Fake {
		return &runner.Fake{
			Commands: map[string]runner.FakeResult{
				"lscpu --json": {Output: `{"lscpu": [
					{"field": "Model name:", "data": "Cortex-A55"},
					{"field": "Core(s) per cluster:", "data": "2"},
					{"field": "Cluster(s):", "data": "1"},
					{"field": "Flags:", "data": "asimd aes"}
				]}`},
				"cat '/proc/meminfo'": {Output: "MemTotal: 8192 kB\n"},
			},
			Scripts: map[string]runner.FakeResult{
				remoteprocCommand: {Output: "/sys/class/remoteproc/remoteproc0/name:Cortex M4\n"},
			},
		}
	}

	t.Run("combines provider results into a typed target", func(t *testing.T) {
		r := newRunner()
		want := &fact.TargetReport{
			CPU:        []fact.CPU{{Name: "Cortex-A55", Cores: 2, Features: []string{"asimd", "aes"}}},
			Memory:     fact.Memory{TotalKiB: 8192},
			Remoteproc: []fact.RemoteProcessor{{Name: "Cortex M4"}},
		}

		got, err := fact.CollectTargetReport(t.Context(), r)

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("includes Vulkan devices when available", func(t *testing.T) {
		r := newRunner()
		r.Commands[vulkanInfoCommand] = runner.FakeResult{Output: `{"Device Properties and Extensions": {
			"GPU0": {"VkPhysicalDeviceProperties": {
				"deviceName": "Example GPU", "deviceType": "PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU",
				"vendorID": "0x13b5", "deviceID": "0x12"
			}}
		}}`}

		report, err := fact.CollectTargetReport(t.Context(), r)

		require.NoError(t, err)
		assert.Equal(t, []fact.VulkanDevice{
			{Name: "Example GPU", Type: "integrated_gpu", VendorID: 0x13b5, DeviceID: 0x12},
		}, report.Vulkan)
	})

	t.Run("propagates a timeout during optional discovery", func(t *testing.T) {
		r := newRunner()
		r.Commands[vulkanInfoCommand] = runner.FakeResult{Err: runner.ErrTimeout}

		_, err := fact.CollectTargetReport(t.Context(), r)

		assert.ErrorIs(t, err, runner.ErrTimeout)
	})

	for _, test := range []struct {
		provider string
		command  string
		shell    bool
	}{
		{provider: "cpu", command: "lscpu --json"},
		{provider: "memory", command: "cat '/proc/meminfo'"},
		{provider: "remoteproc", command: remoteprocCommand, shell: true},
	} {
		t.Run("returns no target when "+test.provider+" fails", func(t *testing.T) {
			r := newRunner()
			responses := r.Commands
			if test.shell {
				responses = r.Scripts
			}
			responses[test.command] = runner.FakeResult{Err: assert.AnError}

			got, err := fact.CollectTargetReport(t.Context(), r)

			assert.Nil(t, got)
			assert.ErrorIs(t, err, assert.AnError)
			assert.ErrorContains(t, err, "collecting "+test.provider)
		})
	}
}

func TestTargetReport(t *testing.T) {
	t.Run("AsTarget", func(t *testing.T) {
		t.Run("preserves the public target fields and value types", func(t *testing.T) {
			report := &fact.TargetReport{
				CPU:        []fact.CPU{{Name: "Cortex-A55", Cores: 4, Features: []string{"asimd", "sve"}}},
				Memory:     fact.Memory{TotalKiB: 4096},
				Remoteproc: []fact.RemoteProcessor{{Name: "m4-control"}},
				Vulkan:     []fact.VulkanDevice{{Name: "Example GPU", Type: "integrated_gpu", VendorID: 0x13b5, DeviceID: 0xffffffff}},
			}
			want := &schema.Target{
				CPU: []schema.CPU{{
					Name:     "Cortex-A55",
					Cores:    4,
					Features: []string{"asimd", "sve"},
				}},
				Memory:       schema.Memory{TotalKiB: 4096},
				Remoteproc:   []schema.RemoteProcessor{{Name: "m4-control"}},
				VulkanDevice: []schema.VulkanDevice{{Name: "Example GPU", Type: "integrated_gpu", VendorID: 0x13b5, DeviceID: 0xffffffff}},
			}

			got := report.AsTarget()

			assert.Equal(t, want, got)
		})
	})
}
