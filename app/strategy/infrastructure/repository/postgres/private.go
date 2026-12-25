package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	dom "github.com/agoXQ/QuantLab/app/strategy/domain/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/domain/version"
	"strings"
	"time"
)

type PrivateWrite struct {
	Command, Mode, Title, BaseTitle, BaseVisibility, BaseStatus, Digest string
	Owner, Source, Version, Current                                     int64
	Hash                                                                []byte
	Draft                                                               version.StrategyVersion
}
type Receipt struct {
	Strategy, Version int64
	Reason            string
}
type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func ReceiptFor(ctx context.Context, db rowReader, owner int64, key string, hash []byte) (Receipt, error) {
	var r Receipt
	var saved []byte
	e := db.QueryRowContext(ctx, "SELECT fingerprint,strategy_id,version_id,reason FROM strategy_command_receipt WHERE owner_id=$1 AND command_id=$2", owner, key).Scan(&saved, &r.Strategy, &r.Version, &r.Reason)
	if e == nil && hash != nil && !bytes.Equal(hash, saved) {
		return Receipt{Reason: "COMMAND_CONFLICT"}, nil
	}
	return r, e
}

// Serialize retries by command before locking the source. Infrastructure failures
// roll back everything, while definitive business rejections are replayable.
func CommitPrivate(ctx context.Context, db *sql.DB, w PrivateWrite) (Receipt, error) {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return Receipt{}, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", w.Command); e != nil {
		return Receipt{}, e
	}
	if r, e := ReceiptFor(ctx, tx, w.Owner, w.Command, w.Hash); e != sql.ErrNoRows {
		return r, e
	}
	r, e := w.apply(ctx, tx)
	if e != nil {
		return Receipt{}, e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO strategy_command_receipt(command_id,owner_id,fingerprint,strategy_id,version_id,reason) VALUES($1,$2,$3,$4,$5,$6)`, w.Command, w.Owner, w.Hash, r.Strategy, r.Version, r.Reason)
	if e != nil {
		return Receipt{}, e
	}
	return r, tx.Commit()
}

func (w PrivateWrite) apply(ctx context.Context, tx *sql.Tx) (Receipt, error) {
	v := w.Draft
	if _, issues := v.Preview(); len(issues) > 0 || w.Owner <= 0 || strings.TrimSpace(w.Title) == "" || len(w.Title) > dom.MaxTitleLength || w.Digest == "" {
		return Receipt{Reason: "INVALID_DRAFT"}, nil
	}
	switch w.Mode {
	case "new":
		if w.Source != 0 || w.Version != 0 || w.Current != 0 {
			return Receipt{Reason: "INVALID_TARGET"}, nil
		}
	case "copy", "append":
		var current int64
		var title, visibility, state string
		e := tx.QueryRowContext(ctx, `SELECT COALESCE(current_version_id,0),title,visibility,status FROM strategy
 WHERE id=$1 AND deletion_token IS NULL AND author_id=$2 AND EXISTS(SELECT 1 FROM strategy_version WHERE id=$3 AND strategy_id=$1) FOR UPDATE`, w.Source, w.Owner, w.Version).Scan(&current, &title, &visibility, &state)
		if e == sql.ErrNoRows {
			return Receipt{Reason: "NOT_FOUND"}, nil
		}
		if e != nil {
			return Receipt{}, e
		}
		if current != w.Current || title != w.BaseTitle || visibility != w.BaseVisibility || state != w.BaseStatus || w.Mode == "append" && (visibility != "PRIVATE" || state == "ARCHIVED" || state == "PUBLISHED" || w.Title != title) {
			return Receipt{Reason: "BASE_CHANGED"}, nil
		}
	default:
		return Receipt{Reason: "INVALID_TARGET"}, nil
	}
	v.StrategyID = w.Source
	if w.Mode != "append" {
		if e := tx.QueryRowContext(ctx, `INSERT INTO strategy(author_id,title,visibility,source_strategy_id) VALUES($1,$2,'PRIVATE',NULLIF($3::bigint,0)) RETURNING id`, w.Owner, w.Title, w.Source).Scan(&v.StrategyID); e != nil {
			return Receipt{}, e
		}
	}
	var n int
	if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM strategy_version WHERE strategy_id=$1", v.StrategyID).Scan(&n); e != nil {
		return Receipt{}, e
	}
	v.VersionNo = fmt.Sprintf("v%d", n+1)
	v.CreatedBy = w.Owner
	v.CreatedAt = time.Now()
	if e := insertVersion(ctx, tx, &v); e != nil {
		return Receipt{}, e
	}
	if _, e := tx.ExecContext(ctx, "UPDATE strategy SET current_version_id=$1,status=CASE WHEN status='DRAFT' THEN 'CONFIGURED' ELSE status END,updated_at=now() WHERE id=$2", v.ID, v.StrategyID); e != nil {
		return Receipt{}, e
	}
	if _, e := tx.ExecContext(ctx, `INSERT INTO strategy_version_source(version_id,command_id,mode,source_strategy_id,source_version_id,digest)
 VALUES($1,$2,$3,NULLIF($4::bigint,0),NULLIF($5::bigint,0),$6)`, v.ID, w.Command, w.Mode, w.Source, w.Version, w.Digest); e != nil {
		return Receipt{}, e
	}
	_, e := tx.ExecContext(ctx, `INSERT INTO strategy_event_outbox(event_id,strategy_id,version_id,kind) VALUES($1,$2,$3,'strategy.version.created')`, w.Command, v.StrategyID, v.ID)
	return Receipt{Strategy: v.StrategyID, Version: v.ID}, e
}
