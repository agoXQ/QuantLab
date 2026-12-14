//go:build !breadthfeed

package breadth

const sourceSchema = "market_ingest"

// The pinned reference roster is never a new trading session.
const masterSchema = "market_ingest"
