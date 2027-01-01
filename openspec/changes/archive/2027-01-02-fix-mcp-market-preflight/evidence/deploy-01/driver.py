from pathlib import Path
import hashlib, json, shlex, subprocess as sp, sys
d=Path(__file__).resolve().parent
h='8b3308a9941bbb140443e82dfcf1cf44cab67c4e'
artifact='aa6da014317a63d932f8cdad689a3a883de97270072efabc310ac70916c59cfd'
pkg=Path(sys.argv[1]).read_bytes()
def check(ok):
    if not ok:raise RuntimeError('abort, verify release state')
check(hashlib.sha256(pkg).hexdigest()==artifact)
args=sys.argv[2:]+['python3 -u -c '+shlex.quote((d/'host.py').read_text())]
def gate(cmd,name):
    data=sp.check_output(shlex.split(cmd.replace('$d',str(d))),timeout=50)
    (d/name).write_bytes(data)
    r=json.loads(data)
    check(r['allowed'] and r['releaseId']=='cb8fdd79e326312b35d4a5b0dba8a6c2bed8d9de778c5153db0d3695c4cb6bcf' and r['commit']==h)
    return r
with sp.Popen(args,stdin=sp.PIPE,stdout=sp.PIPE) as p:
    try:
        p.stdin.write(pkg)
        p.stdin.flush()
        for line in p.stdout:
            print(line.decode().strip(),flush=True)
            if line.strip()==b'LOCKED':break
        else:raise RuntimeError('failed prior to approval')
        sp.run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',h,h],check=True,timeout=30)
        gate('/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow check --change fix-mcp-market-preflight --change-root /Users/agoxq/Documents/Project/QuantLab --root . --action production --release cb8fdd79e326312b35d4a5b0dba8a6c2bed8d9de778c5153db0d3695c4cb6bcf --observed-base bb72bc373e5373f03914de6b0c1aff9e78650219 --input "$d/prod.json" --json','locked-check.json')
        r=gate('/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow release --change fix-mcp-market-preflight --change-root /Users/agoxq/Documents/Project/QuantLab --root . --release cb8fdd79e326312b35d4a5b0dba8a6c2bed8d9de778c5153db0d3695c4cb6bcf --action begin --input "$d/prod.json" --json','prod-begin.json')
        check(r['state']=='ready' and r['next']=='deploy' and r['operationId']=='research-8b3308a9-0102-01' and r['expectedBase']=='bb72bc373e5373f03914de6b0c1aff9e78650219' and r['expectedRevision']=='tracking-715083be-0101-02')
        p.stdin.write(b'GO\n')
        p.stdin.flush()
    finally:p.stdin.close()
    success=False
    for line in p.stdout:
        print(line.decode().strip(),flush=True)
        success=success or line.startswith(b'SUCCESS ')
    check(p.wait()==0 and success)

