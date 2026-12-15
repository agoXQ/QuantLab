package logic

import (
	"context"
	dom "github.com/agoXQ/QuantLab/app/strategy/domain/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/strategy/domain/version"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strings"
)

func PreviewVersion(ctx context.Context, sc *svc.ServiceContext, in *pb.PreviewVersionRequest) (*pb.PreviewVersionResponse, error) {
	owner := userIDFromContext(ctx)
	d := in.GetDraft()
	if owner <= 0 || d == nil {
		return nil, ownerMissing
	}
	out := &pb.PreviewVersionResponse{}
	switch in.Mode {
	case "new":
		if in.SourceStrategyId != 0 || in.SourceVersionId != 0 || in.ExpectedCurrentId != 0 {
			return nil, status.Error(codes.InvalidArgument, "unexpected source")
		}
	case "copy", "append":
		st, err := sc.StrategySvc.Get(ctx, in.SourceStrategyId)
		if err != nil || st.AuthorID != owner {
			return nil, ownerMissing
		}
		v, err := sc.StrategySvc.GetVersion(ctx, in.SourceVersionId)
		if err != nil || v.StrategyID != st.ID {
			return nil, ownerMissing
		}
		if in.ExpectedCurrentId != st.CurrentVersionID {
			return nil, status.Error(codes.FailedPrecondition, "base changed")
		}
		if in.Mode == "append" && (st.Visibility != valueobject.VisibilityPrivate || st.Status == valueobject.LifecycleStatusArchived || st.Status == valueobject.LifecycleStatusPublished || in.Title != st.Title) {
			return nil, status.Error(codes.InvalidArgument, "append requires same editable private target")
		}
		out.Baseline = versionToProto(v)
		out.BaselineTitle = st.Title
		out.BaseVisibility = string(st.Visibility)
		out.BaseStatus = string(st.Status)
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid target")
	}
	v := draftVersion(d)
	out.Sources, out.Issues = v.Preview()
	if strings.TrimSpace(in.Title) == "" {
		out.Issues = append(out.Issues, "title required")
	}
	if len(strings.TrimSpace(in.Title)) > dom.MaxTitleLength {
		out.Issues = append(out.Issues, "title too long")
	}
	return out, nil
}

func draftVersion(d *pb.StrategyVersion) version.StrategyVersion {
	return version.StrategyVersion{
		FormulaText:    d.FormulaText,
		FormulaProfile: d.FormulaProfile,
		RankingRule:    d.RankingRule,
		BuyRule:        d.BuyRule,
		SellRule:       d.SellRule,
		PositionRule:   d.PositionRule,
		RiskRule:       d.RiskRule,
		RebalanceRule:  d.RebalanceRule,
		TradingPlan:    d.TradingPlan,
	}
}
