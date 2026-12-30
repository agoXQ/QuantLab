package logic

import (
	"errors"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
)

func TestRetirementFeedback(t *testing.T) {
	project := func(end string) string {
		job := &j.BacktestJob{Status: "FAILED", ErrorMessage: "missing opening evidence for 000732 on 2023-08-04"}
		job.Config.Sessions = &replaydata.Sessions{Delisting: map[string]string{"000732": end}}
		job.Config.Execution = &j.Execution{Stage: "MATCHING"}
		job.Config.Execution.Code = job.FailureCode(errors.New(job.ErrorMessage))
		return jobToProto(job).ErrorMessage
	}
	a, b := project("2023-08-04"), project("")
	if a == b || project("2023-08-05") != b || project("2023-08-03") != a || b != "EXECUTION_FAILED" {
		t.Fatalf("confirmed delisting and ordinary missing evidence indistinguishable: %q", a)
	}
}
