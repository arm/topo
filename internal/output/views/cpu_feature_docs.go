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
	"asimddp": {
		description: "Compute several 8-bit integer dot products in one Neon instruction.",
		url:         "https://documentation-service.arm.com/static/61b85a52a2506b46a5c323aa#page=6",
	},
	"bf16": {
		description: "Use bfloat16 to halve memory use for data that needs less precision than FP32.",
		url:         "https://learn.arm.com/learning-paths/servers-and-cloud-computing/whisper/whisper_deploy/",
	},
	"i8mm": {
		description: "Multiply 8-bit integer matrices and add the results in one instruction.",
		url:         "https://learn.arm.com/insights/executorch/#cpu-features-such",
	},
	"sme": {
		description: "Speed up matrix multiplication by updating a whole matrix tile at once.",
		url:         "https://learn.arm.com/insights/sme/",
	},
	"sme2": {
		description: "Process several vectors per instruction to speed up work like matrix multiplication.",
		url:         "https://learn.arm.com/learning-paths/cross-platform/multiplying-matrices-with-sme2/overview/",
	},
	"sve": {
		description: "Write vector loops that adapt to the CPU's vector width.",
		url:         "https://learn.arm.com/learning-paths/servers-and-cloud-computing/sve/sve_basics/#arm-sve",
	},
	"sve2": {
		description: "Extend SVE to handle more integer and signal processing tasks in parallel.",
		url:         "https://learn.arm.com/insights/sve/#relationship-sve-sve2",
	},
}
