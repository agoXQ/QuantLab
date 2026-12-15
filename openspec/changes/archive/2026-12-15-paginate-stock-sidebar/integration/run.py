"""Run against two clean checkouts with SIDEBAR_TEST_DSN and PLAYWRIGHT_MODULE set."""
import json, os, pathlib, subprocess, sys, tempfile, time
here = pathlib.Path(__file__).resolve().parent
backend, frontend = map(pathlib.Path, sys.argv[1:])
live = pathlib.Path(tempfile.mkdtemp(prefix="sidebar-live-"))
print(live, flush=True)
jobs = []
def start(name, package, key, **extra):
    overlay = live / (name + ".json")
    overlay.write_text(json.dumps({"Replace": {str(backend / package / "sidebar_live_test.go"): str(here / (name + ".go.txt"))}}))
    job = subprocess.Popen(["go", "test", "-count=1", "-overlay", str(overlay), "-v", "./"+package, "-run", "^TestSidebarLive$"],
        cwd=backend, env=dict(os.environ, LIVE_DIR=str(live), **extra), stdout=(live/name).open("w"), stderr=subprocess.STDOUT)
    jobs.append(job)
    for _ in range(500):
        if (live/key).exists():
            return (live/key).read_text()
        if job.poll() is not None:
            break
        time.sleep(.1)
    raise RuntimeError((live/name).read_text())
try:
    rpc = start("market","app/market/internal/server","rpc")
    url = start("gateway","app/gateway/interfaces/handler","http", LIVE_RPC=rpc)
    subprocess.run(["node","--test","--test-name-pattern=live securities","scripts/stock-sidebar.browser.mjs"],
        cwd=frontend,env=dict(os.environ, SIDEBAR_LIVE=url),check=True)
finally:
    (live/"stop").touch()
    results = [job.wait(timeout=20) for job in jobs]
    log = (live/"market").read_text()
    print(log)
assert not any(results)
deep = [line for line in log.splitlines() if "page:317 " in line]
assert len(deep)==1 and "SQL 2 " in deep[0]
