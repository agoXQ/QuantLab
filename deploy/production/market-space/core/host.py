"""Production probes. No automatic retries, terminations or service changes."""
from contextlib import contextmanager
import select
import hashlib
import json
import os
from pathlib import Path
import re
import socket
import subprocess as sp
import time
import uuid

import safety as s
from safety import require

DB = 'quantlab_market_data'
PG = 'quantlab-production-postgresql-1'
DATA = Path('/srv/quantlab-data')
ROOT = Path('/opt/quantlab/backups')
LOCKS = [Path(p) for p in ('/run/quantlab-install.lock', '/run/quantlab-release.lock',
                           '/opt/quantlab/.ingest-queue')]
JOBS = ('quantlab-market-*', 'quantlab-chart-*', 'quantlab-external*',
        'quantlab-verified*', 'quantlab-maintain*')
PSQL = ['psql', '-XqAt', '-v', 'ON_ERROR_STOP=1', '-U', 'quantlab', '-d', DB]


def run(*cmd, timeout=8):
    return sp.check_output(cmd, text=True, timeout=timeout, stderr=sp.PIPE).strip()


def query(sql):
    return run('docker', 'exec', PG, *PSQL, '-c',
               "BEGIN READ ONLY; SET LOCAL statement_timeout='4s'; "
               "SET LOCAL lock_timeout='300ms'; " + sql + "; COMMIT")


def cancel(name):
    require(re.fullmatch("qlcore_[a-f0-9]{32}", name), "invalid execution identity")
    query(f"""SELECT pg_cancel_backend(pid) FROM pg_stat_activity
      WHERE application_name='{name}' AND datname=current_database()
      AND usename=current_user AND backend_type='client backend' AND state='active'""")


def slack(times, now):
    real = [v for v in times if v]
    require(real, 'missing job schedule')
    return min(real) - now


def sequence(prefix, step, reverse):
    require(1 <= step <= 5 and prefix == (step if reverse else step-1), 'unexpected step')


def capacity(system, data, sizes, step, reverse):
    s.budget(system, data, sizes, step, reverse)
    # Simulate a reversal of the entire committed prefix, including this step.
    # Recheck actual free space after each commit, never rely on WAL recycling.
    volumes = s.volumes(sizes)
    if not reverse:
        system += volumes[step-1]
        data -= volumes[step-1]
    for i in range(step, 0, -1):
        s.budget(system, data, sizes, i, True)
        system -= volumes[i-1]
        data += volumes[i-1]


def space():
    out = []
    for p in (ROOT, DATA):
        stats = os.statvfs(p)
        out.append(stats.f_bavail * stats.f_frsize)
    return out


def busy():
    return bool(run('systemctl','list-units','--no-pager','--no-legend',
                    '--state=active,activating,deactivating','--type=service',*JOBS))


def quiet(opening=True):
    timers = run("systemctl","list-units","--type=timer","--state=active",
                 "--no-pager","--no-legend",*JOBS)
    names = [t.split()[0] for t in timers.splitlines()]
    require("quantlab-market-breadth.timer" in names, "breadth timer missing")
    times = run("systemctl","show","-p","NextElapseUSecRealtime","--value",*names)
    epochs = [int(run("date","-d",t,"+%s")) for t in times.splitlines() if t.strip()]
    if opening:
        s.window(slack(epochs, time.time()), busy(), os.getloadavg()[0])
    else:
        require(not busy(), "unexpected concurrent task")
    active = query("""SELECT (SELECT count(*) FROM pg_stat_progress_basebackup)
        + (SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()
           AND application_name ~ '^qlcore_[a-f0-9]{32}$')
        + (SELECT count(*) FROM pg_prepared_xacts)
        + (SELECT count(*) FROM pg_replication_slots)
        + (SELECT count(*) FROM pg_stat_replication)
        + (SELECT count(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid()
           AND xact_start < now()-interval '5 seconds' AND datname IN
             (current_database(),'quantlab_backtest'))
        + (SELECT count(*) FROM pg_locks WHERE pid<>pg_backend_pid()
           AND database=16385 AND relation IN (17064,17118,17073,17070,17072,
                                                17078,17080,17123,18721))""")
    require(active == "0", "parallel task, replica or lock")
    return sorted(names)


