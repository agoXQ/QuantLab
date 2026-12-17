package tradingrules

import (
	"context"
	"fmt"
	"strings"

	tok "github.com/agoXQ/QuantLab/app/formula/domain/lexer"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

// Check handles rule roles before optimization can eliminate a forbidden term.
// The caller still validates grammar and types with the normal compiler.
func Check(path, text string) error {
	if text == "" {
		return nil
	}
	tokens, err := lexer.NewLexer().Tokenize(context.Background(), text)
	if err != nil {
		return nil
	}
	for i, t := range tokens {
		if t.Type != tok.TOKEN_IDENTIFIER || !trading.Reserved(t.Literal) {
			continue
		}
		if !trading.Allowed(path) || i+1 < len(tokens) && (tokens[i+1].Type == tok.TOKEN_ASSIGN || tokens[i+1].Type == tok.TOKEN_COLON) {
			return fmt.Errorf("CONTEXT_NOT_ALLOWED: %s %s at %d", path, strings.ToUpper(t.Literal), t.Pos)
		}
	}
	return nil
}
func CheckRules(selection, ranking, buy, sell, risk, position, rebalance string, p *tradingplan.Plan) error {
	for _, entry := range [][2]string{{"selection", selection}, {"ranking", ranking}, {"buy", buy}, {"sell", sell}, {"risk", risk}, {"position", position}, {"rebalance", rebalance}} {
		if err := Check(entry[0], entry[1]); err != nil {
			return err
		}
	}
	for i, s := range p.GetBuySteps() {
		if err := Check(fmt.Sprintf("trading_plan.buy_steps[%d].expression", i), s.GetExpression()); err != nil {
			return err
		}
	}
	for i, s := range p.GetTrimSteps() {
		if err := Check(fmt.Sprintf("trading_plan.trim_steps[%d].expression", i), s.GetExpression()); err != nil {
			return err
		}
	}
	return nil
}
