package backtestjob

// SampleSelection records whole-period research exclusions. Universe on the
// job is always the executable set; reconstruct the original for verification.
type SampleSelection struct {
	Excluded        []string `json:"excluded_symbols"`
	Missing         int64    `json:"missing_security_days"`
	RequestedCount  int      `json:"requested_universe_count"`
	RequestedDigest string   `json:"requested_universe_digest"`
}
