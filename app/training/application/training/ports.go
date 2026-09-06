package training

import (
	"context"

	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

type OpportunityGenerator interface {
	Generate(ctx context.Context, req dom.CreateTrainingInput) (*dom.OpportunityBatch, []*dom.Opportunity, error)
}

type BarProvider interface {
	LoadReplayBars(ctx context.Context, opportunity *dom.Opportunity, adjustment string) ([]dom.Bar, error)
}

type EventPublisher interface {
	PublishSessionCompleted(ctx context.Context, result *dom.Result) error
	PublishAccountBankrupt(ctx context.Context, account *dom.Account) error
}
