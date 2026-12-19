package http

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/gin-gonic/gin"

	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainCompiler "github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
	domainLibrary "github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
)

// Handler exposes the Formula Service over HTTP.
//
// Evaluate is optional: when the EvaluatorService and DataPort are nil, the
// /evaluate route is not registered. This keeps the handler usable from the
// minimal HTTP test fixtures that only need compile/validate plumbing.
type Handler struct {
	svc       formula.Service
	evaluator formula.EvaluatorService
	screener  formula.ScreenService
	library   formula.LibraryService
	dataPort  domainEval.DataPort
}

// NewHandler creates a new HTTP handler with only the compile-side surface.
func NewHandler(svc formula.Service) *Handler {
	return &Handler{svc: svc}
}

// NewHandlerWithEvaluator wires the evaluation surface on top of the
// compile-side handler. The evaluator and dataPort are kept as separate
// dependencies so callers can swap the data port (in-memory vs repository
// vs gRPC) without rebuilding the EvaluatorService chain.
func NewHandlerWithEvaluator(
	svc formula.Service,
	evaluator formula.EvaluatorService,
	dataPort domainEval.DataPort,
) *Handler {
	return &Handler{svc: svc, evaluator: evaluator, dataPort: dataPort}
}

func NewHandlerWithScreen(
	svc formula.Service,
	evaluator formula.EvaluatorService,
	screener formula.ScreenService,
	library formula.LibraryService,
	dataPort domainEval.DataPort,
) *Handler {
	return &Handler{svc: svc, evaluator: evaluator, screener: screener, library: library, dataPort: dataPort}
}

// RegisterRoutes registers all formula API routes on the given gin engine.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.POST("/validate", h.Validate)
	rg.POST("/compile", h.Compile)
	rg.POST("/ast", h.GetAST)
	rg.POST("/explain", h.Explain)
	rg.GET("/functions", h.ListFunctions)
	rg.GET("/functions/:name", h.GetFunction)
	rg.GET("/examples", h.ListExamples)
	if h.evaluator != nil && h.dataPort != nil {
		rg.POST("/evaluate", h.Evaluate)
	}
	rg.POST("/screen", h.Screen)
	rg.GET("/library", h.ListSavedFormulas)
	rg.POST("/library", h.CreateSavedFormula)
	rg.GET("/library/:id", h.GetSavedFormula)
	rg.PUT("/library/:id", h.UpdateSavedFormula)
	rg.POST("/library/:id/publish", h.PublishSavedFormula)
	rg.DELETE("/library/:id", h.DeleteSavedFormula)
}

// --- Request / Response types ---

type formulaRequest struct {
	FormulaProfile string `json:"formula_profile"`
	Formula        string `json:"formula" binding:"required"`
}

type validateResponse struct {
	FormulaProfile string `json:"formula_profile"`
	Valid          bool   `json:"valid"`
	ErrorCode      int    `json:"error_code,omitempty"`
	Error          string `json:"error,omitempty"`
}

type compileResponse struct {
	FormulaProfile string `json:"formula_profile"`
	ASTJSON        string `json:"ast_json"`
	PlanJSON       string `json:"plan_json"`
	Valid          bool   `json:"valid"`
	ErrorCode      int    `json:"error_code,omitempty"`
	Error          string `json:"error,omitempty"`
}

type astResponse struct {
	FormulaProfile string `json:"formula_profile"`
	ASTJSON        string `json:"ast_json"`
}

type functionParam struct {
	Name      string `json:"name"`
	ParamType string `json:"param_type"`
}

type functionDefinition struct {
	DataDependencies []string        `json:"data_dependencies,omitempty"`
	Name             string          `json:"name"`
	Category         string          `json:"category"`
	ReturnType       string          `json:"return_type"`
	Description      string          `json:"description"`
	Params           []functionParam `json:"params"`
}

type listFunctionsResponse struct {
	FormulaProfile string               `json:"formula_profile"`
	Functions      []functionDefinition `json:"functions"`
}

