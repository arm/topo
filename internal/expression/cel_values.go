package expression

// Target defines the public CEL schema independently of provider structs.
type Target struct {
	CPU        []CPU             `cel:"cpu"`
	Memory     Memory            `cel:"memory"`
	Remoteproc []RemoteProcessor `cel:"remoteproc"`
}

type CPU struct {
	Name     string   `cel:"name"`
	Cores    int64    `cel:"cores"`
	Features []string `cel:"features"`
}

type Memory struct {
	Total int64 `cel:"total"` // KiB
}

type RemoteProcessor struct {
	Name string `cel:"name"`
}
