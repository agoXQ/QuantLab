package tests

import (
	"context"
	"encoding/json"
	app "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/domain/version"
	"strings"
	"testing"
)

const planJSON = `{"trading_plan":{"version":2,"entry_mode":"direct","exit_mode":"external","position_mode":"equal","max_positions":2,"buy_steps":[{"ratio":0.4},{"ratio":0.6,"expression":"CLOSE > OPEN"}]}}`

func TestPlanBoundary(t *testing.T) {
	for _, pair := range [][2]string{{"0.6", "0.5"}, {"direct", "signal"}, {"external", "staged"}, {"equal", "formula"}, {"CLOSE > OPEN", "CLOSE > ("}, {"version\":2", "version\":3"}} {
		v := version.StrategyVersion{StrategyID: 7, FormulaText: "CLOSE > 1"}
		if err := json.Unmarshal([]byte(strings.Replace(planJSON, pair[0], pair[1], 1)), &v); err != nil {
			t.Fatal(err)
		}
		if v.Validate() == nil {
			t.Errorf("accepted %v", pair)
		}
	}
}
func TestPlanVersion(t *testing.T) {
	ctx := context.Background()
	s := newFixture(t).svc
	st, err := s.Create(ctx, app.CreateRequest{AuthorID: 7, Title: "test"})
	if err != nil {
		t.Fatal(err)
	}
	q := app.CreateVersionRequest{StrategyID: st.Strategy.ID, CallerID: 7, FormulaText: "CLOSE > 1"}
	if err = json.Unmarshal([]byte(planJSON), &q); err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateVersion(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateVersion(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	pub := app.PublishRequest{StrategyID: q.StrategyID, CallerID: 7, VersionID: a.Version.ID}
	if _, err = s.Publish(ctx, pub); err == nil {
		t.Error("published stale version")
	}
	pub.VersionID = b.Version.ID
	pub.CallerID = 8
	if _, err = s.Publish(ctx, pub); err == nil {
		t.Error("published by non-author")
	}
	pub.CallerID = 7
	if _, err = s.Publish(ctx, pub); err != nil {
		t.Fatal(err)
	}
	fork, err := s.Fork(ctx, app.ForkRequest{SourceStrategyID: q.StrategyID, CallerID: 8})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{a.Version.ID, fork.Strategy.CurrentVersionID} {
		v, err := s.GetVersion(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(v)
		if !strings.Contains(string(data), "buy_steps") {
			t.Error("lost plan", id)
		}
	}
}
