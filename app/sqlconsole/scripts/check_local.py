"""Run console checks with a fresh loopback-only PostgreSQL fixture."""

import argparse
import os
from pathlib import Path
import subprocess
import sys

sys.dont_write_bytecode = True
from pressure import ROOT, database


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--frontend", type=Path, help="built QuantLab-FE root with Playwright installed")
    args = parser.parse_args()
    env = dict(os.environ, GOWORK="off", CGO_ENABLED="1")
    # Never accept an ambient database endpoint for this convenience command.
    env.pop("QL_SQL_TEST_DSN", None)
    for key in list(env):
        if key.startswith("QL_SQL_PRESS_"):
            del env[key]
    if args.frontend:
        root = args.frontend.resolve()
        if not all((root / path).is_file() for path in ("dist/index.html", "node_modules/playwright/package.json")):
            parser.error("build the frontend and install its locked dependencies first")
        env["QL_SQL_FE_ROOT"] = str(root)

    def go(*command):
        subprocess.run(["go", *command], env=env, cwd=ROOT, check=True)

    go("mod", "verify")
    go("vet", "./...")
    go("build", "./...")
    with database("postgres:16-alpine") as (_, dsn):
        env["QL_SQL_TEST_DSN"] = dsn
        go("test", "-race", "-count=1", "./...")
        if args.frontend:
            go("test", "-tags", "browser", "-count=1", "-run", "^TestBrowserExecutorPG$", "-v", "./internal/console")


if __name__ == "__main__":
    main()
