package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"
)

type databaseQuery struct {
	Window     string     `json:"window,omitempty"`
	End        *time.Time `json:"end,omitempty"`
	Database   string     `json:"database,omitempty"`
	TableID    string     `json:"tableId,omitempty"`
	TableSort  string     `json:"tableSort,omitempty"`
	TableOrder string     `json:"tableOrder,omitempty"`
	SlowSort   string     `json:"slowSort,omitempty"`
	SlowOrder  string     `json:"slowOrder,omitempty"`
	TablePage  int        `json:"tablePage,omitempty"`
	SlowPage   int        `json:"slowPage,omitempty"`
}

func (s *server) database(ctx context.Context, r *http.Request) (any, *failure) {
	var q databaseQuery
	if !decode(r, &q) {
		return nil, bad
	}
	base := os.Getenv("QL_DB_MONITOR")
	if base == "" {
		return nil, upstream
	}
	payload, _ := json.Marshal(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/database", bytes.NewReader(payload))
	if err != nil {
		return nil, upstream
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, &failure{504, "TIMEOUT"}
		}
		return nil, upstream
	}
	defer res.Body.Close()
	if res.StatusCode == 400 {
		return nil, bad
	}
	if res.StatusCode != 200 {
		return nil, upstream
	}
	var envelope struct {
		Code int
		Data json.RawMessage
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil || len(b) >= 16<<20 || json.Unmarshal(b, &envelope) != nil || envelope.Code != 0 || len(envelope.Data) == 0 {
		return nil, upstream
	}
	return envelope.Data, nil
}
