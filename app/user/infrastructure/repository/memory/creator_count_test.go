package memory

import (
	"context"
	"testing"

	domuser "github.com/agoXQ/QuantLab/app/user/domain/user"
	"github.com/agoXQ/QuantLab/app/user/domain/valueobject"
)

func TestCountCreatorsOnlyActiveCreatorAccounts(t *testing.T) {
	repo := NewUserRepository()
	ctx := context.Background()
	for i, pair := range []struct {
		status  valueobject.AccountStatus
		creator valueobject.CreatorStatus
	}{
		{valueobject.AccountStatusActive, valueobject.CreatorStatusRegular},
		{valueobject.AccountStatusActive, valueobject.CreatorStatusPro},
		{valueobject.AccountStatusActive, valueobject.CreatorStatusVerified},
		{valueobject.AccountStatusSuspended, valueobject.CreatorStatusPro},
	} {
		u := &domuser.User{Username: string(rune('a' + i)), Email: string(rune('a'+i)) + "@example.com", Status: pair.status, CreatorStatus: pair.creator}
		if err := repo.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	count, err := repo.CountCreators(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("count=%d, want 2", count)
	}
}
