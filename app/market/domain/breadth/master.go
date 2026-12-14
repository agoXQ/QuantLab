package breadth

import (
	"fmt"
	"sort"
	"strings"
)

// Keep conflict reports actionable even if a malformed page affects thousands of rows.
type masterIssues []string

func (issues masterIssues) err() error {
	if len(issues) == 0 {
		return nil
	}
	sort.Strings(issues)
	suffix := ""
	if len(issues) > 20 {
		suffix = fmt.Sprintf(" (+%d more)", len(issues)-20)
		issues = issues[:20]
	}
	return fmt.Errorf("%s%s: %w", strings.Join(issues, ", "), suffix, ErrEvidence)
}

// NormalizeMaster validates each status independently before combining L and D.
// This prevents a resolved D row from masking conflicting repeats of L.
func NormalizeMaster(refs []Listing) ([]Listing, error) {
	out := make([]Listing, 0, len(refs))
	index := make(map[string]int, len(refs))
	pairs := make(map[int]Listing)
	var issues masterIssues
	for _, s := range refs {
		if !EquityCode(s.Code) {
			continue
		}
		s.Name = strings.TrimSpace(s.Name)
		if !dateOK(s.From) || s.Until != "" && (!dateOK(s.Until) || s.From >= s.Until) {
			issues = append(issues, "stock_basic "+s.Code+" invalid listing interval")
			continue
		}
		if s.Status != "L" && s.Status != "P" && s.Status != "D" || s.Status == "D" && s.Until == "" {
			issues = append(issues, "stock_basic "+s.Code+" invalid status or missing delisting date")
			continue
		}
		i, ok := index[s.Code]
		if !ok {
			index[s.Code] = len(out)
			out = append(out, s)
			continue
		}
		prev := out[i]
		if prev.From != s.From || prev.ID != s.ID {
			issues = append(issues, "stock_basic "+s.Code+" conflicting listing intervals")
			continue
		}
		if prev.Status != s.Status {
			if prev.Status == "P" || s.Status == "P" {
				issues = append(issues, "stock_basic "+s.Code+" conflicting status")
				continue
			}
			other, exists := pairs[i]
			if !exists {
				pairs[i] = s
				continue
			}
			prev = other
		}
		if prev.Until != s.Until {
			issues = append(issues, "stock_basic "+s.Code+" conflicting listing intervals")
		} else if prev.Name != s.Name {
			issues = append(issues, "stock_basic "+s.Code+" conflicting names")
		}
	}
	for i, other := range pairs {
		listed, delisted := out[i], other
		if listed.Status == "D" {
			listed, delisted = delisted, listed
		}
		// A missing L end is unspecified. Only a valid D for this exact
		// listing can supply it. Never override an explicit different end.
		if listed.Until != "" && listed.Until != delisted.Until {
			issues = append(issues, "stock_basic "+listed.Code+" conflicting listing intervals")
			continue
		}
		listed.Status = "D"
		listed.Until = delisted.Until
		out[i] = listed
	}
	if e := issues.err(); e != nil {
		return nil, e
	}
	return out, nil
}

// ReconcileMaster uses later references only to establish listing boundaries.
// The name and proof of membership must come from the historical observation.
func ReconcileMaster(day string, raw, refs []Listing) ([]Listing, error) {
	return ReconcileWithIssuance(day, raw, refs, nil)
}

// ReconcileWithIssuance receives only independently verified evidence for day.
func ReconcileWithIssuance(day string, raw, refs []Listing, proof map[string]string) ([]Listing, error) {
	if !dateOK(day) {
		return nil, ErrEvidence
	}
	normalized, e := NormalizeMaster(refs)
	if e != nil {
		return nil, e
	}
	byCode := make(map[string]Listing, len(normalized))
	for _, s := range normalized {
		byCode[s.Code] = s
	}
	for code, ref := range proof {
		if !EquityCode(code) || strings.TrimSpace(ref) == "" {
			return nil, ErrEvidence
		}
		if s, ok := byCode[code]; ok && s.From <= day {
			return nil, fmt.Errorf("%s issuance contradicts listing: %w", code, ErrEvidence)
		}
	}
	excluded := map[string]bool{}
	var out []Listing
	var issues masterIssues
	for _, r := range raw {
		if !EquityCode(r.Code) {
			continue
		}
		s, ok := byCode[r.Code]
		if !ok && proof[r.Code] != "" && r.From == "" && !excluded[r.Code] {
			excluded[r.Code] = true
			continue
		}
		if !ok {
			issues = append(issues, "bak_basic "+r.Code+" unmatched or repeated")
			continue
		}
		if r.From != "" && r.From != s.From {
			issues = append(issues, "bak_basic "+r.Code+" conflicting listing date")
			delete(byCode, r.Code)
			continue
		}
		delete(byCode, r.Code)
		if proof[r.Code] != "" {
			excluded[r.Code] = true
		}
		if day < s.From || s.Until != "" && day >= s.Until {
			continue
		}
		s.ID = s.Code + "/" + s.From
		s.Name = strings.TrimSpace(r.Name)
		if s.Name == "" {
			return nil, fmt.Errorf("missing name %s: %w", r.Code, ErrEvidence)
		}
		out = append(out, s)
	}
	if len(proof) != len(excluded) {
		for c := range proof {
			if !excluded[c] {
				issues = append(issues, c+" unused issuance evidence")
			}
		}
	}
	for _, s := range byCode {
		if day >= s.From && (s.Until == "" || day < s.Until) {
			issues = append(issues, s.Code+" missing historical code")
		}
	}
	if e := issues.err(); e != nil {
		return nil, e
	}
	if len(out) == 0 {
		return nil, ErrEvidence
	}
	return out, nil
}
