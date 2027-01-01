package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	d "github.com/agoXQ/QuantLab/app/community/domain/content"
	co "github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type formulaTools struct {
	Rule   string `json:"rule_type,omitempty"`
	Screen bool   `json:"can_screen"`
	Train  bool   `json:"can_train"`
	Reason string `json:"reason,omitempty"`
}
type communitySource struct {
	ID       int64  `json:"content_id"`
	Revision string `json:"revision"`
}

func (h *Handler) formulaBatch(ctx context.Context, posts []*co.Content) (map[int64]*pb.PublicFormula, error) {
	out := map[int64]*pb.PublicFormula{}
	req := &pb.PublicFormulaIDs{}
	for _, p := range posts {
		if p.GetContentType() == "formula" && p.ObjectId > 0 {
			if _, ok := out[p.ObjectId]; !ok {
				out[p.ObjectId] = nil
				req.Ids = append(req.Ids, p.ObjectId)
			}
		}
	}
	if len(req.Ids) == 0 {
		return out, nil
	}
	if h.svc.Formula == nil {
		return nil, fmt.Errorf("formula unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	rows, err := h.svc.Formula.BatchPublicFormulas(ctx, req)
	if err != nil {
		return nil, err
	}
	for _, f := range rows.Items {
		out[f.Id] = f
	}
	return out, nil
}

func formulaFingerprint(f d.FormulaRef) string {
	f.Revision = ""
	b, _ := json.Marshal(f)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func fromLibrary(f *pb.PublicFormula) *d.FormulaRef {
	r := &d.FormulaRef{Kind: "library", ID: f.Id, Rule: f.RuleType, Name: f.Name, Profile: f.FormulaProfile, Updated: f.UpdatedAt, Expression: f.Expression}
	r.Revision = formulaFingerprint(*r)
	return r
}

func validProfile(p string) bool { return p == "quantlab_v1" || p == "tdx_daily_v1" }

func changed(c *gin.Context) { boardError(c, status.Error(codes.FailedPrecondition, "SOURCE_CHANGED")) }

func (h *Handler) prepareFormula(c *gin.Context, e *d.Extra, src *d.FormulaRef, kind string, id int64, title, summary string) bool {
	if len(e.Tags) > 3 {
		response.Error(c, 400, errors.New(10001, "最多选择三个主题"))
		return false
	}
	invalid := func() bool { response.Error(c, 400, errors.ErrInvalidParam); return false }
	if e.Validate(kind, time.Time{}) != nil {
		return invalid()
	}
	if src == nil {
		return true
	}
	if kind != "formula" || !validProfile(src.Profile) || strings.TrimSpace(src.Expression) == "" || !library.IsValidRuleType(src.Rule) {
		return invalid()
	}
	switch src.Kind {
	case "library":
		if id <= 0 {
			return invalid()
		}
		rows, err := h.formulaBatch(c.Request.Context(), []*co.Content{{ContentType: kind, ObjectId: id}})
		if err != nil {
			unavailable(c)
			return false
		}
		f := rows[id]
		if f == nil || f.Expression != src.Expression || f.RuleType != src.Rule || f.FormulaProfile != src.Profile || src.Revision != "" && src.Revision != strconv.FormatInt(f.UpdatedAt, 10) && src.Revision != fromLibrary(f).Revision {
			changed(c)
			return false
		}
		e.Formula = fromLibrary(f)
		e.Formula.Expression = ""
	case "inline":
		if id != 0 || !strings.Contains(strings.TrimSpace(summary), src.Expression) {
			return invalid()
		}
		if h.svc.Formula == nil {
			unavailable(c)
			return false
		}
		valid, err := h.svc.Formula.Validate(c.Request.Context(), &pb.ValidateRequest{Formula: src.Expression, FormulaProfile: src.Profile})
		if err != nil {
			grpcErr(c, err)
			return false
		}
		if !valid.Valid || valid.FormulaProfile != src.Profile {
			return invalid()
		}
		e.Formula = &d.FormulaRef{Kind: "inline", Rule: src.Rule, Profile: src.Profile, Name: strings.TrimSpace(title), Expression: src.Expression}
		e.Formula.Revision = formulaFingerprint(*e.Formula)
	default:
		return invalid()
	}
	return true
}

func resolveFormula(p *co.Content, f *pb.PublicFormula, err error) (*d.FormulaRef, *formulaTools) {
	fail := func(reason string) (*d.FormulaRef, *formulaTools) { return nil, &formulaTools{Reason: reason} }
	if p.GetContentType() != "formula" {
		return fail("unverified")
	}
	ref := d.Decode(p.ExtraJson).Formula
	if ref != nil && ref.Kind == "inline" {
		if ref.Revision != formulaFingerprint(*ref) || !strings.Contains(p.Summary, ref.Expression) {
			return fail("changed")
		}
	} else {
		if err != nil {
			return fail("unavailable")
		}
		if ref == nil {
			if d.Decode(p.ExtraJson).V != 0 || f == nil || f.OwnerId != p.AuthorId || f.UpdatedAt <= 0 || f.UpdatedAt > p.CreatedAt*1e6 || p.Summary != f.Expression && !strings.HasSuffix(p.Summary, "\n"+f.Expression) {
				return fail("unverified")
			}
		} else if f == nil || ref.Kind != "library" || ref.ID != f.Id || ref.Revision != fromLibrary(f).Revision {
			return fail("changed")
		}
		ref = fromLibrary(f)
	}
	if ref.Expression == "" || ref.Rule != "stock_select" || !validProfile(ref.Profile) {
		return nil, &formulaTools{Rule: ref.Rule, Reason: "unsupported"}
	}
	return ref, &formulaTools{Rule: ref.Rule, Screen: true, Train: true}
}

func (h *Handler) readSource(c *gin.Context, id int64) *d.FormulaRef {
	if _, ok := requireLogin(c); !ok {
		return nil
	}
	if h.svc.Community == nil {
		unavailable(c)
		return nil
	}
	ctx := c.Request.Context()
	post, err := h.svc.Community.GetContent(ctx, &co.GetContentRequest{ContentId: id})
	if err != nil {
		grpcErr(c, err)
		return nil
	}
	rows, err := h.formulaBatch(ctx, []*co.Content{post.Content})
	if err != nil {
		unavailable(c)
		return nil
	}
	ref, _ := resolveFormula(post.Content, rows[post.Content.GetObjectId()], nil)
	if ref == nil {
		changed(c)
	}
	return ref
}

func (h *Handler) formulaSource(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	ref := h.readSource(c, id)
	if ref == nil {
		return
	}
	response.OK(c, gin.H{"content_id": id, "expression": ref.Expression, "name": ref.Name, "rule_type": ref.Rule, "formula_profile": ref.Profile, "revision": ref.Revision, "can_train": true, "can_screen": true})
}

func (h *Handler) verifySource(c *gin.Context, s *communitySource, text, profile string, others ...int64) bool {
	if s == nil {
		return true
	}
	if s.ID <= 0 || s.Revision == "" {
		response.Error(c, 400, errors.ErrInvalidParam)
		return false
	}
	for _, id := range others {
		if id != 0 {
			response.Error(c, 400, errors.ErrInvalidParam)
			return false
		}
	}
	ref := h.readSource(c, s.ID)
	if ref == nil {
		return false
	}
	if text != ref.Expression || profile != ref.Profile || s.Revision != ref.Revision {
		changed(c)
		return false
	}
	return true
}

func (h *Handler) verifyScreen(c *gin.Context) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20))
	if err != nil {
		response.Error(c, 400, errors.ErrInvalidParam)
		return false
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	var r struct {
		Source   *communitySource `json:"community_source"`
		Formula  string           `json:"formula"`
		Profile  string           `json:"formula_profile"`
		ID       int64            `json:"formula_id"`
		Strategy int64            `json:"source_strategy_id"`
		Version  int64            `json:"source_version_id"`
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		response.Error(c, 400, errors.ErrInvalidParam)
		return false
	}
	if _, present := fields["community_source"]; !present {
		return true
	}
	if json.Unmarshal(raw, &r) != nil || r.Source == nil {
		response.Error(c, 400, errors.ErrInvalidParam)
		return false
	}
	return h.verifySource(c, r.Source, r.Formula, r.Profile, r.ID, r.Strategy, r.Version)
}
