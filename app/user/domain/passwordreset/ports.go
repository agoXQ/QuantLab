package passwordreset

import (
	"context"
	"time"
)

// Identity comes from a validated access token, never from the request body.
type Identity struct {
	UserID, Version int64
	ExpiresAt       time.Time
}
type Event struct {
	Request, Issue, Action, ActorType, Method, Reason string
	Actor, Target, Issuer                             int64
}

type Audit interface {
	Record(context.Context, Event, string) error
}
type Store interface {
	Audit
	Account(context.Context, int64) (Account, error)
	ByDigest(context.Context, []byte) (int64, error)
	Reserve(context.Context, string, time.Duration, int) (int, func() error, error)
	Lock(context.Context, int64, string) (Transaction, Snapshot, error)
}
type Transaction interface {
	Audit
	Put(Snapshot, string, []byte) error
	CloseLink(Snapshot, string) error
	Consume(Snapshot, string) error
	Commit() error
	Rollback() error
}
