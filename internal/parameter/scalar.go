package parameter

import "fmt"

func formatScalar(value any) (string, error) {
	switch value.(type) {
	case string, bool,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		float32, float64:
		return fmt.Sprint(value), nil
	default:
		return "", fmt.Errorf("expected a scalar value (string, boolean, or number), got %T", value)
	}
}
