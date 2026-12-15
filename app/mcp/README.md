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
Gateway and OAuth resource. Route /mcp **exact match**, /oauth/ and the two
/.well-known/ metadata paths to the MCP process. The SPA owns /mcp/authorize/:id
and the Gateway owns /api/v1/mcp/. Do not log request bodies, credentials,
query strings or OAuth callbacks. Disable framing and caching on consent pages.

MCP_CONTROL_ADDR is the internal gRPC listening address for MCP, and a dial
target on Gateway. Both require MCP_CONTROL_CA, MCP_CONTROL_CERT and
MCP_CONTROL_KEY, with distinct identities quantlab-gateway.internal and
quantlab-mcp.internal. The MCP certificate also needs client authentication.
MCP_USER_ADDR must point to a trusted TLS endpoint for the User service with
SAN quantlab-user.internal. A plaintext zrpc listener is insufficient.

## Verification limits

The browser test uses fixtures. PostgreSQL tests cover actual grant state,
one-use codes, refresh reuse and authenticated HTTP discovery, with a stub
User service. Verify actual certificates, reverse proxy, account status and
client compatibility separately. No client release or public endpoint is ready.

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
Only the signed-in owner can decide at confirm_url within ten minutes.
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
