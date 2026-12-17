package backtestjob

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func TestStampDutySnapshot(t *testing.T) {
	d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"stamp_duty_mode":"historical","stamp_duty_version":"cn-a-duty-20261216.1"}`, true},
		{`{"stamp_duty_mode":"historical","stamp_duty_version":"wrong"}`, false},
		{`{"stamp_duty_mode":"historical"}`, false},
		{`{"stamp_duty_mode":"historical","stamp_duty_version":"cn-a-duty-20261216.1","stamp_duty_rate":0.001}`, false},
		{`{"stamp_duty_mode":"fixed","stamp_duty_rate":0.002}`, true},
		{`{"stamp_duty_rate":0.001}`, true},
	} {
		job := BacktestJob{InitialCapital: 100000, Formula: "C>0", Universe: []string{"000001"}, Range: valueobject.DateRange{Start: d, End: d.AddDate(0, 0, 1)}}
		if err := json.Unmarshal([]byte(tc.raw), &job.Config); err != nil {
			t.Fatal(err)
		}
		if err := job.Validate(); (err == nil) != tc.valid {
			t.Errorf("snapshot %s got %v", tc.raw, err)
		}
	}
}
