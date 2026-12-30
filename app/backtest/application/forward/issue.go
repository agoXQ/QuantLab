package forward

import (
	"errors"
	"github.com/agoXQ/QuantLab/pkg/forwardissue"
)

type failure struct{ *forwardissue.Problem }

func (f failure) Unwrap() error {
	switch f.HTTP {
	case 409:
		return Conflict
	case 503:
		return Unavailable
	}
	return Invalid
}
func issue(code int) error        { return failure{forwardissue.Lookup(code, "")} }
func RuleIssue(slot string) error { return failure{forwardissue.Lookup(46004, slot)} }
func ProblemFor(err error) *forwardissue.Problem {
	var f failure
	switch {
	case errors.As(err, &f):
		return f.Problem
	case errors.Is(err, Conflict):
		return forwardissue.Lookup(46005, "")
	case errors.Is(err, Unavailable):
		return forwardissue.Lookup(46009, "")
	}
	return nil
}