def disk():
    require(socket.gethostname() == "VM-0-11-ubuntu" and os.geteuid()==0, 'host')
    require(ROOT.resolve(strict=True)==ROOT and DATA.resolve(strict=True)==DATA, "path")
    require(os.stat('/').st_dev==ROOT.stat().st_dev!=DATA.stat().st_dev,"device")
    uid = run('findmnt','-no','UUID',str(DATA))
    require(uid==s.UUID and 'rw' in run('findmnt','-no','OPTIONS',str(DATA)).split(','),'mount')
    source = DATA/'pg-market'
    require(source.resolve(strict=True)==source and (source/'identity').read_text().strip()==uid,
            'market disk')
    spc = source/'space'
    require(spc.resolve(strict=True)==spc and spc.stat().st_dev==DATA.stat().st_dev
            and run('stat','-c','%u:%g:%a',str(spc))=='70:70:700','tablespace permissions')
    return uid


def baseline():
    disk()
    state = json.loads(run("docker","inspect","-f","{{json .State}}",PG))
    mounts = json.loads(run("docker","inspect","-f","{{json .Mounts}}",PG))
    require(state["Health"]["Status"]=="healthy" and any(
        m["Source"]==str(DATA/'pg-market') and m["Destination"]=='/ql-market' and m["RW"]
        for m in mounts), "container")
    svc = run("systemctl","list-units","--no-pager","--no-legend","--type=service",
              "--state=running","quantlab@*","quantlab-mcp.service")
    units = sorted(line.split()[0] for line in svc.splitlines())
    require(len(units)==13 and 'quantlab@market.service' in units, 'service count')
    started = run("systemctl","show","-p","InvocationID",*units)
    web = str(Path('/var/www/quantlab/current').resolve(strict=True))
    payload = [state["StartedAt"], web, units, started, run("docker","inspect","-f","{{.Image}}",PG)]
    return hashlib.sha256(json.dumps(payload,sort_keys=True).encode()).hexdigest()


def health():
    def fetch(path):
        return json.loads(run("curl","-fsS","--max-time","5","https://quantlab.wang"+path))
    require(fetch('/healthz').get('status')=='ok', 'healthz')
    quote = fetch('/api/v1/markets/quotes/600693')
    data = quote.get('data') or {}
    require(quote.get('code')==0 and data.get('date') and
            any(item.get('code')=='600693.SH' and item.get('close') is not None
                for item in data.get('items',[])), 'market quote missing')
    checks = ' AND '.join('EXISTS(SELECT 1 FROM '+t+' LIMIT 1)' for t in [
        'breadth_feed.sector_member','breadth_feed.daily_price','market_ingest.stock_daily_metric',
        'market_ingest.daily_price','market_ingest.sector_member'])
    require(query('SELECT '+checks)=='t', 'empty market table or view')


