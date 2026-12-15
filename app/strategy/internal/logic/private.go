package logic

import (
	"context"
	"crypto/sha256"
	"database/sql"

	pg "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func Private(ctx context.Context, db *sql.DB, in interface {
	proto.Message
	GetCommandId() string
}) (*pb.CommandResult, error) {
	owner := userIDFromContext(ctx)
	if db == nil || !privatecommand.Valid(ctx, owner, in) || uuid.Validate(in.GetCommandId()) != nil {
		return nil, ownerMissing
	}
	var r pg.Receipt
	var e error
	if c, ok := in.(*pb.PrivateCommand); ok {
		p := c.GetPreview()
		d := p.GetDraft()
		if d == nil {
			return nil, status.Error(codes.InvalidArgument, "empty command")
		}
		raw, err := (proto.MarshalOptions{Deterministic: true}).Marshal(c)
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(raw)
		r, e = pg.CommitPrivate(ctx, db, pg.PrivateWrite{
			Command: c.CommandId, Owner: owner, Digest: c.Digest, Hash: hash[:],
			Mode: p.Mode, Title: p.Title, Draft: draftVersion(d),
			BaseTitle: c.BaseTitle, BaseVisibility: c.BaseVisibility, BaseStatus: c.BaseStatus,
			Source: p.SourceStrategyId, Version: p.SourceVersionId, Current: p.ExpectedCurrentId,
		})
	} else {
		r, e = pg.ReceiptFor(ctx, db, owner, in.GetCommandId(), nil)
		if e == sql.ErrNoRows {
			return &pb.CommandResult{State: "unknown"}, nil
		}
	}
	if e != nil {
		return nil, status.Error(codes.Unavailable, "receipt unavailable")
	}
	state := "committed"
	if r.Reason != "" {
		state = "rejected"
	}
	return &pb.CommandResult{State: state, StrategyId: r.Strategy, VersionId: r.Version, Reason: r.Reason}, nil
}
