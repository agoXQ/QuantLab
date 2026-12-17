package formula

import (
	"context"
	"fmt"

	"github.com/agoXQ/QuantLab/app/formula/application/tradingrules"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

type ohlcvLibrary struct {
	LibraryService
	compiler Service
}

// Keep saved expressions in storage so their owner can retrieve and repair
// them, but withdraw unavailable entries from usable lists and publication.
func WithOHLCVLibrary(inner LibraryService, compiler Service) LibraryService {
	if inner == nil {
		return nil
	}
	return &ohlcvLibrary{inner, compiler}
}

func (s *ohlcvLibrary) validate(ctx context.Context, expression, profile string) error {
	if err := tradingrules.Check("indicator", expression); err != nil {
		return err
	}
	ctx, err := formulaprofile.With(ctx, profile)
	if err != nil {
		return err
	}
	r, err := s.compiler.Validate(ctx, expression)
	if err != nil {
		return err
	}
	if !r.Valid {
		if len(r.Errors) > 0 {
			return fmt.Errorf("公式不可用：%s", r.Errors[0].Message)
		}
		return fmt.Errorf("公式不可用")
	}
	return nil
}

func (s *ohlcvLibrary) CreateFormula(ctx context.Context, req SaveFormulaRequest) (*library.SavedFormula, error) {
	if err := s.validate(ctx, req.Expression, req.FormulaProfile); err != nil {
		return nil, err
	}
	return s.LibraryService.CreateFormula(ctx, req)
}

func (s *ohlcvLibrary) UpdateFormula(ctx context.Context, req SaveFormulaRequest) (*library.SavedFormula, error) {
	if err := s.validate(ctx, req.Expression, req.FormulaProfile); err != nil {
		return nil, err
	}
	return s.LibraryService.UpdateFormula(ctx, req)
}

func (s *ohlcvLibrary) PublishFormula(ctx context.Context, ownerID, id int64) (*library.SavedFormula, error) {
	f, err := s.LibraryService.GetFormula(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if err := s.validate(ctx, f.Expression, f.FormulaProfile); err != nil {
		return nil, err
	}
	return s.LibraryService.PublishFormula(ctx, ownerID, id)
}

func (s *ohlcvLibrary) GetFormula(ctx context.Context, ownerID, id int64) (*library.SavedFormula, error) {
	f, err := s.LibraryService.GetFormula(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if err := s.checkSavedCapabilities(ctx, f); err != nil {
		if f.OwnerID != ownerID {
			return nil, fmt.Errorf("该公式已下架")
		}
		copy := *f
		copy.ValidationError = err.Error()
		return &copy, nil
	}
	return f, nil
}

func (s *ohlcvLibrary) ListFormulas(ctx context.Context, q library.ListQuery) ([]*library.SavedFormula, error) {
	if q.PublicOnly {
		q.Accept = func(f *library.SavedFormula) bool { return s.checkSavedCapabilities(ctx, f) == nil }
	}
	items, err := s.LibraryService.ListFormulas(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]*library.SavedFormula, 0, len(items))
	for _, item := range items {
		if err := s.checkSavedCapabilities(ctx, item); err != nil {
			if q.PublicOnly || item.OwnerID != q.OwnerID {
				continue
			}
			copy := *item
			copy.ValidationError = err.Error()
			item = &copy
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *ohlcvLibrary) checkSavedCapabilities(ctx context.Context, item *library.SavedFormula) error {
	return s.validate(ctx, item.Expression, item.FormulaProfile)
}