type getFunctionResponse struct {
	FormulaProfile string              `json:"formula_profile"`
	Function       *functionDefinition `json:"function,omitempty"`
}

type listExamplesResponse struct {
	Items []domainFunc.FormulaExample `json:"items"`
}

type evaluateRequest struct {
	DailySnapshotID   string   `json:"daily_snapshot_id,omitempty"`
	AccountSnapshotID string   `json:"account_snapshot_id,omitempty"`
	FormulaProfile    string   `json:"formula_profile"`
	Formula           string   `json:"formula" binding:"required"`
	Universe          []string `json:"universe"`
	AsOfDate          string   `json:"as_of_date"`
	LookbackBars      int      `json:"lookback_bars"`
	DataVersion       string   `json:"data_version"`
}

type universeFilterRequest struct {
	Market     string   `json:"market"`
	Exchange   string   `json:"exchange"`
	Industry   string   `json:"industry"`
	AssetType  string   `json:"asset_type"`
	Status     string   `json:"status"`
	StockCodes []string `json:"stock_codes"`
}

type screenRequest struct {
	DailySnapshotID   string                `json:"daily_snapshot_id,omitempty"`
	AccountSnapshotID string                `json:"account_snapshot_id,omitempty"`
	FormulaProfile    string                `json:"formula_profile"`
	Formula           string                `json:"formula" binding:"required"`
	AsOfDate          string                `json:"as_of_date"`
	LookbackBars      int                   `json:"lookback_bars"`
	DataVersion       string                `json:"data_version"`
	Limit             int                   `json:"limit"`
	UniverseFilter    universeFilterRequest `json:"universe_filter"`
}

type savedFormulaRequest struct {
	FormulaProfile string `json:"formula_profile"`
	Name           string `json:"name" binding:"required"`
	RuleType       string `json:"rule_type" binding:"required"`
	Expression     string `json:"expression" binding:"required"`
	Description    string `json:"description"`
	Visibility     int    `json:"visibility"`
}

type rankingItem struct {
	StockCode string  `json:"stock_code"`
	Score     float64 `json:"score"`
}

type valueItem struct {
	StockCode string   `json:"stock_code"`
	Value     *float64 `json:"value"`
}

type stringValueItem struct {
	StockCode string  `json:"stock_code"`
	Value     *string `json:"value"`
}

type evaluateResponse struct {
	DailySnapshotID        string            `json:"daily_snapshot_id,omitempty"`
	AccountSnapshotID      string            `json:"account_snapshot_id,omitempty"`
	FormulaProfile         string            `json:"formula_profile"`
	FormulaHash            string            `json:"formula_hash"`
	PlanType               string            `json:"plan_type"`
	Selection              []string          `json:"selection,omitempty"`
	Ranking                []rankingItem     `json:"ranking,omitempty"`
	Values                 []valueItem       `json:"values,omitempty"`
	StringValues           []stringValueItem `json:"string_values,omitempty"`
	StringConversionFailed []string          `json:"string_conversion_failed,omitempty"`
	HistoryInsufficient    []string          `json:"history_insufficient,omitempty"`
}

type screenItemResponse struct {
	StockCode string   `json:"stock_code"`
	StockName string   `json:"stock_name"`
	Exchange  string   `json:"exchange"`
	Industry  string   `json:"industry"`
	Score     *float64 `json:"score,omitempty"`
	Selected  bool     `json:"selected"`
}

type screenResponse struct {
	DailySnapshotID        string               `json:"daily_snapshot_id,omitempty"`
	AccountSnapshotID      string               `json:"account_snapshot_id,omitempty"`
	FormulaProfile         string               `json:"formula_profile"`
	FormulaHash            string               `json:"formula_hash"`
	PlanType               string               `json:"plan_type"`
	DataVersion            string               `json:"data_version"`
	UniverseSize           int                  `json:"universe_size"`
	Items                  []screenItemResponse `json:"items"`
	StringConversionFailed []string             `json:"string_conversion_failed,omitempty"`
	HistoryInsufficient    []string             `json:"history_insufficient,omitempty"`
}

