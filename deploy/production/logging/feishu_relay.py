"""Use Grafana Alertmanager webhooks to notify the configured Feishu group."""

import argparse
import base64
import hashlib
import hmac
import json
import re
import sys
import time
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import HTTPRedirectHandler, Request, build_opener


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


OPENER = build_opener(NoRedirect())
CONFIG = Path("/run/secrets/feishu")
URL = re.compile(r"https://open\.feishu\.cn/open-apis/bot/v2/hook/[a-zA-Z0-9-]+")


def send(text):
    try:
        lines = CONFIG.read_text(encoding="utf-8").splitlines()
    except FileNotFoundError:
        lines = []
    if not lines or not lines[0].strip():
        raise ValueError("Feishu webhook is not configured")
    url = lines[0].strip()
    if not URL.fullmatch(url):
        raise ValueError("invalid Feishu webhook URL")
    payload = {"msg_type": "text", "content": {"text": text}}
    if len(lines) > 1 and lines[1].strip():
        timestamp = str(int(time.time()))
        key = f"{timestamp}\n{lines[1].strip()}".encode()
        payload["timestamp"] = timestamp
        payload["sign"] = base64.b64encode(hmac.digest(key, b"", hashlib.sha256)).decode()
    request = Request(
        url, data=json.dumps(payload, ensure_ascii=False).encode(),
        headers={"Content-Type": "application/json; charset=utf-8"}, method="POST",
    )
    try:
        with OPENER.open(request, timeout=8) as response:
            reply = json.loads(response.read(65536))
    except HTTPError as error:
        raise RuntimeError(f"Feishu HTTP status {error.code}") from None
    except (OSError, ValueError):
        raise RuntimeError("Feishu request or response failed") from None
    code = reply.get("code", reply.get("StatusCode"))
    if code != 0:
        raise RuntimeError(f"Feishu rejected request (code {code if isinstance(code, int) else 'unknown'})")


def render(payload):
    alerts = payload.get("alerts")
    if not isinstance(alerts, list) or not alerts:
        raise ValueError("Grafana payload contains no alerts")
    lines = ["QuantLab 生产告警"]
    for alert in alerts[:12]:
        labels, notes = alert.get("labels", {}), alert.get("annotations", {})
        status = "已恢复" if alert.get("status") == "resolved" else "触发"
        title = labels.get("alertname", "运行异常")
        summary = notes.get("summary", "")
        unit = labels.get("unit", "")
        lines.append(f"[{status}] {title}" + (f" · {unit}" if unit else ""))
        if summary:
            lines.append(summary)
    lines.append("Grafana → Alerting → Alert rules")
    return "\n".join(lines)[:4000]


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def do_POST(self):
        if self.path != "/grafana":
            self.send_error(404)
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
            if not 0 < length <= 262144:
                raise ValueError("invalid content length")
            message = render(json.loads(self.rfile.read(length)))
        except (AttributeError, TypeError, ValueError):
            self.send_error(400, "Invalid Grafana alert payload")
            return
        try:
            send(message)
        except (RuntimeError, ValueError) as error:
            print(str(error), file=sys.stderr, flush=True)
            self.send_error(503, "Feishu delivery unavailable")
            return
        print("Feishu delivery accepted", flush=True)
        self.send_response(204)
        self.end_headers()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--test", action="store_true")
    if parser.parse_args().test:
        try:
            send("QuantLab 生产告警 · 飞书机器人验收消息")
        except (RuntimeError, ValueError) as error:
            raise SystemExit(str(error)) from None
        print("Feishu test message accepted")
    else:
        HTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
