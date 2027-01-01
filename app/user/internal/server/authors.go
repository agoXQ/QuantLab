package server

import (
	"context"
	"strings"

	"github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *UserServiceServer) BatchPublicAuthors(ctx context.Context, r *pb.AuthorIDs) (*pb.PublicAuthors, error) {
	ids := r.UserIds
	invalid := status.Error(codes.InvalidArgument, "invalid author list")
	if len(ids) == 0 || len(ids) > 100 {
		return nil, invalid
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return nil, invalid
		}
		seen[id] = true
	}
	out := &pb.PublicAuthors{}
	appendAuthor := func(id int64, nick, user, avatar string) {
		name := strings.TrimSpace(nick)
		if name == "" {
			name = strings.TrimSpace(user)
		}
		if name == "" {
			name = "社区用户"
		}
		out.Items = append(out.Items, &pb.PublicAuthor{UserId: id, Name: name, Avatar: avatar})
	}
	if s.svcCtx.DB == nil {
		for _, id := range ids {
			u, err := s.svcCtx.UserSvc.Get(ctx, id)
			if err == nil && u.Status.IsActive() {
				appendAuthor(id, u.Nickname, u.Username, u.Avatar)
			}
		}
		return out, nil
	}
	rows, err := s.svcCtx.DB.QueryContext(ctx, `SELECT id,coalesce(nickname,''),username,coalesce(avatar,'') FROM app_user WHERE status=1 AND id=ANY($1)`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var nick, user, avatar string
		if err = rows.Scan(&id, &nick, &user, &avatar); err != nil {
			return nil, err
		}
		appendAuthor(id, nick, user, avatar)
	}
	return out, rows.Err()
}
