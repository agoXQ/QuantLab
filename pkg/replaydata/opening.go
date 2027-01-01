package replaydata

// OpeningCounts describes only the retained sample. The parent Opening
// still covers the entire requested pool and binds its revisions and hits.
type OpeningCounts struct {
	Checked int `json:"verified_bars"`
	Unknown int `json:"unverified_bars"`
	Up      int `json:"limit_up_opens"`
	Down    int `json:"limit_down_opens"`
}

type Opening struct {
	Effective  *OpeningCounts            `json:"effective,omitempty"`
	HistorySHA string                    `json:"history_sha256,omitempty"`
	Revisions  map[string]int64          `json:"revisions,omitempty"`
	Hits       map[string]map[string]int `json:"hits,omitempty"`
	Checked    int                       `json:"checked"`
	Unknown    int                       `json:"unknown"`
	Up         int                       `json:"up"`
	Down       int                       `json:"down"`
}
