package views_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/arm/topo/internal/expression"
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
		Memory:     fact.Memory{Total: 8192},
		Remoteproc: []fact.RemoteProcessor{{Name: "m4-control"}, {Name: "dsp-audio"}},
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
 Total memory (KiB): 8192  target.memory.total

── Remote processors (2) ───────────────────────────────────
 Name: m4-control  target.remoteproc[0].name

 Name: dsp-audio  target.remoteproc[1].name
`

			err := views.Print(toPrint, &out, term.Plain)

			require.NoError(t, err)
			assert.Equal(t, want, out.String())
		})

		t.Run("each displayed path evaluates to the corresponding fact in CEL", func(t *testing.T) {
			toPrint := views.TargetDescription{Target: report.AsTarget()}
			var out bytes.Buffer
			want := map[string]any{
				"target.cpu[0].name":        "Cortex-A55",
				"target.cpu[0].cores":       int64(4),
				"target.cpu[0].features":    []string{"aes", "asimd", "sve"},
				"target.cpu[1].name":        "Second CPU",
				"target.cpu[1].cores":       int64(1),
				"target.cpu[1].features":    []string{"aes"},
				"target.memory.total":       int64(8192),
				"target.remoteproc[0].name": "m4-control",
				"target.remoteproc[1].name": "dsp-audio",
			}

			err := views.Print(toPrint, &out, term.Plain)

			require.NoError(t, err)
			got := make(map[string]any)
			for line := range strings.SplitSeq(out.String(), "\n") {
				if _, suffix, ok := strings.Cut(line, "  target."); ok {
					path := "target." + suffix
					value, err := expression.Evaluate(path, toPrint.Target)
					require.NoError(t, err, path)
					got[path] = value
				}
			}
			assert.Equal(t, want, got)
		})

		t.Run("expanded overview lists undocumented features", func(t *testing.T) {
			toPrint := views.TargetDescription{Target: report.AsTarget(), AllFeatures: true}
			var out bytes.Buffer

			err := views.Print(toPrint, &out, term.Plain)

			require.NoError(t, err)
			assert.Equal(t, 2, strings.Count(out.String(), "   aes\n"))
			assert.NotContains(t, out.String(), "use -a")
		})

		t.Run("shows a zero count when there are no remote processors", func(t *testing.T) {
			report := fact.TargetReport{CPU: []fact.CPU{{Name: "Unknown"}}}
			toPrint := views.TargetDescription{Target: report.AsTarget()}
			var out bytes.Buffer

			err := views.Print(toPrint, &out, term.Plain)

			require.NoError(t, err)
			assert.Contains(t, out.String(), "Remote processors (0)")
		})
	})

	t.Run("AsJSON", func(t *testing.T) {
		t.Run("always includes complete CPU feature lists", func(t *testing.T) {
			for _, all := range []bool{false, true} {
				toPrint := views.TargetDescription{Target: report.AsTarget(), AllFeatures: all}
				var out bytes.Buffer

				err := views.Print(toPrint, &out, term.JSON)

				require.NoError(t, err)
				assert.JSONEq(t, `{"cpu":[{"name":"Cortex-A55","cores":4,"features":["aes","asimd","sve"]},{"name":"Second CPU","cores":1,"features":["aes"]}],"memory":{"total":8192},"remoteproc":[{"name":"m4-control"},{"name":"dsp-audio"}]}`, out.String())
			}
		})

		t.Run("renders empty feature and remote processor lists as arrays", func(t *testing.T) {
			report := fact.TargetReport{CPU: []fact.CPU{{Name: "Unknown"}}}
			toPrint := views.TargetDescription{Target: report.AsTarget()}
			var out bytes.Buffer

			err := views.Print(toPrint, &out, term.JSON)

			require.NoError(t, err)
			assert.JSONEq(t, `{"cpu":[{"name":"Unknown","cores":0,"features":[]}],"memory":{"total":0},"remoteproc":[]}`, out.String())
		})
	})
}
