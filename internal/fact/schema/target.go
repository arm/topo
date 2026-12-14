package schema

// Target is the shared field schema for describe output and target expressions.
type Target struct {
	CPU        []CPU             `json:"cpu"`
	Memory     Memory            `json:"memory"`
	Remoteproc []RemoteProcessor `json:"remoteproc"`
}

func NewTarget(cpus []CPU, memory Memory, remoteproc []RemoteProcessor) *Target {
	for i := range cpus {
		cpus[i].Features = emptyIfNil(cpus[i].Features)
	}
	return &Target{
		CPU:        emptyIfNil(cpus),
		Memory:     memory,
		Remoteproc: emptyIfNil(remoteproc),
	}
}

func emptyIfNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

type CPU struct {
	Name     string   `json:"name"`
	Cores    int64    `json:"cores"`
	Features []string `json:"features"`
}

type Memory struct {
	Total int64 `json:"total"` // KiB
}

type RemoteProcessor struct {
	Name string `json:"name"`
}
