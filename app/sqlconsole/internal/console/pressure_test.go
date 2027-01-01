package console

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"testing"
	"time"
)

// Failure in any independent budget blocks a full run. Pressure numbers are
// observations, not acceptance evidence when the fixture is shortened.
type pressureMetrics struct {
	StartUnixMS                                                int64
	PeakLockWaiters, ResidualTransactions                      int
	MaxWaitSampleMS                                            float64
	Mode                                                       string
	Round                                                      int
	WarmupSec, DurationSec                                     float64
	Requests, Errors, BusinessErrors, ObserverErrors           int
	MaxLockEndUnixMS                                           int64
	MaxDispatchMS                                              float64
	P95DispatchMS, P95RoundTripMS, P95ConsoleMS                float64
	P95MS, TPS                                                 float64
	ConsoleRequests, ConsoleErrors, Busy, Commits, ReceiptDiff int
	PeakTarget, PeakControl                                    int
	PeakHeapBytes                                              uint64
	MaxLockMS, P95LockMS                                       float64
}

func (m *pressureMetrics) recordErrors(business, observer int) {
	m.BusinessErrors, m.ObserverErrors = business, observer
	m.Errors = business + observer
}

// The interval includes the attempt to acquire the lock and driver cleanup.
// Timestamp the upper bound for correlation without recording SQL or rows.
func (m *pressureMetrics) recordLock(elapsed time.Duration) float64 {
	ms := float64(elapsed) / float64(time.Millisecond)
	if ms > m.MaxLockMS {
		m.MaxLockMS, m.MaxLockEndUnixMS = ms, time.Now().UnixMilli()
	}
	return ms
}

func TestPressureBudget(t *testing.T) {
	good := pressureMetrics{Mode: "write", Requests: 20, Commits: 2, ConsoleRequests: 2, PeakTarget: 2, PeakControl: 2, MaxLockMS: 500}
	if !good.valid() {
		t.Fatal("at limits should be accepted")
	}
	for _, breakLimit := range []func(*pressureMetrics){
		func(m *pressureMetrics) { m.PeakTarget = 3 }, func(m *pressureMetrics) { m.PeakControl = 3 },
		func(m *pressureMetrics) { m.ResidualTransactions = 1 }, func(m *pressureMetrics) { m.Errors = 1 }, func(m *pressureMetrics) { m.MaxLockMS = 500.001 },
		func(m *pressureMetrics) { m.ReceiptDiff = 1 }, func(m *pressureMetrics) { m.Commits = 0 }, func(m *pressureMetrics) { m.ConsoleErrors = 1 },
	} {
		m := good
		breakLimit(&m)
		if m.valid() {
			t.Fatalf("admitted invalid stress result %+v", m)
		}
	}
}

func (m pressureMetrics) valid() bool {
	return m.ResidualTransactions == 0 && m.Requests > 0 && m.Errors == 0 && m.PeakTarget <= 2 && m.PeakControl <= 2 && m.ConsoleErrors == 0 && m.ReceiptDiff == 0 && m.MaxLockMS <= 500 &&
		(m.Mode == "off" || m.ConsoleRequests > 0) && (m.Mode != "write" || m.Commits > 0 && m.MaxLockMS > 0)
}

func qlP95(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	return values[int(math.Ceil(float64(len(values))*.95))-1]
}

func pressurePeriod(t *testing.T, key string, def time.Duration) time.Duration {
	t.Helper()
	if os.Getenv(key) == "" {
		return def
	}
	d, err := time.ParseDuration(os.Getenv(key))
	if err != nil || d < time.Second || d > def {
		t.Fatalf("invalid %s", key)
	}
	return d
}

