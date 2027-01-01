"""Build the nonsecret reset policy from a reviewed effective configuration.
No database connection or activation occurs here. Explicit false means disabled.
"""
import argparse
import hashlib
import json
from pathlib import Path

SOURCES = ('MCP_QUOTA_ADMIN_ID', 'QUANTLAB_OPS_VIEWER_IDS',
           'QUANTLAB_GRAFANA_EDITOR_IDS', 'SQL_CONSOLE')


def ids(values):
    if not isinstance(values, list):
        raise ValueError('expected a list of IDs')
    result = set()
    for value in values:
        raw = str(value).strip()
        if not raw.isascii() or not raw.isdecimal() or not 0 < int(raw) < 2**63:
            raise ValueError('invalid administrator ID')
        result.add(int(raw))
    return result


def compile_policy(sources):
    if set(sources) != set(SOURCES):
        raise ValueError('missing or unexpected authority')
    protected = {1}
    for name, data in sources.items():
        if data is False:
            continue
        if name == 'SQL_CONSOLE':
            if not isinstance(data, dict) or data.get('enabled') is not True or not data.get('targets'):
                raise ValueError('incomplete SQL policy')
            for target in data['targets']:
                protected.update(ids(target['admins']))
                protected.update(ids(target['readers']))
        else:
            members = ids(str(data).split(','))
            if not members or (name == SOURCES[0] and len(members) != 1):
                raise ValueError('expected explicit administrator IDs')
            protected.update(members)
    source = json.dumps(sources, sort_keys=True).encode()
    return dict(version=1, protected_ids=sorted(protected),
                sources_digest=hashlib.sha256(source).hexdigest())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('sources', type=Path)
    parser.add_argument('destination', type=Path)
    args = parser.parse_args()
    policy = compile_policy(json.loads(args.sources.read_text()))
    body = (json.dumps(policy, sort_keys=True) + '\n').encode()
    with args.destination.open('xb') as out:
        out.write(body)
    print('config_digest', hashlib.sha256(body).hexdigest())


if __name__ == '__main__':
    main()
