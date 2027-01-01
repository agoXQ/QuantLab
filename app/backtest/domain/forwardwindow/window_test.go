package forwardwindow

import "testing"

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		name, listed string
		role         Role
		gap, halt    bool
		want         Action
		reason       string
	}{
		{"N-1", "2026-12-30", 0, true, false, SkipIPO, "ipo_short"},
		{"N", "2026-12-29", 0, false, false, Include, ""},
		{"N+1", "2026-12-28", 0, false, false, Include, ""},
		{"missing first", "2026-12-29", 0, true, false, SkipGap, "missing_daily"},
		{"unknown", "", 0, true, false, Wait, "identity_unverified"},
		{"future", "2027-01-01", 0, false, false, Wait, "identity_unverified"},
		{"halt", "2026-12-28", HeldAfter, false, true, Include, "halted"},
		{"required new", "2026-12-31", ExplicitEquity, true, false, Wait, "required_history"},
		{"held", "2026-12-28", HeldBefore, true, false, Wait, "required_daily"},
		{"pending", "2026-12-28", PendingAtOpen, true, false, Wait, "required_daily"},
		{"acquired", "2026-12-28", HeldAfter, true, false, Wait, "required_daily"},
		{"equity", "2026-12-28", ExplicitEquity, true, false, Wait, "required_daily"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := Facts{Symbol: "301698.SZ", IdentityOK: true, Day: "2026-12-31", First: "2026-12-29", Listed: tc.listed, Roles: tc.role, HaltedToday: tc.halt}
			if tc.gap {
				f.Missing = []string{f.First}
			}
			d := Classify(f)
			if d.Action != tc.want || d.Reason != tc.reason || d.Action == SkipIPO && len(d.Missing) != 0 {
				t.Fatal(d)
			}
		})
	}
}
