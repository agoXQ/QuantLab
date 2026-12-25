package tests

import (
	"context"
	"testing"

	app "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
)

func TestDeletionOwnerAndIdempotence(t *testing.T) {
	for _, caller := range []int64{0, 8, 7} {
		fx := newFixture(t)
		ctx := context.Background()
		v, err := fx.svc.Create(ctx, app.CreateRequest{AuthorID: 7, Title: "delete"})
		if err != nil {
			t.Fatal(err)
		}
		id := v.Strategy.ID
		err = fx.svc.Delete(ctx, id, caller)
		if caller != 7 {
			if err == nil {
				t.Errorf("unauthorized deletion by %d", caller)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		n := len(fx.publisher.Snapshot())
		if err = fx.svc.Delete(ctx, id, caller); err != nil || len(fx.publisher.Snapshot()) != n {
			t.Errorf("repeat deletion republished archive: %v", err)
		}
	}
}
