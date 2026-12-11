package target_test

import (
	"context"
	"testing"

	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoteprocProvider(t *testing.T) {
	const probe = "LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name"

	t.Run("reports distinct devices with duplicate names and gaps in numbering", func(t *testing.T) {
		r := &runner.Fake{Scripts: map[string]runner.FakeResult{
			probe: {
				Output: `/sys/class/remoteproc/remoteproc2/name:Cortex M4
/sys/class/remoteproc/remoteproc7/name:Cortex M4
`,
			},
		}}
		want := []target.RemoteProcessor{{Name: "Cortex M4"}, {Name: "Cortex M4"}}

		got, err := (target.RemoteprocProvider{}).Facts(context.Background(), r)

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("returns empty when sysfs is unavailable", func(t *testing.T) {
		r := &runner.Fake{Scripts: map[string]runner.FakeResult{
			probe: {Err: assert.AnError, Stderr: "grep: /sys/class/remoteproc/*/name: No such file or directory\n"},
		}}

		got, err := (target.RemoteprocProvider{}).Facts(context.Background(), r)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("rejects duplicate device keys", func(t *testing.T) {
		r := &runner.Fake{Scripts: map[string]runner.FakeResult{
			probe: {
				Output: "/sys/class/remoteproc/remoteproc2/name:Cortex M4\n/sys/class/remoteproc/remoteproc2/name:Cortex M55\n",
			},
		}}

		got, err := (target.RemoteprocProvider{}).Facts(context.Background(), r)

		require.ErrorContains(t, err, "duplicate remoteproc fact key")
		assert.Nil(t, got)
	})

	t.Run("rejects an empty name", func(t *testing.T) {
		r := &runner.Fake{Scripts: map[string]runner.FakeResult{
			probe: {Output: "/sys/class/remoteproc/remoteproc2/name: "},
		}}

		_, err := (target.RemoteprocProvider{}).Facts(context.Background(), r)

		assert.ErrorContains(t, err, "empty remoteproc name")
	})

	t.Run("propagates probe errors", func(t *testing.T) {
		r := &runner.Fake{Scripts: map[string]runner.FakeResult{
			probe: {Err: assert.AnError, Stderr: "Permission denied"},
		}}

		_, err := (target.RemoteprocProvider{}).Facts(context.Background(), r)

		assert.ErrorIs(t, err, assert.AnError)
	})
}

func TestRemoteprocNames(t *testing.T) {
	t.Run("returns names in processor order", func(t *testing.T) {
		processors := []target.RemoteProcessor{
			{Name: "Cortex M4"},
			{Name: "Cortex M55"},
		}

		got := target.RemoteprocNames(processors)

		assert.Equal(t, []string{"Cortex M4", "Cortex M55"}, got)
	})
}
