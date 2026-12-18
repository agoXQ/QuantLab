from pathlib import Path
import unittest

base = Path(__file__).parent

def config(name):
    path = base / name
    return path.read_text() if path.exists() else ""

class IntegrationPolicy(unittest.TestCase):
    def test_proxy(self):
        site = config("grafana.conf")
        for rule in ("auth_request /_verify;", 'proxy_set_header Cookie "";',
                     'proxy_set_header Authorization "";', "frame-ancestors https://quantlab.wang",
                     "proxy_hide_header Set-Cookie;", "proxy_set_header X-WEBAUTH-USER $identity;"):
            self.assertIn(rule, site)

    def test_provision(self):
        self.assertIn("GF_AUTH_PROXY_AUTO_SIGN_UP=false", config("proxy.env"))
        self.assertIn("GF_AUTH_PROXY_WHITELIST", config("compose.yaml"))
        self.assertIn("Editor", config("provision.py"))

    def test_browser_entry(self):
        self.assertIn("location = /_ql/exchange", config("grafana.conf"))
        self.assertIn("location = /_ql/status", config("grafana.conf"))

if __name__ == "__main__":
    unittest.main()
