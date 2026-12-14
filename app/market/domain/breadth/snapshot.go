package breadth

import (
	"slices"
	"sort"
)

type Snapshot struct {
	Pool, Day string
	Revision  int64
	Withdrawn bool
	Codes     []string
}
type Timeline map[string][]Snapshot

// Resolve applies revisions before validation so that invalid replacements
// cannot resurrect a superseded roster for the same date.
func Resolve(input []Snapshot) (Timeline, error) {
	latest := map[[2]string]Snapshot{}
	sizes := map[string]int{"000300.SH": 300, "000905.SH": 500, "000852.SH": 1000}
	for _, s := range input {
		if sizes[s.Pool] == 0 || !dateOK(s.Day) || s.Revision < 1 {
			return nil, ErrEvidence
		}
		key := [2]string{s.Pool, s.Day}
		prev := latest[key]
		if s.Revision == prev.Revision && (s.Withdrawn != prev.Withdrawn || !slices.Equal(s.Codes, prev.Codes)) {
			return nil, ErrEvidence
		}
		if s.Revision > prev.Revision {
			latest[key] = s
		}
	}
	t := Timeline{}
	for _, s := range latest {
		if s.Withdrawn || len(s.Codes) != sizes[s.Pool] {
			continue
		}
		if _, e := set(s.Codes); e != nil {
			continue
		}
		t[s.Pool] = append(t[s.Pool], s)
	}
	for _, v := range t {
		sort.Slice(v, func(i, j int) bool { return v[i].Day < v[j].Day })
	}
	return t, nil
}
func (t Timeline) At(pool, day string) Snapshot {
	v := t[pool]
	i := sort.Search(len(v), func(i int) bool { return v[i].Day > day })
	if i == 0 {
		return Snapshot{}
	}
	return v[i-1]
}
