package oauth

import (
	"testing"
	"time"
)

func TestRefreshConflictBoundary(t *testing.T) {
	for _, tc := range []struct {
		age    time.Duration
		latest bool
		want   bool
	}{
		{-time.Microsecond, true, false},
		{0, true, true},
		{10 * time.Millisecond, true, true},
		{249999 * time.Microsecond, true, true},
		{250 * time.Millisecond, true, false},
		{250001 * time.Microsecond, true, false},
		{10 * time.Millisecond, false, false},
	} {
		if got := refreshConflict(tc.age, tc.latest); got != tc.want {
			t.Errorf("age %v, latest %t: got %t, want %t", tc.age, tc.latest, got, tc.want)
		}
	}
}
