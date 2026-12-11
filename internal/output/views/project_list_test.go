package views_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/output/views"
	"github.com/arm/topo/internal/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectList(t *testing.T) {
	t.Run("uses expression when requirement description is absent", func(t *testing.T) {
		requirement := catalog.Requirement{Expression: "true"}
		for _, checked := range []bool{false, true} {
			projects := views.ProjectList{{Project: catalog.Project{Requirements: []catalog.Requirement{requirement}}}}
			want := "Requirements:\n    true\n"
			if checked {
				projects[0].CheckedRequirements = []catalog.RequirementWithCompatibility{{
					Requirement: requirement, Compatibility: catalog.CompatibilitySupported,
				}}
				want = "Requirements:\n    ✓ true\n"
			}

			plain, err := projects.AsPlain(term.NewPalette(false))

			require.NoError(t, err)
			assert.Contains(t, plain, want)
		}
	})

	t.Run("reports requirement errors in JSON", func(t *testing.T) {
		requirement := catalog.Requirement{Description: new("CPU support"), Expression: "target."}
		projects := views.ProjectList{{
			Project:       catalog.Project{Name: "broken", Requirements: []catalog.Requirement{requirement}},
			Compatibility: catalog.CompatibilityError,
			CheckedRequirements: []catalog.RequirementWithCompatibility{{
				Requirement: requirement, Compatibility: catalog.CompatibilityError, Error: "invalid expression",
			}},
		}}

		encoded, jsonErr := projects.AsJSON()

		require.NoError(t, jsonErr)
		var decoded []struct {
			CheckedRequirements []catalog.RequirementWithCompatibility `json:"checked_requirements"`
		}
		require.NoError(t, json.Unmarshal([]byte(encoded), &decoded))
		require.Len(t, decoded, 1)
		assert.Equal(t, projects[0].CheckedRequirements, decoded[0].CheckedRequirements)
	})

	t.Run("reports requirement errors in plain text", func(t *testing.T) {
		requirement := catalog.Requirement{Description: new("CPU support"), Expression: "target."}
		projects := views.ProjectList{{
			Project:       catalog.Project{Name: "broken", Requirements: []catalog.Requirement{requirement}},
			Compatibility: catalog.CompatibilityError,
			CheckedRequirements: []catalog.RequirementWithCompatibility{{
				Requirement: requirement, Compatibility: catalog.CompatibilityError, Error: "invalid expression",
			}},
		}}

		var outBuf bytes.Buffer
		err := views.Print(projects, &outBuf, term.Plain)

		require.NoError(t, err)
		assert.Contains(t, outBuf.String(), "! broken")
		assert.Contains(t, outBuf.String(), `! CPU support
      Error: invalid expression`)
	})

	t.Run("prints legacy features without a target", func(t *testing.T) {
		projects := views.ProjectList{{Project: catalog.Project{
			Name: "legacy", URL: "url.git", Features: []string{"SVE", "NEON"},
		}}}
		var outBuf bytes.Buffer

		err := views.Print(projects, &outBuf, term.Plain)

		require.NoError(t, err)
		assert.Equal(t, `legacy
  Clone:
    topo clone url.git
  Features:
    SVE
    NEON

`, outBuf.String())
	})

	t.Run("prints each requirement result even after a failed requirement", func(t *testing.T) {
		project := catalog.Project{Name: "mixed", URL: "url.git", Requirements: []catalog.Requirement{
			{Description: new("Missing capability"), Expression: "false"},
			{Description: new("Available capability"), Expression: "true"},
		}}
		evaluate := func(name string) (any, error) {
			return map[string]any{
				"cpu": []target.CPU{}, "memory": target.Memory{}, "remoteproc": []target.RemoteProcessor{},
			}[name], nil
		}
		var outBuf bytes.Buffer

		projects := catalog.AnnotateCompatibility(evaluate, []catalog.Project{project})
		err := views.Print(views.ProjectList(projects), &outBuf, term.Plain)

		require.NoError(t, err)
		assert.Equal(t, "✗ mixed\n  Clone:\n    topo clone url.git\n  Requirements:\n    ✗ Missing capability\n    ✓ Available capability\n\n", outBuf.String())
	})

	t.Run("prints multiple items correctly", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name:        "name-of-project",
					Description: "blah blah blah",
					URL:         "url.git",
					Ref:         "main",
				},
			},
			{
				Project: catalog.Project{
					Name:        "name-of-other-project",
					Description: "blah blah blah",
					URL:         "url.git",
					Ref:         "main",
				},
			},
		}

		var outBuf bytes.Buffer

		err := views.Print(
			views.ProjectList(projects),
			&outBuf,
			term.Plain,
		)
		require.NoError(t, err)

		want := `name-of-project
  Clone:
    topo clone url.git#main

  blah blah blah

name-of-other-project
  Clone:
    topo clone url.git#main

  blah blah blah

`
		assert.Equal(t, want, outBuf.String())
	})

	t.Run("ignores requirements when none present", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name:        "name-of-project",
					Description: "blah blah blah",
					URL:         "url.git",
					Ref:         "main",
				},
			},
		}

		var outBuf bytes.Buffer

		err := views.Print(
			views.ProjectList(projects),
			&outBuf,
			term.Plain,
		)
		require.NoError(t, err)

		want := `name-of-project
  Clone:
    topo clone url.git#main

  blah blah blah

`
		assert.Equal(t, want, outBuf.String())
	})

	t.Run("includes requirement descriptions when present", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name:         "name-of-project",
					Description:  "blah blah blah",
					Requirements: []catalog.Requirement{{Description: new("walnut"), Expression: "true"}, {Description: new("almond"), Expression: "true"}},
					URL:          "url.git",
					Ref:          "main",
				},
			},
		}

		var outBuf bytes.Buffer

		err := views.Print(
			views.ProjectList(projects),
			&outBuf,
			term.Plain,
		)
		require.NoError(t, err)

		want := `name-of-project
  Clone:
    topo clone url.git#main
  Requirements:
    walnut
    almond

  blah blah blah

`
		assert.Equal(t, want, outBuf.String())
	})

	t.Run("correctly wraps long descriptions", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name:         "name-of-project",
					Description:  "This sentence exists purely to verify that text wrapping behaves correctly when the content is long enough to span multiple lines.",
					Requirements: []catalog.Requirement{{Description: new("walnut"), Expression: "true"}, {Description: new("almond"), Expression: "true"}},
					URL:          "url.git",
					Ref:          "main",
				},
			},
		}

		var outBuf bytes.Buffer

		err := views.Print(
			views.ProjectList(projects),
			&outBuf,
			term.Plain,
		)
		require.NoError(t, err)

		want := `name-of-project
  Clone:
    topo clone url.git#main
  Requirements:
    walnut
    almond

  This sentence exists purely to verify that text wrapping behaves correctly
  when the content is long enough to span multiple lines.

`
		assert.Equal(t, want, outBuf.String())
	})

	t.Run("correctly splits paragraphs in the description", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name:         "name-of-project",
					Description:  "blah blah blah\n\nblah blah blah",
					Requirements: []catalog.Requirement{{Description: new("walnut"), Expression: "true"}, {Description: new("almond"), Expression: "true"}},
					URL:          "url.git",
					Ref:          "main",
				},
			},
		}

		var outBuf bytes.Buffer

		err := views.Print(
			views.ProjectList(projects),
			&outBuf,
			term.Plain,
		)
		require.NoError(t, err)

		want := `name-of-project
  Clone:
    topo clone url.git#main
  Requirements:
    walnut
    almond

  blah blah blah

  blah blah blah

`
		assert.Equal(t, want, outBuf.String())
	})

	t.Run("omits ref from clone command when ref is empty", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name: "name-of-project",
					URL:  "url.git",
				},
			},
		}

		var outBuf bytes.Buffer

		err := views.Print(
			views.ProjectList(projects),
			&outBuf,
			term.Plain,
		)
		require.NoError(t, err)

		want := `name-of-project
  Clone:
    topo clone url.git

`
		assert.Equal(t, want, outBuf.String())
	})

	t.Run("correctly prints json", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name:         "name-of-project",
					Description:  "blah blah blah\n\nblah blah blah",
					Requirements: []catalog.Requirement{{Description: new("walnut"), Expression: "true"}, {Description: new("almond"), Expression: "true"}},
					URL:          "url.git",
					Ref:          "main",
				},
			},
		}

		var outBuf bytes.Buffer

		err := views.Print(
			views.ProjectList(projects),
			&outBuf,
			term.JSON,
		)
		require.NoError(t, err)

		var got any
		require.NoError(t, json.Unmarshal(outBuf.Bytes(), &got))

		want := []any{
			map[string]any{
				"name":        "name-of-project",
				"description": "blah blah blah\n\nblah blah blah",
				"features":    nil,
				"requirements": []any{
					map[string]any{"description": "walnut", "expression": "true"},
					map[string]any{"description": "almond", "expression": "true"},
				},
				"url": "url.git",
				"ref": "main",
			},
		}

		assert.Equal(t, want, got)
	})

	t.Run("prints compatibility marker when supported = true", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name: "name-of-project",
					URL:  "url.git",
					Ref:  "main",
				},
				Compatibility: catalog.CompatibilitySupported,
			},
		}

		var outBuf bytes.Buffer
		err := views.Print(views.ProjectList(projects), &outBuf, term.Plain)
		require.NoError(t, err)

		assert.Equal(t, "✓ name-of-project\n  Clone:\n    topo clone url.git#main\n\n", outBuf.String())
	})

	t.Run("prints compatibility marker if project is compatible and vice versa", func(t *testing.T) {
		compatibleProject := catalog.ProjectWithCompatibility{
			Project:       catalog.Project{Name: "lasagne"},
			Compatibility: catalog.CompatibilitySupported,
		}
		incompatibleProject := catalog.ProjectWithCompatibility{
			Project:       catalog.Project{Name: "spaghetti"},
			Compatibility: catalog.CompatibilityUnsupported,
		}
		projects := []catalog.ProjectWithCompatibility{compatibleProject, incompatibleProject}

		var outBuf bytes.Buffer
		err := views.Print(views.ProjectList(projects), &outBuf, term.Plain)
		require.NoError(t, err)

		assert.Contains(t, outBuf.String(), "✓ lasagne")
		assert.Contains(t, outBuf.String(), "✗ spaghetti")
	})

	t.Run("json includes compatibility marker if project is compatible and vice versa", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name: "lasagne",
					URL:  "url.git",
					Ref:  "main",
				},
				Compatibility: catalog.CompatibilitySupported,
			},
			{
				Project: catalog.Project{
					Name: "spaghetti",
					URL:  "url.git",
					Ref:  "main",
				},
				Compatibility: catalog.CompatibilityUnsupported,
			},
		}

		var outBuf bytes.Buffer
		err := views.Print(views.ProjectList(projects), &outBuf, term.JSON)
		require.NoError(t, err)

		var got any
		require.NoError(t, json.Unmarshal(outBuf.Bytes(), &got))

		want := []any{
			map[string]any{
				"name":          "lasagne",
				"description":   "",
				"features":      nil,
				"url":           "url.git",
				"ref":           "main",
				"compatibility": "supported",
			},
			map[string]any{
				"name":          "spaghetti",
				"description":   "",
				"features":      nil,
				"url":           "url.git",
				"ref":           "main",
				"compatibility": "unsupported",
			},
		}

		assert.Equal(t, want, got)
	})

	t.Run("json omits compatibility when not present", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name: "name-of-project",
					URL:  "url.git",
					Ref:  "main",
				},
			},
		}

		var outBuf bytes.Buffer
		err := views.Print(views.ProjectList(projects), &outBuf, term.JSON)
		require.NoError(t, err)

		var got any
		require.NoError(t, json.Unmarshal(outBuf.Bytes(), &got))

		want := []any{
			map[string]any{
				"name":        "name-of-project",
				"description": "",
				"features":    nil,
				"url":         "url.git",
				"ref":         "main",
			},
		}

		assert.Equal(t, want, got)
	})
}
