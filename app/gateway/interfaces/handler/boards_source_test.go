package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	d "github.com/agoXQ/QuantLab/app/community/domain/content"
	co "github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

func TestBoardSources(t *testing.T) {
	f := &pb.PublicFormula{Id: 9, Name: "同名", OwnerId: 1, Expression: "CLOSE>1\nAND VOL>50", RuleType: "stock_select", FormulaProfile: "tdx_daily_v1", UpdatedAt: 1000000}
	post := &co.Content{ContentType: "formula", Id: 1, ObjectId: 9, AuthorId: 1, Summary: "说明\n" + f.Expression, CreatedAt: 2}
	if x, _ := resolveFormula(post, f, nil); x == nil || x.Expression != f.Expression {
		t.Fatal(x)
	}
	post.Summary = "说明\nAND VOL>50"
	if x, _ := resolveFormula(post, f, nil); x != nil {
		t.Fatal("used tail")
	}
	ref := fromLibrary(f)
	ref.Expression = ""
	post.ExtraJson = d.Extra{V: 1, Formula: ref}.Encode()
	if x, _ := resolveFormula(post, f, nil); x == nil || x.Profile != "tdx_daily_v1" {
		t.Fatal(x)
	}
	out, _ := json.Marshal(publicContent{Content: post})
	if strings.Contains(string(out), "extra") || strings.Contains(string(out), "revision") {
		t.Fatal(string(out))
	}
	f.UpdatedAt++
	if x, _ := resolveFormula(post, f, nil); x != nil {
		t.Fatal("substituted new version")
	}
	if x, _ := resolveFormula(post, nil, nil); x != nil {
		t.Fatal("private formula exposed")
	}
}

func TestBoardLegacyPrediction(t *testing.T) {
	x := &co.Content{ContentType: d.StockPredictionType, Title: "测试（000001）· 未来 5 个交易日看跌", Summary: "我在 2024-02-29 的走势投票中选择了看跌。\n\n甲\n乙", CreatedAt: time.Date(2024, 2, 29, 0, 0, 0, 0, shanghai).Unix(), ObjectId: 20240229000001}
	if v := prediction(x); v == nil || v.Code != "000001" || v.Reason != "甲\n乙" {
		t.Fatal(v)
	}
	x.CreatedAt--
	if prediction(x) != nil {
		t.Fatal("wrong Shanghai day accepted")
	}
	x.CreatedAt++
	x.Title += "?"
	if prediction(x) != nil {
		t.Fatal("ambiguous legacy template")
	}
}

type publicTestClient struct {
	pb.FormulaServiceClient
	row *pb.PublicFormula
}

func (c *publicTestClient) BatchPublicFormulas(ctx context.Context, r *pb.PublicFormulaIDs, _ ...grpc.CallOption) (*pb.PublicFormulas, error) {
	if c.row == nil {
		return &pb.PublicFormulas{}, nil
	}
	return &pb.PublicFormulas{Items: []*pb.PublicFormula{c.row}}, nil
}

type postTestClient struct {
	co.CommunityServiceClient
	post *co.Content
}

func (c postTestClient) GetContent(context.Context, *co.GetContentRequest, ...grpc.CallOption) (*co.GetContentResponse, error) {
	return &co.GetContentResponse{Content: c.post}, nil
}

func TestBoardVerifyExecution(t *testing.T) {
	f := &pb.PublicFormula{Id: 9, Name: "来源", OwnerId: 1, Expression: "CLOSE>1\\nAND VOL>50", RuleType: "stock_select", FormulaProfile: "tdx_daily_v1", UpdatedAt: 1000000}
	fc := &publicTestClient{row: f}
	ref := fromLibrary(f)
	ref.Expression = ""
	p := &co.Content{Id: 3, ObjectId: 9, ContentType: "formula", ExtraJson: d.Extra{V: 1, Formula: ref}.Encode()}
	h := NewHandler(&svc.ServiceContext{Community: postTestClient{post: p}, Formula: fc})
	issuer := token.MustNewJWTIssuer(token.Config{Secret: strings.Repeat("test", 10), AccessTTL: time.Hour})
	pair, _ := issuer.Issue(2)
	router := gin.New()
	router.Use(middleware.Auth(issuer, false))
	router.POST("/screen", func(c *gin.Context) {
		if h.verifyScreen(c) {
			var v map[string]any
			if c.ShouldBindJSON(&v) != nil || v["formula"] != f.Expression {
				t.Error("proxy body changed")
			}
			c.Status(204)
		}
	})
	run := func(profile string, want int) {
		body, _ := json.Marshal(gin.H{"formula": f.Expression, "formula_profile": profile, "community_source": gin.H{"content_id": 3, "revision": ref.Revision}})
		req := httptest.NewRequest("POST", "/screen", strings.NewReader(string(body)))
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%d expected %d: %s", w.Code, want, w.Body)
		}
	}
	run("tdx_daily_v1", 204)
	run("quantlab_v1", 409)
	f.UpdatedAt++
	run("tdx_daily_v1", 409)
	fc.row = nil
	run("tdx_daily_v1", 409)
}