// Keep the number of workers, arrival times, keys and read/write mix
// independent of the console mode. Measure from scheduled start, including lag.
func businessLoad(l *lab, start time.Time, window time.Duration, done chan<- pressureMetrics) {
	m := pressureMetrics{}
	const period = 20 * time.Millisecond
	latencies := make([]float64, 0, int(window/(20*time.Millisecond)))
	dispatch := make([]float64, 0, cap(latencies))
	roundTrips := make([]float64, 0, cap(latencies))
	stop := start.Add(window)
	// Keep ticker semantics: charge late wakeups to the original due
	// time, skip whole missed periods and never generate catch-up bursts.
	for next := start.Add(period); next.Before(stop); {
		now := next
		time.Sleep(time.Until(now))
		next = now.Add(period * (1 + time.Since(now)/period))
		m.Requests++
		id := 1000 + (m.Requests*97)%8500
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		before := time.Now()
		var err error
		if m.Requests%8 == 0 {
			_, err = l.db.ExecContext(ctx, "UPDATE public.demo_note SET note=$1 WHERE id=$2", strconv.Itoa(m.Requests), id)
		} else {
			var n int
			err = l.db.QueryRowContext(ctx, "SELECT sum(octet_length(note)) FROM public.demo_note WHERE id BETWEEN $1 AND $2", id, id+1023).Scan(&n)
			if err == nil && n == 0 {
				m.Errors++
			}
		}
		cancel()
		if err != nil {
			m.Errors++
		}
		end := time.Now()
		// Keep the original scheduled-to-completion percentile as the gate.
		// Breakdown percentiles are diagnostic only and cannot be subtracted.
		latencies = append(latencies, float64(end.Sub(now))/float64(time.Millisecond))
		dispatch = append(dispatch, float64(before.Sub(now))/float64(time.Millisecond))
		roundTrips = append(roundTrips, float64(end.Sub(before))/float64(time.Millisecond))
	}
	m.TPS = float64(m.Requests-m.Errors) / time.Since(start).Seconds()
	m.P95MS = qlP95(latencies)
	m.P95DispatchMS = qlP95(dispatch)
	if len(dispatch) > 0 {
		m.MaxDispatchMS = dispatch[len(dispatch)-1]
	}
	m.P95RoundTripMS = qlP95(roundTrips)
	done <- m
}

func pressureRequest(l *lab, session, path string, input object) (int, object) {
	body, err := json.Marshal(input)
	if err != nil {
		return 0, nil
	}
	r := call(l.s, "1", path, session, string(body))
	var response struct {
		Data   object `json:"data"`
		Reason string `json:"reason"`
	}
	if err = json.Unmarshal(r.Body.Bytes(), &response); err != nil {
		return 0, nil
	}
	if r.Code == 409 && response.Reason == "BUSY" {
		return 409, nil
	}
	if r.Code != 200 {
		return 0, nil
	}
	return 200, response.Data
}

func pressureConsole(l *lab, session string, m *pressureMetrics) {
	m.ConsoleRequests++
	if m.Mode == "read" {
		code, data := pressureRequest(l, session, "query", SQL("SELECT id,note FROM public.demo_note ORDER BY id LIMIT 500"))
		if code != 200 || data["returned"] != float64(500) {
			m.ConsoleErrors++
		}
		return
	}
	stmt := fmt.Sprintf("UPDATE public.demo_note SET note='load-%d' WHERE id=42", m.ConsoleRequests)
	code, p := pressureRequest(l, session, "preview", SQL(stmt))
	if code != 200 || p["state"] != "PREVIEWED" || p["affected"] != float64(1) {
		m.ConsoleErrors++
		return
	}
	body := SQL(stmt)
	body["confirmation"] = p["confirmation"]
	body["operationId"] = p["operationId"]
	code, r := pressureRequest(l, session, "confirm", body)
	if code == 409 {
		m.Busy++
		return
	}
	if code != 200 || r["state"] != "COMMITTED" || r["affected"] != float64(1) || r["operationId"] != p["operationId"] {
		m.ConsoleErrors++
		return
	}
	m.Commits++
}

func observePools(l *lab, stop <-chan struct{}, done chan<- pressureMetrics) {
	var m pressureMetrics
	tg := l.s.targets["demo"]
	sample := time.NewTicker(5 * time.Millisecond)
	defer sample.Stop()
	// Sample actual blocked backends in the disposable target, including the
	// business replay. Brief waits between samples may not be observed.
	wait := time.NewTicker(50 * time.Millisecond)
	defer wait.Stop()
	mem := time.NewTicker(250 * time.Millisecond)
	defer mem.Stop()
	for {
		select {
		case <-stop:
			done <- m
			return
		case <-sample.C:
			m.PeakTarget = max(m.PeakTarget, tg.ro.Stats().OpenConnections+tg.rw.Stats().OpenConnections)
			m.PeakControl = max(m.PeakControl, l.s.ctl.Stats().OpenConnections)
		case <-wait.C:
			var count int
			var elapsed float64
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			err := l.db.QueryRowContext(ctx, `SELECT count(*),COALESCE(max(extract(epoch FROM clock_timestamp()-waitstart)*1000),0)
 FROM pg_locks JOIN pg_stat_activity USING (pid) WHERE datname=current_database() AND NOT granted`).Scan(&count, &elapsed)
			cancel()
			if err != nil {
				m.Errors++
			}
			m.PeakLockWaiters = max(m.PeakLockWaiters, count)
			m.MaxWaitSampleMS = max(m.MaxWaitSampleMS, elapsed)
		case <-mem.C:
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			m.PeakHeapBytes = max(m.PeakHeapBytes, stats.HeapAlloc)
		}
	}
}

