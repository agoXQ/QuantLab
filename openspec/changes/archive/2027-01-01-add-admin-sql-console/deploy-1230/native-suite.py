"""Supplement the formal Docker runner with a local, single-use PostgreSQL 16.16."""
import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


@contextlib.contextmanager
def database(image, dbname="ql_test"):
    require(dbname in ("ql_test", "community_test", "research_test"), "unknown fixture")
    require(image == 'postgres:16-alpine', 'unexpected suite')
    root = Path(os.environ['QA']).resolve(strict=True)
    native = root / 'native-db' / 'package' / 'native' / 'bin'
    require(subprocess.check_output([native / 'postgres', '--version']).strip()
            == b'postgres (PostgreSQL) 16.16', 'PG 16.16 required')
    secret = secrets.token_hex(24)
    env = {key: os.environ[key] for key in ('HOME','PATH','USER','TMPDIR') if key in os.environ}
    env.update(LANG='C', LC_ALL='C')
    # Run only within this new private directory. Preserve data for investigation if shutdown fails.
    tmp = Path(tempfile.mkdtemp(dir=root / 'native-db', prefix='lab-'))
    pg = tmp / 'data'
    def run(*args, stdin=None):
        result = subprocess.run(args, cwd=tmp, env=env, input=stdin or b'', capture_output=True, timeout=65)
        if result.returncode:
            error = (result.stdout + result.stderr).decode(errors='replace').replace(secret,'***')
            raise RuntimeError(f'{Path(args[0]).name} failed {error[-800:]}')
        return result
    run(native / 'initdb', '-D', pg, '-E', 'UTF8', '--locale=C', '--no-sync',
        '-U', 'ql_test', '--auth-local=scram-sha-256', '--auth-host=scram-sha-256',
        '--pwfile=/dev/stdin', stdin=(secret + '\n').encode())
    startup = run(native / 'postgres','--single','-D',pg,'postgres',
                  stdin=f'CREATE DATABASE {dbname};\n'.encode())
    require(b'ERROR' not in startup.stderr, 'could not create test database')
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        port = sock.getsockname()[1]
    opt = (f'-h 127.0.0.1 -p {port} -k {tmp} -c max_connections=80 -c log_statement=none '
           '-c log_min_error_statement=panic -c log_parameter_max_length=0 '
           '-c log_parameter_max_length_on_error=0')
    run(native / 'pg_ctl', '-D', pg, '-o', opt, '-w', '-l', tmp/'pg.log', 'start')
    try:
        yield 'native-pg16', f'postgres://ql_test:{secret}@127.0.0.1:{port}/{dbname}?sslmode=disable'
    finally:
        run(native / 'pg_ctl','-D',pg,'-w','-m','fast','stop')
        require(not (pg/'postmaster.pid').exists() and not tmp.is_symlink() and
                tmp.resolve().parent == root / 'native-db', 'cleanup identity')
        shutil.rmtree(tmp)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('qa', type=Path)
    parser.add_argument('output')
    args = parser.parse_args()
    os.umask(0o077)
    qa = args.qa.resolve(strict=True)
    logs = qa / 'logs'
    state = json.loads((logs/'exports.json').read_text())
    require(str(qa)==state['qa'] and (logs/'fe-test.ok').is_file(), 'need verified frontend')
    src = Path(state['QuantLab']['test'])/'app/sqlconsole'
    out = (qa/args.output).resolve()
    require(out.parent == qa and not out.exists(), 'new output needed')
    out.mkdir(mode=0o700)
    env = dict(os.environ, QA=str(qa), LOGS=str(out), QL_SQL_FE_ROOT=state['QuantLab-FE']['build'],
               GOPROXY='off', GOTOOLCHAIN='local', GOWORK='off', CGO_ENABLED='1')
    for key in ('QL_SQL_TEST_DSN','PGHOST','PGPASSWORD','DATABASE_URL'):
        env.pop(key,None)
    for filename in logs.glob('*_test.go'):
        shutil.copyfile(filename, out/filename.name)
    # Keep original tests and arguments intact. Only substitute the fixture factory.
    lab = (logs/'qa_lab.py').read_text()
    adapter = 'from scripts.pressure import database'
    require(lab.count(adapter)==1, 'unrecognized fixture')
    (out/'native_pg.py').write_bytes(Path(__file__).read_bytes())
    (out/'qa_lab.py').write_text(lab.replace(adapter, 'from native_pg import database'))
    sh = logs / 'fix-console.sh'
    shutil.copyfile(sh,out/sh.name)
    record = {'native': 'PostgreSQL 16.16 darwin/arm64', 'docker': False,
              'sha256':{f.name:hashlib.sha256(f.read_bytes()).hexdigest()
                        for f in (sh,logs/'qa_lab.py',out/'native_pg.py',out/'qa_lab.py')}}
    (out/'inputs.json').write_text(json.dumps(record,indent=2)+'\n')
    subprocess.run(['sh',out/sh.name],cwd=src,env=env,check=True)
    (out/'suite.ok').touch(exist_ok=False)
    print('Supplemental native SQL suite passed. Docker and D8 still separate.')


if __name__ == '__main__':
    main()

