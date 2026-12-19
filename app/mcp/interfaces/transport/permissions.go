package transport

import (
	"context"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"slices"
	"time"
)

type DetailGrant struct {
	Allowed               *bool    `json:"allowed"`
	Reason                string   `json:"reason"`
	RequiredScope         string   `json:"required_scope"`
	RequiresPlatformGrant *bool    `json:"requires_platform_grant"`
	Actions               []string `json:"actions"`
}

func (a Access) detailGrants(ctx context.Context) map[string]DetailGrant {
	enabled := a.Backtest != nil && a.Store != nil && a.Origin != "" && a.Owner == a.Principal.Owner && a.allows()
	var grants *bt.EvidencePermissionsResponse
	if enabled {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		q := &bt.EvidencePermissionsRequest{}
		if r, e := a.Backtest.EvidencePermissions(privatecommand.Sign(ctx, a.Owner, q), q); e == nil {
			grants = r
		}
	}
	out := map[string]DetailGrant{}
	for _, k := range []string{"orders", "trades", "positions", "explanations"} {
		g := DetailGrant{RequiredScope: "backtest:read", Actions: []string{}, Reason: "NOT_ENABLED"}
		if enabled {
			if grants == nil {
				g.Reason = "UNKNOWN"
				g.Actions = append(g.Actions, "retry")
			} else {
				missing := !slices.Contains(grants.Kinds, k)
				scope := a.allows(g.RequiredScope)
				allowed := scope && !missing
				g.Allowed = &allowed
				g.RequiresPlatformGrant = &missing
				g.Reason = "ALLOWED"
				if !scope {
					g.Reason = "SCOPE_REQUIRED"
					g.Actions = append(g.Actions, "reauthorize")
				}
				if missing {
					if scope {
						g.Reason = "EVIDENCE_ACCESS_REQUIRED"
					} else {
						g.Reason = "SCOPE_AND_EVIDENCE_ACCESS_REQUIRED"
					}
					g.Actions = append(g.Actions, "contact_admin")
				}
			}
		}
		out[k] = g
	}
	return out
}
