package schema

// Target is the shared field schema for describe output and target expressions.
type Target struct {
	CPU          []CPU             `json:"cpu"`
	Memory       Memory            `json:"memory"`
	Remoteproc   []RemoteProcessor `json:"remoteproc"`
	VulkanDevice []VulkanDevice    `json:"vulkan_device"`
}

func NewTarget(cpus []CPU, memory Memory, remoteproc []RemoteProcessor, vulkanDevices []VulkanDevice) *Target {
	for i := range cpus {
		cpus[i].Features = emptyIfNil(cpus[i].Features)
	}
	return &Target{
		CPU:          emptyIfNil(cpus),
		Memory:       memory,
		Remoteproc:   emptyIfNil(remoteproc),
		VulkanDevice: emptyIfNil(vulkanDevices),
	}
}

func emptyIfNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

type CPU struct {
	Name     string   `json:"name"`
	Cores    int      `json:"cores"`
	Features []string `json:"features"`
}

type Memory struct {
	TotalKiB int64 `json:"total_kib"`
}

type RemoteProcessor struct {
	Name string `json:"name"`
}

type VulkanDevice struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	VendorID int64  `json:"vendor_id"`
	DeviceID int64  `json:"device_id"`
}
