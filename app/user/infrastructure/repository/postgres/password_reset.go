package postgres

import (
	"context"
	"database/sql"
	"errors"
	d "github.com/agoXQ/QuantLab/app/user/domain/passwordreset"
	"github.com/lib/pq"
	"math"
	"slices"
	"time"
)

type ResetStore struct {
	DB           *sql.DB
	ConfigDigest string
	ProtectedIDs []int64
}
type ResetTx struct {
	*sql.Tx
	Ctx context.Context
}

var ErrPolicy = errors.New("reset disabled")

func (r ResetStore) Record(ctx context.Context, event d.Event, result string) error {
	return record(ctx, r.DB, event, result)
}
func (t *ResetTx) Record(ctx context.Context, event d.Event, result string) error {
	return record(ctx, t.Tx, event, result)
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func record(ctx context.Context, db executor, e d.Event, result string) error {
	_, err := db.ExecContext(ctx, `insert into auth_reset_audit(request_id,issue_id,action,result,actor_type,actor_id,issuer_id,target_id,method,reason)
 values($1,nullif($2,'')::uuid,$3,$4,$5,nullif($6::bigint,0),nullif($7::bigint,0),nullif($8::bigint,0),nullif($9,''),nullif($10,''))`, e.Request, e.Issue, e.Action, result, e.ActorType, e.Actor, e.Issuer, e.Target, e.Method, e.Reason)
	return err
}
func (r ResetStore) ByDigest(ctx context.Context, digest []byte) (int64, error) {
	var id int64
	e := r.DB.QueryRowContext(ctx, `SELECT coalesce((SELECT target_id FROM auth_reset_link WHERE token_digest=$1),0)
FROM auth_reset_policy WHERE singleton AND enabled AND config_digest=$2 AND protected_ids=$3`, digest, r.ConfigDigest, pq.Array(r.ProtectedIDs)).Scan(&id)
	return id, e
}
func readAccount(row *sql.Row) (d.Account, error) {
	var a d.Account
	e := row.Scan(&a.ID, &a.Name, &a.Email, &a.Status, &a.Hash, &a.Eligibility, &a.Session)
	return a, e
}

const accountCols = "SELECT id,username,email,status,password_hash,eligibility_version,session_version FROM app_user WHERE "

func (r ResetStore) Account(ctx context.Context, id int64) (d.Account, error) {
	return readAccount(r.DB.QueryRowContext(ctx, accountCols+"id=$1", id))
}
func (r ResetStore) Lock(ctx context.Context, id int64, email string) (d.Transaction, d.Snapshot, error) {
	var s d.Snapshot
	tx, e := r.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, s, e
	}
	ok := false
	defer func() {
		if !ok {
			tx.Rollback()
		}
	}()
	var ids pq.Int64Array
	e = tx.QueryRowContext(ctx, "select revision,protected_ids from auth_reset_policy where singleton and enabled and config_digest=$1 for share", r.ConfigDigest).Scan(&s.Revision, &ids)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, s, ErrPolicy
	}
	if e != nil {
		return nil, s, e
	}
	if !slices.Equal([]int64(ids), r.ProtectedIDs) {
		return nil, s, ErrPolicy
	}
	s.Actor, e = readAccount(tx.QueryRowContext(ctx, accountCols+"id=1 for share"))
	if e != nil {
		return nil, s, e
	}
	if email != "" {
		e = tx.QueryRowContext(ctx, "select id from app_user where lower(email)=lower($1)", email).Scan(&id)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return nil, s, e
		}
		if errors.Is(e, sql.ErrNoRows) {
			id = 0
		}
	}
	if id == 1 {
		s.Target = s.Actor
	} else if id > 1 {
		s.Target, e = readAccount(tx.QueryRowContext(ctx, accountCols+"id=$1 for update", id))
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return nil, s, e
		}
	}
	for _, v := range ids {
		if v == id {
			s.Protected = true
		}
	}
	l := &s.Link
	e = tx.QueryRowContext(ctx, `select issue_id,state,issued_at,expires_at,actor_version,target_version,token_digest from auth_reset_link where target_id=$1 for update`, id).Scan(&l.ID, &l.State, &l.Issued, &l.Expires, &l.ActorVersion, &l.TargetVersion, &l.Digest)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return nil, s, e
	}
	l.Issued, l.Expires = l.Issued.UTC(), l.Expires.UTC()
	l.Next = l.Issued.Add(time.Minute)
	if e = tx.QueryRowContext(ctx, "select clock_timestamp()").Scan(&s.Now); e != nil {
		return nil, s, e
	}
	s.Now = s.Now.UTC()
	ok = true
	return &ResetTx{tx, ctx}, s, nil
}
func (t *ResetTx) Put(s d.Snapshot, id string, digest []byte) error {
	_, e := t.ExecContext(t.Ctx, `insert into auth_reset_link as l(target_id,issue_id,issuer_id,actor_version,target_version,issued_at,expires_at,state,token_digest)
 values($1,$2,1,$3,$4,$5,$6,'PENDING',$7) on conflict(target_id) do update set issue_id=excluded.issue_id,actor_version=excluded.actor_version,target_version=excluded.target_version,
 issued_at=excluded.issued_at,expires_at=excluded.expires_at,state='PENDING',token_digest=excluded.token_digest,closed_at=null`, s.Target.ID, id, s.Actor.Eligibility, s.Target.Eligibility, s.Now, s.Now.Add(15*time.Minute), digest)
	return e
}
func (t *ResetTx) One(q string, args ...any) error {
	res, e := t.ExecContext(t.Ctx, q, args...)
	if e != nil {
		return e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return errors.New("unexpected reset row count")
	}
	return nil
}
func (t *ResetTx) CloseLink(s d.Snapshot, state string) error {
	return t.One("update auth_reset_link set state=$1,closed_at=$2,token_digest=null where issue_id=$3 and state='PENDING'", state, s.Now, s.Link.ID)
}
func (t *ResetTx) Consume(s d.Snapshot, hash string) error {
	if e := t.One("update app_user set password_hash=$1,updated_at=$2,session_version=session_version+1 where id=$3 and eligibility_version=$4", hash, s.Now, s.Target.ID, s.Target.Eligibility); e != nil {
		return e
	}
	return t.CloseLink(s, "USED")
}

