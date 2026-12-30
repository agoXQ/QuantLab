package memory

import (
	"context"
	"testing"

	domstrategy "github.com/agoXQ/QuantLab/app/strategy/domain/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/domain/valueobject"
)

func TestStrategyCountExcludesArchived(t *testing.T) {
	repo := NewStrategyRepository()
	for _, status := range []valueobject.LifecycleStatus{
		valueobject.LifecycleStatusDraft,
		valueobject.LifecycleStatusPublished,
		valueobject.LifecycleStatusArchived,
	} {
		if err := repo.Create(context.Background(), &domstrategy.Strategy{AuthorID: 7, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	count, err := repo.Count(context.Background(), domstrategy.ListQuery{AuthorID: 7, ExcludeArchived: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.ReserveArchive(t.Context(), 2, "test"); err != nil {
		t.Fatal(err)
	}
	page, err := repo.List(t.Context(), domstrategy.ListQuery{AuthorID: 7, ForwardOnly: true, Limit: 1})
	if err != nil || len(page) != 1 || page[0].ID != 1 {
		t.Fatal(page, err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
}
