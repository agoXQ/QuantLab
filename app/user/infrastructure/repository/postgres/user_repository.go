package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	userErr "github.com/agoXQ/QuantLab/app/user/domain/errors"
	domuser "github.com/agoXQ/QuantLab/app/user/domain/user"
	"github.com/agoXQ/QuantLab/app/user/domain/valueobject"
)

// UserRepository persists User aggregates in PostgreSQL.
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository wires the repository against an existing *sql.DB.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// Create inserts a new user, assigning the generated id back. Unique
// violation errors map to ErrEmailTaken / ErrUsernameTaken so the
// application service does not need to inspect driver internals.
func (r *UserRepository) Create(ctx context.Context, u *domuser.User) error {
	if u == nil {
		return userErr.ErrInvalidUser
	}
	const stmt = `
		INSERT INTO app_user (
			username, email, password_hash,
			avatar, bio, nickname, location,
			status, creator_status, verified_status, membership_tier,
			created_at, updated_at, last_login_at
		) VALUES (
			$1, $2, $3,
			$4, $5, $6, $7,
			$8, $9, $10, $11,
			$12, $13, $14
		) RETURNING id`
	err := r.db.QueryRowContext(ctx, stmt,
		u.Username, u.Email, u.PasswordHash,
		nullableString(u.Avatar), nullableString(u.Bio),
		nullableString(u.Nickname), nullableString(u.Location),
		int32(u.Status), int32(u.CreatorStatus), int32(u.VerifiedStatus),
		string(u.MembershipTier),
		u.CreatedAt, u.UpdatedAt, u.LastLoginAt,
	).Scan(&u.ID)
	if err != nil {
		return mapUniqueViolation(err)
	}
	return nil
}

// Update applies profile fields only. A stale profile never writes credentials.
func (r *UserRepository) Update(ctx context.Context, u *domuser.User) error {
	if u == nil {
		return userErr.ErrInvalidUser
	}
	return r.change(ctx, `UPDATE app_user SET avatar=$2,bio=$3,nickname=$4,location=$5,updated_at=$6 WHERE id=$1`, u.ID, nullableString(u.Avatar), nullableString(u.Bio), nullableString(u.Nickname), nullableString(u.Location), u.UpdatedAt)
}
func (r *UserRepository) RecordLogin(ctx context.Context, u *domuser.User) error {
	return r.change(ctx, `UPDATE app_user SET last_login_at=$3,updated_at=$4 WHERE id=$1 AND eligibility_version=$2`, u.ID, u.EligibilityVersion, u.LastLoginAt, u.UpdatedAt)
}
func (r *UserRepository) SavePassword(ctx context.Context, u *domuser.User) error {
	return r.change(ctx, `UPDATE app_user SET password_hash=$3,updated_at=$4 WHERE id=$1 AND eligibility_version=$2`, u.ID, u.EligibilityVersion, u.PasswordHash, u.UpdatedAt)
}
func (r *UserRepository) SaveAccount(ctx context.Context, u *domuser.User) error {
	return r.change(ctx, `UPDATE app_user SET status=$3,creator_status=$4,verified_status=$5,membership_tier=$6,updated_at=$7 WHERE id=$1 AND eligibility_version=$2`, u.ID, u.EligibilityVersion, u.Status, u.CreatorStatus, u.VerifiedStatus, u.MembershipTier, u.UpdatedAt)
}
func (r *UserRepository) change(ctx context.Context, q string, args ...any) error {
	res, err := r.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return userErr.ErrUserNotFound
	}
	return nil
}

// Get loads one user.
func (r *UserRepository) Get(ctx context.Context, id int64) (*domuser.User, error) {
	const q = `
		SELECT id, username, email, password_hash,
		       COALESCE(avatar, ''), COALESCE(bio, ''),
		       COALESCE(nickname, ''), COALESCE(location, ''),
		       status, creator_status, verified_status, membership_tier,
		       created_at, updated_at, last_login_at,
		       strategy_count, backtest_count,session_version,eligibility_version
		FROM app_user WHERE id = $1`
	row := r.db.QueryRowContext(ctx, q, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, userErr.ErrUserNotFound
	}
	return u, err
}

