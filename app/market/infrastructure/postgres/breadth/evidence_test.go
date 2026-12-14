package breadth

import (
	"context"
	"fmt"
	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"testing"
)

func sampleEvidence(p Plan) Evidence {
	x := Evidence{Source: "fixture", Revision: "1", From: p.From, Through: p.To}
	for j := 1; j <= 1800; j++ {
		code := fmt.Sprintf("%06d.SZ", j)
		from := p.To
		if j <= 25 {
			from = "2024-03-01"
		}
		x.Stocks = append(x.Stocks, domain.Listing{ID: code, Code: code, Name: code, Status: "L", From: from})
	}
	start := 0
	for j, n := range []int{300, 500, 1000} {
		h := domain.IndexHistory{Code: indices[j+1], From: p.To, Source: "fixture"}
		for _, r := range x.Stocks[start : start+n] {
			h.Base = append(h.Base, r.Code)
		}
		x.Indices = append(x.Indices, h)
		start += n
	}
	return x
}
func TestEvidence(t *testing.T) {
	ctx := context.Background()
	db := seed(t)
	p, e := Audit(ctx, db, "2025-01-04", 1, 500)
	check(t, e)
	x := sampleEvidence(p)
	h, e := SaveEvidence(ctx, db, p, x, digest(x))
	check(t, e)
	if h != digest(x) {
		t.Fatal("missing immutable evidence")
	}
	_, e = SaveEvidence(ctx, db, p, x, h)
	check(t, e)
	var n int
	check(t, db.QueryRow("select count(*) from breadth.evidence where hash=$1 and observed_at<=now()", h).Scan(&n))
	if n != 1 {
		t.Fatal(n)
	}
	x.Indices[0].Base[0] = "600000.SH"
	if _, e = SaveEvidence(ctx, db, p, x, digest(x)); e == nil {
		t.Fatal("member not in verified universe")
	}
	x.Indices = nil
	if _, e = SaveEvidence(ctx, db, p, x, digest(x)); e == nil {
		t.Fatal("same source revision replaced with different evidence")
	}
}
