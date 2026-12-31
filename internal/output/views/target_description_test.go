package views_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/output/views"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTargetDescription(t *testing.T) {
	report := fact.TargetReport{
		CPU: []fact.CPU{
			{Name: "Cortex-A55", Cores: 4, Features: []string{"aes", "asimd", "sve"}},
			{Name: "Second CPU", Cores: 1, Features: []string{"aes"}},
		},
		Memory:     fact.Memory{TotalKiB: 8192},
		Remoteproc: []fact.RemoteProcessor{{Name: "m4-control"}, {Name: "dsp-audio"}},
		Vulkan: []fact.VulkanDevice{
			{Name: "Example GPU", Type: "integrated_gpu", VendorID: 0x13b5, DeviceID: 0x12},
			{Name: "Software renderer", Type: "cpu", VendorID: 0x10005, DeviceID: 0},
		},
	}

	t.Run("AsPlain", func(t *testing.T) {
		t.Run("renders the hardware overview", func(t *testing.T) {
			toPrint := views.TargetDescription{Target: report.AsTarget()}
			var out bytes.Buffer
			want := `── CPUs (2) ────────────────────────────────────────────────
 Name:     Cortex-A55  target.cpu[0].name
 Cores:    4  target.cpu[0].cores
 Features: 3 items  target.cpu[0].features
   asimd - Use one Neon instruction to apply the same operation to multiple values in parallel.
   sve   - Write vector loops that adapt to the CPU's vector width.
   … 1 more (use -a to show all)

 Name:     Second CPU  target.cpu[1].name
 Cores:    1  target.cpu[1].cores
 Features: 1 item  target.cpu[1].features
   … 1 more (use -a to show all)

── Memory ──────────────────────────────────────────────────
 Total memory (KiB): 8192  target.memory.total_kib

── Remote processors (2) ───────────────────────────────────
 Name: m4-control  target.remoteproc[0].name

 Name: dsp-audio  target.remoteproc[1].name

── Vulkan devices (2) ──────────────────────────────────────
 Name:        Example GPU  target.vulkan_device[0].name
 Type:        integrated_gpu  target.vulkan_device[0].type
 Vendor ID:   0x13b5  target.vulkan_device[0].vendor_id
 Device ID:   0x0012  target.vulkan_device[0].device_id

 Name:        Software renderer  target.vulkan_device[1].name
 Type:        cpu  target.vulkan_device[1].type
 Vendor ID:   0x10005  target.vulkan_device[1].vendor_id
 Device ID:   0x0000  target.vulkan_device[1].device_id
`

			err := views.Print(toPrint, &out, term.Plain)

			require.NoError(t, err)
			assert.Equal(t, want, out.String())
		})

		t.Run("expanded overview lists undocumented features", func(t *testing.T) {
			toPrint := views.TargetDescription{Target: report.AsTarget(), AllFeatures: true}
			var out bytes.Buffer

			err := views.Print(toPrint, &out, term.Plain)

			require.NoError(t, err)
			assert.Equal(t, 2, strings.Count(out.String(), "   aes\n"))
			assert.NotContains(t, out.String(), "use -a")
		})

		t.Run("shows unavailable when vulkaninfo could not report devices", func(t *testing.T) {
			report := fact.TargetReport{}
			toPrint := views.TargetDescription{Target: report.AsTarget()}

			out, err := toPrint.AsPlain(term.Renderer{})

			require.NoError(t, err)
			assert.Contains(t, out, "Vulkan devices (unavailable)")
			assert.Contains(t, out, "Check that vulkaninfo is installed and working on the target.")
		})

		t.Run("shows zero counts for absent remote processors and Vulkan devices", func(t *testing.T) {
			report := fact.TargetReport{Vulkan: []fact.VulkanDevice{}}
			toPrint := views.TargetDescription{Target: report.AsTarget()}
			var out bytes.Buffer

			err := views.Print(toPrint, &out, term.Plain)

			require.NoError(t, err)
			assert.Contains(t, out.String(), "Remote processors (0)")
			assert.Contains(t, out.String(), "Vulkan devices (0)")
		})
	})

	t.Run("AsJSON", func(t *testing.T) {
		t.Run("always includes complete CPU feature lists", func(t *testing.T) {
			for _, all := range []bool{false, true} {
				toPrint := views.TargetDescription{Target: report.AsTarget(), AllFeatures: all}
				var out bytes.Buffer

				err := views.Print(toPrint, &out, term.JSON)

				require.NoError(t, err)
				assert.JSONEq(t, `{"cpu":[{"name":"Cortex-A55","cores":4,"features":["aes","asimd","sve"]},{"name":"Second CPU","cores":1,"features":["aes"]}],"memory":{"total_kib":8192},"vulkan_device":[
					{"name":"Example GPU","type":"integrated_gpu","vendor_id":5045,"device_id":18},
					{"name":"Software renderer","type":"cpu","vendor_id":65541,"device_id":0}
				],"remoteproc":[{"name":"m4-control"},{"name":"dsp-audio"}]}`, out.String())
			}
		})

		t.Run("includes an empty array when Vulkan discovery finds no devices", func(t *testing.T) {
			report := fact.TargetReport{Vulkan: []fact.VulkanDevice{}}
			description := views.TargetDescription{Target: report.AsTarget()}

			out, err := description.AsJSON()

			require.NoError(t, err)
			assert.JSONEq(t, `{"cpu":[],"memory":{"total_kib":0},"remoteproc":[],"vulkan_device":[]}`, out)
		})

		t.Run("omits unavailable Vulkan data and keeps empty processor and feature arrays", func(t *testing.T) {
			report := fact.TargetReport{CPU: []fact.CPU{{Name: "Unknown"}}}
			toPrint := views.TargetDescription{Target: report.AsTarget()}
			var out bytes.Buffer

			err := views.Print(toPrint, &out, term.JSON)

			require.NoError(t, err)
			assert.JSONEq(t, `{"cpu":[{"name":"Unknown","cores":0,"features":[]}],"memory":{"total_kib":0},"remoteproc":[]}`, out.String())
		})
	})
}
