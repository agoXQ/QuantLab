// Package migrations shares the operator upgrade scripts with local bootstrap.
package migrations

import _ "embed"

//go:embed 0001_init.sql
var initial string

//go:embed 0002_daily_replay.sql
var replay string

//go:embed 0003_mcp.sql
var research string

func Schema() string {
	return initial + "\n" + replay + "\n" + research + "\n" + Forward + "\n" + visibility + "\n" + delivery + "\n" + cash + "\n" + reportCapacity
}

//go:embed 0005_list_visibility.sql
var visibility string

//go:embed 0004_forward.sql
var forwardBase string

//go:embed 0009_forward_tracking.sql
var tracking string

var Forward = forwardBase + "\n" + tracking

//go:embed 0006_preflight_delivery.sql
var delivery string

//go:embed 0007_cash.sql
var cash string

//go:embed 0008_report_capacity.sql
var reportCapacity string