// --- Handlers ---

// Validate handles POST /api/v1/formula/validate
func (h *Handler) Validate(c *gin.Context) {
	var req formulaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	ctx, ok := requestProfile(c, req.FormulaProfile)
	if !ok {
		return
	}
	result, err := h.svc.Validate(ctx, req.Formula)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	resp := validateResponse{Valid: result.Valid, FormulaProfile: string(formulaprofile.FromContext(ctx))}
	if !result.Valid && len(result.Errors) > 0 {
		resp.ErrorCode = result.Errors[0].Code
		resp.Error = result.Errors[0].Message
	}

	c.JSON(http.StatusOK, resp)
}

// Compile handles POST /api/v1/formula/compile
func (h *Handler) Compile(c *gin.Context) {
	var req formulaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	ctx, ok := requestProfile(c, req.FormulaProfile)
	if !ok {
		return
	}
	result, err := h.svc.Compile(ctx, req.Formula)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	resp := compileResponse{
		FormulaProfile: string(formulaprofile.FromContext(ctx)),
		Valid:          result.Valid,
		ErrorCode:      result.ErrorCode,
		Error:          result.ErrorMsg,
	}
	if result.AST != nil {
		astJSON, _ := json.Marshal(result.AST)
		resp.ASTJSON = string(astJSON)
	}
	if result.Plan != nil {
		planJSON, _ := json.Marshal(result.Plan)
		resp.PlanJSON = string(planJSON)
	}

	c.JSON(http.StatusOK, resp)
}

// GetAST handles POST /api/v1/formula/ast
func (h *Handler) GetAST(c *gin.Context) {
	var req formulaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	ctx, ok := requestProfile(c, req.FormulaProfile)
	if !ok {
		return
	}
	node, err := h.svc.GetAST(ctx, req.Formula)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	astJSON, _ := json.Marshal(node)
	c.JSON(http.StatusOK, astResponse{ASTJSON: string(astJSON), FormulaProfile: string(formulaprofile.FromContext(ctx))})
}

// ListFunctions handles GET /api/v1/formula/functions
func (h *Handler) ListFunctions(c *gin.Context) {
	ctx, ok := requestProfile(c, c.Query("formula_profile"))
	if !ok {
		return
	}
	defs, err := h.svc.ListFunctions(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fns := make([]functionDefinition, 0, len(defs))
	for _, def := range defs {
		params := make([]functionParam, len(def.Args))
		for i, arg := range def.Args {
			params[i] = functionParam{Name: arg.Name, ParamType: arg.ArgType}
		}
		fns = append(fns, functionDefinition{
			Name:             def.Name,
			Category:         def.Category,
			ReturnType:       def.ReturnType,
			Description:      def.Description,
			DataDependencies: def.DataDependencies,
			Params:           params,
		})
	}

	c.JSON(http.StatusOK, listFunctionsResponse{Functions: fns, FormulaProfile: string(formulaprofile.FromContext(ctx))})
}

// GetFunction handles GET /api/v1/formula/functions/:name
func (h *Handler) GetFunction(c *gin.Context) {
	name := c.Param("name")

	ctx, ok := requestProfile(c, c.Query("formula_profile"))
	if !ok {
		return
	}
	def, err := h.svc.GetFunction(ctx, name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if def == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "function not found"})
		return
	}

	params := make([]functionParam, len(def.Args))
	for i, arg := range def.Args {
		params[i] = functionParam{Name: arg.Name, ParamType: arg.ArgType}
	}

	c.JSON(http.StatusOK, getFunctionResponse{
		FormulaProfile: string(formulaprofile.FromContext(ctx)),
		Function: &functionDefinition{
			Name:             def.Name,
			Category:         def.Category,
			ReturnType:       def.ReturnType,
			Description:      def.Description,
			DataDependencies: def.DataDependencies,
			Params:           params,
		},
	})
}

// ListExamples handles GET /api/v1/formula/examples
func (h *Handler) ListExamples(c *gin.Context) {
	c.JSON(http.StatusOK, listExamplesResponse{Items: domainFunc.ListExamples()})
}

