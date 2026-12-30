package dataport

import market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"

// PublishedReader permits freezing the same revisions within a repeatable-read transaction.
type PublishedReader interface {
	market.SnapshotReader
	market.ObservationReader
}

func NewPublishedReader(db PublishedReader) *RepositoryDataPort {
	return &RepositoryDataPort{replayReader: db}
}
func (p *RepositoryDataPort) publishedDB() PublishedReader {
	if p.replayReader != nil {
		return p.replayReader
	}
	if p.dailyFieldsDB == nil {
		return nil
	}
	return p.dailyFieldsDB
}
