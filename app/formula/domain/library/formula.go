package library

import (
	"context"
	"strings"
	"time"
)

type SavedFormula struct {
	ID              int64     `json:"id"`
	OwnerID         int64     `json:"owner_id"`
	Name            string    `json:"name"`
	RuleType        string    `json:"rule_type"`
	FormulaProfile  string    `json:"formula_profile"`
	ValidationError string    `json:"validation_error,omitempty"`
	Expression      string    `json:"expression"`
	Description     string    `json:"description,omitempty"`
	Visibility      int       `json:"visibility"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ListQuery struct {
	IDs     []int64
	Keyword string
	Total   *int
	// Accept filters unsupported public expressions before counting and paging.
	Accept     func(*SavedFormula) bool
	OwnerID    int64
	RuleType   string
	PublicOnly bool
	Limit      int
	Offset     int
}

type Repository interface {
	Create(ctx context.Context, f *SavedFormula) error
	Update(ctx context.Context, f *SavedFormula) error
	Publish(ctx context.Context, ownerID, id int64, updatedAt time.Time) (*SavedFormula, error)
	Delete(ctx context.Context, ownerID, id int64) error
	Get(ctx context.Context, ownerID, id int64) (*SavedFormula, error)
	List(ctx context.Context, q ListQuery) ([]*SavedFormula, error)
}

const (
	VisibilityPrivate = 1
	VisibilityPublic  = 2
)

func NormalizeRuleType(ruleType string) string {
	return strings.ToLower(strings.TrimSpace(ruleType))
}

func IsValidRuleType(ruleType string) bool {
	switch NormalizeRuleType(ruleType) {
	case "stock_select", "buy_rule", "sell_rule", "position_rule", "rebalance_rule", "risk_rule", "ranking_rule":
		return true
	default:
		return false
	}
}
