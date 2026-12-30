"""Single-action CLI for the QuantLab core table move. Package with build.py."""
import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import stat
import sys
import time

import backup
import cleanup
import host
import moves
import safety as s
from safety import require


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def pinned(path, sha):
    require(path.is_absolute() and path.resolve(strict=True)==path, 'manifest path')
    st = path.lstat()
    require(stat.S_ISREG(st.st_mode) and st.st_nlink==1 and st.st_size<8*1024*1024
            and st.st_uid==os.geteuid() and not st.st_mode & 0o077, 'manifest metadata')
    raw = path.read_bytes()
    require(hashlib.sha256(raw).hexdigest()==sha, 'manifest changed')
    return json.loads(raw)


def can_retire(prefix, before, current, history):
    return prefix==5 and before==history and moves.increment(before,current)


def confirm_position(prefix):
    placed, sizes = host.inventory()
    require(moves.position(placed)==prefix, 'physical position differs from receipt')
    return sizes


def log_file(path, data):
    with path.open('x', encoding='utf-8') as stream:
        json.dump(data,stream,sort_keys=True,ensure_ascii=False)
        stream.write('\n')
        stream.flush()
        os.fsync(stream.fileno())
    fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def parse_witness(text):
    moves.increment(text,text)  # validation, no growth expected
    parsed = [r.split('|') for r in text.splitlines()]
    return {r[0]:r[1] for r in parsed}, {r[0]:r[3] for r in parsed}


@contextmanager
def bounded(guard, receipt):
    """Bound readback/backup work even when a stream stalls."""
    start = time.monotonic()
    old = signal.getsignal(signal.SIGALRM)

    def alarm(*_):
        free = host.space()
        receipt['floor'] = list(map(min,receipt.get('floor',free),free))
        s.watch(time.monotonic()-start,*free,0)
        require(guard.poll() is None, "collector lock lost")

    signal.signal(signal.SIGALRM,alarm)
    signal.setitimer(signal.ITIMER_REAL,1,1)
    try:
        yield
    finally:
        signal.setitimer(signal.ITIMER_REAL,0)
        signal.signal(signal.SIGALRM,old)


def migrate(args, prefix, expected, sizes, guard, record):
    reverse = args.action=='reverse'
    step = args.step
    host.sequence(prefix,step,reverse)
    host.capacity(*host.space(),sizes,step,reverse)
    if reverse:
        # Reverse the latest data, never reload a stale dump over new writes.
        now = host.run_sql(moves.verify_sql(prefix),guard,record.setdefault('live',{}))
        expected, _ = parse_witness(now)
    require(host.baseline()==args.base, 'deployment changed')
    host.quiet()
    host.check_live(guard)
    host.capacity(*host.space(),confirm_position(prefix),step,reverse)
    record['state']='outcome-unknown'
    report = host.run_sql(moves.sql(step,reverse,expected),guard,record.setdefault('sql',{}))
    record['witness'] = report
    after = prefix + (-1 if reverse else 1)
    confirm_position(after)
    require(report.split('|')[0]==str(step), 'missing transaction receipt')
    record['state']='position-verified'
    record['prefix']=after
    host.health()


