package server

import (
	"context"

	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *FormulaServiceServer) BatchPublicFormulas(ctx context.Context, r *pb.PublicFormulaIDs) (*pb.PublicFormulas, error) {
	invalid := status.Error(codes.InvalidArgument, "invalid formula IDs")
	if len(r.Ids) == 0 || len(r.Ids) > 100 {
		return nil, invalid
	}
	seen := map[int64]bool{}
	for _, id := range r.Ids {
		if id <= 0 || seen[id] {
			return nil, invalid
		}
		seen[id] = true
	}
	rows, err := s.svcCtx.LibraryService.ListFormulas(ctx, library.ListQuery{IDs: r.Ids, PublicOnly: true, Limit: len(r.Ids)})
	if err != nil {
		return nil, err
	}
	out := &pb.PublicFormulas{}
	for _, f := range rows {
		if f.Visibility != library.VisibilityPublic || !seen[f.ID] || f.ValidationError != "" {
			continue
		}
		profile := f.FormulaProfile
		if profile == "" {
			profile = "quantlab_v1"
		}
		if profile != "quantlab_v1" && profile != "tdx_daily_v1" {
			continue
		}
		out.Items = append(out.Items, &pb.PublicFormula{Id: f.ID, OwnerId: f.OwnerID, Name: f.Name, Expression: f.Expression, FormulaProfile: profile, RuleType: f.RuleType, UpdatedAt: f.UpdatedAt.UnixMicro()})
	}
	return out, nil
}
