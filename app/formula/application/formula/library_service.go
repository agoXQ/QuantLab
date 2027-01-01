package formula

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"

	domainLibrary "github.com/agoXQ/QuantLab/app/formula/domain/library"
)

type LibraryService interface {
	CreateFormula(ctx context.Context, req SaveFormulaRequest) (*domainLibrary.SavedFormula, error)
	UpdateFormula(ctx context.Context, req SaveFormulaRequest) (*domainLibrary.SavedFormula, error)
	PublishFormula(ctx context.Context, ownerID, id int64) (*domainLibrary.SavedFormula, error)
	DeleteFormula(ctx context.Context, ownerID, id int64) error
	GetFormula(ctx context.Context, ownerID, id int64) (*domainLibrary.SavedFormula, error)
	ListFormulas(ctx context.Context, q domainLibrary.ListQuery) ([]*domainLibrary.SavedFormula, error)
}

type SaveFormulaRequest struct {
	ID             int64
	OwnerID        int64
	Name           string
	RuleType       string
	Expression     string
	FormulaProfile string
	Description    string
	Visibility     int
}

type libraryService struct {
	repo  domainLibrary.Repository
	clock func() time.Time
}

func NewLibraryService(repo domainLibrary.Repository, clock func() time.Time) LibraryService {
	if repo == nil {
		return nil
	}
	if clock == nil {
		clock = time.Now
	}
	return &libraryService{repo: repo, clock: clock}
}

func (s *libraryService) CreateFormula(ctx context.Context, req SaveFormulaRequest) (*domainLibrary.SavedFormula, error) {
	f, err := s.build(req)
	if err != nil {
		return nil, err
	}
	now := s.clock()
	f.CreatedAt = now
	f.UpdatedAt = now
	if err := s.repo.Create(ctx, f); err != nil {
		return nil, err
	}
	return f, nil
}

func (s *libraryService) UpdateFormula(ctx context.Context, req SaveFormulaRequest) (*domainLibrary.SavedFormula, error) {
	if req.ID <= 0 {
		return nil, fmt.Errorf("formula id is required")
	}
	current, err := s.repo.Get(ctx, req.OwnerID, req.ID)
	if err != nil {
		return nil, err
	}

	f, err := s.build(req)
	if err != nil {
		return nil, err
	}
	f.ID = req.ID
	if req.Visibility == 0 {
		f.Visibility = current.Visibility
	}
	f.CreatedAt = current.CreatedAt
	f.UpdatedAt = s.clock()
	if err := s.repo.Update(ctx, f); err != nil {
		return nil, err
	}
	return f, nil
}

func (s *libraryService) PublishFormula(ctx context.Context, ownerID, id int64) (*domainLibrary.SavedFormula, error) {
	if ownerID <= 0 || id <= 0 {
		return nil, fmt.Errorf("owner id and formula id are required")
	}
	return s.repo.Publish(ctx, ownerID, id, s.clock())
}

func (s *libraryService) DeleteFormula(ctx context.Context, ownerID, id int64) error {
	if ownerID <= 0 || id <= 0 {
		return fmt.Errorf("owner id and formula id are required")
	}
	return s.repo.Delete(ctx, ownerID, id)
}

func (s *libraryService) GetFormula(ctx context.Context, ownerID, id int64) (*domainLibrary.SavedFormula, error) {
	if ownerID <= 0 || id <= 0 {
		return nil, fmt.Errorf("owner id and formula id are required")
	}
	return s.repo.Get(ctx, ownerID, id)
}

func (s *libraryService) ListFormulas(ctx context.Context, q domainLibrary.ListQuery) ([]*domainLibrary.SavedFormula, error) {
	if q.OwnerID <= 0 && !(q.PublicOnly && len(q.IDs) > 0) {
		return nil, fmt.Errorf("owner id is required")
	}
	q.RuleType = domainLibrary.NormalizeRuleType(q.RuleType)
	if q.RuleType != "" && !domainLibrary.IsValidRuleType(q.RuleType) {
		return nil, fmt.Errorf("invalid rule_type")
	}
	if q.Offset < 0 {
		return nil, fmt.Errorf("invalid offset")
	}
	q.Keyword = strings.TrimSpace(q.Keyword)
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 100
	}
	return s.repo.List(ctx, q)
}

func (s *libraryService) build(req SaveFormulaRequest) (*domainLibrary.SavedFormula, error) {
	if req.OwnerID <= 0 {
		return nil, fmt.Errorf("owner id is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("formula name is required")
	}
	if len(name) > 128 {
		return nil, fmt.Errorf("formula name too long")
	}
	ruleType := domainLibrary.NormalizeRuleType(req.RuleType)
	if !domainLibrary.IsValidRuleType(ruleType) {
		return nil, fmt.Errorf("invalid rule_type")
	}
	expression := strings.TrimSpace(req.Expression)
	if expression == "" {
		return nil, fmt.Errorf("formula expression is required")
	}
	visibility := req.Visibility
	if visibility == 0 {
		visibility = domainLibrary.VisibilityPrivate
	}
	if visibility != domainLibrary.VisibilityPrivate && visibility != domainLibrary.VisibilityPublic {
		return nil, fmt.Errorf("invalid visibility")
	}
	profile, err := formulaprofile.Parse(req.FormulaProfile)
	if err != nil {
		return nil, err
	}
	return &domainLibrary.SavedFormula{
		FormulaProfile: string(profile),
		OwnerID:        req.OwnerID,
		Name:           name,
		RuleType:       ruleType,
		Expression:     expression,
		Description:    strings.TrimSpace(req.Description),
		Visibility:     visibility,
	}, nil
}

func (s *libraryService) FindIndicator(ctx context.Context, ownerID int64, name string, at time.Time) (*domainLibrary.SavedFormula, error) {
	if source, ok := s.repo.(domainLibrary.IndicatorSource); ok {
		return source.FindIndicator(ctx, ownerID, name, at)
	}
	return nil, nil
}

func (s *libraryService) LatestIndicatorRevision(ctx context.Context) (string, error) {
	if source, ok := s.repo.(domainLibrary.IndicatorVersions); ok {
		return source.LatestIndicatorRevision(ctx)
	}
	return "", nil
}