def execute(args, guard, directory, receipt):
    placed,sizes = host.inventory()
    prefix = moves.position(placed)
    receipt.update(start_prefix=prefix, before=host.space(), timers=host.quiet())
    host.health()
    data = directory/'source'
    manifest = data/'manifest.json'
    if args.action=='backup':
        require(prefix==0, "expected original layout")
        cap = s.backup_cap(*host.space(), sizes)
        with bounded(guard,receipt):
            expected = backup.create(data, cap)
            require(backup.verify(data)==expected,"backup mismatch")
        receipt['backup_sha']=digest(manifest)
        receipt['prefix']=prefix
        host.check_live(guard)
        require(confirm_position(0)==sizes, "archive source changed")
        return

    with bounded(guard,receipt):
        pinned(manifest,args.backup_sha)
        expected = backup.verify(data)
        pinned(manifest,args.backup_sha)
    receipt['backup_sha']=args.backup_sha
    host.check_live(guard)
    if args.action in ('apply','reverse'):
        require(args.acceptance and args.acceptance_sha, 'prior receipt required')
        prior = pinned(args.acceptance,args.acceptance_sha)
        allowed = ('apply','reverse','verify') if prefix else ('backup','reverse','verify')
        require(args.acceptance.parent==directory and prior['state']=='complete' and
                prior['prefix']==prefix and prior['action'] in allowed and
                prior['run']==args.run and prior['base']==args.base and
                prior['artifact']==args.artifact and prior['backup_sha']==args.backup_sha,
                'stale or unverified predecessor')
        receipt['predecessor']=args.acceptance_sha
        migrate(args,prefix,expected,sizes,guard,receipt)
        return

    host.quiet()
    current = host.run_sql(moves.verify_sql(prefix),guard,receipt.setdefault('verify',{}))
    receipt['witness']=current
    actual,_ = parse_witness(current)
    if args.action=='verify':
        require(actual==expected, 'snapshot differs; investigate before acceptance')
        receipt['prefix']=prefix
        return

    require(args.acceptance and args.acceptance_sha, 'verification receipt required')
    proof = pinned(args.acceptance,args.acceptance_sha)
    require(args.acceptance.parent==directory and proof['action']=='verify' and
            proof['state']=='complete' and prefix==proof['prefix']==5 and
            proof['backup_sha']==args.backup_sha and proof['base']==args.base and
            proof['artifact']==args.artifact, 'invalid migration receipt')
    before = proof['witness']
    history, cutoffs = parse_witness(before)
    require(history==expected, 'invalid acceptance data')
    host.quiet()
    old = host.run_sql(moves.verify_sql(prefix,cutoffs),guard,receipt.setdefault('history',{}))
    require(can_retire(prefix,before,current,old), 'increment absent or history changed')
    require(args.plan and args.plan_sha, 'reviewed file list required')
    plan = pinned(args.plan,args.plan_sha)
    require(host.baseline()==args.base and host.quiet()==receipt['timers'], 'environment changed')
    confirm_position(5)
    host.health()
    host.check_live(guard)
    receipt['plan_sha']=args.plan_sha
    receipt['retirement'] = cleanup.run(plan,verified=True,apply=args.action=='cleanup')
    require(receipt['retirement']['status']==('complete' if args.action=='cleanup' else 'preview'),
            'retirement halted')


def control(args, artifact):
    s.authority(args.action,args.attempt,args.artifact,args.base,artifact,host.baseline())
    require(re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,39}', args.run), 'invalid run')
    directory = host.ROOT / ('market-core-'+args.run)
    with s.locked(host.LOCKS), host.collector_guard() as guard:
        require(host.baseline()==args.base, 'baseline drift')
        if args.action=='backup':
            directory.mkdir(mode=0o700)
        st = directory.lstat()
        require(directory.resolve(strict=True)==directory and stat.S_ISDIR(st.st_mode)
                and st.st_uid==0 and stat.S_IMODE(st.st_mode)==0o700
                and st.st_dev==host.ROOT.stat().st_dev, 'receipt path')
        stem = directory/args.attempt
        log_file(stem.with_suffix('.start'),dict(action=args.action,artifact=artifact,
                                                base=args.base,started=time.time(),step=args.step))
        receipt = dict(state='blocked',action=args.action,run=args.run,attempt=args.attempt,
                       step=args.step,artifact=artifact,base=args.base,started=time.time())
        final = stem.with_suffix('.json')
        try:
            execute(args,guard,directory,receipt)
            require(host.baseline()==args.base and host.quiet(opening=False)==receipt['timers'],
                    'post-check failed')
            host.health()
            receipt['state']='complete'
        except BaseException as exc:
            receipt['error']=str(exc)[:300] if isinstance(exc,ValueError) else type(exc).__name__
            try:
                require(receipt.get('sql',{}).get('session_exited',True), 'unconfirmed session')
                receipt['observed_prefix']=moves.position(host.inventory()[0])
            except Exception:
                receipt['observed_prefix']=None
            raise
        finally:
            receipt.update(ended=time.time(),after=host.space())
            log_file(final,receipt)
            print(json.dumps(dict(state=receipt['state'],receipt=str(final),
                                  sha=digest(final),backup_sha=receipt.get('backup_sha'),
                                  after=receipt['after'])))


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action',nargs='?',default='inspect',
                        choices=['inspect','backup','apply','verify','reverse','preview','cleanup'])
    for name in ('run','attempt','artifact','base','backup-sha','plan-sha','acceptance-sha'):
        parser.add_argument('--'+name,default='')
    parser.add_argument('--step',type=int,choices=range(1,6))
    for name in ('plan','acceptance'):
        parser.add_argument('--'+name,type=Path)
    args = parser.parse_args()
    artifact = digest(Path(sys.argv[0]))
    if args.action=='inspect':
        observed = host.baseline()
        layout,sizes = host.inventory()
        host.health()
        print(json.dumps(dict(base=observed,artifact=artifact,position=moves.position(layout),
                              sizes=sizes,free=host.space(),jobs_active=host.busy())))
        return
    require((args.step is not None)==(args.action in ('apply','reverse')), 'invalid step option')
    control(args,artifact)
