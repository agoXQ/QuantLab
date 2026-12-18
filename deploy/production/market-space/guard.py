from pathlib import Path
import sys

# Only opt-in production hosts with an existing PG16 cluster use this file.
source = Path(__file__).resolve().parents[1] / 'compose.yml'
base = source.read_text()
target = '    volumes: ["postgres-data:/var/lib/postgresql/data"]'
assert base.count(target)==1
guard = """    entrypoint:
      - /bin/sh
      - -ec
      - |
        test "$$(cat /var/lib/postgresql/data/PG_VERSION)" = 16
        test -s /var/lib/postgresql/data/global/pg_control
        test "$$(cat /ql-market/identity)" = f7733b5a-2374-44ec-acc0-22eb0181085f
        test -d /ql-market/space
        test "$$(stat -c '%u:%g:%a' /ql-market/space)" = 70:70:700
        test "$$(stat -c %d /ql-market)" != "$$(stat -c %d /var/lib/postgresql/data)"
        exec docker-entrypoint.sh "$$@"
      - pg-disk-check
    volumes:
      - postgres-data:/var/lib/postgresql/data
      - type: bind
        source: /srv/quantlab-data/pg-market
        target: /ql-market
        bind:
          create_host_path: false"""
sys.stdout.write(base.replace(target,guard))
