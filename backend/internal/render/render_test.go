package render

import "testing"

func TestFormatTHB(t *testing.T) {
	tests := []struct {
		satang int64
		want   string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{50, "0.50"},
		{100, "1.00"},
		{123450, "1,234.50"},
		{1_000_000, "10,000.00"},
		{123456789, "1,234,567.89"},
		{-500, "-5.00"},
	}
	for _, tc := range tests {
		if got := FormatTHB(tc.satang); got != tc.want {
			t.Errorf("FormatTHB(%d) = %q, want %q", tc.satang, got, tc.want)
		}
	}
}
