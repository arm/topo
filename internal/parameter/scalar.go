package parameter

import "fmt"

func formatScalar(value any) (string, error) {
	switch value.(type) {
	case string, bool, int64, uint64, float64:
		return fmt.Sprint(value), nil
	default:
		return "", fmt.Errorf("expected a scalar value (string, boolean, or number), got %T", value)
	}
}
