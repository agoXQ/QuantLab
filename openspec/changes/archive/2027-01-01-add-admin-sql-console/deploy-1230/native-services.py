"""Local supplemental service checks, each using a separate fresh PG16 instance."""
from pathlib import Path
import os, re, runpy, json, subprocess, sys

def main():
    os.umask(0o077)
    qa = Path(sys.argv[1]).resolve(strict=True)
    os.environ['QA'] = str(qa)
    make_db = runpy.run_path(str(Path(__file__).with_name('native-suite.py')))['database']
    tests = Path(json.loads((qa/'logs/exports.json').read_text())['QuantLab']['test'])
    out = qa / sys.argv[2]
    if out.resolve().parent != qa or out.exists() or tests.parent != qa:
        raise ValueError('expected new evidence and independent export')
    out.mkdir()
    handler = './app/gateway/interfaces/handler'
    config = [
        ('user','USER_TEST_DSN','ql_test','./app/user/tests',['TestPostgres_UserCRUD','TestPostgres_FollowFlow']),
        ('forward','FORWARD_TEST_DSN','ql_test',handler,['TestForwardHTTP']),
        ('portfolio','QL_RESEARCH_TEST_DSN','research_test',handler,['TestPortfolioWorkflow']),
        ('community','COMMUNITY_TEST_DSN','community_test',handler,['TestCommunityReactionsHTTP'])]
    results = {}
    for name, key, db, pkg, wanted in config:
        print('Testing',name,flush=True)
        with make_db('postgres:16-alpine', db) as (_, dsn):
            env = {k:os.environ[k] for k in ('HOME','LANG','TMPDIR','PATH','USER','GOROOT',
                   'GOPATH','GOMODCACHE','GOCACHE','GOENV') if k in os.environ}
            env.update({key:dsn}, GOPROXY='off', GOTOOLCHAIN='local', GIN_MODE='release')
            args = ['go','test','-count=1','-v']
            if name in ('portfolio','community'):
                args += ['-tags','integration']
            args += [pkg,'-run','^('+'|'.join(wanted)+')$']
            r = subprocess.run(args, cwd=tests, env=env, text=True, stdout=subprocess.PIPE,
                               stderr=subprocess.STDOUT, timeout=300)
            text = r.stdout.replace(dsn,'<temporary DSN>').replace(dsn.split(':')[2].split('@')[0],'<temporary>')
            (out/(name+'.log')).write_text(text)
            passes = re.findall(r'^--- PASS: (\w+) ',text,re.M)
            if r.returncode or sorted(passes)!=sorted(wanted) or '--- SKIP:' in text:
                raise RuntimeError('incomplete checks '+name)
            results[name]=passes
    (out/'checks.json').write_text(json.dumps(results,indent=2)+'\n')

if __name__=='__main__':
    main()

