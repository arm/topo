package fact

import (
	"context"
	"errors"
	"fmt"

	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/ssh"
)

type TargetReport struct {
	CPU        []CPU
	Memory     Memory
	Remoteproc []RemoteProcessor
	Vulkan     []VulkanDevice
}

func (report *TargetReport) AsTarget() *schema.Target {
	processors := make([]schema.CPU, len(report.CPU))
	for i, processor := range report.CPU {
		processors[i] = schema.CPU{
			Name:     processor.Name,
			Cores:    processor.Cores,
			Features: processor.Features,
		}
	}
	remoteProcessors := make([]schema.RemoteProcessor, len(report.Remoteproc))
	for i, processor := range report.Remoteproc {
		remoteProcessors[i] = schema.RemoteProcessor{Name: processor.Name}
	}
	var devices []schema.VulkanDevice
	if report.Vulkan != nil {
		devices = make([]schema.VulkanDevice, len(report.Vulkan))
	}
	for i, device := range report.Vulkan {
		devices[i] = schema.VulkanDevice{
			Name:     device.Name,
			Type:     device.Type,
			VendorID: int64(device.VendorID),
			DeviceID: int64(device.DeviceID),
		}
	}
	return schema.NewTarget(processors, schema.Memory{TotalKiB: report.Memory.TotalKiB}, remoteProcessors, devices)
}

func CollectTargetReport(ctx context.Context, r runner.CommandRunner) (*TargetReport, error) {
	processors, err := CollectCPU(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting cpu: %w", err)
	}
	memory, err := CollectMemory(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting memory: %w", err)
	}
	remoteProcessors, err := CollectRemoteproc(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("collecting remoteproc: %w", err)
	}
	devices, err := CollectVulkan(ctx, r)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, runner.ErrTimeout) || errors.Is(err, ssh.ErrSSH) {
			return nil, fmt.Errorf("collecting vulkan: %w", err)
		}
	}
	return &TargetReport{
		CPU:        processors,
		Memory:     memory,
		Remoteproc: remoteProcessors,
		Vulkan:     devices,
	}, nil
}
