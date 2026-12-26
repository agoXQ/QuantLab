package frozen

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sync/atomic"

	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// Scope the probe to this reader or publication transaction. Never cache
// a canceled probe, nor share a capability across databases or principals.
type digestSupport struct{ state atomic.Int32 }

func (d *digestSupport) enabled(ctx context.Context, src snapshotSource) (bool, error) {
	if replaymetrics.Disabled(ctx, "digest") {
		return false, nil
	}
	if state := d.state.Load(); state != 0 {
		return state > 0, nil
	}
	const probe = `SELECT COALESCE(pg_catalog.has_function_privilege(
 pg_catalog.to_regprocedure('pg_catalog.sha256(bytea)'), 'EXECUTE'), false)`
	var ok bool
	replaymetrics.Add(ctx, "digest_probes", 1)
	if err := src.QueryRowContext(ctx, probe).Scan(&ok); err != nil {
		return false, err
	}
	if ok {
		d.state.Store(1)
	} else {
		d.state.Store(-1)
		replaymetrics.Add(ctx, "digest_unavailable", 1)
	}
	return ok, nil
}

func checkedDigest(raw []byte, hashOnly bool) string {
	if !hashOnly {
		return digest(raw)
	}
	if len(raw) != sha256.Size {
		return ""
	}
	return fmt.Sprintf("sha256:%x", raw)
}
