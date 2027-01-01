package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/lib/pq"
	"strconv"
	"time"

	domainLibrary "github.com/agoXQ/QuantLab/app/formula/domain/library"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	const stmt = `
SELECT pg_advisory_xact_lock(60231481);
CREATE TABLE IF NOT EXISTS saved_formula (
    id          BIGSERIAL PRIMARY KEY,
    owner_id    BIGINT NOT NULL,
    name        VARCHAR(128) NOT NULL,
    rule_type   VARCHAR(32) NOT NULL,
    expression  TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    visibility  INT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL
);
ALTER TABLE saved_formula ADD COLUMN IF NOT EXISTS formula_profile VARCHAR(32) NOT NULL DEFAULT 'quantlab_v1';
ALTER TABLE saved_formula ALTER COLUMN formula_profile SET DEFAULT 'tdx_daily_v1';
ALTER TABLE saved_formula ADD COLUMN IF NOT EXISTS visibility INT NOT NULL DEFAULT 1;
CREATE INDEX IF NOT EXISTS idx_saved_formula_owner_updated ON saved_formula(owner_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_saved_formula_owner_type ON saved_formula(owner_id, rule_type, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_saved_formula_public_updated ON saved_formula(visibility, updated_at DESC, id DESC);
CREATE TABLE IF NOT EXISTS saved_formula_revision (
    revision_id BIGSERIAL PRIMARY KEY,
    formula_id BIGINT NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    name VARCHAR(128) NOT NULL,
    expression TEXT NOT NULL,
    formula_profile VARCHAR(32) NOT NULL,
    visibility INT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_formula_revision_latest ON saved_formula_revision(formula_id,revision_id DESC);
CREATE INDEX IF NOT EXISTS idx_formula_revision_name ON saved_formula_revision(lower(name),formula_id);
CREATE OR REPLACE FUNCTION record_saved_formula_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(60231482);
    INSERT INTO saved_formula_revision(formula_id,name,expression,formula_profile,visibility)
    VALUES(NEW.id,NEW.name,NEW.expression,NEW.formula_profile,NEW.visibility);
    RETURN NEW;
END
$$;
DROP TRIGGER IF EXISTS trg_saved_formula_revision ON saved_formula;
CREATE TRIGGER trg_saved_formula_revision AFTER INSERT OR UPDATE OF name,expression,formula_profile,visibility ON saved_formula
FOR EACH ROW EXECUTE FUNCTION record_saved_formula_revision();
INSERT INTO saved_formula_revision(formula_id,name,expression,formula_profile,visibility)
SELECT f.id,f.name,f.expression,f.formula_profile,f.visibility FROM saved_formula f
WHERE NOT EXISTS (SELECT 1 FROM saved_formula_revision r WHERE r.formula_id=f.id);`
	_, err := db.ExecContext(ctx, stmt)
	return err
}

func (r *Repository) Create(ctx context.Context, f *domainLibrary.SavedFormula) error {
	const stmt = `
INSERT INTO saved_formula (owner_id, name, rule_type, expression, description, visibility, created_at, updated_at, formula_profile)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id`
	return r.db.QueryRowContext(ctx, stmt,
		f.OwnerID, f.Name, f.RuleType, f.Expression, f.Description, f.Visibility, f.CreatedAt, f.UpdatedAt, f.FormulaProfile,
	).Scan(&f.ID)
}

func (r *Repository) Update(ctx context.Context, f *domainLibrary.SavedFormula) error {
	const stmt = `
UPDATE saved_formula
SET name = $3, rule_type = $4, expression = $5, description = $6, visibility = $7, updated_at = $8, formula_profile = $9
WHERE id = $1 AND owner_id = $2`
	res, err := r.db.ExecContext(ctx, stmt,
		f.ID, f.OwnerID, f.Name, f.RuleType, f.Expression, f.Description, f.Visibility, f.UpdatedAt, f.FormulaProfile,
	)
	if err != nil {
		return err
	}
	return ensureAffected(res)
}

