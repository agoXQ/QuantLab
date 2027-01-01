package memory

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	domainLibrary "github.com/agoXQ/QuantLab/app/formula/domain/library"
)

type Repository struct {
	mu        sync.RWMutex
	nextID    int64
	data      map[int64]*domainLibrary.SavedFormula
	revisions map[int64][]domainLibrary.SavedFormula
}

func NewRepository() *Repository {
	return &Repository{nextID: 1, data: make(map[int64]*domainLibrary.SavedFormula), revisions: make(map[int64][]domainLibrary.SavedFormula)}
}

func (r *Repository) Create(_ context.Context, f *domainLibrary.SavedFormula) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *f
	cp.ID = r.nextID
	r.nextID++
	r.data[cp.ID] = &cp
	r.revisions[cp.ID] = append(r.revisions[cp.ID], cp)
	f.ID = cp.ID
	return nil
}

func (r *Repository) Publish(_ context.Context, ownerID, id int64, updatedAt time.Time) (*domainLibrary.SavedFormula, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.data[id]
	if !ok || current.OwnerID != ownerID {
		return nil, fmt.Errorf("formula not found")
	}
	cp := *current
	cp.Visibility = domainLibrary.VisibilityPublic
	cp.UpdatedAt = updatedAt
	r.data[id] = &cp
	r.revisions[id] = append(r.revisions[id], cp)
	return &cp, nil
}

func (r *Repository) Update(_ context.Context, f *domainLibrary.SavedFormula) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.data[f.ID]
	if !ok || current.OwnerID != f.OwnerID {
		return fmt.Errorf("formula not found")
	}
	cp := *f
	r.data[f.ID] = &cp
	r.revisions[f.ID] = append(r.revisions[f.ID], cp)
	return nil
}

func (r *Repository) Delete(_ context.Context, ownerID, id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.data[id]
	if !ok || current.OwnerID != ownerID {
		return fmt.Errorf("formula not found")
	}
	delete(r.data, id)
	return nil
}

func (r *Repository) Get(_ context.Context, ownerID, id int64) (*domainLibrary.SavedFormula, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	current, ok := r.data[id]
	if !ok || current.OwnerID != ownerID {
		return nil, fmt.Errorf("formula not found")
	}
	cp := *current
	return &cp, nil
}

func (r *Repository) List(_ context.Context, q domainLibrary.ListQuery) ([]*domainLibrary.SavedFormula, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]*domainLibrary.SavedFormula, 0)
	for _, current := range r.data {
		if len(q.IDs) > 0 && !slices.Contains(q.IDs, current.ID) {
			continue
		}
		if q.PublicOnly {
			if current.Visibility != domainLibrary.VisibilityPublic {
				continue
			}
		} else if current.OwnerID != q.OwnerID {
			continue
		}
		if q.RuleType != "" && current.RuleType != q.RuleType {
			continue
		}
		if q.Keyword != "" && !strings.Contains(strings.ToLower(current.Name+"\n"+current.Description+"\n"+current.Expression), strings.ToLower(q.Keyword)) {
			continue
		}
		cp := *current
		if q.Accept != nil && !q.Accept(&cp) {
			continue
		}
		items = append(items, &cp)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	if q.Total != nil {
		*q.Total = len(items)
	}
	if q.Offset > 0 && q.Offset < len(items) {
		items = items[q.Offset:]
	} else if q.Offset >= len(items) {
		return []*domainLibrary.SavedFormula{}, nil
	}
	if q.Limit > 0 && len(items) > q.Limit {
		items = items[:q.Limit]
	}
	return items, nil
}

func (r *Repository) FindIndicator(ctx context.Context, ownerID int64, name string, at time.Time) (*domainLibrary.SavedFormula, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var own, public *domainLibrary.SavedFormula
	var ownCount, publicCount int
	for id, current := range r.data {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		revisions := r.revisions[id]
		for i := len(revisions) - 1; i >= 0; i-- {
			f := revisions[i]
			if f.UpdatedAt.After(at) {
				continue
			}
			if strings.EqualFold(f.Name, name) {
				if ownerID > 0 && f.OwnerID == ownerID {
					own, ownCount = &f, ownCount+1
				} else if f.Visibility == domainLibrary.VisibilityPublic && current.Visibility == domainLibrary.VisibilityPublic {
					public, publicCount = &f, publicCount+1
				}
			}
			break
		}
	}
	if ownCount > 1 || ownCount == 0 && publicCount > 1 {
		return nil, domainLibrary.ErrAmbiguousIndicator
	}
	if own != nil {
		return own, nil
	}
	return public, nil
}