// GetByEmail returns the user by email.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*domuser.User, error) {
	const q = `
		SELECT id, username, email, password_hash,
		       COALESCE(avatar, ''), COALESCE(bio, ''),
		       COALESCE(nickname, ''), COALESCE(location, ''),
		       status, creator_status, verified_status, membership_tier,
		       created_at, updated_at, last_login_at,
		       strategy_count, backtest_count,session_version,eligibility_version
		FROM app_user WHERE LOWER(email) = LOWER($1)`
	row := r.db.QueryRowContext(ctx, q, email)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, userErr.ErrUserNotFound
	}
	return u, err
}

// GetByUsername returns the user by username.
func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*domuser.User, error) {
	const q = `
		SELECT id, username, email, password_hash,
		       COALESCE(avatar, ''), COALESCE(bio, ''),
		       COALESCE(nickname, ''), COALESCE(location, ''),
		       status, creator_status, verified_status, membership_tier,
		       created_at, updated_at, last_login_at,
		       strategy_count, backtest_count,session_version,eligibility_version
		FROM app_user WHERE LOWER(username) = LOWER($1)`
	row := r.db.QueryRowContext(ctx, q, username)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, userErr.ErrUserNotFound
	}
	return u, err
}

type scannable interface {
	Scan(dest ...any) error
}

func scanUser(row scannable) (*domuser.User, error) {
	var (
		u           domuser.User
		statusInt   int32
		creatorInt  int32
		verifiedInt int32
		tierStr     string
		lastLoginAt sql.NullTime
	)
	if err := row.Scan(
		&u.ID, &u.Username, &u.Email, &u.PasswordHash,
		&u.Avatar, &u.Bio, &u.Nickname, &u.Location,
		&statusInt, &creatorInt, &verifiedInt, &tierStr,
		&u.CreatedAt, &u.UpdatedAt, &lastLoginAt,
		&u.StrategyCount, &u.BacktestCount, &u.SessionVersion, &u.EligibilityVersion,
	); err != nil {
		return nil, err
	}
	u.Status = valueobject.AccountStatus(statusInt)
	u.CreatorStatus = valueobject.CreatorStatus(creatorInt)
	u.VerifiedStatus = valueobject.VerifiedStatus(verifiedInt)
	u.MembershipTier = valueobject.MembershipTier(tierStr)
	if lastLoginAt.Valid {
		t := lastLoginAt.Time
		u.LastLoginAt = &t
	}
	return &u, nil
}

// mapUniqueViolation translates a Postgres unique violation into the
// matching domain error so the application layer can react without
// peeking at driver-level types.
func mapUniqueViolation(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint") {
		switch {
		case strings.Contains(msg, "uniq_app_user_email"):
			return userErr.ErrEmailTaken
		case strings.Contains(msg, "uniq_app_user_username"):
			return userErr.ErrUsernameTaken
		}
	}
	return fmt.Errorf("user repository: %w", err)
}

// IncrementStrategyCount atomically bumps the strategy counter,
// clamping the result at zero so a stray "deleted" event cannot push
// the value negative. ErrUserNotFound surfaces when the row is gone.
func (r *UserRepository) IncrementStrategyCount(ctx context.Context, userID int64, delta int64) error {
	return r.bumpCounter(ctx, "strategy_count", userID, delta)
}

func (r *UserRepository) CountCreators(ctx context.Context) (int64, error) {
	var count int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_user WHERE status = $1 AND creator_status > $2`,
		valueobject.AccountStatusActive, valueobject.CreatorStatusRegular).Scan(&count); err != nil {
		return 0, fmt.Errorf("count creators: %w", err)
	}
	return count, nil
}

// IncrementBacktestCount mirrors IncrementStrategyCount for the
// backtest counter.
func (r *UserRepository) IncrementBacktestCount(ctx context.Context, userID int64, delta int64) error {
	return r.bumpCounter(ctx, "backtest_count", userID, delta)
}

func (r *UserRepository) bumpCounter(ctx context.Context, column string, userID int64, delta int64) error {
	stmt := fmt.Sprintf(`UPDATE app_user SET %s = GREATEST(%s + $2, 0), updated_at = NOW() WHERE id = $1`, column, column)
	res, err := r.db.ExecContext(ctx, stmt, userID, delta)
	if err != nil {
		return fmt.Errorf("bump %s: %w", column, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return userErr.ErrUserNotFound
	}
	return nil
}
