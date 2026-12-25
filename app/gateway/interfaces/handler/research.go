package handler

import (
	common "github.com/agoXQ/QuantLab/api/common/v1"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	pf "github.com/agoXQ/QuantLab/app/portfolio/pb"
	st "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"sort"
	"strconv"
	"strings"
)

type researchAsset struct {
	Kind      string              `json:"kind"`
	ID        int64               `json:"id"`
	Name      string              `json:"name"`
	VersionID int64               `json:"version_id"`
	Version   string              `json:"version"`
	Published bool                `json:"published"`
	Updated   int64               `json:"updated_at"`
	Members   []*pf.PortfolioItem `json:"members,omitempty"`
	Summary   *bt.RunSummary      `json:"summary,omitempty"`
}

func assetPage(a []researchAsset, byReturn bool, offset, limit int) ([]researchAsset, string) {
	sort.Slice(a, func(i, j int) bool {
		x, y := a[i], a[j]
		if byReturn {
			if x.Summary.GetHasReport() != y.Summary.GetHasReport() {
				return x.Summary.GetHasReport()
			}
			if x.Summary.GetTotalReturn() != y.Summary.GetTotalReturn() {
				return x.Summary.GetTotalReturn() > y.Summary.GetTotalReturn()
			}
		}
		if x.Updated != y.Updated {
			return x.Updated > y.Updated
		}
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.ID > y.ID
	})
	start := min(offset, len(a))
	end := min(start+limit, len(a))
	next := ""
	if end < len(a) {
		next = strconv.Itoa(end)
	}
	return a[start:end], next
}

func (h *Handler) researchAssets(c *gin.Context) {
	square := c.Query("scope") == "square"
	var owner int64
	if !square {
		var ok bool
		owner, ok = requireLogin(c)
		if !ok {
			return
		}
	}
	offset, e := strconv.Atoi(c.DefaultQuery("cursor", "0"))
	if e != nil || offset < 0 {
		grpcErr(c, status.Error(codes.InvalidArgument, "游标无效"))
		return
	}
	ctx := middleware.Outgoing(c)
	kind := c.Query("kind")
	key := strings.ToLower(strings.TrimSpace(c.Query("q")))
	matches := func(n string) bool { return strings.Contains(strings.ToLower(n), key) }
	a := []researchAsset{}
	ids := []int64{}
	warnings := []string{}
	if kind != "portfolio" {
		for cur := ""; ; {
			r, e := h.svc.Strategy.ListStrategies(ctx, &st.ListStrategiesRequest{ExcludeArchived: true, AuthorId: owner, Limit: 100, Cursor: &common.Cursor{NextCursor: cur}, PublicOnly: square})
			if e != nil {
				warnings = append(warnings, "单策略")
				break
			}
			for _, s := range r.Strategies {
				if !matches(s.Title) || square && !isPublicStrategy(s) || !square && s.AuthorId != owner {
					continue
				}
				a = append(a, researchAsset{Kind: "strategy", ID: s.Id, Name: s.Title, VersionID: s.CurrentVersionId, Updated: s.UpdatedAt, Published: s.Status == common.Status_PUBLISHED})
				if s.CurrentVersionId > 0 {
					ids = append(ids, s.CurrentVersionId)
				}
			}
			next := r.GetCursor().GetNextCursor()
			if next == "" || next == cur {
				break
			}
			cur = next
		}
	}
	if kind != "strategy" {
		if h.svc.Portfolio == nil {
			warnings = append(warnings, "组合")
		} else {
			for cur := ""; ; {
				r, e := h.svc.Portfolio.ListPortfolios(ctx, &pf.ListPortfoliosRequest{OwnerId: owner, Limit: 100, Cursor: &common.Cursor{NextCursor: cur}, PublicOnly: square})
				if e != nil {
					warnings = append(warnings, "组合")
					break
				}
				for _, p := range r.Portfolios {
					if !matches(p.Name) || square && (p.Status != common.Status_PUBLISHED || p.Visibility != common.Visibility_PUBLIC) || !square && p.OwnerId != owner {
						continue
					}
					ver := max(p.DraftVersion, p.CurrentVersion)
					a = append(a, researchAsset{Kind: "portfolio", ID: p.Id, Name: p.Name, VersionID: int64(ver), Version: strconv.Itoa(int(ver)), Members: p.Items, Published: p.CurrentVersion == ver && ver > 0, Updated: p.UpdatedAt})
				}
				next := r.GetCursor().GetNextCursor()
				if next == "" || next == cur {
					break
				}
				cur = next
			}
		}
	}
	labels, e := h.resolveLabels(c, ids)
	if e != nil {
		warnings = append(warnings, "版本")
	}
	results := map[int64]*bt.RunSummary{}
	for len(ids) > 0 && !square {
		n := min(len(ids), 500)
		if h.svc.Backtest == nil {
			warnings = append(warnings, "回测")
			break
		}
		r, e := h.svc.Backtest.ListBacktests(ctx, &bt.ListBacktestsRequest{UserId: owner, SummaryVersionIds: ids[:n]})
		if e != nil {
			warnings = append(warnings, "回测")
			break
		}
		for _, v := range r.Summaries {
			results[v.VersionId] = v
		}
		ids = ids[n:]
	}
	for i := range a {
		x := &a[i]
		if x.Kind != "strategy" {
			continue
		}
		x.Version = labels[x.VersionID].GetVersionNo()
		if r := results[x.VersionID]; r != nil && r.StrategyId == x.ID {
			x.Summary = r
		}
	}
	values, next := assetPage(a, c.Query("sort") == "return" && len(warnings) == 0, offset, int(queryLimit(c)))
	response.OK(c, gin.H{"items": values, "next_cursor": next, "total": len(a), "warnings": warnings})
}
