package product

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Money int64

const MaxPriceCents Money = 99999999999999

func (m Money) String() string {
	value := int64(m)
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	return fmt.Sprintf("%s%d.%02d", sign, value/100, value%100)
}

func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

func (m Money) Value() (driver.Value, error) {
	return m.String(), nil
}

func (m *Money) Scan(value any) error {
	var cents int64

	switch v := value.(type) {
	case int64:
		cents = v * 100
	case int:
		cents = int64(v) * 100
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("invalid money value: %v", v)
		}
		cents = int64(math.Round(v * 100))
	case []byte:
		parsed, err := centsFromString(string(v))
		if err != nil {
			return err
		}
		cents = parsed
	case string:
		parsed, err := centsFromString(v)
		if err != nil {
			return err
		}
		cents = parsed
	case nil:
		return fmt.Errorf("money cannot be NULL")
	default:
		return fmt.Errorf("unsupported money value type %T", value)
	}

	*m = Money(cents)
	return nil
}

func centsFromString(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, fmt.Errorf("invalid money value: empty")
	}

	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, fmt.Errorf("invalid money value: %q", value)
	}

	return int64(math.Round(number * 100)), nil
}
