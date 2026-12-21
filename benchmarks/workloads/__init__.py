"""Project-specific benchmark steps, prompts and verification."""

from . import object_detection, simd

WORKLOADS = {"detection": object_detection, "simd": simd}
