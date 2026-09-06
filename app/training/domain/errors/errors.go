// Package errors defines domain-level errors for the K-Line Training service.
package errors

import "errors"

var (
	ErrInvalidUserID             = errors.New("invalid user id")
	ErrInvalidTrainingMode       = errors.New("invalid training mode")
	ErrInvalidBarCount           = errors.New("invalid bar count")
	ErrAccountBankrupt           = errors.New("training account is bankrupt")
	ErrOpportunityNotFound       = errors.New("training opportunity not found")
	ErrOpportunityLocked         = errors.New("training opportunity is locked")
	ErrSessionNotFound           = errors.New("training session not found")
	ErrSessionNotRunning         = errors.New("training session is not running")
	ErrOrderNotFound             = errors.New("training order not found")
	ErrOrderNotCancellable       = errors.New("training order is not cancellable")
	ErrInsufficientCash          = errors.New("insufficient cash")
	ErrInsufficientPosition      = errors.New("insufficient position")
	ErrInvalidHandCount          = errors.New("invalid hand count")
	ErrInvalidOrderSide          = errors.New("invalid order side")
	ErrInvalidPriceTick          = errors.New("invalid price tick")
	ErrOrderTypeDisabled         = errors.New("order type is disabled")
	ErrTradeSuspended            = errors.New("security is suspended")
	ErrLimitUpCannotBuy          = errors.New("limit up cannot buy")
	ErrLimitDownCannotSell       = errors.New("limit down cannot sell")
	ErrNoAvailableTrainingSample = errors.New("no available training sample")
	ErrMarketDataUnavailable     = errors.New("market data unavailable")
)