func (r *Repository) Publish(ctx context.Context, ownerID, id int64, updatedAt time.Time) (*domainLibrary.SavedFormula, error) {
	const stmt = `
UPDATE saved_formula
SET visibility = $3, updated_at = $4
WHERE id = $1 AND owner_id = $2
RETURNING id, owner_id, name, rule_type, expression, description, visibility, created_at, updated_at, COALESCE(NULLIF(formula_profile, ''), 'quantlab_v1')`
	var f domainLibrary.SavedFormula
	err := r.db.QueryRowContext(ctx, stmt, id, ownerID, domainLibrary.VisibilityPublic, updatedAt).Scan(
		&f.ID, &f.OwnerID, &f.Name, &f.RuleType, &f.Expression, &f.Description, &f.Visibility, &f.CreatedAt, &f.UpdatedAt, &f.FormulaProfile,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("formula not found")
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *Repository) Delete(ctx context.Context, ownerID, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM saved_formula WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	return ensureAffected(res)
}

func (r *Repository) Get(ctx context.Context, ownerID, id int64) (*domainLibrary.SavedFormula, error) {
	const q = `
SELECT id, owner_id, name, rule_type, expression, description, visibility, created_at, updated_at, COALESCE(NULLIF(formula_profile, ''), 'quantlab_v1')
FROM saved_formula
WHERE id = $1 AND owner_id = $2`
	var f domainLibrary.SavedFormula
	err := r.db.QueryRowContext(ctx, q, id, ownerID).Scan(
		&f.ID, &f.OwnerID, &f.Name, &f.RuleType, &f.Expression, &f.Description, &f.Visibility, &f.CreatedAt, &f.UpdatedAt, &f.FormulaProfile,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("formula not found")
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *Repository) List(ctx context.Context, q domainLibrary.ListQuery) ([]*domainLibrary.SavedFormula, error) {
	args := []any{}
	stmt := `
SELECT id, owner_id, name, rule_type, expression, description, visibility, created_at, updated_at, COALESCE(NULLIF(formula_profile, ''), 'quantlab_v1')
FROM saved_formula
WHERE 1 = 1`
	if len(q.IDs) > 0 {
		stmt += " AND id=ANY($1)"
		args = append(args, pq.Array(q.IDs))
	}
	if q.PublicOnly {
		stmt += fmt.Sprintf(` AND visibility = $%d`, len(args)+1)
		args = append(args, domainLibrary.VisibilityPublic)
	} else {
		stmt += fmt.Sprintf(` AND owner_id = $%d`, len(args)+1)
		args = append(args, q.OwnerID)
	}
	if q.RuleType != "" {
		stmt += fmt.Sprintf(` AND rule_type = $%d`, len(args)+1)
		args = append(args, q.RuleType)
	}
	if q.Keyword != "" {
		stmt += fmt.Sprintf(" AND strpos(lower(concat_ws(chr(10),name,description,expression)), lower($%d))>0", len(args)+1)
		args = append(args, q.Keyword)
	}
	stmt += " ORDER BY updated_at DESC, id DESC"
	// Public availability is a DSL rule. Filter before counting in the same ordered snapshot.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if q.Accept == nil {
		if q.Total != nil {
			if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM ("+stmt+") results", args...).Scan(q.Total); err != nil {
				return nil, err
			}
		}
		stmt += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
		args = append(args, q.Limit, q.Offset)
	}
	rows, err := tx.QueryContext(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	total := 0
	items := make([]*domainLibrary.SavedFormula, 0)
	for rows.Next() {
		var f domainLibrary.SavedFormula
		if err := rows.Scan(&f.ID, &f.OwnerID, &f.Name, &f.RuleType, &f.Expression, &f.Description, &f.Visibility, &f.CreatedAt, &f.UpdatedAt, &f.FormulaProfile); err != nil {
			return nil, err
		}
		if q.Accept != nil {
			if !q.Accept(&f) {
				continue
			}
			total++
			if total <= q.Offset || len(items) >= q.Limit {
				continue
			}
		}
		items = append(items, &f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if q.Accept != nil && q.Total != nil {
		*q.Total = total
	}
	return items, tx.Commit()
}

func ensureAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("formula not found")
	}
	return nil
}

func (r *Repository) FindIndicator(ctx context.Context, ownerID int64, name string, at time.Time) (*domainLibrary.SavedFormula, error) {
	revision, pinned := domainLibrary.IndicatorFrontier(ctx)
	rows, err := r.db.QueryContext(ctx, `
		SELECT f.id, f.owner_id, v.name, v.expression, v.formula_profile, v.recorded_at
		FROM (SELECT DISTINCT formula_id FROM saved_formula_revision WHERE lower(name)=lower($2) AND (NOT $4 AND recorded_at<=$3 OR $4 AND revision_id<=$5)) ids
		JOIN saved_formula f ON f.id=ids.formula_id
		JOIN LATERAL (
		  SELECT name,expression,formula_profile,visibility,recorded_at
		  FROM saved_formula_revision WHERE formula_id=f.id AND (NOT $4 AND recorded_at<=$3 OR $4 AND revision_id<=$5)
		  ORDER BY revision_id DESC LIMIT 1
		) v ON lower(v.name)=lower($2)
		WHERE ($1>0 AND f.owner_id=$1) OR (f.visibility=2 AND v.visibility=2)
		ORDER BY ($1>0 AND f.owner_id=$1) DESC, f.id
		LIMIT 2`, ownerID, name, at, pinned, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *domainLibrary.SavedFormula
	for rows.Next() {
		f := new(domainLibrary.SavedFormula)
		if err := rows.Scan(&f.ID, &f.OwnerID, &f.Name, &f.Expression, &f.FormulaProfile, &f.UpdatedAt); err != nil {
			return nil, err
		}
		if found == nil {
			found = f
		} else if ownerID <= 0 || (found.OwnerID == ownerID) == (f.OwnerID == ownerID) {
			return nil, domainLibrary.ErrAmbiguousIndicator
		}
	}
	return found, rows.Err()
}

func (r *Repository) LatestIndicatorRevision(ctx context.Context) (string, error) {
	var revision int64
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(max(revision_id),0) FROM saved_formula_revision`).Scan(&revision)
	return strconv.FormatInt(revision, 10), err
}
