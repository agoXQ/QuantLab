package community

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	d "github.com/agoXQ/QuantLab/app/community/domain/content"
	e "github.com/agoXQ/QuantLab/app/community/domain/errors"
)

type BoardRequest struct {
	Board, Scope, Cursor string
	Viewer               int64
	Limit                int
}
type anchor struct {
	V                 int
	Board, Scope      string
	Owner, Micros, ID int64
}

func (a anchor) encode() string {
	raw, _ := json.Marshal(a)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func (s *service) ListBoardFeed(ctx context.Context, r BoardRequest) (*FeedResult, error) {
	types, valid := d.BoardTypes(r.Board)
	if !valid || r.Limit < 1 || r.Limit > 100 || len(r.Cursor) > 512 || (r.Scope != "mine" && r.Scope != "public") {
		return nil, e.ErrInvalidContent
	}
	f := d.BoardFilter{Types: types, Exclude: r.Board == "general", Limit: r.Limit + 1}
	if r.Scope == "mine" {
		if r.Viewer <= 0 {
			return nil, e.ErrInvalidUserID
		}
		f.Author = r.Viewer
	}
	a := anchor{V: 1, Board: r.Board, Scope: r.Scope, Owner: f.Author}
	if r.Cursor != "" {
		var x anchor
		b, err := base64.RawURLEncoding.Strict().DecodeString(r.Cursor)
		if err != nil || json.Unmarshal(b, &x) != nil || x.encode() != r.Cursor || x.ID <= 0 || x.Micros <= 0 || x.Micros > 253402300799999999 || x.Board != a.Board || x.Scope != a.Scope || x.Owner != a.Owner || x.V != 1 {
			return nil, e.ErrInvalidContent
		}
		f.Before = time.UnixMicro(x.Micros)
		f.ID = x.ID
	}
	rows, err := s.deps.Contents.ListBoard(ctx, f)
	if err != nil {
		return nil, err
	}
	result := &FeedResult{}
	if len(rows) > r.Limit {
		rows = rows[:r.Limit]
		last := rows[len(rows)-1]
		a.Micros = last.CreatedAt.UnixMicro()
		a.ID = last.ID
		result.Cursor = PageCursor{HasMore: true, NextCursor: a.encode()}
	}
	for _, c := range rows {
		result.Items = append(result.Items, &FeedItem{Content: c, Score: feedScore(c), CreatedAt: c.CreatedAt.Unix()})
	}
	return result, nil
}

func (s *service) Visible(ctx context.Context, ids []int64) ([]*d.Content, error) {
	if len(ids) < 1 || len(ids) > 100 {
		return nil, e.ErrInvalidContentID
	}
	return s.deps.Contents.ListBoard(ctx, d.BoardFilter{IDs: ids, Limit: len(ids)})
}

func (s *service) ContentState(ctx context.Context, user, id, object int64, remove bool) (d.State, error) {
	if user <= 0 {
		return d.State{}, e.ErrInvalidUserID
	}
	if (id <= 0 && object <= 0) || (remove && id <= 0) {
		return d.State{}, e.ErrInvalidContentID
	}
	return s.deps.Contents.ContentState(ctx, user, id, object, remove)
}
