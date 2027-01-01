"""Stage only the SQL fragment and a Gateway identity drop-in, without installing either."""
from pathlib import Path
from hashlib import sha256
import argparse
import os


LIVE = '17ab4b0f42b75805c7c59c2b75d307f6c3b36ffdf58b44984a759d71c72a55ac'
TEMPLATE = '3bc64a376ad4e5d23e83c204e2012550fc6f57991a6c5be7454e34c0f79dc1c8'
GATEWAY = '52dfa1fb6acd375f88ea58514dbb86061a8b5657d67e4d8d8060720a82964a0b'
FACING = '/etc/quantlab-gateway'
ANCHOR = '    location /api/ {'
INCLUDE = 'include /etc/quantlab-mcp/public.inc;'


def require(value, message):
    if not value:
        raise ValueError(message)


def render(live, sample, unit, *, expected=LIVE):
    require(sha256(live).hexdigest()==expected and
            sha256(sample).hexdigest()==TEMPLATE and sha256(unit).hexdigest()==GATEWAY,
            'new input requires review')
    current, template = live.decode(), sample.decode()
    require('listen 443 ssl;' in current and 'listen 80 default_server;' in current and
            'server_name quantlab.wang www.quantlab.wang;' in current and
            current.count(ANCHOR)==current.count(INCLUDE)==1 and 'ql_sql' not in current and
            '/api/v1/admin/sql' not in current, 'unexpected virtual host')
    fmt, = [line for line in template.splitlines() if line.startswith('log_format ql_sql ')]
    start = template.index('    location ^~ /api/v1/admin/sql {')
    block = template[start:template.index(ANCHOR,start)]
    added = fmt + '\n'
    staged = added + current.replace(ANCHOR,block+ANCHOR,1)
    require(staged.count(block)==1 and staged[len(added):].replace(block,'',1)==current,
            'site preservation')
    # Existing operations / Grafana / quota drop-ins are loaded first. The SQL
    # identity must not read the group-shared .env or the user service's config.
    base = unit.decode()
    require(base.count('SupplementaryGroups=quantlab-sql-socket')==1 and
            'EnvironmentFile=\nEnvironmentFile=/etc/quantlab/gateway.env' in base,
            'unexpected unit')
    drop = base.replace('SupplementaryGroups=quantlab-sql-socket',
                        'SupplementaryGroups=\nSupplementaryGroups=quantlab-ops quantlab-sql-socket')
    drop += ('ExecStart=\nExecStart=/opt/quantlab/bin/gateway -f '+FACING+'/gateway.yaml\n'
             'InaccessiblePaths=/opt/quantlab/.env /opt/quantlab/config\n')
    return staged.encode(), drop.encode()


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('production',type=Path)
    parser.add_argument('--current',type=Path)
    parser.add_argument('--out',type=Path)
    args=parser.parse_args()
    sample=(args.production/'nginx.conf').read_bytes()
    unit=(args.production/'sql-console/gateway.conf').read_bytes()
    if not args.current:
        require(not args.out,'no synthetic output on disk')
        example=('server {\n    listen 80 default_server;\n    listen 443 ssl;\n'
                 '    server_name quantlab.wang www.quantlab.wang;\n    '+INCLUDE+
                 '\n'+ANCHOR+' proxy_pass http://127.0.0.1:8000; }\n}\n').encode()
        digest=sha256(example).hexdigest()
        config, identity=render(example,sample,unit,expected=digest)
        for value in (b'proxy_next_upstream off;',b'proxy_buffering off;',b'proxy_cache off;',
                      b'if ($scheme != https) { return 403; }',b'proxy_request_buffering off;',
                      b'proxy_set_header Cookie "";',b'client_max_body_size 128k;'):
            require(config.count(value)==1,'missing safety setting')
        require(b'quantlab-ops quantlab-sql-socket' in identity and
                b'/etc/quantlab-gateway/gateway.yaml' in identity,'gateway permissions')
        for x,y,z in ((example+b' ',sample,unit),(example,sample+b' ',unit),(example,sample,unit+b' ')):
            try:
                render(x,y,z,expected=digest)
            except ValueError:
                continue
            raise ValueError('changed input accepted')
        print('Synthetic insertion, reversal, identity and three drift checks passed')
        return
    require(args.current.resolve(strict=True)==args.current and args.current.is_file(),
            'not a regular absolute path')
    config, identity=render(args.current.read_bytes(),sample,unit)
    if args.out:
        os.umask(0o077)
        require(args.out.resolve()==args.out and not args.out.exists(),'use a new staging directory')
        args.out.mkdir(mode=0o700)
        for name,body in [('quantlab.conf',config),('zz-sql.conf',identity)]:
            with (args.out/name).open('xb') as f:
                f.write(body)
    print('Edge files sha256',sha256(config).hexdigest(),sha256(identity).hexdigest())


if __name__=='__main__':
    main()

