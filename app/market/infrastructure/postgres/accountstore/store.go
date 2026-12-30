package accountstore

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/lib/pq"
)

//go:embed schema.sql
var schema string

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, schema)
	return err
}

type Store struct{ DB *sql.DB }

func (s Store) Replace(ctx context.Context, owner int64, data accountdata.Data) (int64, error) {
	if owner <= 0 {
		return 0, accountdata.ErrAccess
	}
	if err := accountdata.Validate(data); err != nil {
		return 0, err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if len(payload) > 512<<10 {
		return 0, fmt.Errorf("%w: 快照超过 512 KiB", accountdata.ErrInvalid)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var epoch, revision int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO market_account_formula_access (owner_id) VALUES ($1)
		ON CONFLICT (owner_id) DO UPDATE SET enabled = TRUE
		RETURNING epoch`, owner).Scan(&epoch)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO market_account_formula_snapshot (owner_id, epoch, payload)
		VALUES ($1, $2, $3::jsonb) RETURNING revision`, owner, epoch, string(payload)).Scan(&revision)
	if err != nil {
		return 0, err
	}
	return revision, tx.Commit()
}

func (s Store) Revoke(ctx context.Context, owner int64) error {
	if owner <= 0 {
		return accountdata.ErrAccess
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO market_account_formula_access (owner_id, enabled) VALUES ($1, FALSE)
		ON CONFLICT (owner_id) DO UPDATE SET enabled = FALSE,
		    epoch = market_account_formula_access.epoch + 1 WHERE market_account_formula_access.enabled`, owner)
	return err
}

// Latest returns the account frontier. Zero pins the absence of a snapshot.
func (s Store) Latest(ctx context.Context, owner int64) (int64, error) {
	if owner <= 0 {
		return 0, accountdata.ErrAccess
	}
	var revision int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(max(s.revision),0)
		FROM market_account_formula_access a
		JOIN market_account_formula_snapshot s ON s.owner_id = a.owner_id AND s.epoch = a.epoch
		WHERE a.owner_id = $1 AND a.enabled`, owner).Scan(&revision)
	return revision, err
}

// Read resolves all cutoffs under one database read snapshot. A fixed revision
// must belong to the caller and the caller's current authorization epoch.
func (s Store) Read(ctx context.Context, owner int64, revision *int64, cutoffs []time.Time) ([]*accountdata.Data, int64, error) {
	return ReadAt(ctx, s.DB, owner, revision, cutoffs)
}
func ReadAt(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, owner int64, revision *int64, cutoffs []time.Time) ([]*accountdata.Data, int64, error) {
	if owner <= 0 {
		return nil, 0, accountdata.ErrAccess
	}
	rows, err := db.QueryContext(ctx, `
		WITH grant_state AS (
		    SELECT COALESCE(a.enabled,TRUE) AND ($2::bigint IS NULL OR $2=0 OR EXISTS (
		        SELECT 1 FROM market_account_formula_snapshot p
		        WHERE p.owner_id=$1 AND p.epoch=a.epoch AND p.revision=$2
		    )) AS allowed, a.epoch
		    FROM (SELECT 1) seed LEFT JOIN market_account_formula_access a ON a.owner_id=$1
		), frontier AS (
		    SELECT g.*, COALESCE($2::bigint,(
		        SELECT max(s.revision) FROM market_account_formula_snapshot s
		        WHERE s.owner_id=$1 AND s.epoch=g.epoch
		    ),0) AS revision FROM grant_state g
		)
		SELECT f.allowed, f.revision, r.revision,
		    CASE WHEN row_number() OVER (PARTITION BY r.revision ORDER BY dates.position)=1 THEN r.payload END
		FROM frontier f
		CROSS JOIN unnest($3::timestamptz[]) WITH ORDINALITY AS dates(cutoff, position)
		LEFT JOIN LATERAL (
		    SELECT s.revision,s.payload FROM market_account_formula_snapshot s
		    WHERE f.allowed AND s.owner_id=$1 AND s.epoch=f.epoch
		      AND s.revision<=f.revision AND s.visible_at<=dates.cutoff
		    ORDER BY s.visible_at DESC,s.revision DESC LIMIT 1
		) r ON TRUE ORDER BY dates.position`, owner, revision, pq.Array(cutoffs))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]*accountdata.Data, 0, len(cutoffs))
	decoded := make(map[int64]*accountdata.Data)
	var frontier int64
	for rows.Next() {
		var allowed bool
		var id sql.NullInt64
		var payload []byte
		if err := rows.Scan(&allowed, &frontier, &id, &payload); err != nil {
			return nil, 0, err
		}
		if !allowed {
			return nil, 0, accountdata.ErrAccess
		}
		if id.Valid && decoded[id.Int64] == nil {
			var data accountdata.Data
			if err := json.Unmarshal(payload, &data); err != nil {
				return nil, 0, err
			}
			decoded[id.Int64] = &data
		}
		out = append(out, decoded[id.Int64])
	}
	return out, frontier, rows.Err()
}

// Fixed reads exactly the authorized revision, independent of the historical
// signal date. Check-only calls never transfer the private configuration.
func Fixed(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, owner, revision int64, latest, load bool) (*accountdata.Data, error) {
	if owner <= 0 || revision <= 0 {
		return nil, accountdata.ErrAccess
	}
	var raw []byte
	err := db.QueryRowContext(ctx, `SELECT CASE WHEN $4 THEN s.payload END
 FROM market_account_formula_snapshot s JOIN market_account_formula_access a
 ON a.owner_id=s.owner_id AND a.epoch=s.epoch AND a.enabled
 WHERE s.owner_id=$1 AND s.revision=$2 AND s.visible_at<=statement_timestamp()
 AND (NOT $3 OR NOT EXISTS(SELECT FROM market_account_formula_snapshot n
 WHERE n.owner_id=a.owner_id AND n.epoch=a.epoch AND n.revision>s.revision))`, owner, revision, latest, load).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, accountdata.ErrAccess
	}
	if err != nil || !load {
		return nil, err
	}
	var data *accountdata.Data
	if json.Unmarshal(raw, &data) != nil || data == nil || accountdata.Validate(*data) != nil {
		return nil, accountdata.ErrAccess
	}
	return data, nil
}
