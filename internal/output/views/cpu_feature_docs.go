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
		url:         "https://developer.arm.com/community/arm-community-blogs/b/tools-software-ides-blog/posts/dot-neoverse-n1-accelerating-dsp-functions-with-the-dot-instructions",
	},
	"bf16": {
		description: "Use bfloat16 to halve memory use for data that needs less precision than FP32.",
		url:         "https://learn.arm.com/learning-paths/cross-platform/integer-vs-floats/introduction-integer-float-types/#other-floating-point-data-types-fp16-bf16-and-fp8",
	},
	"i8mm": {
		description: "Multiply 8-bit integer matrices and add the results in one instruction.",
		url:         "https://newsroom.arm.com/blog/democratizing-ai-on-mobile#h-how-arm-and-tecno-enable-real-time-generative-ai-on-smartphones:~:text=Integer%208%2Dbit%20Matrix%20Multiply%20%28i8MM%29",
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
