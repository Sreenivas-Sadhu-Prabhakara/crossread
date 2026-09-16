package domain

import "testing"

func TestFormatINR(t *testing.T) {
	tests := []struct {
		paise int64
		want  string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{50, "0.50"},
		{100, "1.00"},
		{25000, "250.00"},
		{50000, "500.00"},
		{92500, "925.00"},
		{544500, "5,445.00"},
		{123456789, "12,34,567.89"},
		{100000000, "10,00,000.00"},
		{1000000000, "1,00,00,000.00"},
		{-544500, "-5,445.00"},
	}
	for _, tc := range tests {
		if got := FormatINR(tc.paise); got != tc.want {
			t.Errorf("FormatINR(%d) = %q, want %q", tc.paise, got, tc.want)
		}
	}
}

func TestFormatQuantity(t *testing.T) {
	tests := []struct {
		milli int64
		want  string
	}{
		{0, "0.000"},
		{1, "0.001"},
		{10, "0.010"},
		{100, "0.100"},
		{1000, "1.000"},
		{2500, "2.500"},
		{18000, "18.000"},
		{-2500, "-2.500"},
	}
	for _, tc := range tests {
		if got := FormatQuantity(tc.milli); got != tc.want {
			t.Errorf("FormatQuantity(%d) = %q, want %q", tc.milli, got, tc.want)
		}
	}
}
