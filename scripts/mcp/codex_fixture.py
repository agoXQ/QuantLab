"""Disposable OAuth/MCP service for the Codex renewal integration tests.

Use only the temporary home created by isolated_client(). No credentials, URLs
with callback parameters, or HTTP request bodies are written to test output.
"""

import base64
import hashlib
import json
import os
import secrets
import tempfile
import threading
import time
from contextlib import contextmanager
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlsplit

from renewal_check import app_server, probe


SERVER = "quantlab-mcp"
SCOPE = "research:guide"
CAPABILITIES = {
    "account_hint": "***22",
    "available": ["capabilities"],
    "scopes": [SCOPE],
    "schema_version": "1.0",
    "protocol": "2025-06-18",
}


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, status, value=None, **headers):
        body = b"" if value is None else json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        for key, val in headers.items():
            self.send_header(key, val)
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        origin = self.server.origin
        path = urlsplit(self.path).path
        if path == "/mcp":
            return self.send(405)
        if path == "/.well-known/oauth-protected-resource/mcp":
            return self.send(200, {
                "resource": origin + "/mcp",
                "authorization_servers": [origin],
                "scopes_supported": [SCOPE],
            })
        if path == "/.well-known/oauth-authorization-server":
            return self.send(200, {
                "issuer": origin + ("/changed" if self.server.changed_issuer else ""),
                "registration_endpoint": origin + "/oauth/register",
                "authorization_endpoint": origin + "/oauth/authorize",
                "token_endpoint": origin + "/oauth/token",
                "code_challenge_methods_supported": ["S256"],
                "response_types_supported": ["code"],
                "grant_types_supported": ["authorization_code", "refresh_token"],
                "token_endpoint_auth_methods_supported": ["none"],
                "scopes_supported": [SCOPE],
            })
        self.send(404)

    def do_POST(self):
        site = self.server
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if self.path == "/oauth/register":
            redirects = json.loads(body)["redirect_uris"]
            return self.send(201, {
                "client_id": "fixture",
                "redirect_uris": redirects,
                "token_endpoint_auth_method": "none",
                "response_types": ["code"],
                "grant_types": ["authorization_code", "refresh_token"],
            })
        if self.path == "/oauth/token":
            with site.lock:
                return self.exchange({k: v[0] for k, v in parse_qs(body.decode()).items()})
        if self.path != "/mcp":
            return self.send(404)
        if (time.monotonic() >= site.expires or
                self.headers.get("Authorization") != "Bearer " + site.access):
            metadata = site.origin + "/.well-known/oauth-protected-resource/mcp"
            return self.send(401, **{"WWW-Authenticate": f'Bearer resource_metadata="{metadata}"'})
        request = json.loads(body)
        method = request["method"]
        if "id" not in request:
            return self.send(202)
        if method == "initialize":
            result = {
                "protocolVersion": request["params"]["protocolVersion"],
                "serverInfo": {"name": "fixture", "version": "1"},
                "capabilities": {"tools": {}},
            }
        elif method == "tools/list":
            result = {"tools": [{"name": "capabilities", "inputSchema": {"type": "object"}}]}
        elif method == "tools/call" and request["params"]["name"] == "capabilities":
            result = {
                "content": [{"type": "text", "text": json.dumps(CAPABILITIES)}],
                "structuredContent": CAPABILITIES,
                "isError": False,
            }
        else:
            return self.send(400)
        self.send(200, {"jsonrpc": "2.0", "id": request["id"], "result": result})

    def exchange(self, form):
        site = self.server
        invalid = {"error": "invalid_grant"}
        if form.get("grant_type") == "refresh_token":
            site.refresh_attempts += 1
        if (form.get("client_id") != "fixture" or
                form.get("resource", site.origin + "/mcp") != site.origin + "/mcp"):
            return self.send(400, invalid)
        if form["grant_type"] == "authorization_code":
            digest = hashlib.sha256(form["code_verifier"].encode()).digest()
            if (site.grants or form.get("code") != site.code or
                    base64.urlsafe_b64encode(digest).rstrip(b"=").decode() != site.challenge):
                return self.send(400, invalid)
            site.grants += 1
            ttl = site.login_ttl
        elif form["grant_type"] == "refresh_token":
            if not site.grants or site.replays:
                return self.send(400, invalid)
            if form.get("refresh_token") != site.refresh:
                if (form.get("refresh_token") == site.previous and
                        time.monotonic() - site.rotated < 0.25):
                    return self.send(503, {"error": "temporarily_unavailable"}, **{"Retry-After": "1"})
                site.replays += 1
                site.expires = 0
                return self.send(400, invalid)
            site.rotated = time.monotonic()
            site.rotations += 1
            ttl = site.first_refresh_ttl if site.rotations == 1 else 900
        else:
            return self.send(400, invalid)
        site.previous, site.refresh = site.refresh, secrets.token_urlsafe()
        site.access = secrets.token_urlsafe()
        site.expires = time.monotonic() + ttl
        self.send(200, {"access_token": site.access, "refresh_token": site.refresh,
                        "expires_in": ttl, "token_type": "Bearer", "scope": SCOPE})


