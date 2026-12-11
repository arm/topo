package post_deploy_test

import (
	"testing"

	"github.com/arm/topo/internal/deploy/post_deploy"
	"github.com/arm/topo/internal/project"
	"github.com/arm/topo/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSuccessMessage(t *testing.T) {
	t.Run("returns deployment_success_message from compose file", func(t *testing.T) {
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `
x-topo:
  deployment_success_message: "Deployment complete!"
services:
  app:
    image: nginx
`)
		composeProject, err := project.Read(project.Scope{ComposeFiles: []string{composeFile}})
		require.NoError(t, err)

		message, err := post_deploy.SuccessMessage(composeProject, "Run `topo ps` to see deployed containers")

		require.NoError(t, err)
		assert.Equal(t, "Deployment complete!", message)
	})

	t.Run("returns default message when deployment_success_message is absent", func(t *testing.T) {
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `
services:
  app:
    image: nginx
`)
		composeProject, err := project.Read(project.Scope{ComposeFiles: []string{composeFile}})
		require.NoError(t, err)

		message, err := post_deploy.SuccessMessage(composeProject, "default message")

		require.NoError(t, err)
		assert.Equal(t, "default message", message)
	})

	t.Run("interpolates env vars in deployment_success_message", func(t *testing.T) {
		composeFile := testutil.RequireWriteComposeFile(t, t.TempDir(), `
name: test-project
x-topo:
  deployment_success_message: "${COMPOSE_PROJECT_NAME} deployed - ${EXTRA_MESSAGE}"
services:
  app:
    image: nginx
`)
		t.Setenv("EXTRA_MESSAGE", "cool!")
		composeProject, err := project.Read(project.Scope{ComposeFiles: []string{composeFile}})
		require.NoError(t, err)

		message, err := post_deploy.SuccessMessage(composeProject, "default message")

		require.NoError(t, err)
		assert.Equal(t, "test-project deployed - cool!", message)
	})
}
