"""Probe QuantLab via Codex app-server without running a model or a write tool."""
import argparse
import contextlib
import json
import math
import os
import re
import select
import subprocess
import sys
import threading
import time

SERVER = "quantlab-mcp"


class _Rpc:
    def __init__(self, child):
        self.child = child
        self.serial = 0
        self.buf = bytearray()
        self.events = []
        self.refresh_attempts = 0

    def count_attempts(self):
        # Only count a fixed marker from this subprocess. Never emit raw stderr.
        for line in self.child.stderr:
            if b"refresh token present, attempting refresh" in line:
                self.refresh_attempts += 1

    def send(self, obj):
        self.child.stdin.write(json.dumps(obj).encode() + b"\n")
        self.child.stdin.flush()

    def read(self, deadline):
        while b"\n" not in self.buf:
            if not select.select([self.child.stdout], [], [], max(0, deadline - time.monotonic()))[0]:
                raise RuntimeError("Codex RPC timed out")
            data = os.read(self.child.stdout.fileno(), 65536)
            if not data or len(self.buf) > 16 * 1024 * 1024:
                raise RuntimeError("Invalid Codex RPC stream")
            self.buf.extend(data)
        line, _, self.buf = self.buf.partition(b"\n")
        msg = json.loads(line)
        if "method" in msg:
            if msg.get("id") is not None:
                raise RuntimeError("Unexpected server request, refusing interaction")
            if msg["method"] == "mcpServer/oauthLogin/completed":
                self.events.append(msg)
        return msg

    def call(self, method, params):
        self.serial += 1
        self.send({"id": self.serial, "method": method, "params": params})
        deadline = time.monotonic() + 60
        while time.monotonic() < deadline:
            msg = self.read(deadline)
            if msg.get("id") == self.serial:
                if "error" in msg:
                    raise RuntimeError(f"Codex RPC failed at {method}")
                return msg["result"]
        raise RuntimeError("Codex RPC timed out")

    def wait(self, method):
        deadline = time.monotonic() + 60
        while time.monotonic() < deadline:
            for i, msg in enumerate(self.events):
                if msg["method"] == method:
                    return self.events.pop(i)["params"]
            self.read(deadline)
        raise RuntimeError("Notification timed out")


@contextlib.contextmanager
def app_server(binary, env, cwd):
    process_env = dict(os.environ if env is None else env, RUST_LOG="rmcp::transport::auth=debug")
    with subprocess.Popen([binary, "app-server"], env=process_env, cwd=cwd,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE) as child:
        rpc = _Rpc(child)
        log_reader = threading.Thread(target=rpc.count_attempts, daemon=True)
        log_reader.start()
        try:
            rpc.call("initialize", {"clientInfo": {"name": "ql_renewal", "version": "1.0"},
                                    "capabilities": {"experimentalApi": True}})
            rpc.send({"method": "initialized"})
            yield rpc
        finally:
            child.stdin.close()
            try:
                child.wait(timeout=5)
            except subprocess.TimeoutExpired:
                child.terminate()
                try:
                    child.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    child.kill()
                    child.wait()
            log_reader.join(timeout=2)


def probe(rpc):
    thread = rpc.call("thread/start", {"ephemeral": True, "sandbox": "read-only",
                                       "approvalPolicy": "never"})["thread"]["id"]
    status = rpc.call("mcpServerStatus/list", {"threadId": thread, "serverName": SERVER,
                                               "detail": "toolsAndAuthOnly"})
    if not any(s.get("name") == SERVER and "capabilities" in s.get("tools", {})
               for s in status["data"]):
        raise RuntimeError("QuantLab capabilities unavailable")
    result = rpc.call("mcpServer/tool/call", {"threadId": thread, "server": SERVER,
                                             "tool": "capabilities", "arguments": {}})
    if result.get("isError"):
        raise RuntimeError("QuantLab capabilities failed")
    caps = result.get("structuredContent")
    if not caps and result.get("content"):
        caps = json.loads(result["content"][0]["text"])
    if not isinstance(caps, dict) or "capabilities" not in caps.get("available", []):
        raise RuntimeError("Invalid capabilities response")
    return caps


def verified(samples):
    """Match three successful probes to the same grant's server-side observations."""
    if not isinstance(samples, list) or len(samples) != 3:
        return False
    before, after, reopened = samples
    try:
        if not (isinstance(before["grant"], str) and before["grant"].strip()
                and re.fullmatch(r"\*{3}[0-9]{2}", before["account_hint"])
                and isinstance(before["scopes"], list) and before["scopes"]):
            return False
        for row in samples:
            if not re.fullmatch(r"[0-9]+[.][0-9]+[.][0-9]+[.a-zA-Z0-9-]*", row["client_version"]):
                return False
            if row["ok"] is not True or row["revoked"] is not False:
                return False
            if any(type(row[k]) is not int or row[k] < minimum
                   for k, minimum in (("logins", 1), ("pid", 1), ("rotations", 0))):
                return False
            if not all(math.isfinite(row[k]) for k in ("start", "end", "expires_at", "access_until")):
                return False
            if not (0 < row["start"] <= row["end"] < row["access_until"] <= row["expires_at"]):
                return False
            if any(row[k] != before[k] for k in
                   ("grant", "logins", "expires_at", "account_hint", "scopes")):
                return False
        return (before["access_until"] < after["start"] <= after["rotated_at"] <= after["end"]
                < reopened["start"]
                and before["rotations"] + 1 == after["rotations"] == reopened["rotations"]
                and after["rotated_at"] == reopened["rotated_at"]
                and after["access_until"] == reopened["access_until"]
                and after["pid"] != reopened["pid"]
                and after["refresh_attempts"] == 1 and reopened["refresh_attempts"] == 0)
    except (TypeError, KeyError):
        return False


def measure(binary, *, env=None, cwd=None):
    # One disposable app-server per invocation. No login, logout or direct token access.
    version = subprocess.check_output([binary, "--version"], env=env, cwd=cwd,
                                      stderr=subprocess.DEVNULL, timeout=15, text=True).strip()
    if not re.fullmatch(r"codex-cli [0-9]+[.][0-9]+[.][0-9]+[.a-zA-Z0-9-]*", version):
        raise RuntimeError("Unknown Codex CLI version")
    start = time.time()
    with app_server(binary, env, cwd) as rpc:
        caps = probe(rpc)
        hint = caps["account_hint"]
        scopes = sorted(caps["scopes"])
        if not re.fullmatch(r"\*{3}[0-9]{2}", hint) or not scopes or not all(
                re.fullmatch(r"[a-z]+:[a-z]+", scope) for scope in scopes):
            raise RuntimeError("Unexpected QuantLab account or scope format")
        end = time.time()
    return {"ok": True, "start": start, "end": end, "pid": rpc.child.pid,
            "client_version": version.split()[1], "refresh_attempts": rpc.refresh_attempts,
            "account_hint": hint, "scopes": scopes}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("probe").add_argument("--codex", default="codex")
    commands.add_parser("verify", help="read a JSON array of three joined observations on stdin")
    args = parser.parse_args()
    if args.action == "probe":
        print(json.dumps(measure(args.codex)))
    elif not verified(json.load(sys.stdin)):
        raise SystemExit("Automatic renewal has not been demonstrated")
    else:
        print("Matched renewal and reconnection on the same grant")


if __name__ == "__main__":
    try:
        main()
    except (KeyError, RuntimeError, TypeError, ValueError, OSError, subprocess.SubprocessError):
        raise SystemExit("Probe failed. Check the Codex connection and evidence format.") from None
