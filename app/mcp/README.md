# QuantLab MCP — development slice

Disabled by default. Tool availability depends on configuration. An available contract in
contracts/catalog.json is not an operational tool. Do not enable on a public host.

## Local checks

- go test ./app/mcp/... ./app/gateway/interfaces/handler
- sh app/mcp/test-postgres.sh uses Docker postgres:16-alpine on a random local
  port and a fresh database. No platform database is attached. Run integration
  tests only against disposable databases. They create fixed users and clients.
- go vet -tags integration ./app/mcp/...
- node --test distribution/skills/evaluation.test.mjs

## Integration configuration

Provision a dedicated database using infrastructure/oauth/schema.sql as a
migration. Do not run migrations from the HTTP process. Configure MCP_DB_DSN
with restricted database rights and supply MCP_TOKEN_SECRET from a secret
store (at least 32 random bytes). Set MCP_ENABLED=true only in isolation.
MCP_LISTEN defaults to 127.0.0.1:8190.

Use a common HTTPS MCP_PUBLIC_ORIGIN without a trailing slash for the browser,
Gateway and OAuth resource. For exact /mcp route browser GET requests accepting text/html to the SPA, and all other requests (including event streams and POST) to MCP. Vary on Accept and bypass shared caching for MCP. Route /oauth/ and the two
/.well-known/ metadata paths to the MCP process. The SPA owns /mcp/authorize/:id
and the Gateway owns /api/v1/mcp/. Do not log request bodies, credentials,
query strings or OAuth callbacks. Disable framing and caching on consent pages.

MCP_CONTROL_ADDR is the internal gRPC listening address for MCP, and a dial
target on Gateway. Both require MCP_CONTROL_CA, MCP_CONTROL_CERT and
MCP_CONTROL_KEY, with distinct identities quantlab-gateway.internal and
quantlab-mcp.internal. The MCP certificate also needs client authentication.
MCP_USER_ADDR must point to a trusted TLS endpoint for the User service with
SAN quantlab-user.internal. A plaintext zrpc listener is insufficient.

## Rollback switches

Restart all MCP replicas after changing these settings. Keep the database,
secrets, internal control listener and downstream connections available.

- Set MCP_COMPARE_ENABLED=true to expose comparison to eligible readers.
  It defaults to off. Disabling comparison leaves runs and reports available.
- MCP_RUN_ENABLED=false stops new previews and runs. Keep Backtest connected
  for status, cancellation and reconciliation.
- MCP_SAVE_ENABLED=false also blocks approvals from already opened pages.
  Keep MCP_SAVE_SECRET and the Strategy connection for accepted commands.
  Pending requests can still be read or declined.
- With MCP_ENABLED=true, MCP_RECOVERY_ONLY=true restricts public HTTP to
  POST /oauth/revoke. Internal control still allows rejection and revocation.
  Workers continue processing accepted operations with their dependencies.
  This does not revoke grants automatically. Revoke affected grants before
  restoring normal access. MCP_ENABLED=false shuts down these paths too.

## Verification limits

Standalone browser tests use fixtures. PostgreSQL tests cover actual grant state,
one-use codes, refresh reuse and authenticated HTTP discovery, with a stub
User service. Verify actual certificates, reverse proxy, account status and
client compatibility separately. No client release or public endpoint is ready.

## Audit lookup by operation

Apply infrastructure/oauth/schema.sql before updating the server. The script
adds a nullable operation_id to audit_events and links new lifecycle and charge
events in the operation transaction. It can recover only the initial event of
an older operation using its command ID. Older transitions and charges remain
in the account history without an operation link.

In /settings/mcp, enter an exact operation UUID, request UUID or tool name.
Check the client on each row if multiple clients used the same operation ID.
A successful run receipt means that a job was created. Check backtest_status
for completion. The separate charged row records the quota consumed.

## Formula and audit update

Reapply the idempotent OAuth schema before starting this version. Grant changes
and their receipts commit together. Protect the audit schema from public access.
Set MCP_FORMULA_ADDR to a trusted gRPC TLS endpoint for quantlab-formula.internal
with the same CA and client identity as the User RPC. Without it only the guide
and discovery are exposed. The guide supports seven topics via research_guide
and resources/read. Use formula_functions and formula_check with research:guide.
Inspect records through /settings/mcp. The current per-account read limit is
120 tracked calls per rolling minute. Audit records omit arguments and outputs.

Run go test ./app/formula/tests -run TestMCPFormula for the real compiler over
in-memory gRPC. It needs no user credentials or market data.

