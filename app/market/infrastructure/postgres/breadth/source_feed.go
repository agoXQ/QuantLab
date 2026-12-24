//go:build breadthfeed

package breadth

// Only the dedicated task reads the reviewed window and live tail.
const sourceSchema = "breadth_feed"

// The pinned reference roster is never a new trading session.
const masterSchema = "breadth_input"

const revisionRows = "breadth_feed.revision_rows(id)"

const latestRows = "breadth_feed.revision_rows(l.id)"

const readerPrefix = "breadth_feed.reader_frontier($1::date) || '-feed-' || "
