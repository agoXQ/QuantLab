package formula

import (
	"context"
	"fmt"

	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

type ohlcvLibrary struct {
	LibraryService
	compiler     Service
	capabilities *ohlcvService
}

// Keep saved expressions in storage so their owner can retrieve and repair
// them, but withdraw unavailable entries from usable lists and publication.
func WithOHLCVLibrary(inner LibraryService, compiler Service) LibraryService {
	if inner == nil {
		return nil
	}
	capabilities, ok := compiler.(*ohlcvService)
	if !ok {
		capabilities = &ohlcvService{}
	}
	return &ohlcvLibrary{inner, compiler, capabilities}
}

func (s *ohlcvLibrary) validate(ctx context.Context, expression, profile string) error {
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
	if req.FormulaProfile == "" {
		current, err := s.LibraryService.GetFormula(ctx, req.OwnerID, req.ID)
		if err != nil {
			return nil, err
		}
		req.FormulaProfile = current.FormulaProfile
	}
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
	if f.OwnerID != ownerID {
		if err := s.checkSavedCapabilities(ctx, f); err != nil {
			return nil, fmt.Errorf("该公式已下架")
		}
	}
	return f, nil
}

func (s *ohlcvLibrary) ListFormulas(ctx context.Context, q library.ListQuery) ([]*library.SavedFormula, error) {
	items, err := s.LibraryService.ListFormulas(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]*library.SavedFormula, 0, len(items))
	for _, item := range items {
		// A dependency failure must not masquerade as an empty catalog.
		if err := s.checkSavedCapabilities(ctx, item); err == nil {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *ohlcvLibrary) checkSavedCapabilities(ctx context.Context, item *library.SavedFormula) error {
	ctx, err := formulaprofile.With(ctx, item.FormulaProfile)
	if err != nil {
		return err
	}
	return s.capabilities.checkCapabilities(ctx, item.Expression)
}
