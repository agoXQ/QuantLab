// Package formulaprofile defines the shared daily execution contract.
package formulaprofile

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Profile string

const (
	QuantLabV1 Profile = "quantlab_v1"
	TDXDailyV1 Profile = "tdx_daily_v1"

	RetiredReason = "FORMULA_PROFILE_RETIRED"
	InvalidReason = "FORMULA_PROFILE_INVALID"
)

type requestError struct {
	reason string
	raw    string
}

func (e *requestError) Error() string {
	return fmt.Sprintf("%s: formula_profile %q", e.reason, e.raw)
}

func Parse(raw string) (Profile, error) {
	switch Profile(raw) {
	case "", TDXDailyV1:
		return TDXDailyV1, nil
	case QuantLabV1:
		return "", &requestError{reason: RetiredReason, raw: raw}
	default:
		return "", &requestError{reason: InvalidReason, raw: raw}
	}
}

// StoredSource reads a persisted provenance value. Old rows predate the field.
func StoredSource(raw string) Profile {
	if raw == "" {
		return QuantLabV1
	}
	return Profile(raw)
}

func Reason(err error) string {
	var local *requestError
	if errors.As(err, &local) {
		return local.reason
	}
	if st, ok := status.FromError(err); ok && st.Code() == codes.InvalidArgument {
		for _, detail := range st.Details() {
			if info, ok := detail.(*errdetails.ErrorInfo); ok && info.Domain == "formula.quantlab" {
				return info.Reason
			}
		}
	}
	return ""
}

// RPCError translates profile failures and preserves other application errors.
func RPCError(err error) error {
	reason := Reason(err)
	if reason == "" {
		return err
	}
	st := status.New(codes.InvalidArgument, err.Error())
	withInfo, detailErr := st.WithDetails(&errdetails.ErrorInfo{Reason: reason, Domain: "formula.quantlab"})
	if detailErr != nil {
		return st.Err()
	}
	return withInfo.Err()
}

func With(ctx context.Context, raw string) (context.Context, error) {
	_, err := Parse(raw)
	return ctx, err
}

func FromContext(context.Context) Profile {
	return TDXDailyV1
}

func HashInput(_ context.Context, expression string) string {
	return string(TDXDailyV1) + "\x00" + expression
}
