package logic

import (
	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Version labels contain no expressions. Hidden strategies are omitted.
func (l *ListStrategiesLogic) labels(ids []int64) ([]*pb.VersionLabel, error) {
	if len(ids) > 1000 {
		return nil, status.Error(codes.InvalidArgument, "版本批次过大")
	}
	owner := userIDFromContext(l.ctx)
	out := []*pb.VersionLabel{}
	if l.svcCtx.DB == nil {
		for _, id := range ids {
			v, e := l.svcCtx.StrategySvc.GetVersion(l.ctx, id)
			if e != nil {
				continue
			}
			version := versionToProto(v)
			s, e := l.svcCtx.StrategySvc.Get(l.ctx, version.StrategyId)
			if e != nil {
				continue
			}
			st := strategyToProto(s)
			public := st.Status == common.Status_PUBLISHED && st.Visibility == common.Visibility_PUBLIC
			if st.Status != common.Status_DELETED && (public || owner > 0 && st.AuthorId == owner) {
				out = append(out, &pb.VersionLabel{Id: id, StrategyId: st.Id, Title: st.Title, Published: public, VersionNo: version.VersionNo})
			}
		}
		return out, nil
	}
	rows, err := l.svcCtx.DB.QueryContext(l.ctx, `SELECT v.id,s.id,v.version_no,s.title,s.status='PUBLISHED' AND s.visibility='PUBLIC' FROM strategy_version v JOIN strategy s ON s.id=v.strategy_id WHERE s.status<>'DELETED' AND v.id=ANY($1) AND ((s.author_id=$2 AND $2>0) OR (s.status='PUBLISHED' AND s.visibility='PUBLIC'))`, pq.Array(ids), owner)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "版本查询失败")
	}
	defer rows.Close()
	for rows.Next() {
		v := new(pb.VersionLabel)
		if err = rows.Scan(&v.Id, &v.StrategyId, &v.VersionNo, &v.Title, &v.Published); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
