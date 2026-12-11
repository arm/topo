package post_deploy

import (
	"cmp"

	"github.com/compose-spec/compose-go/v2/types"
)

func SuccessMessage(composeProject *types.Project, defaultMessage string) (string, error) {
	var metadata struct {
		DeploymentSuccessMessage string `mapstructure:"deployment_success_message"`
	}
	if _, err := composeProject.Extensions.Get("x-topo", &metadata); err != nil {
		return "", err
	}
	return cmp.Or(metadata.DeploymentSuccessMessage, defaultMessage), nil
}
