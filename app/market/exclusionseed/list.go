// Package exclusionseed provides the immutable initial list for import and dry runs.
package exclusionseed

import _ "embed"

//go:embed candidates.tsv
var data string

const Digest = "8e6b1bed59fdd068f6fb3f728c584d1b63a61f8dccd2ff28eb50519064a5b35f"

func TSV() string { return data }
