package expression

// CELTarget defines the public CEL schema independently of provider structs.
type CELTarget struct {
	CPU        []CELCPU             `cel:"cpu"`
	Memory     CELMemory            `cel:"memory"`
	Remoteproc []CELRemoteProcessor `cel:"remoteproc"`
}

type CELCPU struct {
	Name     string   `cel:"name"`
	Cores    int64    `cel:"cores"`
	Features []string `cel:"features"`
}

type CELMemory struct {
	Total int64 `cel:"total"` // KiB
}

type CELRemoteProcessor struct {
	Name string `cel:"name"`
}
