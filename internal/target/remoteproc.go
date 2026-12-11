package target

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/arm/topo/internal/runner"
)

const remoteprocNameField = "name"

type RemoteprocProvider struct{}

type RemoteProcessor struct {
	Name string `cel:"name"`
}

func (RemoteprocProvider) Facts(ctx context.Context, r runner.CommandRunner) ([]RemoteProcessor, error) {
	out, stderr, err := r.RunShell(ctx, "LC_ALL=C grep -H ^ /sys/class/remoteproc/*/name")
	if err != nil {
		if strings.Contains(stderr, "No such file or directory") {
			return nil, nil
		}
		return nil, err
	}

	devices := make(map[string]RemoteProcessor)
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		deviceID, name, err := parseRemoteprocLine(line)
		if err != nil {
			return nil, err
		}
		key := deviceID + "." + remoteprocNameField
		if _, exists := devices[key]; exists {
			return nil, fmt.Errorf("duplicate remoteproc fact key: %q", key)
		}
		devices[key] = RemoteProcessor{Name: name}
	}
	processors := make([]RemoteProcessor, 0, len(devices))
	for _, key := range slices.Sorted(maps.Keys(devices)) {
		processors = append(processors, devices[key])
	}
	return processors, nil
}

func RemoteprocNames(processors []RemoteProcessor) []string {
	var names []string
	for _, processor := range processors {
		names = append(names, processor.Name)
	}
	return names
}

func parseRemoteprocLine(line string) (string, string, error) {
	filename, name, ok := strings.Cut(line, ":")
	if !ok {
		return "", "", fmt.Errorf("invalid remoteproc entry: %q", line)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", fmt.Errorf("empty remoteproc name in line: %q", line)
	}
	return path.Base(path.Dir(filename)), name, nil
}
