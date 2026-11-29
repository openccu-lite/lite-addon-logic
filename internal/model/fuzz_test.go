package model

import "testing"

// What ParseDuration takes is a duration of this world - not negative, not longer than a hundred
// years - and reads the same again as the file writes it.
func FuzzParseDuration(f *testing.F) {
	for _, s := range []string{"30s", "1h30min", "", "5", "1min1h", "99999999999999999999s", "7000000h", "876000h", "2147483648h"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := ParseDuration(s)
		if err != nil {
			return
		}
		if d < 0 || d.Std() > maxDuration {
			t.Fatalf("%q reads as %v", s, int64(d))
		}
		again, err := ParseDuration(d.String())
		if err != nil || again != d {
			t.Fatalf("%q: %v writes %q, which reads %v (%v)", s, int64(d), d.String(), again, err)
		}
	})
}
