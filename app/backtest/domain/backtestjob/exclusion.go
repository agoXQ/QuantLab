package backtestjob

import "slices"

// BacktestExclusion records manual exclusions separately from missing bars.
type BacktestExclusion struct {
	Version         int      `json:"version"`
	CandidateCount  int      `json:"candidate_count"`
	CandidateDigest string   `json:"candidate_digest"`
	Excluded        []string `json:"excluded_symbols"`
}

const ExclusionWarning = "已按人工名单全时段排除异常证券，可能产生事后选样偏差。"

func (b *BacktestExclusion) Summary() map[string]any {
	result := map[string]any{"version": b.Version, "candidate_count": b.CandidateCount, "candidate_digest": b.CandidateDigest, "excluded_count": len(b.Excluded), "excluded_symbols": b.Excluded, "checked_pool_count": b.CandidateCount - len(b.Excluded)}
	if len(b.Excluded) > 0 {
		result["warning"] = ExclusionWarning
	}
	return result
}

// Candidates validates the frozen partition without consulting live flags.
func (b *BacktestExclusion) Candidates(pool []string) ([]string, bool) {
	if b == nil {
		return pool, true
	}
	if b.Version != 1 || b.Excluded == nil || !slices.IsSorted(b.Excluded) || !slices.IsSorted(pool) || b.CandidateCount != len(pool)+len(b.Excluded) {
		return nil, false
	}
	codes := append(slices.Clone(pool), b.Excluded...)
	slices.Sort(codes)
	return codes, len(codes) > 0 && codes[0] != "" && len(slices.Compact(codes)) == b.CandidateCount && evidenceDigest(codes) == b.CandidateDigest
}

// ApplyBacktestExclusions partitions a resolved, sorted candidate pool.
func (j *BacktestJob) ApplyBacktestExclusions(flags map[string]bool) {
	b := &BacktestExclusion{Version: 1, CandidateCount: len(j.Universe), CandidateDigest: evidenceDigest(j.Universe), Excluded: make([]string, 0, len(flags))}
	pool := make([]string, 0, len(j.Universe))
	for _, code := range j.Universe {
		if flags[code] {
			b.Excluded = append(b.Excluded, code)
		} else {
			pool = append(pool, code)
		}
	}
	j.Config.BacktestExclusion = b
	j.Universe = pool
}
