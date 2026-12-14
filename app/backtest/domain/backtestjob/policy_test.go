package backtestjob

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDecisionSnapshot(t *testing.T) {
	var c Config
	if err := json.Unmarshal([]byte(`{"decision_policy":{"version":1,"max_positions":5,"steps":[0.4,0.6]}}`), &c); err != nil {
		t.Fatal(err)
	}
	c.Normalize()
	raw, _ := json.Marshal(c)
	if c.MaxPositionCount != 5 || !bytes.Contains(raw, []byte("decision_policy")) {
		t.Fatalf("snapshot lost %s", raw)
	}
}
func TestDecisionInvalid(t *testing.T) {
	for _, p := range []DecisionPolicy{{Version: 2}, {Version: 1, MaxPositions: -1}, {Version: 1, Steps: []float64{.2, .3}, AddRule: "x"}, {Version: 1, TrimRule: "x"}, {Version: 1, FreezeDrawdown: .3, LiquidateDrawdown: .1}} {
		c := Config{DecisionPolicy: &p}
		c.Normalize()
		if c.DecisionPolicy.Valid() {
			t.Fatalf("accepted %+v", p)
		}
	}
}
