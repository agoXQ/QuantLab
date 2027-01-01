package handler

import (
	"github.com/agoXQ/QuantLab/app/formula/research"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
	formulapb "github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
)

// registerFormulas mounts /api/v1/formulas. These power the Monaco DSL
// editor: validate/compile for live syntax checks, functions for
// autocomplete and hover docs.
func (h *Handler) registerFormulas(rg *gin.RouterGroup) {
	f := rg.Group("/formulas")
	f.POST("/validate", h.formulaValidate)
	f.POST("/compile", h.formulaCompile)
	f.POST("/ast", h.formulaAST)
	f.POST("/explain", h.formulaExplain)
	f.GET("/functions", h.formulaListFunctions)
	f.GET("/functions/:name", h.formulaGetFunction)
	f.GET("/examples", h.formulaExamples)
	// Evaluate is proxied to the formula service's own HTTP server
	// because Evaluate is not in the gRPC proto. When FormulaHTTPAddr
	// is empty the route returns 503.
	f.POST("/evaluate", h.formulaEvaluate)
	f.POST("/screen", h.formulaScreen)
	f.GET("/library", h.formulaLibraryList)
	f.POST("/library", h.formulaLibraryCreate)
	f.GET("/library/:id", h.formulaLibraryGet)
	f.PUT("/library/:id", h.formulaLibraryUpdate)
	f.POST("/library/:id/publish", h.formulaLibraryPublish)
	f.DELETE("/library/:id", h.formulaLibraryDelete)
}

func (h *Handler) formulaValidate(c *gin.Context) {
	var req struct {
		Formula        string `json:"formula" binding:"required"`
		FormulaProfile string `json:"formula_profile"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Formula.Validate(c.Request.Context(), &formulapb.ValidateRequest{Formula: req.Formula, FormulaProfile: req.FormulaProfile})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) formulaCompile(c *gin.Context) {
	var req struct {
		Formula        string `json:"formula" binding:"required"`
		FormulaProfile string `json:"formula_profile"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Formula.Compile(c.Request.Context(), &formulapb.CompileRequest{Formula: req.Formula, FormulaProfile: req.FormulaProfile})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) formulaAST(c *gin.Context) {
	var req struct {
		Formula        string `json:"formula" binding:"required"`
		FormulaProfile string `json:"formula_profile"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Formula.GetAST(c.Request.Context(), &formulapb.GetASTRequest{Formula: req.Formula, FormulaProfile: req.FormulaProfile})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"ast_json": out.AstJson, "formula_profile": out.FormulaProfile})
}

type catalogueItem struct {
	*formulapb.FunctionDefinition
	research.Capability
	Version string `json:"capability_version"`
}

func describeFunction(def *formulapb.FunctionDefinition) catalogueItem {
	return catalogueItem{def, research.CapabilityFor(def.GetName()), research.Version}
}
func (h *Handler) formulaListFunctions(c *gin.Context) {
	out, err := h.svc.Formula.ListFunctions(c.Request.Context(), &formulapb.ListFunctionsRequest{FormulaProfile: c.Query("formula_profile")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	items := make([]catalogueItem, 0, len(out.Functions))
	for _, def := range out.Functions {
		items = append(items, describeFunction(def))
	}
	response.OK(c, gin.H{"items": items, "formula_profile": out.FormulaProfile})
}

func (h *Handler) formulaGetFunction(c *gin.Context) {
	name := c.Param("name")
	if name == "" {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Formula.GetFunction(c.Request.Context(), &formulapb.GetFunctionRequest{Name: name, FormulaProfile: c.Query("formula_profile")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"function": describeFunction(out.Function), "formula_profile": out.FormulaProfile})
}

func (h *Handler) formulaExamples(c *gin.Context) {
	response.OK(c, gin.H{"items": domainFunc.ListExamples()})
}

// formulaEvaluate reverse-proxies POST /api/v1/formulas/evaluate to the
// formula service's HTTP server. The formula service owns the evaluator
// (AST + data port); the gateway just forwards the JSON body and passes
// the response through unchanged.
func (h *Handler) formulaEvaluate(c *gin.Context) {
	setFormulaCaller(c)
	h.proxyFormulaHTTP(c, "/api/v1/formula/evaluate")
}

func (h *Handler) formulaScreen(c *gin.Context) {
	if !h.verifyScreen(c) {
		return
	}
	setFormulaCaller(c)
	h.proxyFormulaHTTP(c, "/api/v1/formula/screen")
}

func (h *Handler) formulaExplain(c *gin.Context) {
	h.proxyFormulaHTTP(c, "/api/v1/formula/explain")
}

func (h *Handler) formulaLibraryList(c *gin.Context) {
	if !h.requireFormulaLibraryLogin(c) {
		return
	}
	h.proxyFormulaHTTP(c, "/api/v1/formula/library")
}

func (h *Handler) formulaLibraryCreate(c *gin.Context) {
	if !h.requireFormulaLibraryLogin(c) {
		return
	}
	h.proxyFormulaHTTP(c, "/api/v1/formula/library")
}

func (h *Handler) formulaLibraryGet(c *gin.Context) {
	if !h.requireFormulaLibraryLogin(c) {
		return
	}
	h.proxyFormulaHTTP(c, "/api/v1/formula/library/"+c.Param("id"))
}

func (h *Handler) formulaLibraryUpdate(c *gin.Context) {
	if !h.requireFormulaLibraryLogin(c) {
		return
	}
	h.proxyFormulaHTTP(c, "/api/v1/formula/library/"+c.Param("id"))
}

func (h *Handler) formulaLibraryPublish(c *gin.Context) {
	if !h.requireFormulaLibraryLogin(c) {
		return
	}
	h.proxyFormulaHTTP(c, "/api/v1/formula/library/"+c.Param("id")+"/publish")
}

func (h *Handler) formulaLibraryDelete(c *gin.Context) {
	if !h.requireFormulaLibraryLogin(c) {
		return
	}
	h.proxyFormulaHTTP(c, "/api/v1/formula/library/"+c.Param("id"))
}

func setFormulaCaller(c *gin.Context) {
	c.Request.Header.Del("X-User-Id")
	if caller := middleware.CallerID(c); caller > 0 {
		c.Request.Header.Set("X-User-Id", strconv.FormatInt(caller, 10))
	}
}

func (h *Handler) requireFormulaLibraryLogin(c *gin.Context) bool {
	userID, ok := requireLogin(c)
	if !ok {
		return false
	}
	c.Request.Header.Set("X-User-Id", strconv.FormatInt(userID, 10))
	return true
}

func (h *Handler) proxyFormulaHTTP(c *gin.Context, targetPath string) {
	if h.svc.FormulaHTTPAddr == "" {
		response.Error(c, http.StatusServiceUnavailable, errors.New(50010, "formula http not configured"))
		return
	}
	target, err := url.Parse(h.svc.FormulaHTTPAddr)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, errors.ErrInternal)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	original := c.Request.URL.Path
	c.Request.URL.Path = targetPath
	proxy.ModifyResponse = func(resp *http.Response) error {
		// The formula service returns a bare JSON object (no envelope);
		// wrap it so the frontend's client interceptor handles it uniformly.
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		response.Error(c, http.StatusBadGateway, errors.New(50011, "formula service unreachable: "+err.Error()))
	}
	// Restore path after proxy (cleanup for any middleware that runs after).
	defer func() { c.Request.URL.Path = original }()
	proxy.ServeHTTP(c.Writer, c.Request)
}
