package console

import (
	"context"
	"database/sql"
	"net/url"
	"slices"
)

func validate(c Config) error {
	origin, e := url.Parse(c.Origin)
	if e != nil || origin.Hostname() == "" || origin.User != nil || origin.Scheme+"://"+origin.Host != c.Origin ||
		(origin.Scheme != "https" && !(origin.Scheme == "http" && slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, origin.Hostname()))) {
		return invalid
	}
	files := map[string]bool{c.KeyFile: true, c.ControlFile: true}
	if c.KeyFile == c.ControlFile {
		return invalid
	}
	for _, t := range c.Targets {
		if !alias.MatchString(t.ID) || !alias.MatchString(t.Env) || !alias.MatchString(t.Database) {
			return invalid
		}
		for _, f := range []string{t.ReadFile, t.WriteFile} {
			if f != "" {
				if files[f] {
					return invalid
				}
				files[f] = true
			}
		}
		if t.DirectSQL && (len(t.Admins) != 1 || t.Admins[0] != "1" || len(t.Readers) != 0 || len(t.Tables) != 0) {
			return invalid
		}
		for _, group := range [][]string{t.Readers, t.Admins} {
			for _, id := range group {
				if !actorID.MatchString(id) {
					return invalid
				}
			}
		}
		tables := map[string]bool{}
		for _, r := range t.Tables {
			key := r.Schema + "." + r.Table
			if tables[key] || !safeObject(r.Schema) || !safeObject(r.Table) || !tokenID.MatchString(r.StructureVersion) || len(r.Read) == 0 {
				return invalid
			}
			tables[key] = true
			for _, cols := range [][]string{r.Read, r.Insert, r.Update, r.PrimaryKey} {
				for i, col := range cols {
					if !safeObject(col) || slices.Contains(cols[:i], col) || !slices.Contains(r.Read, col) {
						return invalid
					}
				}
			}
		}
	}
	return nil
}

// Epochs are append-only. Serialize publication, reject rollbacks and reject a
// different manifest under an existing revision. Old sessions cannot mint new
// write intents after the revision advances.
func (s *Service) publish(ctx context.Context) error {
	tx, e := s.ctl.BeginTx(ctx, nil)
	if e != nil {
		return auditDown
	}
	defer tx.Rollback()
	var database string
	if tx.QueryRowContext(ctx, "SELECT current_database()").Scan(&database) != nil || checkRole(ctx, tx, database) != nil {
		return invalid
	}
	for _, t := range s.targets {
		if t.Database == database {
			return invalid
		}
	}
	if _, e = tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock(12490128)"); e != nil {
		return auditDown
	}
	var rev int64
	var policy string
	e = tx.QueryRowContext(ctx, "SELECT revision,policy FROM ql_console.policy_epoch ORDER BY revision DESC LIMIT 1").Scan(&rev, &policy)
	if e != nil && e != sql.ErrNoRows {
		return auditDown
	}
	if rev > s.cfg.Revision || rev == s.cfg.Revision && policy != s.policy() {
		return invalid
	}
	if rev < s.cfg.Revision {
		if _, e = tx.ExecContext(ctx, "INSERT INTO ql_console.policy_epoch(revision,policy) VALUES($1,$2)", s.cfg.Revision, s.policy()); e != nil {
			return auditDown
		}
		if _, e = tx.ExecContext(ctx, "UPDATE ql_console.workspace SET revoked_at=clock_timestamp() WHERE revoked_at IS NULL"); e != nil {
			return auditDown
		}
	}
	return tx.Commit()
}
