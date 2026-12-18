package views_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/output/views"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectList(t *testing.T) {
	t.Run("uses expression when requirement description is absent", func(t *testing.T) {
		requirement := catalog.Requirement{Expression: "{{ true }}"}
		for _, checked := range []bool{false, true} {
			projects := views.ProjectList{{Project: catalog.Project{Requirements: []catalog.Requirement{requirement}}}}
			want := "Requirements:\n  {{ true }}\n"
			if checked {
				projects[0].CheckedRequirements = []catalog.RequirementWithCompatibility{{
					Requirement: requirement, Compatibility: catalog.CompatibilitySupported,
				}}
				want = "Requirements:\n  ✓ {{ true }}\n"
			}

			plain, err := projects.AsPlain(term.Palette{})

			require.NoError(t, err)
			assert.Contains(t, plain, want)
		}
	})

	t.Run("reports requirement errors in JSON", func(t *testing.T) {
		requirement := catalog.Requirement{Description: new("CPU support"), Expression: "{{ target. }}"}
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
		requirement := catalog.Requirement{Description: new("CPU support"), Expression: "{{ target. }}"}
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
		assert.True(t, strings.HasPrefix(outBuf.String(), "broken\n\nRequirements:"))
		assert.Contains(t, outBuf.String(), `! CPU support
    Error: invalid expression`)
	})

	t.Run("indents every line of a requirement error without changing caret alignment", func(t *testing.T) {
		requirement := catalog.Requirement{Description: new("CPU support"), Expression: "{{ target. }}"}
		projects := views.ProjectList{{
			Project: catalog.Project{Name: "broken", Requirements: []catalog.Requirement{requirement}},
			CheckedRequirements: []catalog.RequirementWithCompatibility{{
				Requirement: requirement, Compatibility: catalog.CompatibilityError,
				Error: "invalid expression\n | target.\n | .......^",
			}},
		}}

		plain, err := projects.AsPlain(term.Palette{})

		require.NoError(t, err)
		assert.Contains(t, plain, "  ! CPU support\n    Error: invalid expression\n     | target.\n     | .......^\n")
	})

	t.Run("prints legacy features without a target", func(t *testing.T) {
		projects := views.ProjectList{{Project: catalog.Project{
			Name: "legacy", URL: "url.git", Features: []string{"SVE", "NEON"},
		}}}
		var outBuf bytes.Buffer

		err := views.Print(projects, &outBuf, term.Plain)

		require.NoError(t, err)
		assert.Equal(t, `legacy

Features:
  SVE
  NEON

Clone:
  topo clone url.git
`, outBuf.String())
	})

	t.Run("prints each requirement result even after a failed requirement", func(t *testing.T) {
		project := catalog.Project{Name: "mixed", URL: "url.git", Requirements: []catalog.Requirement{
			{Description: new("Missing capability"), Expression: "{{ false }}"},
			{Description: new("Available capability"), Expression: "{{ true }}"},
		}}
		var outBuf bytes.Buffer

		projects := catalog.AnnotateRequirementsCompatibility(&fact.TargetReport{}, []catalog.Project{project})
		err := views.Print(views.ProjectList(projects), &outBuf, term.Plain)

		require.NoError(t, err)
		assert.Equal(t, `mixed

Requirements:
  ✗ Missing capability
  ✓ Available capability

Clone:
  topo clone url.git
`, outBuf.String())
	})

	t.Run("separates projects and preserves pinned clone commands", func(t *testing.T) {
		projects := views.ProjectList{
			{Project: catalog.Project{Name: "Hello World", Description: "A minimal app.\n", URL: "hello.git", Ref: "main"}},
			{Project: catalog.Project{
				Name: "Benchmark", Description: "Compare processors.", URL: "benchmark.git",
				Requirements: []catalog.Requirement{{Description: new("Supports NEON")}, {Description: new("Supports SVE")}},
			}},
		}

		got, err := projects.AsPlain(term.Palette{})

		require.NoError(t, err)
		assert.Equal(t, `Hello World

A minimal app.

Clone:
  topo clone hello.git#main

`+strings.Repeat("─", 68)+`

Benchmark

Compare processors.

Requirements:
  Supports NEON
  Supports SVE

Clone:
  topo clone benchmark.git
`, got)
	})

	t.Run("wraps descriptions and preserves paragraph breaks", func(t *testing.T) {
		projects := views.ProjectList{{Project: catalog.Project{
			Name: "Demo", URL: "demo.git",
			Description: "This sentence exists\npurely to verify that text wrapping behaves correctly when the content is long enough to span multiple lines.\n\nSecond paragraph.\n- One\n- Two",
		}}}

		got, err := projects.AsPlain(term.Palette{})

		require.NoError(t, err)
		assert.Equal(t, `Demo

This sentence exists purely to verify that text wrapping behaves
correctly when the content is long enough to span multiple lines.

Second paragraph.
- One
- Two

Clone:
  topo clone demo.git
`, got)
	})

	t.Run("uses describe palette for labels, dividers and repository links", func(t *testing.T) {
		const url = "https://example.com/demo.git"
		palette := term.Palette{EnableColors: true, EnableHyperlinks: true}
		projects := views.ProjectList{
			{Project: catalog.Project{Name: "Demo", URL: url, Ref: "main"}},
			{Project: catalog.Project{Name: "Other", URL: url}},
		}

		got, err := projects.AsPlain(palette)

		require.NoError(t, err)
		assert.Contains(t, got, palette.Color(term.Bold, "Demo"))
		assert.Contains(t, got, palette.Color(term.Gray, "Clone:")+"\n  topo clone "+palette.Link(url, url)+palette.Color(term.Dim, "#main"))
		assert.Contains(t, got, palette.Color(term.Dim, strings.Repeat("─", 68)))
	})

	t.Run("prints nothing for an empty catalog", func(t *testing.T) {
		got, err := views.ProjectList{}.AsPlain(term.Palette{})

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("correctly prints json", func(t *testing.T) {
		projects := []catalog.ProjectWithCompatibility{
			{
				Project: catalog.Project{
					Name:         "name-of-project",
					Description:  "blah blah blah\n\nblah blah blah",
					Requirements: []catalog.Requirement{{Description: new("walnut"), Expression: "{{ true }}"}, {Description: new("almond"), Expression: "{{ true }}"}},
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
					map[string]any{"description": "walnut", "expression": "{{ true }}"},
					map[string]any{"description": "almond", "expression": "{{ true }}"},
				},
				"url": "url.git",
				"ref": "main",
			},
		}

		assert.Equal(t, want, got)
	})

	t.Run("shows compatibility on individual features only", func(t *testing.T) {
		project := catalog.Project{Name: "Demo", URL: "demo.git", Features: []string{"NEON", "SVE"}}
		projects := views.ProjectList{{
			Project: project, Compatibility: catalog.CompatibilitySupported,
			CheckedFeatures: []catalog.FeatureWithCompatibility{
				{Feature: "NEON", Compatibility: catalog.CompatibilitySupported},
				{Feature: "SVE", Compatibility: catalog.CompatibilityUnsupported},
			},
		}}
		palette := term.Palette{EnableColors: true}

		got, err := projects.AsPlain(palette)

		require.NoError(t, err)
		assert.Equal(t, palette.Color(term.Bold, "Demo")+"\n\n"+palette.Color(term.Gray, "Features:")+"\n  "+
			palette.Color(term.Green, "✓")+" NEON\n  "+palette.Color(term.Red, "✗")+" SVE\n\n"+
			palette.Color(term.Gray, "Clone:")+"\n  topo clone demo.git\n", got)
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
