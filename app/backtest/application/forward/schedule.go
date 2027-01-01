package forward

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

var Forbidden = errors.New("contest administrator required")

type seasonPlan struct {
	Title, Start, End, Calendar string
	Month                       string
	Bootstrap                   bool
}
type calendarGap struct{ day string }

func (g calendarGap) Error() string { return "calendar unavailable on " + g.day }

func (s *Service) calendarWindow(ctx context.Context, from, to time.Time) ([]time.Time, string, error) {
	if s.CalendarRange == nil {
		return nil, "", calendarGap{date(from)}
	}
	days, e := s.CalendarRange(ctx, from, to)
	if e != nil {
		return nil, "", calendarGap{date(from)}
	}
	var open []time.Time
	var bits strings.Builder
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		v, ok := days[date(d)]
		if !ok {
			return nil, "", calendarGap{date(d)}
		}
		if v {
			open = append(open, d)
			bits.WriteByte('1')
		} else {
			bits.WriteByte('0')
		}
	}
	return open, hash([]byte(date(from) + bits.String())), nil
}

func parseDay(v string) time.Time   { d, _ := time.ParseInLocation(time.DateOnly, v, zone); return d }
func monthOf(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, zone) }
func deadline(day string) time.Time { return parseDay(day).Add(570 * time.Minute) }
func (s *Service) monthlyPlan(ctx context.Context, now, month time.Time, bootstrap bool) (seasonPlan, error) {
	from := month
	if month.Before(midnight(now)) {
		from = midnight(now)
	}
	days, _, e := s.calendarWindow(ctx, from, month.AddDate(0, 1, -1))
	if e != nil {
		return seasonPlan{}, e
	}
	for len(days) > 0 && days[0].Add(570*time.Minute).Before(now.Add(48*time.Hour)) {
		days = days[1:]
	}
	if len(days) < 2 {
		return seasonPlan{}, nil
	}
	start, end := days[0], days[len(days)-1]
	_, digest, e := s.calendarWindow(ctx, start, end)
	return seasonPlan{Title: month.Format("2006 年 1 月月赛"), Start: date(start), End: date(end), Month: date(month), Calendar: digest, Bootstrap: bootstrap}, e
}

func duplicateSeason(ctx context.Context, q rowReader, p seasonPlan) (bool, error) {
	var found bool
	e := q.QueryRowContext(ctx, "select exists(select from forward_seasons where trim(title)=$1 and starts=$2 and ends=$3)", p.Title, p.Start, p.End).Scan(&found)
	return found, e
}

// Callers hold the single schedule row. Rules and capital are never client inputs.
func (s *Service) insertSeason(ctx context.Context, tx *sql.Tx, p seasonPlan, actor int64) (string, error) {
	kind := "manual"
	if p.Month != "" {
		kind = "monthly"
	}
	base := p.Title
	for i := 2; ; i++ {
		found, e := duplicateSeason(ctx, tx, p)
		if e != nil {
			return "", e
		}
		if !found {
			break
		}
		if kind == "manual" {
			return "", issue(46016)
		}
		p.Title = fmt.Sprintf("%s (%d)", base, i)
	}
	_, digest, e := s.calendarWindow(ctx, parseDay(p.Start), parseDay(p.End))
	if e != nil {
		return "", issue(46010)
	}
	if digest != p.Calendar {
		return "", issue(46005)
	}
	opened, e := s.now(ctx, tx)
	if e != nil {
		return "", e
	}
	if deadline(p.Start).Before(opened.Add(48 * time.Hour)) {
		return "", issue(46020)
	}
	var sid string
	e = tx.QueryRowContext(ctx, `insert into forward_seasons(title,starts,ends,capital,kind,month_key,bootstrap,opened_at,created_by,calendar_digest)
 values($1,$2,$3,1000000,$4,nullif($5,'')::date,$6,$7,nullif($8::bigint,0),$9) returning id::text`, p.Title, p.Start, p.End, kind, p.Month, p.Bootstrap, opened, actor, digest).Scan(&sid)
	return sid, e
}

