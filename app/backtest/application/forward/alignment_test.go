package forward

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"strings"
	"testing"
	"time"
)

type reservable struct {
	*source
	available bool
}

func (r *reservable) ForwardAvailable(context.Context, int64) (bool, error) { return r.available, nil }
func TestForwardReservation(t *testing.T) {
	s, p := fixture(t)
	r := &reservable{s.Resolver.(*source), true}
	s.Resolver = r
	v, err := s.Call(ctx, 7, "preview", "", p)
	if err != nil {
		t.Fatal(err)
	}
	r.available = false
	p["digest"] = v["digest"]
	if _, err = s.Call(ctx, 7, "create", "deleted", p); err == nil {
		t.Fatal("opened a deleted strategy")
	}
}
func TestForwardReasons(t *testing.T) {
	s, p := fixture(t)
	for _, tc := range [][3]string{{"capital", "0", "金额"}, {"start_date", "2026-12-17", "日期"}, {"version_id", "3", "版本"}, {"digest", "expired", "预览"}} {
		q := M{}
		for k, v := range p {
			q[k] = v
		}
		q[tc[0]] = tc[1]
		op := "preview"
		if tc[0] == "digest" {
			op = "create"
		}
		_, err := s.Call(ctx, 7, op, "test", q)
		if err == nil || !strings.Contains(err.Error(), tc[2]) || !errors.Is(err, map[bool]error{true: Conflict, false: Invalid}[op == "create"]) {
			t.Errorf("%s: %v", tc[0], err)
		}
	}
}
func TestForwardBarrier(t *testing.T) {
	s, _ := fixture(t)
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = lockStrategy(ctx, tx, 1); err != nil {
		t.Fatal(err)
	}
	c, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if s.WaitForwardCreates(c, 1) == nil || c.Err() == nil {
		t.Fatal("reservation bypassed in-flight transaction")
	}
	if err = s.WaitForwardCreates(ctx, 2); err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	if err = s.WaitForwardCreates(ctx, 1); err != nil {
		t.Fatal(err)
	}
}

func TestPlanCompatibility(t *testing.T) {
	for _, version := range []int{0, 1, 2} {
		f := frozen{Engine: engine}
		if version != 0 {
			f.Plan = &backtestjob.ExecutionPlan{Version: version}
		}
		b, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		_, err = thaw(b, hash(b))
		if (version == 2) != (err != nil) {
			t.Fatalf("version %d: %v", version, err)
		}
		if _, err = thaw(b, "broken"); err == nil {
			t.Fatal("accepted corrupt plan")
		}
	}
}
func TestForwardUnavailableStages(t *testing.T) {
	for _, tc := range []struct {
		stage string
		code  int
	}{{"market", 46009}, {"calendar", 46010}} {
		s, p := fixture(t)
		if tc.stage == "market" {
			s.Revision = func(context.Context) (string, error) { return "", errors.New("private") }
		} else {
			s.Days = func(context.Context, time.Time) ([]time.Time, error) { return nil, errors.New("private") }
		}
		_, err := s.Call(ctx, 7, "preview", "", p)
		if problem := ProblemFor(err); problem == nil || problem.Code != tc.code || strings.Contains(err.Error(), "private") {
			t.Fatal(tc, err)
		}
	}
}

type unverified struct{ strategysync.Resolver }

func TestNoArchiveReader(t *testing.T) {
	s, p := fixture(t)
	s.Resolver = unverified{s.Resolver}
	if _, err := s.Call(ctx, 7, "preview", "", p); !errors.Is(err, Unavailable) {
		t.Fatal("unverified source accepted", err)
	}
}
