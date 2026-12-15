package schema_test

import (
	"testing"

	"github.com/arm/topo/internal/fact/schema"
	"github.com/stretchr/testify/assert"
)

func TestNewTarget(t *testing.T) {
	t.Run("normalizes nil processor and device lists", func(t *testing.T) {
		got := schema.NewTarget(nil, schema.Memory{}, nil, nil)

		assert.Equal(t, &schema.Target{CPU: []schema.CPU{}, Remoteproc: []schema.RemoteProcessor{}, VulkanDevice: []schema.VulkanDevice{}}, got)
	})

	t.Run("normalizes missing features on each CPU", func(t *testing.T) {
		cpus := []schema.CPU{{}, {Features: []string{"sve"}}, {}}

		got := schema.NewTarget(cpus, schema.Memory{}, nil, nil)

		assert.Equal(t, []schema.CPU{
			{Features: []string{}},
			{Features: []string{"sve"}},
			{Features: []string{}},
		}, got.CPU)
	})
}
