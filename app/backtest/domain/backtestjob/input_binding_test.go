package backtestjob

import (
	"encoding/json"
	"testing"
)

func TestSnapshotBindingSurvivesQueue(t *testing.T) {
	var c Config
	if err := json.Unmarshal([]byte(`{"snapshot_id":"sha256:A","snapshot_format":2}`), &c); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(c)
	var got map[string]any
	json.Unmarshal(b, &got)
	if got["snapshot_id"] != "sha256:A" || got["snapshot_format"] != float64(2) {
		t.Fatalf("queue dropped frozen identity: %v", got["snapshot_id"])
	}
}
