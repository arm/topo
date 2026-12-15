package fact_test

import (
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func vulkanRunner(output string) *runner.Fake {
	return &runner.Fake{Commands: map[string]runner.FakeResult{
		"vulkaninfo -o '/dev/stdout' --vkconfig_output": {Output: output},
	}}
}

func TestCollectVulkan(t *testing.T) {
	t.Run("returns devices in GPU index order", func(t *testing.T) {
		const output = `{"Device Properties and Extensions": {
			"GPU1": {"VkPhysicalDeviceProperties": {
				"deviceName": "Software renderer",
				"deviceType": "PHYSICAL_DEVICE_TYPE_CPU",
				"vendorID": "0x10005",
				"deviceID": "0x0000"
			}},
			"GPU0": {"VkPhysicalDeviceProperties": {
				"deviceName": "Example GPU",
				"deviceType": "PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU",
				"vendorID": "0x13b5",
				"deviceID": "0xffffffff"
			}}
		}}`

		devices, err := fact.CollectVulkan(t.Context(), vulkanRunner(output))

		require.NoError(t, err)
		assert.Equal(t, []fact.VulkanDevice{
			{Name: "Example GPU", Type: "integrated_gpu", VendorID: 0x13b5, DeviceID: 0xffffffff},
			{Name: "Software renderer", Type: "cpu", VendorID: 0x10005, DeviceID: 0},
		}, devices)
	})

	t.Run("accepts a fully qualified Vulkan device type", func(t *testing.T) {
		const output = `{"Device Properties and Extensions": {
			"GPU0": {"VkPhysicalDeviceProperties": {
				"deviceName": "CPU",
				"deviceType": "VK_PHYSICAL_DEVICE_TYPE_CPU",
				"vendorID": "0",
				"deviceID": "0"
			}}
		}}`

		devices, err := fact.CollectVulkan(t.Context(), vulkanRunner(output))

		require.NoError(t, err)
		require.Len(t, devices, 1)
		assert.Equal(t, "cpu", devices[0].Type)
	})

	t.Run("returns an empty list when no devices are reported", func(t *testing.T) {
		const output = `{"Device Properties and Extensions": {}}`

		devices, err := fact.CollectVulkan(t.Context(), vulkanRunner(output))

		require.NoError(t, err)
		assert.Equal(t, []fact.VulkanDevice{}, devices)
	})

	t.Run("rejects empty stdout", func(t *testing.T) {
		devices, err := fact.CollectVulkan(t.Context(), vulkanRunner(""))

		assert.ErrorContains(t, err, "invalid vulkaninfo JSON")
		assert.Nil(t, devices)
	})

	t.Run("rejects an unexpected device type prefix", func(t *testing.T) {
		const output = `{"Device Properties and Extensions": {
			"GPU0": {"VkPhysicalDeviceProperties": {
				"deviceName": "CPU",
				"deviceType": "DEVICE_TYPE_CPU"
			}}
		}}`

		devices, err := fact.CollectVulkan(t.Context(), vulkanRunner(output))

		assert.ErrorContains(t, err, "failed to parse deviceType")
		assert.Nil(t, devices)
	})

	t.Run("rejects a device ID larger than 32 bits", func(t *testing.T) {
		const output = `{"Device Properties and Extensions": {
			"GPU0": {"VkPhysicalDeviceProperties": {
				"deviceName": "CPU",
				"deviceType": "PHYSICAL_DEVICE_TYPE_CPU",
				"vendorID": "0",
				"deviceID": "0x100000000"
			}}
		}}`

		devices, err := fact.CollectVulkan(t.Context(), vulkanRunner(output))

		assert.ErrorContains(t, err, "failed to parse deviceID")
		assert.Nil(t, devices)
	})
}
