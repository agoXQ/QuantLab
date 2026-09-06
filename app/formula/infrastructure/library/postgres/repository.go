package postgres

import (
	"context"
	"database/sql"
	"fmt"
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
ALTER TABLE saved_formula ADD COLUMN IF NOT EXISTS visibility INT NOT NULL DEFAULT 1;
CREATE INDEX IF NOT EXISTS idx_saved_formula_owner_updated ON saved_formula(owner_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_saved_formula_owner_type ON saved_formula(owner_id, rule_type, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_saved_formula_public_updated ON saved_formula(visibility, updated_at DESC, id DESC);`
	_, err := db.ExecContext(ctx, stmt)
	return err
}

func (r *Repository) Create(ctx context.Context, f *domainLibrary.SavedFormula) error {
	const stmt = `
INSERT INTO saved_formula (owner_id, name, rule_type, expression, description, visibility, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id`
	return r.db.QueryRowContext(ctx, stmt,
		f.OwnerID, f.Name, f.RuleType, f.Expression, f.Description, f.Visibility, f.CreatedAt, f.UpdatedAt,
	).Scan(&f.ID)
}

func (r *Repository) Update(ctx context.Context, f *domainLibrary.SavedFormula) error {
	const stmt = `
UPDATE saved_formula
SET name = $3, rule_type = $4, expression = $5, description = $6, visibility = $7, updated_at = $8
WHERE id = $1 AND owner_id = $2`
	res, err := r.db.ExecContext(ctx, stmt,
		f.ID, f.OwnerID, f.Name, f.RuleType, f.Expression, f.Description, f.Visibility, f.UpdatedAt,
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
RETURNING id, owner_id, name, rule_type, expression, description, visibility, created_at, updated_at`
	var f domainLibrary.SavedFormula
	err := r.db.QueryRowContext(ctx, stmt, id, ownerID, domainLibrary.VisibilityPublic, updatedAt).Scan(
		&f.ID, &f.OwnerID, &f.Name, &f.RuleType, &f.Expression, &f.Description, &f.Visibility, &f.CreatedAt, &f.UpdatedAt,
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
SELECT id, owner_id, name, rule_type, expression, description, visibility, created_at, updated_at
FROM saved_formula
WHERE id = $1 AND owner_id = $2`
	var f domainLibrary.SavedFormula
	err := r.db.QueryRowContext(ctx, q, id, ownerID).Scan(
		&f.ID, &f.OwnerID, &f.Name, &f.RuleType, &f.Expression, &f.Description, &f.Visibility, &f.CreatedAt, &f.UpdatedAt,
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
	args := []any{q.Limit, q.Offset}
	stmt := `
SELECT id, owner_id, name, rule_type, expression, description, visibility, created_at, updated_at
FROM saved_formula
WHERE 1 = 1`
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
	stmt += ` ORDER BY updated_at DESC, id DESC LIMIT $1 OFFSET $2`
	rows, err := r.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]*domainLibrary.SavedFormula, 0)
	for rows.Next() {
		var f domainLibrary.SavedFormula
		if err := rows.Scan(&f.ID, &f.OwnerID, &f.Name, &f.RuleType, &f.Expression, &f.Description, &f.Visibility, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, &f)
	}
	return items, rows.Err()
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
