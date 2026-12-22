package project_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/arm/topo/internal/env"
	"github.com/arm/topo/internal/parameter"
	"github.com/arm/topo/internal/project"
	"github.com/arm/topo/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadParameters(t *testing.T) {
	t.Run("loads parameter metadata in declaration order", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    MEMORY_KIB:
      description: Total target memory in KiB
      example: "1048576"
      suggested: "{{ target.memory.total_kib }}"
    EMPTY: {}
    UNSET: {}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{
			{
				Name:        "MEMORY_KIB",
				Description: "Total target memory in KiB",
				Example:     "1048576",
				Suggested:   new("{{ target.memory.total_kib }}"),
			},
			{Name: "EMPTY"},
			{Name: "UNSET"},
		}, projectParameters.Parameters)
	})

	t.Run("browser picker", func(t *testing.T) {
		t.Run("uses the Topo project name for a picker declared in another Compose file", func(t *testing.T) {
			base := testutil.RequireWriteComposeFile(t, t.TempDir(), `name: compose-demo
x-topo:
  name: model-demo
`)
			override := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    MODEL:
      browser_picker: 'https://picker.example/models?format=gguf'
`)

			projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{base, override}})

			require.NoError(t, err)
			assert.Equal(t, "model-demo", projectParameters.ProjectName)
			assert.Equal(t, []parameter.Parameter{{
				Name:          "MODEL",
				BrowserPicker: new("https://picker.example/models?format=gguf"),
			}}, projectParameters.Parameters)
		})

		t.Run("uses the first Topo project name when a later file also names the project", func(t *testing.T) {
			base := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  name: original-demo
  parameters:
    MODEL:
      browser_picker: 'https://picker.example/models'
`)
			override := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  name: renamed-demo
`)

			projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{base, override}})

			require.NoError(t, err)
			assert.Equal(t, "original-demo", projectParameters.ProjectName)
			assert.Equal(t, []parameter.Parameter{{
				Name:          "MODEL",
				BrowserPicker: new("https://picker.example/models"),
			}}, projectParameters.Parameters)
		})

		t.Run("rejects non-scalar browser picker definitions", func(t *testing.T) {
			for _, test := range []struct {
				name  string
				value string
			}{
				{"mapping", `{url: 'https://picker.example'}`},
				{"sequence", `[]`},
			} {
				t.Run(test.name, func(t *testing.T) {
					path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    MODEL:
      browser_picker: `+test.value+"\n")

					_, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

					assert.ErrorContains(t, err, `invalid browser_picker for parameter "MODEL"`)
				})
			}
		})

		t.Run("decodes browser picker as an optional string", func(t *testing.T) {
			path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    EMPTY: {browser_picker: ""}
    OMITTED: {}
    NULL_FIELDS: {browser_picker: null}
    NUMBER: {browser_picker: 123}
`)

			projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

			require.NoError(t, err)
			assert.ElementsMatch(t, []parameter.Parameter{
				{Name: "EMPTY", BrowserPicker: new("")},
				{Name: "OMITTED"},
				{Name: "NULL_FIELDS"},
				{Name: "NUMBER", BrowserPicker: new("123")},
			}, projectParameters.Parameters)
		})
	})

	t.Run("rejects non-scalar suggested definitions", func(t *testing.T) {
		for _, test := range []struct {
			name  string
			value string
		}{
			{"nested picker", `{browser_picker: 'https://picker.example'}`},
			{"sequence", `[]`},
		} {
			t.Run(test.name, func(t *testing.T) {
				path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    MODEL:
      suggested: `+test.value+"\n")

				_, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

				assert.ErrorContains(t, err, `invalid suggested for parameter "MODEL"`)
			})
		}
	})

	t.Run("decodes suggested as an optional string", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    EMPTY: {suggested: ""}
    OMITTED: {}
    NULL_FIELDS: {suggested: null}
    NUMBER: {suggested: 123}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.ElementsMatch(t, []parameter.Parameter{
			{Name: "EMPTY", Suggested: new("")},
			{Name: "OMITTED"},
			{Name: "NULL_FIELDS"},
			{Name: "NUMBER", Suggested: new("123")},
		}, projectParameters.Parameters)
	})

	t.Run("loads references sorted by path and preserves duplicate expressions at distinct locations", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    image: alpine
    environment:
      FIRST: "${TOPO_TEST_PARAMETER:-one}/${TOPO_TEST_PARAMETER:-two}"
      SECOND: "${TOPO_TEST_PARAMETER:-one}/${TOPO_TEST_PARAMETER:-two}"
      ESCAPED: "$${TOPO_TEST_PARAMETER}"
    command: ["echo", "prefix-${TOPO_TEST_PARAMETER?required}"]
x-topo:
  parameters:
    TOPO_TEST_PARAMETER: {}
    TOPO_TEST_UNSET_PARAMETER: {}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.ElementsMatch(t, []parameter.Parameter{
			{
				Name: "TOPO_TEST_PARAMETER",
				References: []parameter.Reference{
					{Path: "services.app.command[1]", Expression: "prefix-${TOPO_TEST_PARAMETER?required}"},
					{Path: "services.app.environment.FIRST", Expression: "${TOPO_TEST_PARAMETER:-one}/${TOPO_TEST_PARAMETER:-two}"},
					{Path: "services.app.environment.SECOND", Expression: "${TOPO_TEST_PARAMETER:-one}/${TOPO_TEST_PARAMETER:-two}"},
				},
			},
			{Name: "TOPO_TEST_UNSET_PARAMETER"},
		}, projectParameters.Parameters)
	})

	t.Run("loads parameter references from a long-form Compose include", func(t *testing.T) {
		child := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    image: alpine
    environment: {TOKEN: "${TOPO_TEST_LONG_FORM_TOKEN}"}
`)
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), `include:
  - path: `+child+`
x-topo:
  parameters: {TOPO_TEST_LONG_FORM_TOKEN: {}}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		require.Len(t, projectParameters.Parameters, 1)
		assert.Equal(t, []parameter.Reference{{
			Path:       "services.app.environment.TOKEN",
			Expression: "${TOPO_TEST_LONG_FORM_TOKEN}",
		}}, projectParameters.Parameters[0].References)
	})

	t.Run("loads current values from env files", func(t *testing.T) {
		root := t.TempDir()
		path := testutil.RequireWriteComposeFile(t, root, `services:
  app:
    image: alpine
    environment: {TOPO_TEST_FILE_PARAMETER: "${TOPO_TEST_FILE_PARAMETER}"}
x-topo:
  parameters: {TOPO_TEST_FILE_PARAMETER: {}}
`)
		basePath := filepath.Join(root, ".env")
		envPath := filepath.Join(root, env.DefaultFilename)
		testutil.RequireWriteFile(t, basePath, "TOPO_TEST_FILE_PARAMETER=base\n")
		testutil.RequireWriteFile(t, envPath, "TOPO_TEST_FILE_PARAMETER=configured\n")

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}, EnvFiles: []string{basePath, envPath}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{{
			Name:          "TOPO_TEST_FILE_PARAMETER",
			ExistingValue: new("configured"),
			References:    []parameter.Reference{{Path: "services.app.environment.TOPO_TEST_FILE_PARAMETER", Expression: "${TOPO_TEST_FILE_PARAMETER}"}},
		}}, projectParameters.Parameters)
	})

	t.Run("excludes current values from .env beside an included Compose file", func(t *testing.T) {
		testutil.RequireUnsetenv(t, "TOPO_TEST_FILE_PARAMETER")
		includeFolder := t.TempDir()
		baseFolder := t.TempDir()
		includeComposeFile := testutil.RequireWriteComposeFile(t, includeFolder, `services:
  app:
    image: alpine
    environment: {TOPO_TEST_FILE_PARAMETER: "${TOPO_TEST_FILE_PARAMETER}"}
`)
		path := testutil.RequireWriteComposeFile(t, baseFolder, `include:
  - `+includeComposeFile+`

x-topo:
  parameters: {TOPO_TEST_FILE_PARAMETER: {}}
`)
		includeSiblingEnv := filepath.Join(includeFolder, ".env")
		testutil.RequireWriteFile(t, includeSiblingEnv, "TOPO_TEST_FILE_PARAMETER=value_from_sibling\n")

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{{
			Name:       "TOPO_TEST_FILE_PARAMETER",
			References: []parameter.Reference{{Path: "services.app.environment.TOPO_TEST_FILE_PARAMETER", Expression: "${TOPO_TEST_FILE_PARAMETER}"}},
		}}, projectParameters.Parameters)
	})

	t.Run("adjacent .env.topo overrides .env", func(t *testing.T) {
		testutil.RequireUnsetenv(t, "TOPO_TEST_GREETING")
		directory := t.TempDir()
		contents := `services:
  app:
    image: alpine
    environment: {GREETING: '${TOPO_TEST_GREETING}'}
x-topo:
  parameters: {TOPO_TEST_GREETING: {}}
`
		composeFile := testutil.RequireWriteComposeFile(t, directory, contents)
		testutil.RequireWriteFile(t, filepath.Join(directory, ".env"), "TOPO_TEST_GREETING=default\n")
		testutil.RequireWriteFile(t, filepath.Join(directory, ".env.topo"), "TOPO_TEST_GREETING=configured\n")

		projectParameters, err := project.LoadParameters(project.Scope{
			ComposeFiles: []string{composeFile},
			EnvFiles:     []string{filepath.Join(directory, ".env"), filepath.Join(directory, ".env.topo")},
		})

		require.NoError(t, err)
		require.Len(t, projectParameters.Parameters, 1)
		assert.Equal(t, new("configured"), projectParameters.Parameters[0].ExistingValue)
	})

	t.Run("later Compose file environment overrides earlier files", func(t *testing.T) {
		testutil.RequireUnsetenv(t, "TOPO_TEST_GREETING")
		baseDirectory, overrideDirectory := t.TempDir(), t.TempDir()
		contents := `services:
  app:
    image: alpine
    environment: {GREETING: '${TOPO_TEST_GREETING}'}
x-topo:
  parameters: {TOPO_TEST_GREETING: {}}
`
		base := testutil.RequireWriteComposeFile(t, baseDirectory, contents)
		override := testutil.RequireWriteComposeFile(t, overrideDirectory, "services: {}\n")
		testutil.RequireWriteFile(t, filepath.Join(baseDirectory, ".env"), "TOPO_TEST_GREETING=base\n")
		testutil.RequireWriteFile(t, filepath.Join(overrideDirectory, ".env"), "TOPO_TEST_GREETING=override\n")

		projectParameters, err := project.LoadParameters(project.Scope{
			ComposeFiles: []string{base, override},
			EnvFiles:     []string{filepath.Join(baseDirectory, ".env"), filepath.Join(overrideDirectory, ".env")},
		})

		require.NoError(t, err)
		require.Len(t, projectParameters.Parameters, 1)
		assert.Equal(t, new("override"), projectParameters.Parameters[0].ExistingValue)
	})

	t.Run("prefers process values over env file values", func(t *testing.T) {
		t.Setenv("TOPO_TEST_PARAMETER", "shell=value")
		root := t.TempDir()
		path := testutil.RequireWriteComposeFile(t, root, `services:
  app:
    image: alpine
    environment: {TOPO_TEST_PARAMETER: "${TOPO_TEST_PARAMETER}"}
x-topo:
  parameters: {TOPO_TEST_PARAMETER: {}}
`)
		basePath := filepath.Join(root, ".env")
		envPath := filepath.Join(root, env.DefaultFilename)
		testutil.RequireWriteFile(t, basePath, "TOPO_TEST_PARAMETER=base\n")
		testutil.RequireWriteFile(t, envPath, "TOPO_TEST_PARAMETER=topo\n")

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}, EnvFiles: []string{basePath, envPath}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{{
			Name:          "TOPO_TEST_PARAMETER",
			ExistingValue: new("shell=value"),
			References:    []parameter.Reference{{Path: "services.app.environment.TOPO_TEST_PARAMETER", Expression: "${TOPO_TEST_PARAMETER}"}},
		}}, projectParameters.Parameters)
	})

	t.Run("loads legacy args in declaration order", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  args: {PORT: {}, HOST: {}}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{{Name: "PORT"}, {Name: "HOST"}}, projectParameters.Parameters)
	})

	t.Run("prefers parameters over legacy args", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    PORT: {}
  args:
    LEGACY: {}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{{Name: "PORT"}}, projectParameters.Parameters)
	})

	t.Run("resolves aliases and merge keys with explicit overrides", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-defaults: &defaults
  description: HTTP port
  example: "8080"
x-topo:
  parameters:
    OVERRIDE:
      <<: *defaults
      example: "9000"
    ORIGINAL: *defaults
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{
			{Name: "OVERRIDE", Description: "HTTP port", Example: "9000"},
			{Name: "ORIGINAL", Description: "HTTP port", Example: "8080"},
		}, projectParameters.Parameters)
	})

	t.Run("returns no parameters without metadata", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), "services: {}\n")

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		require.NoError(t, err)
		assert.Empty(t, projectParameters.Parameters)
	})

	t.Run("reports missing files", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.yaml")

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.Equal(t, parameter.ProjectParameters{}, projectParameters)
	})

	t.Run("reports invalid YAML", func(t *testing.T) {
		path := testutil.RequireWriteComposeFile(t, t.TempDir(), "x-topo: [")

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{path}})

		assert.ErrorContains(t, err, "failed to decode project metadata")
		assert.Equal(t, parameter.ProjectParameters{}, projectParameters)
	})

	t.Run("collects parameter declarations from every Compose file", func(t *testing.T) {
		base := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    FIRST: {description: First parameter}
`)
		override := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    SECOND: {description: Second parameter}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{base, override}})

		require.NoError(t, err)
		var declarations []parameter.Parameter
		for _, declared := range projectParameters.Parameters {
			declarations = append(declarations, parameter.Parameter{Name: declared.Name, Description: declared.Description})
		}
		assert.ElementsMatch(t, []parameter.Parameter{
			{Name: "FIRST", Description: "First parameter"},
			{Name: "SECOND", Description: "Second parameter"},
		}, declarations)
	})

	t.Run("later Compose files override parameters without moving them", func(t *testing.T) {
		base := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    FIRST: {description: Original}
    SECOND: {}
`)
		override := testutil.RequireWriteComposeFile(t, t.TempDir(), `x-topo:
  parameters:
    FOURTH: {}
    FIRST: {description: Updated}
    THIRD: {}
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{base, override}})

		require.NoError(t, err)
		assert.Equal(t, []parameter.Parameter{
			{Name: "FIRST", Description: "Updated"},
			{Name: "SECOND"},
			{Name: "FOURTH"},
			{Name: "THIRD"},
		}, projectParameters.Parameters)
	})

	t.Run("discovers parameter references in later Compose files", func(t *testing.T) {
		base := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    image: alpine
x-topo:
  parameters: {TOPO_TEST_GREETING: {}}
`)
		override := testutil.RequireWriteComposeFile(t, t.TempDir(), `services:
  app:
    environment:
      GREETING: "${TOPO_TEST_GREETING:?Greeting is required}"
`)

		projectParameters, err := project.LoadParameters(project.Scope{ComposeFiles: []string{base, override}})

		require.NoError(t, err)
		require.Len(t, projectParameters.Parameters, 1)
		assert.Equal(t, []parameter.Reference{{
			Path:       "services.app.environment.GREETING",
			Expression: "${TOPO_TEST_GREETING:?Greeting is required}",
		}}, projectParameters.Parameters[0].References)
	})
}
