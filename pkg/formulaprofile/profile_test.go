package formulaprofile

import (
	"context"
	"strings"
	"testing"
)

func TestSingleDailyRequestProfile(t *testing.T) {
	for _, raw := range []string{"", "tdx_daily_v1"} {
		profile, err := Parse(raw)
		if err != nil || profile != TDXDailyV1 {
			t.Errorf("Parse(%q) = %q, %v, want tdx_daily_v1", raw, profile, err)
		}
	}
	for raw, reason := range map[string]string{"quantlab_v1": "FORMULA_PROFILE_RETIRED", "other": "FORMULA_PROFILE_INVALID"} {
		_, err := Parse(raw)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("Parse(%q) error = %v, want %s", raw, err, reason)
		}
	}
	if got := FromContext(context.Background()); got != TDXDailyV1 {
		t.Errorf("implicit execution profile = %q, want tdx_daily_v1", got)
	}
}

func TestProfileReasonSurvivesRPC(t *testing.T) {
	_, err := Parse("quantlab_v1")
	if got := Reason(RPCError(err)); got != RetiredReason {
		t.Fatalf("RPC reason = %q, want %q", got, RetiredReason)
	}
	if got := StoredSource(""); got != QuantLabV1 {
		t.Fatalf("empty historical source = %q, want quantlab_v1", got)
	}
}
