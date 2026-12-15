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
