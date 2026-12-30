package handler

import (
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	pb "github.com/agoXQ/QuantLab/app/portfolio/pb"
	st "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *Handler) resolveLabels(c *gin.Context, ids []int64) (map[int64]*st.VersionLabel, error) {
	labels := map[int64]*st.VersionLabel{}
	for len(ids) > 0 {
		n := min(len(ids), 500)
		out, e := h.svc.Strategy.ListStrategies(middleware.Outgoing(c), &st.ListStrategiesRequest{ResolveVersionIds: ids[:n]})
		if e != nil {
			return nil, e
		}
		for _, v := range out.Labels {
			labels[v.Id] = v
		}
		ids = ids[n:]
	}
	return labels, nil
}
func (h *Handler) checkMembers(c *gin.Context, plan *pb.VersionPlan, public bool) error {
	var ids []int64
	for _, m := range plan.Members {
		ids = append(ids, m.GetVersionId())
	}
	labels, e := h.resolveLabels(c, ids)
	if e != nil {
		return e
	}
	for i, m := range plan.Members {
		v := labels[m.GetVersionId()]
		if v == nil || v.StrategyId != m.GetStrategyId() || public && !v.Published {
			return status.Errorf(codes.InvalidArgument, "第 %d 个成员版本不可用，请重新选择", i+1)
		}
	}
	return nil
}
func (h *Handler) savePortfolioVersion(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	var in pb.VersionPlan
	if c.ShouldBindJSON(&in) != nil {
		grpcErr(c, status.Error(codes.InvalidArgument, "组合参数无效"))
		return
	}
	if e := h.checkMembers(c, &in, false); e != nil {
		grpcErr(c, e)
		return
	}
	out, e := h.svc.Portfolio.SaveVersion(middleware.Outgoing(c), &in)
	if e != nil {
		grpcErr(c, e)
		return
	}
	response.OK(c, out)
}
func (h *Handler) readPortfolioVersion(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	v, ok := parseID(c, "version")
	if !ok {
		return
	}
	if v > 2147483647 {
		grpcErr(c, status.Error(codes.InvalidArgument, "版本号无效"))
		return
	}
	out, e := h.svc.Portfolio.ReadVersion(middleware.Outgoing(c), &pb.VersionKey{PortfolioId: id, Version: int32(v)})
	if e != nil {
		grpcErr(c, e)
		return
	}
	response.OK(c, out)
}
