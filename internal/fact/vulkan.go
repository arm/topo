package fact

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/arm/topo/internal/runner"
)

type VulkanDevice struct {
	Name     string
	Type     string
	VendorID uint32
	DeviceID uint32
}

const (
	vkConfigDeviceTypePrefix = "PHYSICAL_DEVICE_TYPE_"
	vulkanEnumPrefix         = "VK_"
)

type vkConfigReport struct {
	GPUs map[string]vkConfigDevice `json:"Device Properties and Extensions"`
}

type vkConfigDevice struct {
	Properties vkConfigDeviceProperties `json:"VkPhysicalDeviceProperties"`
}

type vkConfigDeviceProperties struct {
	Name     string `json:"deviceName"`
	Type     string `json:"deviceType"`
	VendorID string `json:"vendorID"`
	DeviceID string `json:"deviceID"`
}

func CollectVulkan(ctx context.Context, r runner.CommandRunner) ([]VulkanDevice, error) {
	stdout, _, err := r.Run(ctx, "vulkaninfo", "-o", "/dev/stdout", "--vkconfig_output")
	if err != nil {
		return nil, err
	}

	var report vkConfigReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		return nil, fmt.Errorf("invalid vulkaninfo JSON on stdout: %w", err)
	}
	if report.GPUs == nil {
		return nil, fmt.Errorf("vulkaninfo JSON is missing the device section")
	}
	devices := make([]VulkanDevice, len(report.GPUs))
	for i := range devices {
		key := fmt.Sprintf("GPU%d", i)
		gpu, ok := report.GPUs[key]
		if !ok {
			return nil, fmt.Errorf("failed to find %s in vulkaninfo output", key)
		}
		properties := gpu.Properties
		if properties.Name == "" {
			return nil, fmt.Errorf("failed to read deviceName for %s", key)
		}
		enum := strings.TrimPrefix(properties.Type, vulkanEnumPrefix)
		deviceType, ok := strings.CutPrefix(enum, vkConfigDeviceTypePrefix)
		if !ok || deviceType == "" {
			return nil, fmt.Errorf("failed to parse deviceType %q for %s", properties.Type, key)
		}
		vendorID, err := strconv.ParseUint(properties.VendorID, 0, 32)
		if err != nil {
			return nil, fmt.Errorf("failed to parse vendorID for %s: %w", key, err)
		}
		deviceID, err := strconv.ParseUint(properties.DeviceID, 0, 32)
		if err != nil {
			return nil, fmt.Errorf("failed to parse deviceID for %s: %w", key, err)
		}
		devices[i] = VulkanDevice{
			Name:     properties.Name,
			Type:     strings.ToLower(deviceType),
			VendorID: uint32(vendorID),
			DeviceID: uint32(deviceID),
		}
	}
	return devices, nil
}