// Reserve is independent of the business transaction. Only successful reauthentication releases a slot.
func (r ResetStore) Reserve(ctx context.Context, key string, window time.Duration, max int) (int, func() error, error) {
	tx, e := r.DB.BeginTx(ctx, nil)
	if e != nil {
		return 0, nil, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "insert into auth_reset_limit(bucket) values($1) on conflict do nothing", key); e != nil {
		return 0, nil, e
	}
	var locked int
	if e = tx.QueryRowContext(ctx, "select 1 from auth_reset_limit where bucket=$1 for update", key).Scan(&locked); e != nil {
		return 0, nil, e
	}
	var now time.Time
	if e = tx.QueryRowContext(ctx, "select clock_timestamp()").Scan(&now); e != nil {
		return 0, nil, e
	}
	var count int
	var first sql.NullTime
	if e = tx.QueryRowContext(ctx, `select count(*),min(v) from auth_reset_limit,unnest(stamps) v where bucket=$1 and v>$2`, key, now.Add(-window)).Scan(&count, &first); e != nil {
		return 0, nil, e
	}
	if count >= max {
		return int(math.Ceil(first.Time.Add(window).Sub(now).Seconds())), nil, nil
	}
	if _, e = tx.ExecContext(ctx, `update auth_reset_limit set stamps=array(select v from unnest(stamps) v where v>$2) || array[$3::timestamptz] where bucket=$1`, key, now.Add(-window), now); e != nil {
		return 0, nil, e
	}
	if e = tx.Commit(); e != nil {
		return 0, nil, e
	}
	return 0, func() error {
		_, e := r.DB.ExecContext(ctx, "update auth_reset_limit set stamps=array_remove(stamps,$2) where bucket=$1", key, now)
		return e
	}, nil
}
