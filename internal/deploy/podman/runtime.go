package podman

import (
	"errors"
	"fmt"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
)

func EnsureNoRuntimeSet(composeProject *types.Project) error {
	runtimes := listCustomServiceRuntimes(composeProject)
	if len(runtimes) == 0 {
		return nil
	}

	return errors.New(`specifying "runtime:" in Compose files is unsupported for Podman deployments: ` + formatServiceRuntimes(runtimes))
}

type serviceRuntime struct {
	serviceName string
	runtime     string
}

func listCustomServiceRuntimes(composeProject *types.Project) []serviceRuntime {
	var collected []serviceRuntime
	for _, serviceName := range composeProject.ServiceNames() {
		runtime := strings.TrimSpace(composeProject.Services[serviceName].Runtime)
		if runtime != "" {
			collected = append(collected, serviceRuntime{
				serviceName: serviceName,
				runtime:     runtime,
			})
		}
	}

	return collected
}

func formatServiceRuntimes(runtimes []serviceRuntime) string {
	formatted := make([]string, 0, len(runtimes))
	for _, serviceRuntime := range runtimes {
		formatted = append(formatted, fmt.Sprintf("%q service uses %q", serviceRuntime.serviceName, serviceRuntime.runtime))
	}
	return strings.Join(formatted, ", ")
}
