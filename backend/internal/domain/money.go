package domain

import (
	"errors"
	"fmt"
)

// Satang is an integer amount of Thai satang (1 THB = 100 satang).
// All monetary arithmetic in the backend uses Satang; never float64.
type Satang int64

const (
	SatangPerTHB   Satang = 100
	MinTopupSatang Satang = 100 * SatangPerTHB // ฿100
	QuickTopup100  Satang = 100 * SatangPerTHB
	QuickTopup200  Satang = 200 * SatangPerTHB
	QuickTopup500  Satang = 500 * SatangPerTHB
	QuickTopup1000 Satang = 1000 * SatangPerTHB
)

var ErrInvalidAmount = errors.New("invalid amount")

func (s Satang) Valid() bool { return s >= 0 }

func (s Satang) Add(other Satang) (Satang, error) {
	if other < 0 {
		return 0, ErrInvalidAmount
	}
	sum := s + other
	if sum < s {
		return 0, ErrInvalidAmount
	}
	return sum, nil
}

func (s Satang) Sub(other Satang) (Satang, error) {
	if other < 0 || other > s {
		return 0, ErrInvalidAmount
	}
	return s - other, nil
}

// String formats as THB with two decimals, e.g. 12345 -> "฿123.45".
func (s Satang) String() string {
	neg := s < 0
	v := int64(s)
	if neg {
		v = -v
	}
	whole := v / 100
	frac := v % 100
	out := fmt.Sprintf("฿%c%d.%02d", 0, whole, frac)
	if neg {
		return "-" + out
	}
	return out
}
