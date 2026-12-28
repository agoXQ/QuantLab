"""Coordinate two production flocks, the live baseline recheck and the pinned release file."""
import hashlib,os,shlex,subprocess,json
from pathlib import Path
here=Path(__file__).resolve().parent
project=Path(os.environ['PROJECT'])
source=Path(os.environ['BIND'])
commit='3172430f9b3f262324af8fe918dd8daffcce5bc0'
dev='62e483567c827f692e1efad228fa04eff9852fad'
base='2f0660472f03bc0bde404589f5c210f6a866cb66'
artifact=Path(os.environ['B'])/'dist/release-linux-amd64.tar'
host='root@43.139.151.228'
opts=['-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=10','-o','ClearAllForwardings=yes','-o','ServerAliveInterval=10','-o','ServerAliveCountMax=6']
def run(args,cwd=source):
    return subprocess.check_output(args,cwd=cwd,text=True,timeout=100).strip()
def verify():
    for repo in (project,source):
        print(run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',commit,dev],repo),flush=True)
    assert run(['git','rev-parse','HEAD'])==commit and not run(['git','status','--porcelain'])
    run(['openspec','validate','reduce-backtest-recomputation','--strict'],project)
    for gate in ('prepare-release','production'):
        state=json.loads(run(['python3','scripts/devflow.py','check','--root','.','--change','reduce-backtest-recomputation','--change-root',str(project),'--action',gate,'--observed-base',base,'--json']))
        assert state['allowed'] and not state['missing']
        print(gate,state['scopes'][gate],flush=True)
    assert hashlib.sha256(artifact.read_bytes()).hexdigest()=='2b095cda60e74e73153b6c7e80d9264b37d255d99bd16456365ca35af84fcbbb'
assert __debug__
assert here==project/'openspec/changes/reduce-backtest-recomputation/delivery-3172430'
assert hashlib.sha256((here/'observe.sh').read_bytes()).hexdigest()=='5b48a4baea5f01697c05fc9f6c15e0aeef8068a4b59a9986781373f77078b18c'
assert hashlib.sha256((here/'apply02.sh').read_bytes()).hexdigest()=='a5a0e8c4e9a201628181d0535b301684487ddbe105b4247b585a538866608726'
program=(here/'observe.sh').read_text()+'\n'+(here/'apply02.sh').read_text()
subprocess.run(['bash','-n'],input=program,text=True,check=True)
verify()
with subprocess.Popen(['ssh',*opts,host,'bash -c '+shlex.quote(program)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True,bufsize=1) as proc:
    try:
        seen=[]
        for line in proc.stdout:
            print(line.rstrip(),flush=True)
            phase=line.strip()
            if phase=='LOCKED_BASELINE':
                assert not seen
                verify()
                print('BACKUP',file=proc.stdin,flush=True)
            elif phase=='BACKUP_OK':
                assert seen==['LOCKED_BASELINE']
                subprocess.run(['scp',*opts,'-q',str(artifact),host+':/opt/quantlab/backups/bt-3172430-20261228-02/release.tar'],timeout=480,check=True)
                print('STAGED',file=proc.stdin,flush=True)
            elif phase=='STAGED_OK':
                assert seen==['LOCKED_BASELINE','BACKUP_OK']
                verify()
                print('SWITCH',file=proc.stdin,flush=True)
            elif phase.startswith('DEPLOYED bt-3172430-20261228-02 '):
                assert len(seen)==3
            else:continue
            seen.append(phase)
        rc=proc.wait()
        if rc or len(seen)!=4:raise SystemExit(f'remote rc={rc}, phases={seen}')
    finally:
        proc.stdin.close()
        for line in proc.stdout:print(line.rstrip(),flush=True)
