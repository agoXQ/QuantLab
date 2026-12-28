package console

import (
	"context"
	"database/sql/driver"
	"errors"
	"github.com/lib/pq"
	"net"
	"sync"
	"time"
)

var capacity = errors.New("CAPACITY")

// Both read and write DSNs consume the same physical connection budget.
// No idle target connections. Reject at dial time instead of queuing behind
// active requests in database/sql.
type quota struct{ total, local chan struct{} }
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
	stop func() bool
}

func (q *quota) release() { <-q.total; <-q.local }
func (c leasedConn) Close() error {
	defer c.release()
	c.stop()
	return c.pgConn.Close()
}
func (c limitedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	select {
	case c.local <- struct{}{}:
	default:
		return nil, capacity
	}
	select {
	case c.total <- struct{}{}:
	default:
		<-c.local
		return nil, capacity
	}
	// The first dial belongs to this non-reused target connection. Later
	// dials made by pq to deliver cancellation must remain independent.
	connector, err := pq.NewConnector(c.dsn)
	if err != nil {
		c.release()
		return nil, invalid
	}
	dialer := &targetDialer{life: ctx}
	connector.Dialer(dialer)
	conn, err := connector.Connect(ctx)
	if err != nil {
		c.release()
		return nil, err
	}
	pg, ok := conn.(pgConn)
	if !ok {
		conn.Close()
		c.release()
		return nil, invalid
	}
	return &leasedConn{pg, c.quota, dialer.stop}, nil
}

// Bound a blocked socket read even when the driver's out-of-band cancel
// request cannot reach PostgreSQL. Each target connection lives for one
// request only and is never returned to an idle pool.
type targetDialer struct {
	life context.Context
	once sync.Once
	stop func() bool
}

func (d *targetDialer) Dial(network, address string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, address)
}
func (d *targetDialer) DialTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.DialContext(ctx, network, address)
}
func (d *targetDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dial := net.Dialer{Timeout: time.Second}
	conn, err := dial.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	d.once.Do(func() {
		d.stop = context.AfterFunc(d.life, func() { _ = conn.SetDeadline(time.Now().Add(100 * time.Millisecond)) })
	})
	return conn, nil
}