// Evaluate handles POST /api/v1/formula/evaluate.
//
// The request runs through the same Compile pipeline (cache / log / event /
// metrics) as /compile, then dispatches the produced plan into the AST
// evaluator using the data port wired at boot. Universe is required so the
// evaluator can materialise a deterministic result; AsOfDate defaults to
// "now" when omitted, matching the application-layer EvaluatorService.
func (h *Handler) Evaluate(c *gin.Context) {
	if h.evaluator == nil || h.dataPort == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "evaluator not configured"})
		return
	}

	var req evaluateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if len(req.Universe) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "universe is required"})
		return
	}

	asOf := time.Now()
	if req.AsOfDate != "" {
		parsed, err := parseAsOfDate(req.AsOfDate)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid as_of_date: " + err.Error()})
			return
		}
		asOf = parsed
	}

	result, err := h.evaluator.Evaluate(dailyCutoffContext(c.Request.Context(), req.AsOfDate, asOf), formula.EvaluateRequest{
		OwnerID:           formulaOwner(c),
		Formula:           req.Formula,
		FormulaProfile:    req.FormulaProfile,
		DailySnapshotID:   req.DailySnapshotID,
		AccountSnapshotID: req.AccountSnapshotID,
		Universe:          req.Universe,
		AsOfDate:          asOf,
		LookbackBars:      req.LookbackBars,
		DataVersion:       req.DataVersion,
		DataPort:          h.dataPort,
	})
	if err != nil {
		writeEvaluationError(c, err)
		return
	}

	if result.AccountSnapshotID != "" {
		c.Header("Cache-Control", "private, no-store")
	}
	c.JSON(http.StatusOK, buildEvaluateResponse(result))
}

type screenCalendar interface {
	ScreenTradingDate(ctx context.Context, day string, latest bool) (string, error)
}

func calendarUnavailable(c *gin.Context) {
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "无法确认交易日，请稍后重试", "reason": "SCREEN_CALENDAR_UNAVAILABLE"})
}

func (h *Handler) Screen(c *gin.Context) {
	if h.screener == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "screener not configured"})
		return
	}
	var req screenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	zone := time.FixedZone("Asia/Shanghai", 8*3600)
	today := time.Now().In(zone).Format(time.DateOnly)
	day := today
	var asOf time.Time
	latest := req.AsOfDate == ""
	if !latest {
		parsed, err := parseAsOfDate(req.AsOfDate)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid as_of_date: " + err.Error()})
			return
		}
		asOf = parsed
		day = parsed.In(zone).Format(time.DateOnly)
		if day > today {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择不晚于今天的交易日", "reason": "INVALID_SCREEN_DATE"})
			return
		}
	}
	calendar, ok := h.dataPort.(screenCalendar)
	if !ok {
		calendarUnavailable(c)
		return
	}
	resolved, err := calendar.ScreenTradingDate(c.Request.Context(), day, latest)
	if err != nil || (latest && resolved == "") {
		calendarUnavailable(c)
		return
	}
	if !latest && resolved != day {
		c.JSON(http.StatusBadRequest, gin.H{"error": "所选日期为非交易日，请重新选择", "reason": "INVALID_SCREEN_DATE"})
		return
	}
	if latest {
		asOf, err = time.Parse(time.DateOnly, resolved)
		if err != nil {
			calendarUnavailable(c)
			return
		}
	}
	res, err := h.screener.Screen(dailyCutoffContext(c.Request.Context(), req.AsOfDate, asOf), formula.ScreenRequest{
		OwnerID:           formulaOwner(c),
		Formula:           req.Formula,
		FormulaProfile:    req.FormulaProfile,
		DailySnapshotID:   req.DailySnapshotID,
		AccountSnapshotID: req.AccountSnapshotID,
		AsOfDate:          asOf,
		LookbackBars:      req.LookbackBars,
		DataVersion:       req.DataVersion,
		Limit:             req.Limit,
		UniverseFilter: formula.UniverseFilter{
			Market:     req.UniverseFilter.Market,
			Exchange:   req.UniverseFilter.Exchange,
			Industry:   req.UniverseFilter.Industry,
			AssetType:  req.UniverseFilter.AssetType,
			Status:     req.UniverseFilter.Status,
			StockCodes: req.UniverseFilter.StockCodes,
		},
	})
	if err != nil {
		writeEvaluationError(c, err)
		return
	}
	if res.AccountSnapshotID != "" {
		c.Header("Cache-Control", "private, no-store")
	}
	c.JSON(http.StatusOK, buildScreenResponse(res))
}

