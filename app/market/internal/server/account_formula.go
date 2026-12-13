package server

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type AccountFormulaServer struct {
	pb.UnimplementedAccountFormulaServiceServer
	store accountstore.Store
}

func NewAccountFormulaServer(db *sql.DB) *AccountFormulaServer {
	return &AccountFormulaServer{store: accountstore.Store{DB: db}}
}

func (s *AccountFormulaServer) owner(ctx context.Context) (int64, error) {
	id, err := dashboardCaller(ctx)
	if err != nil {
		return 0, err
	}
	if s.store.DB == nil {
		return 0, status.Error(codes.Unavailable, "账户公式数据暂不可用")
	}
	return id, nil
}

func (s *AccountFormulaServer) Get(ctx context.Context, _ *emptypb.Empty) (*pb.AccountFormulaSnapshot, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	results, revision, err := s.store.Read(ctx, owner, nil, []time.Time{time.Now()})
	if err != nil {
		return nil, accountFormulaError(err)
	}
	res := &pb.AccountFormulaSnapshot{AccountSnapshotId: strconv.FormatInt(revision, 10)}
	if data := results[0]; data != nil {
		res.Data = &pb.AccountFormulaData{Portfolios: accountGroups(data.Portfolios), Blocks: accountGroups(data.Blocks), Markers: data.Markers}
	}
	return res, nil
}

func (s *AccountFormulaServer) Replace(ctx context.Context, req *pb.AccountFormulaData) (*pb.AccountFormulaSnapshot, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	portfolios, err := readAccountGroups(req.GetPortfolios())
	if err != nil {
		return nil, accountFormulaError(err)
	}
	blocks, err := readAccountGroups(req.GetBlocks())
	if err != nil {
		return nil, accountFormulaError(err)
	}
	id, err := s.store.Replace(ctx, owner, accountdata.Data{Portfolios: portfolios, Blocks: blocks, Markers: req.GetMarkers()})
	if err != nil {
		return nil, accountFormulaError(err)
	}
	return &pb.AccountFormulaSnapshot{AccountSnapshotId: strconv.FormatInt(id, 10), Data: req}, nil
}

func (s *AccountFormulaServer) Revoke(ctx context.Context, _ *emptypb.Empty) (*emptypb.Empty, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.store.Revoke(ctx, owner); err != nil {
		return nil, accountFormulaError(err)
	}
	return &emptypb.Empty{}, nil
}

func accountFormulaError(err error) error {
	switch {
	case errors.Is(err, accountdata.ErrAccess):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, accountdata.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, "账户公式数据操作失败")
	}
}

func readAccountGroups(groups []*pb.AccountFormulaGroup) (map[string][]string, error) {
	out := make(map[string][]string, len(groups))
	for _, group := range groups {
		name := group.GetName()
		if _, exists := out[name]; exists {
			return nil, accountdata.ErrInvalid
		}
		out[name] = group.GetStockCodes()
	}
	return out, nil
}

func accountGroups(groups map[string][]string) []*pb.AccountFormulaGroup {
	out := make([]*pb.AccountFormulaGroup, 0, len(groups))
	for name, members := range groups {
		out = append(out, &pb.AccountFormulaGroup{Name: name, StockCodes: members})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
