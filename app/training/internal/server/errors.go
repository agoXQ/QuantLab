package server

import (
	"errors"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func translateError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domainErr.ErrInvalidUserID):
		return status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, domainErr.ErrOpportunityNotFound), errors.Is(err, domainErr.ErrSessionNotFound), errors.Is(err, domainErr.ErrOrderNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domainErr.ErrInvalidTrainingMode), errors.Is(err, domainErr.ErrInvalidBarCount), errors.Is(err, domainErr.ErrInvalidHandCount), errors.Is(err, domainErr.ErrInvalidOrderSide), errors.Is(err, domainErr.ErrInvalidPriceTick):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domainErr.ErrAccountBankrupt), errors.Is(err, domainErr.ErrOpportunityLocked), errors.Is(err, domainErr.ErrSessionNotRunning), errors.Is(err, domainErr.ErrOrderNotCancellable), errors.Is(err, domainErr.ErrOrderTypeDisabled), errors.Is(err, domainErr.ErrInsufficientCash), errors.Is(err, domainErr.ErrInsufficientPosition), errors.Is(err, domainErr.ErrTradeSuspended), errors.Is(err, domainErr.ErrLimitUpCannotBuy), errors.Is(err, domainErr.ErrLimitDownCannotSell), errors.Is(err, domainErr.ErrNoAvailableTrainingSample):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domainErr.ErrMarketDataUnavailable):
		return status.Error(codes.Unavailable, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
