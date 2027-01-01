// Package forwardwindow classifies one finite-window input without altering
// portfolio state or making an unavailable observation look like a price.
package forwardwindow

type Role uint8

const (
	HeldBefore Role = 1 << iota
	PendingAtOpen
	HeldAfter
	ExplicitEquity
)

type Action string

const (
	Include Action = "include"
	SkipIPO Action = "skip_ipo"
	SkipGap Action = "skip_gap"
	Wait    Action = "wait"
)

type Facts struct {
	Symbol, Listed, First, Day string
	Roles                      Role
	IdentityOK, HaltedToday    bool
	Missing                    []string
	InvalidReason              string
}

type Decision struct {
	Symbol  string
	Action  Action
	Reason  string
	Missing []string
}

func Classify(f Facts) Decision {
	d := Decision{Symbol: f.Symbol, Action: Wait, Missing: f.Missing}
	switch {
	case !f.IdentityOK || f.Symbol == "" || f.First == "" || f.First > f.Day || f.Listed > f.Day || (f.Listed == "" && len(f.Missing) > 0):
		d.Reason = "identity_unverified"
	case f.InvalidReason != "":
		d.Reason = f.InvalidReason
	case f.Listed > f.First:
		d.Missing = nil
		if f.Roles != 0 {
			d.Reason = "required_history"
		} else {
			d.Action, d.Reason = SkipIPO, "ipo_short"
		}
	case len(f.Missing) > 0:
		if f.Roles != 0 {
			d.Reason = "required_daily"
		} else {
			d.Action, d.Reason = SkipGap, "missing_daily"
		}
	default:
		d.Action = Include
		if f.HaltedToday {
			d.Reason = "halted"
		}
	}
	return d
}
