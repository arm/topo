package views

type cpuFeatureDoc struct {
	description string
	url         string
}

var cpuFeatureDocs = map[string]cpuFeatureDoc{
	"asimd": {
		description: "Use one Neon instruction to apply the same operation to multiple values in parallel.",
		url:         "https://support.arm.com/documentation/102474/0100/Overview",
	},
	"sve": {
		description: "Write vector loops that adapt to the CPU's vector width.",
		url:         "https://learn.arm.com/learning-paths/servers-and-cloud-computing/sve/sve_basics/#arm-sve",
	},
}
