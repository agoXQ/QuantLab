package replaydata

type Opening struct {
	HistorySHA string                    `json:"history_sha256,omitempty"`
	Revisions  map[string]int64          `json:"revisions,omitempty"`
	Hits       map[string]map[string]int `json:"hits,omitempty"`
	Checked    int                       `json:"checked"`
	Unknown    int                       `json:"unknown"`
	Up         int                       `json:"up"`
	Down       int                       `json:"down"`
}