// parseAsOfDate accepts the two shapes the rest of the platform uses: a
// date-only "2006-01-02" string for cross-section requests, and full
// RFC3339 for replay / audit traffic. Anything else surfaces as a 400 to
// the caller rather than silently defaulting to "now".
func dailyCutoffContext(ctx context.Context, raw string, asOf time.Time) context.Context {
	if len(raw) > len(time.DateOnly) {
		return domainEval.WithDailyCutoff(ctx, asOf)
	}
	return ctx
}

func parseAsOfDate(raw string) (time.Time, error) {
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, raw)
}

func writeEvaluationError(c *gin.Context, err error) {
	code := http.StatusBadRequest
	if errors.Is(err, accountdata.ErrAccess) {
		code = http.StatusForbidden
		c.Header("Cache-Control", "private, no-store")
	}
	c.JSON(code, gin.H{"error": err.Error(), "reason": formulaprofile.Reason(err)})
}

func buildEvaluateResponse(res *formula.EvaluateResult) evaluateResponse {
	resp := evaluateResponse{FormulaHash: res.FormulaHash, FormulaProfile: res.FormulaProfile, DailySnapshotID: res.DailySnapshotID, AccountSnapshotID: res.AccountSnapshotID}
	if res.Result == nil {
		return resp
	}
	resp.PlanType = string(res.Result.PlanType)
	resp.HistoryInsufficient = res.Result.HistoryInsufficient
	resp.StringConversionFailed = res.Result.StringConversionFailed
	switch res.Result.PlanType {
	case domainCompiler.PlanTypeFilter, domainCompiler.PlanTypeSignal:
		if res.Result.Selection != nil {
			resp.Selection = res.Result.Selection.StockCodes
		}
	case domainCompiler.PlanTypeSort:
		if res.Result.Ranking != nil {
			items := make([]rankingItem, len(res.Result.Ranking.StockCodes))
			for i, code := range res.Result.Ranking.StockCodes {
				items[i] = rankingItem{StockCode: code, Score: res.Result.Ranking.Scores[i]}
			}
			resp.Ranking = items
		}
	case domainCompiler.PlanTypeValue:
		if res.Result.Values != nil {
			items := make([]valueItem, len(res.Result.Values.StockCodes))
			for i, code := range res.Result.Values.StockCodes {
				items[i] = valueItem{StockCode: code}
				value := res.Result.Values.Values[i]
				if !math.IsNaN(value) && !math.IsInf(value, 0) {
					items[i].Value = &value
				}
			}
			resp.Values = items
		}
		if text := res.Result.StringValues; text != nil {
			for i, code := range text.StockCodes {
				item := stringValueItem{StockCode: code}
				if observation := text.Values[i]; observation.Valid {
					item.Value = &observation.Text
				}
				resp.StringValues = append(resp.StringValues, item)
			}
		}
	}
	return resp
}

func buildScreenResponse(res *formula.ScreenResult) screenResponse {
	if res == nil {
		return screenResponse{}
	}
	items := make([]screenItemResponse, 0, len(res.Items))
	for _, item := range res.Items {
		items = append(items, screenItemResponse{
			StockCode: item.StockCode,
			StockName: item.StockName,
			Exchange:  item.Exchange,
			Industry:  item.Industry,
			Score:     item.Score,
			Selected:  item.Selected,
		})
	}
	return screenResponse{
		FormulaHash:            res.FormulaHash,
		HistoryInsufficient:    res.HistoryInsufficient,
		StringConversionFailed: res.StringConversionFailed,
		FormulaProfile:         res.FormulaProfile,
		DailySnapshotID:        res.DailySnapshotID,
		AccountSnapshotID:      res.AccountSnapshotID,
		PlanType:               res.PlanType,
		DataVersion:            res.DataVersion,
		UniverseSize:           res.UniverseSize,
		Items:                  items,
	}
}