class Fixture(ThreadingHTTPServer):
    changed_issuer = False
    expires = grants = refresh_attempts = rotations = replays = 0
    access = refresh = previous = ""
    login_ttl = 1
    first_refresh_ttl = 900

    def __init__(self, home):
        super().__init__(("127.0.0.1", 0), Handler)
        self.lock = threading.Lock()
        self.origin = f"http://127.0.0.1:{self.server_port}"
        self.home = home
        self.env = {
            "HOME": str(home), "CODEX_HOME": str(home), "PATH": os.environ["PATH"],
            "TMPDIR": str(home), "NO_PROXY": "127.0.0.1,localhost",
            "HTTPS_PROXY": "http://127.0.0.1:1", "HTTP_PROXY": "http://127.0.0.1:1",
        }
        with (home / "config.toml").open("x") as config:
            config.write(
                'cli_auth_credentials_store = "file"\nmcp_oauth_credentials_store = "file"\n'
                'check_for_update_on_startup = false\n'
                f'\n[mcp_servers.{SERVER}]\nurl = "{self.origin}/mcp"\n'
            )
        self.synthetic_credentials = home / ".credentials.json"

    def login(self, binary):
        with app_server(binary, self.env, self.home) as rpc:
            auth = rpc.call("mcpServer/oauth/login", {"name": SERVER})
            url = urlsplit(auth["authorizationUrl"])
            if url.geturl().split("?")[0] != self.origin + "/oauth/authorize":
                raise RuntimeError("expected local authorization")
            args = parse_qs(url.query)
            callback = urlsplit(args["redirect_uri"][0])
            if callback.scheme != "http" or callback.hostname != "127.0.0.1" or not callback.port:
                raise RuntimeError("expected loopback callback")
            self.code = secrets.token_urlsafe()
            self.challenge = args["code_challenge"][0]
            query = urlencode({"code": self.code, "state": args["state"][0]})
            conn = HTTPConnection("127.0.0.1", callback.port, timeout=10)
            try:
                conn.request("GET", callback.path + "?" + query)
                conn.getresponse().read()
            finally:
                conn.close()
            done = rpc.wait("mcpServer/oauthLogin/completed")
            if not done["success"] or done["name"] != SERVER or self.grants != 1:
                raise RuntimeError("fixture login failed")

    def wait_for_expiry(self):
        time.sleep(max(0, self.expires - time.monotonic()) + 0.1)

    def discover(self, binary):
        with app_server(binary, self.env, self.home) as rpc:
            result = rpc.call("mcpServerStatus/list", {"serverName": SERVER})
            return any(s["name"] == SERVER and "capabilities" in s["tools"] for s in result["data"])

    def call(self, binary):
        with app_server(binary, self.env, self.home) as rpc:
            try:
                return probe(rpc) == CAPABILITIES
            except RuntimeError:
                return False

    def has_binding(self):
        data = json.loads(self.synthetic_credentials.read_text())
        return any(item.get("issuer") == self.origin and
                   item.get("refresh_token") == self.refresh for item in data.values())

    def remove_fixture_issuer(self):
        data = json.loads(self.synthetic_credentials.read_text())
        for item in data.values():
            del item["issuer"]
        self.synthetic_credentials.write_text(json.dumps(data))


@contextmanager
def isolated_client():
    with tempfile.TemporaryDirectory() as temp:
        with Fixture(Path(temp)) as site:
            server = threading.Thread(target=site.serve_forever, daemon=True)
            server.start()
            try:
                yield site
            finally:
                site.shutdown()
                server.join()
