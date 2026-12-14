package breadth

import (
	"errors"
	"regexp"
	"sort"
	"time"
)

type Listing struct{ ID, Code, Name, From, Until, Status string }
type Change struct {
	Day, Source         string
	Add, Drop, Snapshot []string
}
type IndexHistory struct {
	Code, From, Through, Source, CoverageProof string
	Base                                       []string
	Changes                                    []Change
}

var equity = regexp.MustCompile(`^((60[0-9]{4}|68[89][0-9]{3})\.SH|(00|30)[0-9]{4}\.SZ|([48][0-9]{5}|92[0-9]{4})\.BJ)$`)

func dateOK(s string) bool { _, e := time.Parse(time.DateOnly, s); return e == nil }

var ErrEvidence = errors.New("incomplete or conflicting historical evidence")

// Stocks resolves verified half-open identity/name intervals. The upstream
// source has to prove code transitions. Similar names do not imply identity.
func Stocks(day string, rows []Listing) (map[string]Listing, error) {
	if !dateOK(day) {
		return nil, ErrEvidence
	}
	out := map[string]Listing{}
	ids := map[string]bool{}
	for _, r := range rows {
		if !equity.MatchString(r.Code) || r.ID == "" || !dateOK(r.From) || r.Until != "" && (!dateOK(r.Until) || r.From >= r.Until) || r.Status != "P" && r.Status != "L" && r.Status != "D" || r.Status == "D" && r.Until == "" {
			return nil, ErrEvidence
		}
		if day < r.From || r.Until != "" && day >= r.Until {
			continue
		}
		if ids[r.ID] || out[r.Code].ID != "" {
			return nil, ErrEvidence
		}
		if r.Name == "" {
			r.Name = r.Code
		}
		ids[r.ID] = true
		out[r.Code] = r
	}
	if len(out) == 0 {
		return nil, ErrEvidence
	}
	return out, nil
}
func set(codes []string) (map[string]bool, error) {
	m := map[string]bool{}
	for _, s := range codes {
		if !equity.MatchString(s) || m[s] {
			return nil, ErrEvidence
		}
		m[s] = true
	}
	return m, nil
}

// Through is the last day covered by an independently verified event
// feed. Without that attestation a snapshot is valid on From alone.
func Members(day string, h IndexHistory) ([]string, error) {
	n := map[string]int{"000300.SH": 300, "000905.SH": 500, "000852.SH": 1000}[h.Code]
	if h.Through == "" {
		h.Through = h.From
	}
	if !dateOK(day) || !dateOK(h.From) || !dateOK(h.Through) || h.Source == "" || h.Through != h.From && h.CoverageProof == "" || day < h.From || day > h.Through || n == 0 || len(h.Base) != n {
		return nil, ErrEvidence
	}
	m, e := set(h.Base)
	if e != nil {
		return nil, e
	}
	prev := h.From
	for _, c := range h.Changes {
		if !dateOK(c.Day) || c.Day <= prev || c.Day > h.Through || c.Source == "" || len(c.Add) == 0 || len(c.Add) != len(c.Drop) || len(c.Snapshot) != n {
			return nil, ErrEvidence
		}
		prev = c.Day
		if c.Day > day {
			continue
		}
		add, e := set(c.Add)
		if e != nil {
			return nil, e
		}
		for _, s := range c.Drop {
			if !m[s] || add[s] {
				return nil, ErrEvidence
			}
			delete(m, s)
		}
		for s := range add {
			if m[s] {
				return nil, ErrEvidence
			}
			m[s] = true
		}
		if c.Snapshot != nil {
			snap, e := set(c.Snapshot)
			if e != nil || len(snap) != n {
				return nil, ErrEvidence
			}
			for s := range snap {
				if !m[s] {
					return nil, ErrEvidence
				}
			}
		}
	}
	out := make([]string, 0, n)
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// EquityCode reports whether the full market code belongs to the A-share universe.
func EquityCode(code string) bool { return equity.MatchString(code) }
