package replaydata

// Sessions contains only restrictions relevant to the requested date range.
type Sessions struct {
	VenueVersion    int                        `json:"venue_version,omitempty"`
	HaltArchiveSHA  string                     `json:"halt_archive_sha,omitempty"`
	ListingRevision int64                      `json:"listing_revision,omitempty"`
	Retired         *Retirement                `json:"retirement,omitempty"`
	History         *History                   `json:"history,omitempty"`
	Delisting       map[string]string          `json:"delisting,omitempty"`
	Opening         *Opening                   `json:"opening,omitempty"`
	Listing         map[string]string          `json:"listing,omitempty"`
	Halts           map[string]map[string]Halt `json:"halts,omitempty"`
}
type Halt struct {
	ChainProof string  `json:"chain_proof,omitempty"`
	Archive    bool    `json:"archive,omitempty"`
	ID         int64   `json:"id"`
	Close      float64 `json:"close"`
}

func (s *Sessions) Count() int {
	n := 0
	for _, v := range s.Halts {
		n += len(v)
	}
	return n
}

type History struct {
	SHA       string `json:"sha"`
	Factors   int    `json:"factors"`
	Matched   int    `json:"matched"`
	Halts     int    `json:"halts"`
	Conflicts int    `json:"conflicts"`
}
