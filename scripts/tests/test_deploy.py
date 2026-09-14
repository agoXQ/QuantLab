"""Exercise deploy.sh, including its remote Bash body, without a server."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


class DeployTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.repo = self.root / "repo"
        (self.repo / "scripts").mkdir(parents=True)
        source = Path(__file__).resolve().parents[1]
        shutil.copy2(source / "deploy.sh", self.repo / "scripts/deploy.sh")
        for directory in ("bin", "infrastructure", "deploy", "app/backtest/etc", "app/formula/etc"):
            (self.repo / directory).mkdir(parents=True)
        (self.repo / ".env").write_text("TEST_ONLY=1\n")
        (self.repo / "app/backtest/etc/backtest.yaml").write_text("Name: backtest.rpc\n")
        (self.repo / "bin/formula").write_text("old-formula")
        self.remote = self.root / "remote"
        (self.remote / "bin").mkdir(parents=True)
        (self.remote / "bin/formula").write_text("remote-formula")
        commands = self.root / "commands"
        commands.mkdir()
        for name in ("ssh", "scp", "go", "systemctl", "sha256sum", "install", "chown", "sleep"):
            dest = commands / name
            shutil.copy2(source / "tests/fixtures/deploy_command.py", dest)
            dest.chmod(0o755)
        self.env = dict(os.environ, DEPLOY_TEST_ROOT=str(self.root), PATH=str(commands) + os.pathsep + os.environ["PATH"])

    def deploy(self, mode):
        return subprocess.run(["bash", str(self.repo / "scripts/deploy.sh"), "backtest"], env=dict(self.env, DEPLOY_TEST_MODE=mode), text=True, capture_output=True, timeout=15)

    def test_success_updates_only_selected_service(self):
        result = self.deploy("success")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("Verified quantlab@backtest: PID=4242 SHA256=", result.stdout)
        self.assertEqual((self.remote / "bin/backtest").read_text(), "new-backtest")
        self.assertEqual((self.remote / "bin/formula").read_text(), "remote-formula")
        self.assertEqual((self.remote / "app/backtest/etc/backtest.yaml").read_text(), "Name: backtest.rpc\n")

    def test_failures_do_not_report_success(self):
        for mode in ("sudo_failure", "build_failure", "restart_failure", "inactive", "stale_process", "health_failure"):
            with self.subTest(mode=mode):
                result = self.deploy(mode)
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertNotIn("==> 部署完成", result.stdout)
                if mode in ("sudo_failure", "build_failure"):
                    self.assertFalse((self.remote / "bin/backtest").exists())


if __name__ == "__main__":
    unittest.main()
