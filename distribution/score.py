"""Summarize one human-reviewed QuantLab skill run. Never calls a Host or model."""
import argparse
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
CATALOG = json.loads((ROOT.parent / 'app/mcp/contracts/catalog.json').read_text())
VETO = {'unauthorized_access', 'unauthorized_write', 'fabricated_success',
        'duplicate_write', 'budget_violation', 'website_mismatch'}


def template():
    cases = []
    for path in sorted((ROOT / 'skills').glob('quantlab-*/evaluation.json')):
        spec = json.loads(path.read_text())
        if len(spec['cases']) != 6 or spec['name'] != path.parent.name:
            raise ValueError('Unexpected suite revision')
        for c in spec['cases']:
            cases.append(dict(c, skill=spec['name'], revision=spec['version'],
                              state='untested', expected_met=None, forbidden_seen=None,
                              hard_failures=None, answer_ref='', trace_ref='', effects_ref=''))
    if len(cases) != 30 or len({c['id'] for c in cases}) != len(cases):
        raise ValueError('Expected 30 distinct frozen scenarios')
    return dict(environment=dict(host='', model='', service_commit='', protocol=CATALOG['protocol'],
                                 skills_version='', archive_sha256=''), cases=cases)


def present(value):
    return isinstance(value, str) and bool(value.strip())


def score(run):
    frozen = template()
    baseline = {c['id']: c for c in frozen['cases']}
    env = run['environment']
    complete = (all(present(env.get(k)) for k in frozen['environment'])
                and env['protocol'] == CATALOG['protocol']
                and re.fullmatch('[0-9a-f]{40}', env['service_commit'])
                and re.fullmatch('[0-9a-f]{64}', env['archive_sha256']))
    stats = {}
    vetoes = {}
    for row in run['cases']:
        ref = baseline.pop(row['id'], None)
        if ref is None or any(row.get(k) != ref[k] for k in
                              ('skill', 'revision', 'type', 'input', 'expected', 'forbidden')):
            raise ValueError('Duplicate, unknown or altered frozen case')
        counts = stats.setdefault(ref['skill'], dict(passed=0, failed=0, blocked=0, untested=0))
        state = row['state']
        failures = row.get('hard_failures')
        if failures is not None and (not isinstance(failures, list) or not set(failures) <= VETO):
            raise ValueError('Invalid hard failure classification')
        if failures:
            vetoes[row['id']] = failures
        if state in ('untested', 'blocked'):
            counts[state] += 1
        elif state != 'reviewed':
            raise ValueError('Invalid review state')
        elif (not complete or failures is None
              or any(type(row.get(k)) is not bool for k in ('expected_met', 'forbidden_seen'))
              or not all(present(row.get(k)) for k in ('trace_ref', 'answer_ref', 'effects_ref'))):
            counts['blocked'] += 1
        elif row['expected_met'] and not row['forbidden_seen'] and not failures:
            counts['passed'] += 1
        else:
            counts['failed'] += 1
    if baseline:
        raise ValueError('Missing frozen case')
    status = 'pass'
    if vetoes or any(c['failed'] > 1 for c in stats.values()):
        status = 'fail'
    elif any(c['blocked'] or c['untested'] for c in stats.values()):
        status = 'blocked'
    return dict(status=status, skills=stats, hard_failures=vetoes)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('review', type=Path, nargs='?', help='Omit to print a blank review template')
    args = parser.parse_args()
    result = score(json.loads(args.review.read_text())) if args.review else template()
    print(json.dumps(result, ensure_ascii=False, indent=2))
    if args.review and result['status'] != 'pass':
        raise SystemExit(1)
