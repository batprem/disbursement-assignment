package domain

import (
	"errors"
	"strconv"
	"strings"
)

// ErrInvalidAmount means a THB text amount could not be parsed exactly into
// satang (empty, non-numeric, negative, or more than two decimal places).
var ErrInvalidAmount = errors.New("invalid amount")

// ParseTHBToSatang converts a user-entered THB amount (e.g. "5000", "5,000.50",
// "350") into int64 satang exactly. It rejects negatives and any amount with
// more than two decimal places so no rounding ever happens on money.
func ParseTHBToSatang(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", "")
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, ErrInvalidAmount
	}

	intPart, fracPart, hasFrac := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	if !allDigits(intPart) {
		return 0, ErrInvalidAmount
	}

	var frac int64
	if hasFrac {
		if len(fracPart) == 0 || len(fracPart) > 2 || !allDigits(fracPart) {
			return 0, ErrInvalidAmount
		}
		// Right-pad to exactly two digits ("5" -> "50").
		for len(fracPart) < 2 {
			fracPart += "0"
		}
		f, err := strconv.ParseInt(fracPart, 10, 64)
		if err != nil {
			return 0, ErrInvalidAmount
		}
		frac = f
	}

	baht, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	return baht*100 + frac, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