func (h *Handler) ListSavedFormulas(c *gin.Context) {
	ownerID, ok := requireOwner(c)
	if !ok {
		return
	}
	if h.library == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "formula library not configured"})
		return
	}
	q := formulaLibraryListQuery(ownerID, c)
	var total int
	q.Total = &total
	q.Keyword = c.Query("q")
	items, err := h.library.ListFormulas(c.Request.Context(), q)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

func (h *Handler) CreateSavedFormula(c *gin.Context) {
	ownerID, ok := requireOwner(c)
	if !ok {
		return
	}
	var req savedFormulaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	item, err := h.library.CreateFormula(c.Request.Context(), formula.SaveFormulaRequest{
		OwnerID: ownerID, Name: req.Name, RuleType: req.RuleType, Expression: req.Expression, FormulaProfile: req.FormulaProfile, Description: req.Description, Visibility: req.Visibility,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "reason": formulaprofile.Reason(err)})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"formula": item})
}

func (h *Handler) GetSavedFormula(c *gin.Context) {
	ownerID, ok := requireOwner(c)
	if !ok {
		return
	}
	id, ok := parseIntParam(c, "id")
	if !ok {
		return
	}
	item, err := h.library.GetFormula(c.Request.Context(), ownerID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"formula": item})
}

func (h *Handler) UpdateSavedFormula(c *gin.Context) {
	ownerID, ok := requireOwner(c)
	if !ok {
		return
	}
	id, ok := parseIntParam(c, "id")
	if !ok {
		return
	}
	var req savedFormulaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	item, err := h.library.UpdateFormula(c.Request.Context(), formula.SaveFormulaRequest{
		ID: id, OwnerID: ownerID, Name: req.Name, RuleType: req.RuleType, Expression: req.Expression, FormulaProfile: req.FormulaProfile, Description: req.Description, Visibility: req.Visibility,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "reason": formulaprofile.Reason(err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"formula": item})
}

func (h *Handler) PublishSavedFormula(c *gin.Context) {
	ownerID, ok := requireOwner(c)
	if !ok {
		return
	}
	id, ok := parseIntParam(c, "id")
	if !ok {
		return
	}
	item, err := h.library.PublishFormula(c.Request.Context(), ownerID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"formula": item})
}

func (h *Handler) DeleteSavedFormula(c *gin.Context) {
	ownerID, ok := requireOwner(c)
	if !ok {
		return
	}
	id, ok := parseIntParam(c, "id")
	if !ok {
		return
	}
	if err := h.library.DeleteFormula(c.Request.Context(), ownerID, id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

func formulaOwner(c *gin.Context) int64 {
	id, _ := strconv.ParseInt(strings.TrimSpace(c.GetHeader("X-User-Id")), 10, 64)
	return max(id, 0)
}

func requireOwner(c *gin.Context) (int64, bool) {
	id := formulaOwner(c)
	if id == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return 0, false
	}
	return id, true
}

func parseIntParam(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param(name)), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + name})
		return 0, false
	}
	return id, true
}

func formulaLibraryListQuery(ownerID int64, c *gin.Context) domainLibrary.ListQuery {
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	return domainLibrary.ListQuery{
		OwnerID:    ownerID,
		RuleType:   c.Query("rule_type"),
		PublicOnly: strings.EqualFold(c.Query("scope"), "public"),
		Limit:      limit,
		Offset:     offset,
	}
}

func requestProfile(c *gin.Context, raw string) (context.Context, bool) {
	ctx, err := formulaprofile.With(c.Request.Context(), raw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "reason": formulaprofile.Reason(err)})
		return nil, false
	}
	return ctx, true
}
