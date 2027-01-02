from pathlib import Path
import hashlib,json,shlex,subprocess as sp,sys
d=Path(__file__).resolve().parent
h='70e8455775c44e334682fab01f9fc004ba4e51de'
artifact='a6e3c666ee4d616d0055d6ac2f1ddd79b715eff66ae45dd0d02a863dee0e1aca'
root='/Users/agoxq/Documents/Project/QuantLab'
wt='/Users/agoxq/.devflow/worktrees/009d1c864100035511a5a743/QuantLab'
a='exclusions-70e84557-0103-03'
pkg=Path('/Users/agoxq/.devflow/test-runs/exclusions-009d-0103-01-build/quantlab-exclusions-70e84557.tar.gz').read_bytes()
def check(ok):
    if not ok:raise RuntimeError('abort, verify release state')
check(hashlib.sha256(pkg).hexdigest()==artifact)
args=shlex.split('ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=12 -o ServerAliveInterval=20 -o ServerAliveCountMax=12 root@43.139.151.228')+['python3 -u -c '+shlex.quote((d/'host.py').read_text())]
seed=(d.parent/'candidates.tsv').read_bytes()
probe=Path('/private/tmp/ql-readonly-exclusions-70e84557-0103-01').read_bytes()
check(hashlib.sha256(probe).hexdigest()=='8174a5e656f9bb48670a1054180c90d77163cb5f433a8cb311c68732549bf4c5')
def gate(cmd,name):
    data=sp.check_output(shlex.split(cmd),timeout=65,cwd=wt)
    (d/name).write_bytes(data)
    r=json.loads(data)
    check(r['allowed'] and r['releaseId']=='d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba' and r['commit']==h)
    return r
def baseline():
    for wd in [root,wt]:
        sp.run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',h,h],check=True,timeout=50,cwd=wd)
baseline()
gate('/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow check --root /Users/agoxq/.devflow/worktrees/009d1c864100035511a5a743/QuantLab --change-root /Users/agoxq/Documents/Project/QuantLab --change exclude-flagged-backtest-securities --json --action production --input /Users/agoxq/Documents/Project/QuantLab/openspec/changes/exclude-flagged-backtest-securities/evidence/deploy-03/prod.json --release d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba --observed-base 93349de76a73c919148d665c92d80ecc8868bb41','pre-send.json')
print('sending verified package and read-only checker to memory',flush=True)
with sp.Popen(args,stdin=sp.PIPE,stdout=sp.PIPE) as p:
    try:
        p.stdin.write(pkg)
        p.stdin.write(str(len(seed)).encode()+b'\n'+seed)
        p.stdin.write(probe)
        p.stdin.flush()
        for line in p.stdout:
            print(line.decode().strip(),flush=True)
            if line.strip()==b'LOCKED':break
        else:raise RuntimeError('failed prior to approval')
        baseline()
        gate('/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow check --root /Users/agoxq/.devflow/worktrees/009d1c864100035511a5a743/QuantLab --change-root /Users/agoxq/Documents/Project/QuantLab --change exclude-flagged-backtest-securities --json --action production --input /Users/agoxq/Documents/Project/QuantLab/openspec/changes/exclude-flagged-backtest-securities/evidence/deploy-03/prod.json --release d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba --observed-base 93349de76a73c919148d665c92d80ecc8868bb41','locked-check.json')
        r=gate('/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow release --root /Users/agoxq/.devflow/worktrees/009d1c864100035511a5a743/QuantLab --change-root /Users/agoxq/Documents/Project/QuantLab --change exclude-flagged-backtest-securities --json --action begin --input /Users/agoxq/Documents/Project/QuantLab/openspec/changes/exclude-flagged-backtest-securities/evidence/deploy-03/prod.json --release d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba','prod-begin.json')
        check(r['state']=='ready' and r['next']=='deploy' and r['operationId']==a and r['expectedBase']=='93349de76a73c919148d665c92d80ecc8868bb41' and r['expectedRevision']=='4d869cba177fe5997b5d08f38a0bed1a4159ac84e8c6b5cc04dd224ce12e1d27')
        p.stdin.write(b'GO\n')
        p.stdin.flush()
    finally:p.stdin.close()
    success=False
    for line in p.stdout:
        print(line.decode().strip(),flush=True)
        success=success or line.startswith(b'SUCCESS ')
    check(p.wait()==0 and success)