func (s *Service) RunSchedule(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		run, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := s.Schedule(run)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("forward monthly: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Schedule commits each month separately so an incomplete next month never
// rolls back an already bookable first event.
func (s *Service) Schedule(ctx context.Context) error {
	for range 2 {
		more, e := s.scheduleOne(ctx)
		if e != nil || !more {
			return e
		}
	}
	return nil
}

// Recheck only still-open events. A correction must not rewrite their dates,
// cancel existing entries or prevent a different, valid month from opening.
func (s *Service) recheckCalendar(ctx context.Context, tx *sql.Tx, now time.Time) error {
	rows, e := tx.QueryContext(ctx, `select id,starts::text,ends::text from forward_seasons
 where closed_at is null and published is distinct from ends and rules_version='daily-v1'
 and (starts+time '09:30') at time zone 'Asia/Shanghai'>$1 order by id`, now)
	if e != nil {
		return e
	}
	type window struct {
		id         int64
		start, end string
	}
	var windows []window
	for rows.Next() {
		var w window
		if e = rows.Scan(&w.id, &w.start, &w.end); e != nil {
			rows.Close()
			return e
		}
		windows = append(windows, w)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	for _, w := range windows {
		var missing any
		d, _, err := s.calendarWindow(ctx, parseDay(w.start), parseDay(w.end))
		var gap calendarGap
		switch {
		case errors.As(err, &gap):
			missing = gap.day
		case err != nil:
			return err
		case len(d) == 0 || date(d[0]) != w.start:
			missing = w.start
		case date(d[len(d)-1]) != w.end:
			missing = w.end
		}
		if _, e = tx.ExecContext(ctx, "update forward_seasons set calendar_gap=$2 where id=$1 and calendar_gap is distinct from $2::date", w.id, missing); e != nil {
			return e
		}
	}
	return nil
}

func (s *Service) scheduleOne(ctx context.Context) (bool, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	var resume sql.NullString
	e = tx.QueryRowContext(ctx, "select next_month::text from forward_schedule_state where singleton for update skip locked").Scan(&resume)
	if e == sql.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	now, e := s.now(ctx, tx)
	if e != nil {
		return false, e
	}
	if e = s.recheckCalendar(ctx, tx, now); e != nil {
		return false, e
	}
	var last sql.NullString
	var future, first bool
	e = tx.QueryRowContext(ctx, `select month_key::text,(starts+time '09:30') at time zone 'Asia/Shanghai'>$1,bootstrap from forward_seasons where kind='monthly' order by month_key desc limit 1`, now).Scan(&last, &future, &first)
	if e != nil && e != sql.ErrNoRows {
		return false, e
	}
	month := monthOf(now)
	if last.Valid && !parseDay(last.String).Before(month) {
		month = parseDay(last.String).AddDate(0, 1, 0)
	}
	if resume.Valid && parseDay(resume.String).After(month) {
		month = parseDay(resume.String)
	}
	success := func(next any) error {
		_, err := tx.ExecContext(ctx, `update forward_schedule_state set revision=revision+1,checked_at=$1,
 succeeded_at=case when gap is null and $2::date is null then $1 else succeeded_at end,
 problem=case when gap is not null then 'calendar' when $2::date is not null then 'searching' end,
 missing_day=gap,next_month=$2 from
 (select min(calendar_gap) gap from forward_seasons where (starts+time '09:30') at time zone 'Asia/Shanghai'>$1) pending`, now, next)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if future && !first {
		return false, success(nil)
	}
	// A missing future successor is retried even if the bootstrap already began.
	bootstrap := !future && (!last.Valid || parseDay(last.String).Before(monthOf(now)))
	for range 4 {
		plan, err := s.monthlyPlan(ctx, now, month, bootstrap)
		if err != nil {
			var gap calendarGap
			if !errors.As(err, &gap) {
				return false, err
			}
			_, e = tx.ExecContext(ctx, "update forward_schedule_state set checked_at=$1,problem='calendar',missing_day=$2,next_month=$3,revision=revision+1", now, gap.day, date(month))
			if e != nil {
				return false, e
			}
			if e = tx.Commit(); e != nil {
				return false, e
			}
			return false, err
		}
		if plan.Start == "" {
			month = month.AddDate(0, 1, 0)
			continue
		}
		if _, e = s.insertSeason(ctx, tx, plan, 0); e != nil {
			return false, e
		}
		return bootstrap, success(nil)
	}
	return false, success(date(month))
}

func adminAllowed(ctx context.Context, q rowReader, owner int64, lock bool) error {
	query := "select owner_id from forward_contest_admins where owner_id=$1 and enabled"
	if lock {
		query += " for share"
	}
	e := q.QueryRowContext(ctx, query, owner).Scan(&owner)
	if e == sql.ErrNoRows {
		return Forbidden
	}
	return e
}
func (s *Service) manualPlan(ctx context.Context, q rowReader, owner int64, p M, confirm bool) (seasonPlan, string, error) {
	plan := seasonPlan{Title: strings.TrimSpace(str(p, "title")), Start: str(p, "start_date"), End: str(p, "end_date")}
	for k := range p {
		if k != "title" && k != "start_date" && k != "end_date" && !(confirm && k == "digest") {
			return plan, "", Invalid
		}
	}
	if plan.Title == "" {
		return plan, "", issue(46017)
	}
	start, end := parseDay(plan.Start), parseDay(plan.End)
	if start.IsZero() || end.IsZero() || !start.Before(end) {
		return plan, "", issue(46018)
	}
	now, e := s.now(ctx, q)
	if e != nil {
		return plan, "", e
	}
	if deadline(plan.Start).Before(now.Add(48 * time.Hour)) {
		return plan, "", issue(46020)
	}
	days, digest, e := s.calendarWindow(ctx, start, end)
	if e != nil {
		return plan, "", issue(46010)
	}
	if len(days) < 2 || !days[0].Equal(start) || !days[len(days)-1].Equal(end) {
		return plan, "", issue(46019)
	}
	plan.Calendar = digest
	b, _ := json.Marshal([]any{owner, plan, engine, "1000000.00"})
	return plan, hash(b), nil
}

func (s *Service) admin(ctx context.Context, owner int64, op, key string, p M) (out M, err error) {
	if op == "create_season" {
		defer func() {
			if err != nil {
				result := "unavailable"
				if p := ProblemFor(err); p != nil {
					result = fmt.Sprint(p.Code)
				} else if errors.Is(err, Forbidden) {
					result = "forbidden"
				} else if errors.Is(err, Invalid) {
					result = "invalid"
				}
				log.Printf("forward manual actor=%d request=%s result=%s", owner, hash([]byte(key)), result)
			}
		}()
	}
	if err = adminAllowed(ctx, s.DB, owner, false); err != nil {
		return nil, err
	}
	if op == "admin_seasons" {
		return s.seasons(ctx, true)
	}
	if op != "preview_season" && (key == "" || len(key) > 128) {
		return nil, Invalid
	}
	if op == "season_request" {
		var sid string
		e := s.DB.QueryRowContext(ctx, "select result->>'season_id' from forward_requests where owner_id=$1 and op='create_season' and token=$2", owner, key).Scan(&sid)
		if e == sql.ErrNoRows {
			return M{"committed": false, "season_id": nil}, nil
		}
		return M{"committed": true, "season_id": sid}, e
	}
	if op == "preview_season" {
		plan, digest, e := s.manualPlan(ctx, s.DB, owner, p, false)
		if e != nil {
			return nil, e
		}
		if found, e := duplicateSeason(ctx, s.DB, plan); e != nil {
			return nil, e
		} else if found {
			return nil, issue(46016)
		}
		return M{"title": plan.Title, "start_date": plan.Start, "end_date": plan.End, "capital": "1000000.00", "rules": seasonRules, "deadline": stamp(deadline(plan.Start)), "digest": digest}, nil
	}
	// Replay before mutable calendar, time and duplicate checks.
	body, _ := json.Marshal(p)
	sum := hash(body)
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = adminAllowed(ctx, tx, owner, true); e != nil {
		return nil, e
	}
	var saved []byte
	var existing string
	e = tx.QueryRowContext(ctx, `insert into forward_requests values($1,'create_season',$2,$3,null)
 on conflict(owner_id,op,token) do update set token=excluded.token returning digest,result`, owner, key, sum).Scan(&existing, &saved)
	if e != nil {
		return nil, e
	}
	if existing != sum {
		return nil, issue(46013)
	}
	if saved != nil {
		e = json.Unmarshal(saved, &out)
		return out, e
	}
	plan, digest, e := s.manualPlan(ctx, tx, owner, p, true)
	if e != nil {
		return nil, e
	}
	if str(p, "digest") != digest {
		return nil, issue(46005)
	}
	var locked bool
	if e = tx.QueryRowContext(ctx, "select singleton from forward_schedule_state for update").Scan(&locked); e != nil {
		return nil, e
	}
	sid, e := s.insertSeason(ctx, tx, plan, owner)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "insert into forward_season_audit(season_id,actor,request_ref,result) values($1,$2,$3,'created')", sid, owner, hash([]byte(key))); e != nil {
		return nil, e
	}
	now, e := s.now(ctx, tx)
	if e != nil {
		return nil, e
	}
	out, e = decode(tx.QueryRowContext(ctx, "select row_to_json(v) from ("+seasonProjection(true)+" where s.id=$2)v", now, sid))
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "update forward_requests set result=$3 where owner_id=$1 and op='create_season' and token=$2", owner, key, string(raw)); e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