func seedPressure(l *lab) {
	exec(l.t, l.db, "INSERT INTO public.demo_note SELECT i,repeat('x',64) FROM generate_series(1000,10999) i; ANALYZE public.demo_note")
}

func pressurePhase(l *lab, mode, session string, duration time.Duration, start time.Time) pressureMetrics {
	m := pressureMetrics{Mode: mode, DurationSec: duration.Seconds(), StartUnixMS: start.UnixMilli()}
	var hold, service []float64
	l.s.onLocked = func(d time.Duration) { hold = append(hold, m.recordLock(d)) }
	defer func() { l.s.onLocked = nil }()
	receiptCount := func() int {
		var count int
		if err := l.db.QueryRow("SELECT count(*) FROM ql_console.receipt WHERE state='APPLIED'").Scan(&count); err != nil {
			l.t.Fatal(err)
		}
		return count
	}
	base := receiptCount()
	stop := make(chan struct{})
	pools, done := make(chan pressureMetrics, 1), make(chan pressureMetrics, 1)
	time.Sleep(time.Until(start))
	go observePools(l, stop, pools)
	go businessLoad(l, start, duration, done)
	// A single operator at a fixed cadence. No retry on contention or failure.
	if mode != "off" {
		for at := start.Add(170 * time.Millisecond); at.Before(start.Add(duration)); at = at.Add(time.Second) {
			time.Sleep(time.Until(at))
			if time.Since(start) >= duration {
				break
			}
			before := time.Now()
			pressureConsole(l, session, &m)
			service = append(service, float64(time.Since(before))/float64(time.Millisecond))
		}
	}
	results := <-done
	close(stop)
	peaks := <-pools
	m.PeakTarget, m.PeakControl, m.PeakHeapBytes = peaks.PeakTarget, peaks.PeakControl, peaks.PeakHeapBytes
	m.PeakLockWaiters, m.MaxWaitSampleMS = peaks.PeakLockWaiters, peaks.MaxWaitSampleMS
	m.Requests, m.TPS, m.P95MS = results.Requests, results.TPS, results.P95MS
	m.recordErrors(results.Errors, peaks.Errors)
	m.MaxDispatchMS = results.MaxDispatchMS
	m.P95DispatchMS, m.P95RoundTripMS = results.P95DispatchMS, results.P95RoundTripMS
	m.P95ConsoleMS = qlP95(service)
	m.P95LockMS = qlP95(hold)
	m.ReceiptDiff = receiptCount() - base - m.Commits
	if err := l.db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()
 AND pid<>pg_backend_pid() AND xact_start IS NOT NULL`).Scan(&m.ResidualTransactions); err != nil {
		l.t.Fatal(err)
	}
	return m
}

// TestSQLPressure runs only with explicit environment configuration. The
// companion script builds one test binary and rotates modes across containers.
func TestSQLPressure(t *testing.T) {
	mode := os.Getenv("QL_SQL_PRESS_MODE")
	if mode == "" {
		t.Skip("opt in with scripts/pressure.py")
	}
	if mode != "off" && mode != "read" && mode != "write" {
		t.Fatal("unknown mode")
	}
	round, _ := strconv.Atoi(os.Getenv("QL_SQL_PRESS_ROUND"))
	warm := pressurePeriod(t, "QL_SQL_PRESS_WARMUP", 2*time.Minute)
	window := pressurePeriod(t, "QL_SQL_PRESS_DURATION", 10*time.Minute)
	// Measure the live discovery path on all three arms with the original
	// schedule, sample periods, business load, and safety budgets.
	l := directLab(t)
	seedPressure(l)
	l.s.cfg.Enabled = mode != "off"
	l.s.targets["demo"].WriteEnabled = mode == "write"
	var sess string
	if mode != "off" {
		sess = l.open()
	}
	epoch, err := strconv.ParseInt(os.Getenv("QL_SQL_PRESS_START"), 10, 64)
	clock := time.Now()
	// Convert once and retain Go's monotonic clock for both phases.
	start := clock.Add(time.Unix(epoch, 0).Sub(clock))
	if err != nil || !start.After(clock) || start.Sub(clock) > time.Minute {
		t.Fatal("missing or late shared start")
	}
	pre := pressurePhase(l, mode, sess, warm, start)
	result := pressurePhase(l, mode, sess, window, start.Add(warm))
	result.Round, result.WarmupSec = round, warm.Seconds()
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("QL_PRESSURE %s\n", raw)
	if pre.Errors+pre.ConsoleErrors != 0 || pre.ReceiptDiff != 0 || pre.PeakTarget > 2 || pre.PeakControl > 2 || pre.MaxLockMS > 500 {
		t.Errorf("warm-up outside budget %+v", pre)
	}
	if !result.valid() {
		t.Errorf("measurement outside budget %+v", result)
	}
}

// These cases are deterministic and outside the timed samples. Holding an
// incompatible lock or disconnecting a client must not poison the next call.
func TestPressureRecovery(t *testing.T) {
	l := setup(t)
	session := l.open()
	candidate := l.confirmPayload(session, update)
	blocker, err := l.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback()
	if _, err = blocker.Exec("LOCK TABLE ONLY public.demo_note IN ROW EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	result := l.api("confirm", session, candidate, 409)
	if result["reason"] != "BUSY" {
		t.Fatalf("expected lock contention, got %v", result["reason"])
	}
	if err = blocker.Rollback(); err != nil {
		t.Fatal(err)
	}
	if l.value() != "待核对" {
		t.Fatal("contention changed the row")
	}
	// A real, cancellable many-to-many count. Wait for the data statement,
	// not a guessed sleep, before sending a second request for this actor.
	exec(t, l.db, "INSERT INTO public.demo_note SELECT i,'same' FROM generate_series(1000,20999) i; ANALYZE public.demo_note")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { l.s.ServeHTTP(w, r.WithContext(ctx)) })
	input, _ := json.Marshal(SQL("SELECT count(a.id) FROM demo_note a JOIN demo_note b ON a.note=b.note"))
	done := make(chan int, 1)
	go func() { done <- call(client, "1", "query", session, string(input)).Code }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var active bool
		if err = l.db.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND state='active' AND clock_timestamp() - query_start > interval '50 ms' AND query LIKE 'SELECT CASE WHEN %')").Scan(&active); err != nil {
			t.Fatal(err)
		}
		if active {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("read workload never active")
		}
		time.Sleep(5 * time.Millisecond)
	}
	l.api("query", session, SQL("SELECT id FROM demo_note WHERE id=42"), 429)
	cancel()
	select {
	case code := <-done:
		if code < 400 {
			t.Fatalf("abandoned read delivered data: %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled read did not release its slot")
	}
	l.api("query", session, SQL("SELECT id FROM demo_note WHERE id=42"), 200)
	candidate = l.confirmPayload(session, update)
	for range 2 {
		if state := l.api("confirm", session, candidate, 200)["state"]; state != "COMMITTED" {
			t.Fatalf("unexpected retry status %v", state)
		}
	}
	var receipts int
	if err = l.db.QueryRow("SELECT count(*) FROM ql_console.receipt WHERE state='APPLIED'").Scan(&receipts); err != nil || receipts != 1 || l.value() != "已核对" {
		t.Fatal("wrong receipt count/row after recovery", err)
	}
	var held bool
	var details string
	if err = l.db.QueryRow("SELECT count(*)>0,coalesce(string_agg(format('%s/%s/%s/%s/%s/%s',l.pid,l.mode,l.granted,a.backend_type,a.state,a.usename),','),'') FROM pg_locks l LEFT JOIN pg_stat_activity a ON a.pid=l.pid WHERE l.relation='public.demo_note'::regclass AND l.pid<>pg_backend_pid() AND l.database=(SELECT oid FROM pg_database WHERE datname=current_database())").Scan(&held, &details); err != nil || held {
		t.Fatal("leaked locks on demo_note", err, details)
	}
}

// Check the exact reader backend as well as the original whole-table assertion.
// Receiving a local error is not proof that the remote transaction went away.
func TestCancelledReaderReleasesTable(t *testing.T) {
	checkCancelledReader(t, setup(t))
}

func checkCancelledReader(t *testing.T, l *lab) {
	session := l.open()
	exec(t, l.db, "INSERT INTO public.demo_note SELECT i,'same' FROM generate_series(1000,20999)i; ANALYZE public.demo_note")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { l.s.ServeHTTP(w, r.WithContext(ctx)) })
	input, _ := json.Marshal(SQL("SELECT count(a.id) FROM demo_note a JOIN demo_note b ON a.note=b.note"))
	done := make(chan int, 1)
	go func() { done <- call(client, "1", "query", session, string(input)).Code }()
	var pid int
	until := time.Now().Add(2 * time.Second)
	for pid == 0 {
		if e := l.db.QueryRow("SELECT coalesce(max(pid),0) FROM pg_stat_activity WHERE datname=current_database() AND usename=$1 AND state='active' AND clock_timestamp()-query_start>interval '50 ms' AND query LIKE 'SELECT CASE WHEN %'", l.s.targets["demo"].reader).Scan(&pid); e != nil {
			t.Fatal(e)
		}
		if time.Now().After(until) {
			t.Fatal("no long query")
		}
		time.Sleep(time.Millisecond * 5)
	}
	at := time.Now()
	cancel()
	select {
	case code := <-done:
		if code < 400 {
			t.Fatal(code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no response")
	}
	released := time.Since(at)
	var samples int
	for {
		var active bool
		if e := l.db.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND relation='public.demo_note'::regclass AND granted)", pid).Scan(&active); e != nil {
			t.Fatal(e)
		}
		if !active {
			break
		}
		samples++
		if time.Since(at) > 2*time.Second {
			t.Fatalf("reader retained a lock > 2s after cancel; client returned at %v", released)
		}
		time.Sleep(time.Millisecond * 15)
	}
	t.Logf("request returned at %v, lock gone by %v, positive samples after return %d", released, time.Since(at), samples)
	if samples != 0 {
		t.Errorf("reader PID %d still held the table after response", pid)
	}
}

func TestPressurePhaseBreakdown(t *testing.T) {
	l := setup(t)
	seedPressure(l)
	s := l.open()
	start := time.Now().Add(200 * time.Millisecond)
	m := pressurePhase(l, "read", s, time.Second, start)
	if !m.valid() || m.MaxDispatchMS < m.P95DispatchMS || m.StartUnixMS != start.UnixMilli() || m.Requests <= 0 || m.Requests > 49 || time.Since(start) < 980*time.Millisecond {
		t.Fatal("wrong replay clock or cadence")
	}
	raw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	var fields map[string]any
	if e = json.Unmarshal(raw, &fields); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"P95DispatchMS", "P95RoundTripMS", "P95ConsoleMS"} {
		v, ok := fields[key].(float64)
		if !ok || v <= 0 || (key != "P95ConsoleMS" && v > m.P95MS) {
			t.Errorf("missing or inconsistent %s", key)
		}
	}
}

// Keep the combined gate while distinguishing an observer timeout from a
// failed business operation. Durations cover client-side cleanup too.
func TestPressureWriteBreakdown(t *testing.T) {
	m := pressureMetrics{Mode: "write", Requests: 10, Commits: 1, ConsoleRequests: 1}
	m.recordLock(500 * time.Millisecond)
	end := m.MaxLockEndUnixMS
	m.recordLock(time.Millisecond)
	if end == 0 || m.MaxLockEndUnixMS != end || m.MaxLockMS != 500 || !m.valid() {
		t.Fatal("lost maximum", m)
	}
	m.recordErrors(1, 2)
	if m.Errors != 3 || m.BusinessErrors != 1 || m.ObserverErrors != 2 || m.valid() {
		t.Fatal("lost error attribution", m)
	}
	raw, err := json.Marshal(m)
	var fields map[string]any
	if err != nil || json.Unmarshal(raw, &fields) != nil {
		t.Fatal("invalid pressure metrics")
	}
	for _, key := range []string{"BusinessErrors", "ObserverErrors", "MaxLockEndUnixMS", "MaxDispatchMS"} {
		if _, ok := fields[key].(float64); !ok {
			t.Errorf("missing pressure diagnostic %s", key)
		}
	}
}