def inventory():
    disk_id = disk()
    guard = query("""SELECT d.oid FROM pg_database d WHERE datname=current_database()
      AND dattablespace=1663 AND NOT pg_is_in_recovery()
      AND current_setting('server_version_num')::int / 10000=16
      AND current_setting('fsync')='on' AND current_setting('full_page_writes')='on'
      AND current_setting('synchronous_commit')='on'
      AND has_tablespace_privilege(1663,'CREATE') AND has_tablespace_privilege(25822,'CREATE')
      AND EXISTS(SELECT 1 FROM pg_tablespace WHERE oid=25822 AND spcname='ql_market'
                 AND pg_tablespace_location(oid)='/ql-market/space')""")
    require(guard=='16385','instance drift')
    rows = query("""SELECT json_build_array(c.oid::bigint,c.relname,coalesce(i.indrelid,c.oid)::bigint,
        CASE WHEN i.indexrelid IS NULL THEN '' ELSE pg_get_indexdef(c.oid) END,
        CASE WHEN c.reltablespace=0 THEN 1663 ELSE c.reltablespace::int END,
        (c.relpersistence='p' AND NOT c.relispartition AND pg_get_userbyid(c.relowner)=current_user
          AND ((c.relkind='r' AND NOT c.relhastriggers AND NOT c.relrowsecurity)
          OR (c.relkind='i' AND i.indisvalid AND i.indisready AND i.indislive))),
        CASE WHEN c.relkind='r' THEN pg_table_size(c.oid) ELSE pg_relation_size(c.oid) END)
      FROM pg_class c LEFT JOIN pg_index i ON i.indexrelid=c.oid
      WHERE c.relnamespace='market_ingest'::regnamespace
       AND coalesce(i.indrelid,c.oid) IN (17073,17064,17118)""")
    objects = [json.loads(row) for row in rows.splitlines()]
    return s.catalog(int(guard),disk_id,objects), {r[0]:r[-1] for r in objects}

# Keep the existing collector locks in a separate, short-lived session so
# backup, preflight, commit checks and cleanup share the same exclusion.
@contextmanager
def collector_guard():
    proc = sp.Popen(['docker','exec','-i',PG,*PSQL], stdin=sp.PIPE,
                    stdout=sp.PIPE, stderr=sp.DEVNULL)
    try:
        proc.stdin.write(b"SELECT pg_try_advisory_lock(734819204) AND "
                         b"pg_try_advisory_lock(734819210) AND "
                         b"pg_try_advisory_lock(734819211);\n")
        proc.stdin.flush()
        require(select.select([proc.stdout], [], [], 6)[0] and
                proc.stdout.readline().strip()==b't', "collector busy")
        yield proc
    finally:
        proc.stdin.close()
        proc.stdout.close()
        try:
            proc.wait(timeout=6)
        except sp.TimeoutExpired:
            proc.kill()
            proc.wait()
            raise


def check_live(guard):
    require(guard.poll() is None and not busy(), "lost maintenance window")
    disk()


def run_sql(sql, guard, receipt):
    """One uniquely named client. No retries, even for a broken connection."""
    name = "qlcore_"+uuid.uuid4().hex
    start = last = time.monotonic()
    previous = space()
    receipt["lowest"] = list(previous)
    receipt["client"] = name
    args = ["docker","exec","-e","PGAPPNAME="+name,"-i",PG,*PSQL]
    proc = sp.Popen(args, stdin=sp.PIPE, stdout=sp.PIPE, stderr=sp.PIPE)
    payload = sql.encode()
    try:
        while True:
            try:
                out, err = proc.communicate(input=payload, timeout=1)
                require(proc.returncode==0, "client failed, reconcile position before continuing")
                return out.decode().strip()
            except sp.TimeoutExpired:
                payload = None
            now, free = time.monotonic(), space()
            rate = max(a-b for a,b in zip(previous,free))/max(now-last,0.01)
            previous, last = free, now
            receipt['lowest'] = list(map(min,receipt['lowest'],free))
            s.watch(now-start, *free, rate)
            check_live(guard)
            wal = int(query("SELECT coalesce(sum(size),0) FROM pg_ls_waldir()"))
            receipt['wal_high'] = max(receipt.get('wal_high',0),wal)
    except BaseException:
        if proc.poll() is None:
            try:
                cancel(name)
            finally:
                try:
                    proc.communicate(timeout=12)
                except sp.TimeoutExpired:
                    proc.kill()
                    proc.communicate()
        raise
    finally:
        receipt['session_exited'] = query(
            f"SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() "
            f"AND usename=current_user AND application_name='{name}'") == '0'
        require(receipt['session_exited'], "session outcome unknown")
        receipt['elapsed_seconds'] = round(time.monotonic()-start,3)
