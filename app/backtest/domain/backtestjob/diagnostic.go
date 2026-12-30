package backtestjob

import (
	"context"
	"database/sql/driver"
	"errors"
	"github.com/google/uuid"
	"regexp"
	"strings"
	"time"
)

// Execution belongs to one attempt. Never store a database error or formula
// in the public projection. Elapsed time accumulates over repeated phases.
type Difference struct {
	Field    string `json:"field"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Count    int64  `json:"count"`
}

var publicDigest = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

func (d Difference) Valid() bool {
	_, a := time.Parse(time.DateOnly, d.Start)
	_, b := time.Parse(time.DateOnly, d.End)
	return (d.Field == "market_block" || d.Field == "coverage_digest" || d.Field == "input_proof") && d.Count > 0 && a == nil && b == nil && d.Start <= d.End && publicDigest.MatchString(d.Expected) && publicDigest.MatchString(d.Actual) && d.Expected != d.Actual
}
func (x *Execution) CaptureDifference(err error) {
	x.Differences = nil
	x.collect(err, 0)
}
func (x *Execution) collect(err error, depth int) {
	if err == nil || depth > 32 || len(x.Differences) >= 8 {
		return
	}
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range many.Unwrap() {
			x.collect(child, depth+1)
		}
		return
	}
	cause, ok := err.(interface {
		Difference() (string, string, string, string, string, int64)
	})
	if !ok {
		x.collect(errors.Unwrap(err), depth+1)
		return
	}
	{
		field, start, end, left, right, n := cause.Difference()
		d := Difference{field, start, end, left, right, n}
		if d.Valid() {
			x.Differences = append(x.Differences, d)
		}
	}
}

type Execution struct {
	Sequence    int64            `json:"sequence"`
	LastSample  time.Time        `json:"-"`
	Differences []Difference     `json:"differences,omitempty"`
	Stage       string           `json:"stage"`
	ID          string           `json:"diagnostic_id,omitempty"`
	Code        string           `json:"error_code,omitempty"`
	Since       time.Time        `json:"since"`
	Duration    map[string]int64 `json:"duration_ns,omitempty"`
}

func (j *BacktestJob) Phase(stage string) {
	if j.Config.Execution == nil {
		j.Config.Execution = &Execution{ID: uuid.NewString(), Duration: map[string]int64{}}
	}
	x := j.Config.Execution
	now := time.Now()
	if x.Duration == nil {
		x.Duration = map[string]int64{}
	}
	if !x.Since.IsZero() {
		x.Duration[x.Stage] += max(int64(0), int64(now.Sub(x.Since)))
	}
	x.Sequence++
	x.Since = now
	x.Stage = stage
}

const DelistedHolding = "DELISTED_HOLDING"

var ErrDelistedHolding = errors.New(DelistedHolding)

// Older matching adapters report a missing open. Only an exact frozen
// boundary for the same security can identify a delisting.
var missingOpen = regexp.MustCompile(`^missing opening evidence for ([0-9]{6}) on ([0-9]{4}-[0-9]{2}-[0-9]{2})$`)

func (j *BacktestJob) FailureCode(err error) string {
	if errors.Is(err, ErrDelistedHolding) {
		return DelistedHolding
	}
	x := j.Config.Execution
	if x == nil {
		return "EXECUTION_FAILED"
	}
	if errors.Is(err, driver.ErrBadConn) {
		return "DATABASE_UNAVAILABLE"
	}
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if x.Stage == "MATCHING" && j.Config.Sample == nil && j.Config.Sessions != nil {
			if m := missingOpen.FindStringSubmatch(cause.Error()); m != nil {
				if end := j.Config.Sessions.Delisting[m[1]]; end != "" && m[2] >= end {
					return DelistedHolding
				}
			}
		}
		code, _, _ := strings.Cut(cause.Error(), ":")
		switch code {
		case "research reference snapshot unavailable":
			return "INPUT_SNAPSHOT_CHANGED"
		case "research adjustment unavailable", "research input snapshot unavailable":
			return "INPUT_SNAPSHOT_UNAVAILABLE"
		case "INPUT_SNAPSHOT_CHANGED", "INPUT_SNAPSHOT_UNAVAILABLE", "INPUT_INTEGRITY_FAILED", "MARKET_DATA_READ_FAILED", "WORKER_LEASE_EXPIRED", "FORMULA_RUNTIME_ERROR", "DATABASE_UNAVAILABLE", "RESULT_PERSIST_FAILED":
			return code
		}
	}
	if (x.Stage == "POST_RUN_VERIFICATION" || x.Stage == "PRE_RUN_VERIFICATION") && errors.Is(err, context.DeadlineExceeded) {
		return "MARKET_DATA_READ_FAILED"
	}
	if x.Stage == "PERSISTING" {
		return "RESULT_PERSIST_FAILED"
	}
	if x.Stage == "LOADING_DATA" {
		return "MARKET_DATA_READ_FAILED"
	}
	return "EXECUTION_FAILED"
}

type PublicDiagnostic struct {
	Stage, Code, ID, Quota string
	Retry, Preview         *bool
	Elapsed                int64
	Progress               float64
}

func Project(status string, progress float64, x *Execution) PublicDiagnostic {
	v := PublicDiagnostic{Stage: "UNKNOWN", Quota: "unknown", Progress: min(.99, max(0, progress))}
	switch strings.ToUpper(status) {
	case "COMPLETED":
		v.Stage = "COMPLETED"
		v.Progress = 1
		return v
	case "CREATED", "QUEUED":
		v.Stage = "QUEUED"
		return v
	case "FAILED":
		v.Code = "EXECUTION_FAILED"
	}
	if x == nil {
		return v
	}
	switch x.Stage {
	case "LOADING_DATA", "COMPUTING", "MATCHING", "PRE_RUN_VERIFICATION", "POST_RUN_VERIFICATION", "PERSISTING":
		v.Stage = x.Stage
	}
	elapsed := time.Duration(x.Duration[v.Stage])
	if strings.EqualFold(status, "RUNNING") && !x.Since.IsZero() {
		elapsed += max(0, time.Since(x.Since))
	}
	v.Elapsed = elapsed.Milliseconds()
	if v.Code == "" {
		return v
	}
	v.ID = x.ID
	retry, preview := false, false
	switch x.Code {
	case "MARKET_DATA_READ_FAILED", "DATABASE_UNAVAILABLE", "RESULT_PERSIST_FAILED", "WORKER_LEASE_EXPIRED":
		retry = true
	case DelistedHolding, "INPUT_SNAPSHOT_CHANGED", "INPUT_SNAPSHOT_UNAVAILABLE", "FORMULA_RUNTIME_ERROR":
		preview = true
	case "INPUT_INTEGRITY_FAILED":
	default:
		return v
	}
	v.Code = x.Code
	v.Retry = &retry
	v.Preview = &preview
	return v
}
