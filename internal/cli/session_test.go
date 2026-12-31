package cli

import "testing"

func TestDigits(t *testing.T) {
	if got, err := digits("+62 812-3456"); got != "628123456" || err != nil {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"0812345", "62abc"} {
		if got, err := digits(bad); err == nil {
			t.Fatalf("%q diterima sebagai %q", bad, got)
		}
	}
}
