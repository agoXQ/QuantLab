package console

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"time"

	"github.com/lib/pq"
)

var capacity = errors.New("CAPACITY")

// Both roles count against the same physical connection budget, including
// idle sockets. Never queue a new dial behind another active operation.
type quota struct {
	total, local chan struct{}
	pools, all   []*sql.DB
}

// database/sql has separate pools per identity. Reclaim an idle slot on
// demand without touching checked-out connections or sharing credentials.
func reserve(slots chan struct{}, pools []*sql.DB) bool {
	select {
	case slots <- struct{}{}:
		return true
	default:
	}
	for _, pool := range pools {
		if pool.Stats().Idle > 0 {
			pool.SetMaxIdleConns(0)
			pool.SetMaxIdleConns(1)
		}
		select {
		case slots <- struct{}{}:
			return true
		default:
		}
	}
	return false
}
func (q *quota) release() { <-q.total; <-q.local }

type limitedConnector struct {
	driver.Connector
	*quota
	dsn string
}
type pgConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.QueryerContext
	driver.ExecerContext
	driver.NamedValueChecker
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}
type leasedConn struct {
	pgConn
	*quota
	socket   net.Conn
	stop     func() bool
	bad      bool
	readOnly bool
	plans    map[string]driver.StmtQueryContext
}

// Arm a new watchdog for each transaction, including BEGIN. The driver sends
// a separate CancelRequest; let PostgreSQL send its error and release its
// locks before locally timing out a cancelled read. Retain the short fallback
// on writes to stay within the existing 500 ms lock budget.
func (c *leasedConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	c.readOnly = opts.ReadOnly
	grace := 100 * time.Millisecond
	if opts.ReadOnly {
		grace = 700 * time.Millisecond
	}
	c.stop = context.AfterFunc(ctx, func() { _ = c.socket.SetDeadline(time.Now().Add(grace)) })
	tx, err := c.pgConn.BeginTx(ctx, opts)
	if err != nil {
		c.disarm(err)
		return nil, err
	}
	return &leasedTx{tx, c}, nil
}

// Prepare only the three fixed, parameterized catalog statements. The
// server owns the plans until this physical session closes. Re-execute each
// lookup against live metadata. No values or user SQL enter this map.
func (c *leasedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	// A cleanup probe is outside a transaction. Bound all socket I/O by
	// the probe budget, then discard this connection with its deadline.
	if query == readerLocksSQL {
		c.bad = true
		deadline, ok := ctx.Deadline()
		if !ok || c.socket.SetDeadline(deadline) != nil {
			return nil, context.DeadlineExceeded
		}
	}
	if !c.readOnly || (query != tableSQL && query != columnSQL && query != pinSQL) {
		return c.pgConn.QueryContext(ctx, query, args)
	}
	if c.plans == nil {
		c.plans = make(map[string]driver.StmtQueryContext, 3)
	}
	plan := c.plans[query]
	if plan == nil {
		stmt, err := c.pgConn.PrepareContext(ctx, query)
		if err != nil {
			return nil, err
		}
		var ok bool
		if plan, ok = stmt.(driver.StmtQueryContext); !ok {
			c.bad = true
			return nil, invalid
		}
		c.plans[query] = plan
	}
	return plan.QueryContext(ctx, args)
}

type leasedTx struct {
	driver.Tx
	conn *leasedConn
}

func (tx *leasedTx) Commit() error {
	err := tx.Tx.Commit()
	tx.conn.disarm(err)
	return err
}
func (tx *leasedTx) Rollback() error {
	err := tx.Tx.Rollback()
	tx.conn.disarm(err)
	return err
}
func (c *leasedConn) disarm(err error) {
	// A running callback can touch the socket later. Never pool that socket,
	// or a connection whose transaction outcome is uncertain.
	if !c.stop() || err != nil {
		c.bad = true
	}
	c.stop = nil
	c.readOnly = false
}
func (c *leasedConn) IsValid() bool { return !c.bad && c.stop == nil && c.pgConn.IsValid() }
func (c *leasedConn) ResetSession(ctx context.Context) error {
	if !c.IsValid() || c.pgConn.ResetSession(ctx) != nil {
		return driver.ErrBadConn
	}
	return nil
}
func (c *leasedConn) Close() error {
	defer c.release()
	if c.stop != nil {
		c.stop()
	}
	// An unresponsive peer must not block eviction of an idle socket.
	timer := time.AfterFunc(100*time.Millisecond, func() { _ = c.socket.Close() })
	defer timer.Stop()
	return c.pgConn.Close()
}
func (c limitedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if !reserve(c.local, c.pools) {
		return nil, capacity
	}
	if !reserve(c.total, c.all) {
		<-c.local
		return nil, capacity
	}
	cfg, err := pq.NewConfig(c.dsn)
	if err != nil {
		c.release()
		return nil, invalid
	}
	// Bound both startup and the separate cancellation handshake, including EOF.
	if cfg.ConnectTimeout <= 0 || cfg.ConnectTimeout > time.Second {
		cfg.ConnectTimeout = time.Second
	}
	if deadline, ok := ctx.Deadline(); ok {
		cfg.ConnectTimeout = min(cfg.ConnectTimeout, time.Until(deadline))
		if cfg.ConnectTimeout <= 0 {
			c.release()
			return nil, context.DeadlineExceeded
		}
	}
	connector, err := pq.NewConnectorConfig(cfg)
	if err != nil {
		c.release()
		return nil, invalid
	}
	dialer := &targetDialer{}
	connector.Dialer(dialer)
	conn, err := connector.Connect(ctx)
	if err != nil {
		c.release()
		return nil, err
	}
	dialer.ready = true
	pg, ok := conn.(pgConn)
	if !ok || dialer.socket == nil {
		conn.Close()
		c.release()
		return nil, invalid
	}
	return &leasedConn{pgConn: pg, quota: c.quota, socket: dialer.socket}, nil
}

// Remember the final successful startup dial. A cancel socket must not inherit
// the expired business context.
type targetDialer struct {
	net.Dialer
	ready  bool
	socket net.Conn
}

func (d *targetDialer) DialTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.DialContext(ctx, network, address)
}
func (d *targetDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, address)
	if err == nil && !d.ready {
		d.socket = conn
	}
	return conn, err
}
