package schema

// Target is the shared field schema for describe output and target expressions.
type Target struct {
	CPU        []CPU             `json:"cpu"`
	Memory     Memory            `json:"memory"`
	Remoteproc []RemoteProcessor `json:"remoteproc"`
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
