package backtest

import (
	"context"
	"fmt"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	"strings"
)

type sectionScope struct {
	members    map[string]map[string]bool
	industries map[string]map[string]string
	sessions   bool
}
type sessionProvider interface {
	SectionDay(context.Context, string, string, []string) (map[string]trading.Session, error)
}

func sectionScopeFor(j *job.BacktestJob) (sectionScope, error) {
	c := &j.Config
	var s sectionScope
	if m, ok := any(c).(interface {
		CoverageMembers() (string, map[string]map[string]bool, error)
	}); ok {
		digest, days, err := m.CoverageMembers()
		if err != nil {
			return s, err
		}
		if digest != "" {
			if days == nil {
				return s, fmt.Errorf("CONTEXT_UNVERIFIED: membership")
			}
			s.members = days
		}
	}
	if m, ok := any(c).(interface {
		CoverageIndustries() map[string]map[string]string
	}); ok {
		s.industries = m.CoverageIndustries()
	}
	rules := []string{j.Formula, c.RankingRule, c.BuyRule, c.SellRule, c.RebalanceRule, c.PositionRule, c.RiskRule}
	if d := c.DecisionPolicy; d != nil {
		rules = append(rules, d.AddRule, d.TrimRule)
	}
	if t := c.TradingPlan; t != nil {
		for _, step := range t.BuySteps {
			rules = append(rules, step.GetExpression())
		}
		for _, step := range t.TrimSteps {
			rules = append(rules, step.GetExpression())
		}
	}
	for _, rule := range rules {
		u := strings.ToUpper(rule)
		if strings.Contains(u, "ADVANCE_RATIO") || strings.Contains(u, "LIMIT_UP_COUNT") {
			s.sessions = true
		}
	}
	return s, nil
}
func (s sectionScope) bind(ctx context.Context, source any, v *trading.View, j *job.BacktestJob, day string) error {
	if s.members != nil {
		v.Members = s.members[day]
		v.Industries = s.industries[day]
		if v.Members == nil {
			return fmt.Errorf("CONTEXT_UNVERIFIED: membership %s", day)
		}
	}
	if reader, ok := source.(sessionProvider); s.sessions && ok {
		rows, err := reader.SectionDay(ctx, day, j.DataVersion, j.Universe)
		if err != nil {
			return err
		}
		if rows == nil {
			return fmt.Errorf("CONTEXT_UNVERIFIED: session %s", day)
		}
		v.Sessions = rows
	}
	return nil
}
