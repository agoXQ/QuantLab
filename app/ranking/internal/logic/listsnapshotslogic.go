package logic

import (
	"context"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/ranking/internal/svc"
	"github.com/agoXQ/QuantLab/app/ranking/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListSnapshotsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListSnapshotsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListSnapshotsLogic {
	return &ListSnapshotsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListSnapshotsLogic) ListSnapshots(in *pb.ListSnapshotsRequest) (*pb.ListSnapshotsResponse, error) {
	if l.svcCtx.Repository == nil {
		return &pb.ListSnapshotsResponse{Snapshots: []*pb.RankingSnapshot{}, Cursor: &commonpb.Cursor{}}, nil
	}
	snapshots, cursor, err := l.svcCtx.Repository.Snapshots(l.ctx, in.GetType(), in.GetPeriod(), in.GetLimit(), cursorValue(in.GetCursor()))
	if err != nil {
		return nil, err
	}

	return &pb.ListSnapshotsResponse{Snapshots: snapshots, Cursor: cursor}, nil
}

func (l *ListSnapshotsLogic) ListTrainingSnapshots(in *pb.ListTrainingSnapshotsRequest) (*pb.ListSnapshotsResponse, error) {
	if l.svcCtx.Repository == nil {
		return &pb.ListSnapshotsResponse{Snapshots: []*pb.RankingSnapshot{}, Cursor: &commonpb.Cursor{}}, nil
	}
	snapshots, cursor, err := l.svcCtx.Repository.TrainingSnapshots(l.ctx, in.GetType(), in.GetPeriod(), in.GetLimit(), cursorValue(in.GetCursor()))
	if err != nil {
		return nil, err
	}

	return &pb.ListSnapshotsResponse{Snapshots: snapshots, Cursor: cursor}, nil
}
