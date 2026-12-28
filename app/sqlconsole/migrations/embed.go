// Package migrations exposes the exact same schema fingerprint SQL to the
// deployment review and to the runtime catalog check.
package migrations

import _ "embed"

//go:embed pins.sql
var Pins string
