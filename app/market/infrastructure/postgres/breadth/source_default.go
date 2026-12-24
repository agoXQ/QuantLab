//go:build !breadthfeed

package breadth

const sourceSchema = "market_ingest"

// The pinned reference roster is never a new trading session.
const masterSchema = "market_ingest"

const revisionRows = "market_ingest.daily_revision_row"

const latestRows = "market_ingest.daily_revision_row"

const readerPrefix = ""
