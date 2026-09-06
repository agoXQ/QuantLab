package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	domainLibrary "github.com/agoXQ/QuantLab/app/formula/domain/library"
)

type Repository struct {
	mu     sync.RWMutex
	nextID int64
	data   map[int64]*domainLibrary.SavedFormula
}

func NewRepository() *Repository {
	return &Repository{nextID: 1, data: make(map[int64]*domainLibrary.SavedFormula)}
}

func (r *Repository) Create(_ context.Context, f *domainLibrary.SavedFormula) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *f
	cp.ID = r.nextID
	r.nextID++
	r.data[cp.ID] = &cp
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
		cp := *current
		items = append(items, &cp)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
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