Set MCP_STRATEGY_ADDR to the trusted TLS endpoint with SAN
quantlab-strategy.internal for owner-only strategy_list and strategy_get.
Update Strategy first. The owner-view metadata enforces ID keyset pagination
and restricts reads, and the MCP boundary independently rechecks ownership.
strategy_preview accepts draft and target; use mode=new or pass source_strategy_id,
source_version_id and expected_current_id as strings with mode=copy or append.
Preview checks the V2 plan without saving or changing the active version.

## Private strategy saves

Apply the PostgreSQL schema in Strategy's postgres/migrations.go and the MCP
schema before enabling writes. Strategy and MCP need the same dedicated
MCP_SAVE_SECRET (at least 32 random bytes). Keep it separate from MCP_TOKEN_SECRET.
The service signature binds the subject, RPC type and immutable command over
the trusted TLS connection. No save secret belongs in Gateway, a Host or a Skill.
Set MCP_SAVE_ENABLED=true on MCP only after configuring the website and Strategy.
The worker can drain accepted commands with the flag off. Keep the token secret
available until all encrypted operations have terminated.

Submit the exact preview inputs, digest and a fresh UUID to strategy_save.
Enable MCP_DIALOG_ENABLED=true alongside MCP_SAVE_ENABLED after applying the
additive schema, updating Gateway, MCP and the consent page, and verifying
POST SSE forwarding without buffering. Allow 150 seconds for the save request
and forward authenticated POST replies and DELETE with Mcp-Session-Id to
the same MCP process. Never log session IDs or form contents. The SDK closes
idle sessions after five minutes. Limits are 16 per account, 1024 per process.

The owner grants write permission on the updated website. A Host with form
elicitation may then relay decisions. Trust only clients that actually ask the
user. Old grants (including refreshed tokens) need a new authorization to use
dialogs. A form has two minutes to receive accept with approve=true. Decline,
cancel, malformed responses and timeout cannot authorize a write. Only an
unsupported client can switch a pending form to web confirmation, without
extending the deadline. Use the returned expires_at. Web-only intents last
ten minutes. Only the owner may decide at confirm_url.

To disable dialogs, turn MCP_DIALOG_ENABLED off and restart. New saves use
web confirmation. Prior form intents cannot be approved on the website.
Wait for pending forms to expire before rolling back the server binary.
Keep the dispatcher and secrets available for previously accepted saves.
Poll operation_get with the original UUID. After an ambiguous reply, keep that
UUID. The worker checks Strategy receipts before redelivery. MANUAL_REVIEW
requires operator reconciliation against the command receipt before resuming.
The transaction queues a unique version event in strategy_event_outbox.
External event delivery and production alerting are outside this local test.

For a browser-backed integration test set MCP_BROWSER_ROOT to the absolute
QuantLab-FE checkout with npm dependencies installed and PLAYWRIGHT_MODULE to
a local Playwright index.mjs with Chromium installed. Run sh app/mcp/test-postgres.sh.
The test uses local gRPC transports and a fixture login. It runs Chromium
through the Gateway for the decision and immutable version lookup. Without
MCP_BROWSER_ROOT it exercises the same routes directly in Go.

## Backtest pilot

Keep execution disabled outside an isolated pilot. Apply the additive MCP and
Backtest PostgreSQL schemas before deploying the updated services. Configure
MCP_BACKTEST_ADDR with a trusted TLS endpoint for quantlab-backtest.internal.
Supply a separate MCP_BACKTEST_SECRET of at least 32 random bytes to MCP and
Backtest. The key signs service calls and protects preview payloads. Retain it
until outstanding commands and their previews have been reconciled.

Backtest requires its durable job database, queue workers, the Strategy resolver
and the Market database. Allow enough connections for each worker's output
transaction plus independent renewal, dispatch and control queries. The worker
renews every 15 seconds with a 60 second lease. Lost wakeups are retried after
15 seconds. A lost execution lease fails that job without starting another.
Queued jobs must be drained before disabling workers.

MCP_RUN_ENABLED=true allows active registered accounts with a valid grant
to use up to 20 MCP backtests per Asia/Shanghai calendar day by default.
All clients share the account limit. The website is counted separately.
The grant task budget still applies across days. An explicit mcp.compute_limits
row replaces the daily default. Zero or expired rows block new runs. Removing
the override restores the default without clearing usage. Coordinate changes
with the account transaction lock pg_advisory_xact_lock(1296257056, hashint8(owner_id)).
Turning the flag off retains recovery, status and cancellation. Investigate
held reservations older than five minutes and MANUAL_REVIEW by the original
command receipt. A timeout alone does not release a reservation.

