package domain

import (
	"errors"
	"testing"
)

func TestParseTHBToSatang(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"5000", 500000, false},
		{"350", 35000, false},
		{"5,000", 500000, false},
		{"5000.50", 500050, false},
		{"0.5", 50, false},
		{"0.05", 5, false},
		{"10,000.00", 1000000, false},
		{"  42 ", 4200, false},
		{".5", 50, false},
		{"", 0, true},
		{"abc", 0, true},
		{"5000.005", 0, true}, // more than two decimals
		{"5000.", 0, true},
		{"-5", 0, true},
		{"+5", 0, true},
		{"5.5.5", 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseTHBToSatang(tc.in)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidAmount) {
					t.Fatalf("ParseTHBToSatang(%q) err = %v, want ErrInvalidAmount", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseTHBToSatang(%q) unexpected err %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("ParseTHBToSatang(%q) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

// The spec's worked example: 2 x 5,000 + 350 = 10,350 THB (1,035,000 satang).
func TestParseTHBWorkedExample(t *testing.T) {
	monitor, _ := ParseTHBToSatang("5000")
	taxi, _ := ParseTHBToSatang("350")
	total := 2*monitor + 1*taxi
	if total != 1_035_000 {
		t.Fatalf("worked example total = %d, want 1,035,000", total)
	}
}
