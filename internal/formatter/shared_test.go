package formatter

import "testing"

func TestImpactRenderedRounded(t *testing.T) {
	cases := []struct {
		name string
		in   float64
		want string
	}{
		{"41.985091694549155_becomes_42", 41.985091694549155, "42"},
		{"40.39701163053679_becomes_40.4", 40.39701163053679, "40.4"},
		{"10_stays_10", 10, "10"},
		{"0_stays_0", 0, "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatFloatTrim(tc.in); got != tc.want {
				t.Errorf("formatFloatTrim(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