Use backtest_preview with strategy_id and version_id as decimal strings and
start and end as ISO dates. Optional execution_mode and rebalance_period
apply only without a V2 plan. Verify valid, can_submit, coverage and remaining.
The listed-stock universe is a current sample. The pilot admits a conservative
subset of daily price and volume expressions with bounded history. The same
Market implementation serves the coverage RPC and the colocated Backtest
adapter. An explicit valid zero-volume bar counts as a halt proxy. An absent
bar for a listed security blocks the preview. Complete calendar rows are
required, including closed dates. Results are checked against the pinned
coverage fingerprint before and after execution.

Use backtest_run once with preview_id, digest and a UUID operation_id.
Poll operation_get with that UUID. A succeeded operation means a job exists.
Read backtest_status by job_id, or use backtest_list with operation_id to
recover after reconnecting. Use backtest_cancel with a separate operation_id
and the original job_id. A completed or failed job keeps its actual status.
A rejected creation releases the hold. Failure or cancellation after creation
retains the single charge. The website link is independent of the client grant.

The disposable database script also runs the Backtest PostgreSQL regression
and TestResearch cases. With MCP_BROWSER_ROOT and PLAYWRIGHT_MODULE set, it
opens the cancelled task in Chromium after the fixture grant is revoked.
TestResearchRun also registers a client, denies and then approves consent,
checks state at a loopback callback, exchanges the PKCE code and revokes
access from settings. Chromium uses a synthetic login through a test proxy.
Without browser configuration Go drives the Gateway routes directly.
These tests use a fixture resolver and synthetic prices.

### 回测取证与比较

使用本人 job_id 字符串，先查 backtest_status。backtest_report 默认给出全程指标，显式 range 只计算该范围内最大回撤，格式为 {"start":"2024-01-01","end":"2024-12-31"}。缺失净值或交易日历时区间值为空。

Backtest 迁移新增 backtest_dispatch.engine_version 和 backtest_evidence_access。明细需同时具备读取权限和有效数据许可，默认拒绝。授权数据由平台侧维护，owner_id 对应账号，kinds 为获准的类别数组，expires_at 为截止时间。用 backtest_details 指定 orders、trades、positions 或 explanations，支持 range、symbol 和 page.limit（1 至 100），将 next_cursor 放回相同筛选的 page.cursor。引用 source.row 时同时保留 job_id。

backtest_compare 传 baseline_job_id、candidate_job_id、expected_changes（如 ["formula_text"]）及 objective。示例 {"metric":"max_drawdown","direction":"lower","constraints":[{"metric":"annual_return","direction":"higher","min_delta":"-2"}]} 要求回撤严格下降且年化下降不超过两个百分点。差值为候选减基准，夏普比率直接相减。higher 配 min_delta，lower 配 max_delta，含边界。先读 comparability 和 reasons，历史引擎未知或缺少必要快照时不判定达标。

## Isolated transport and migration checks

Run `MCP_LOCAL_SCALE=1 sh app/mcp/test-postgres.sh` for the optional order-page
burst. The script creates a disposable PostgreSQL instance. Never point the
integration tests at persistent application databases. The burst inserts
100,000 synthetic orders on a completed job and issues 20 concurrent first-page
requests from one test account. Percentiles cover SDK calls including local TLS,
authentication and audit. The reported size is the encoded CallToolResult.
This short probe does not establish sustained capacity or a website baseline.

TestResearchRun uses a local TLS server and the Go MCP SDK. Registration,
account lookup and consent use fixtures. Code exchange, HTTP tool calls,
drain-only operation recovery and revocation exercise the service code.
TestResearchUpgrade applies the operator scripts in a transaction-scoped
schema, repeats 0003_mcp.sql and checks that old jobs stay unscheduled.
Bootstrap embeds the same three scripts. The new trading-day indexes use
ordinary CREATE INDEX. Review build time and write locking on large order
and trade tables before any non-test rollout.

### Evidence SQL comparison

Run `MCP_PLAN_PROBE=1 sh app/mcp/test-postgres.sh` separately. This mode runs
only the PostgreSQL 16 plan probe in a disposable container. Each trial uses a
new schema in a rolled-back transaction. The probe inserts 100,000 synthetic
orders and 100,000 matching trades into a single job on one day. It compares
the window query from 4ed9c11 with the current page query, with and without
the two evidence indexes. It checks the first and final pages including the
cursor watermark, and asserts bounded forward and backward scans for this
specific fixture. Different symbol filters and day distributions can yield
different plans.

The read median uses five alternating EXPLAIN ANALYZE samples after one
warm-up per variant. The write median uses six fresh bulk inserts per arm
with alternating order. Times are PostgreSQL execution times excluding
commit, RPC, application work and transport. WAL bytes refer to log generation,
not retained storage. Use the separate MCP_LOCAL_SCALE run for HTTPS latency.
