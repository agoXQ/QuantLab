#!/usr/bin/env python3
"""Offline regression against independent BE/FE test exports. Requires local Go
modules, installed FE dependencies, Playwright Chromium and a local PG16 image.

python3 -B stock-regression.py --backend BE-test --frontend FE-test \
    --dist FE-test/dist --out NEW-EVIDENCE-DIR

--part web runs only FE unit, route and feedback checks.
--part live runs the Go checks, HTTP probes and both live browser fixtures.
Neither partial run is recorded as a full run. Never run during D8 measurements.
"""
import argparse
from contextlib import contextmanager
from functools import partial
from hashlib import sha256
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import secrets
import signal
import subprocess
import tempfile
import threading
import time
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import ProxyHandler, build_opener

HANDLER = 'app/gateway/interfaces/handler'
MARKET = 'app/market/internal/server'
PG = {'COMMUNITY_TEST_DSN': 'community_test', 'QL_RESEARCH_TEST_DSN': 'research_test',
      'SIDEBAR_TEST_DSN': 'sidebar_test'}


def require(condition, reason):
    if not condition:
        raise RuntimeError(reason)


def digest(path):
    return sha256(path.read_bytes()).hexdigest()


def fixture(be, path):
    # The core-workflows change was archived after its actual binaries shipped.
    for root in (be / 'openspec/changes', Path(__file__).resolve().parents[2]):
        source = root / 'archive' / path
        if source.is_file():
            return source
    raise FileNotFoundError(path)


def stop(proc):
    if proc.poll() is None:
        os.killpg(proc.pid, signal.SIGTERM)
        try:
            proc.wait(timeout=8)
        except subprocess.TimeoutExpired:
            os.killpg(proc.pid, signal.SIGKILL)
            proc.wait()


@contextmanager
def process(log, cwd, env, args):
    print('Running', log.name, flush=True)
    with log.open('x') as f:
        proc = subprocess.Popen(args, env=env, cwd=cwd, stdout=f, stderr=subprocess.STDOUT,
                                start_new_session=True)
        try:
            yield proc
        finally:
            stop(proc)


def run(log, cwd, env, args):
    with process(log, cwd, env, args) as proc:
        require(proc.wait(timeout=1200) == 0, f'command failed, see {log}')
    return log.read_text()


def go_pass(log, minimum, *required):
    text = log.read_text()
    names = re.findall(r'^--- PASS: (\S+)', text, re.M)
    require(len(names) >= minimum and set(required) <= set(names)
            and not re.search(r'--- (SKIP|FAIL):', text), f'failed or incomplete Go tests: {log}')
    return len(names)


@contextmanager
def postgres(a, env, report):
    def docker(*args, **kwargs):
        return subprocess.check_output(['docker', *args], text=True, timeout=60,
                                       env=kwargs.get('env', env)).strip()

    endpoint = docker('context', 'inspect', '--format', '{{.Endpoints.docker.Host}}')
    require(endpoint.startswith('unix:///'), 'local Docker socket required')
    require(not a.image.startswith('-'), 'provide a cached PostgreSQL 16 image')
    image_id = docker('image', 'inspect', '--format', '{{.Id}}', a.image)
    require(re.fullmatch('sha256:[0-9a-f]{64}', image_id), 'invalid local image id')
    password = secrets.token_hex(24)
    cid = docker('run', '--pull=never', '--rm', '-d', '--tmpfs', '/var/lib/postgresql/data',
                 '-e', 'POSTGRES_PASSWORD', '-p', '127.0.0.1::5432', image_id,
                 env=dict(env, POSTGRES_PASSWORD=password))
    require(re.fullmatch('[0-9a-f]{64}', cid), 'invalid container id')
    try:
        address = docker('port', cid, '5432/tcp')
        require(re.fullmatch(r'127\.0\.0\.1:\d+', address), 'unexpected published port')
        for _ in range(120):
            try:
                docker('exec', cid, 'pg_isready', '-q', '-h', '127.0.0.1', '-U', 'postgres')
                break
            except subprocess.CalledProcessError:
                time.sleep(.5)
        else:
            raise RuntimeError('temporary PostgreSQL did not start')
        version = docker('exec', cid, 'psql', '-U', 'postgres', '-Atc', 'show server_version_num')
        require(re.fullmatch(r'16\d{4}', version), 'PostgreSQL 16 required')
        report['postgres'] = {'image': image_id, 'server_version_num': version}
        for db in PG.values():
            docker('exec', cid, 'createdb', '-U', 'postgres', db)
        yield dict(env, **{key: f'postgres://postgres:{password}@{address}/{db}?sslmode=disable'
                           for key, db in PG.items()})
    finally:
        docker('stop', '--time', '10', cid)


@contextmanager
def serving(log, cwd, env, args, ready, pattern, sentinel=None):
    with process(log, cwd, env, args) as proc:
        for _ in range(1800):
            match = re.search(pattern, ready.read_text()) if ready.exists() else None
            if match and proc.poll() is None:
                break
            require(proc.poll() is None, f'fixture failed to start: {log}')
            time.sleep(.1)
        else:
            raise RuntimeError(f'fixture timeout: {log}')
        try:
            yield match.group(1)
        finally:
            if sentinel:
                sentinel.touch(exist_ok=True)
            else:
                proc.send_signal(signal.SIGINT)
            require(proc.wait(timeout=30) == 0, f'fixture failed: {log}')
            go_pass(log, 1, 'TestSidebarLive' if sentinel else 'TestSidebarDirectoryIntegration')


def live_fixture(a, tmp, env, name, package, key, report):
    # Same harness used by align-stock-directory. Extend only the watchdog.
    source = fixture(a.backend, '2026-12-15-paginate-stock-sidebar/integration/' + name + '.go.txt')
    report[name + '_fixture_sha256'] = digest(source)
    original = source.read_text()
    require(original.count('i < 900;') == 1, 'unexpected fixture loop')
    overlay = tmp / (name + '.json')
    go = tmp / (name + '.go')
    target = a.backend / package / 'sidebar_live_test.go'
    require(not target.exists(), 'refusing to replace a source test')
    go.write_text(original.replace('i < 900;', 'i < 52000;'))
    overlay.write_text(json.dumps({'Replace': {str(target): str(go)}}))
    args = ['go', 'test', '-count=1', '-timeout=90m', '-overlay', str(overlay), '-v',
            './' + package, '-run', '^TestSidebarLive$']
    pattern = r'^(127\.0\.0\.1:\d+)$' if key == 'rpc' else r'^(http://127\.0\.0\.1:\d+)$'
    return serving(a.out / (name + '-5266.log'), a.backend, dict(env, LIVE_DIR=str(tmp)),
                   args, tmp / key, pattern, tmp / 'stop')


def directory_probes(out, origin, live):
    opener = build_opener(ProxyHandler({}))
    probes = out / 'directory.jsonl'

    def read(params, status=200, server=origin):
        try:
            response = opener.open(server + '/api/v1/markets/securities?' + params, timeout=8)
        except HTTPError as err:
            response = err
        with response:
            body = json.load(response)
            require(response.status == status and body['code'] == (0 if status == 200 else 10001),
                    f'bad HTTP or business status: {params}')
            with probes.open('a') as log:
                print(json.dumps([server, params, status, body], ensure_ascii=False), file=log)
            return body.get('data') or {}

    def codes(data):
        return [r['stock_code'] for r in data['items']]

    for keyword, total in [('', 21), ('&keyword=002', 20)]:
        data = read('page=1&page_size=1&exchange=SZSE' + keyword)
        require(data['applied_exchange'] == 'SZSE' and codes(data) == ['002493']
                and data['total'] == total, 'first matching SZSE stock')
    require(codes(read('page=1&page_size=1')) == ['600232'], 'global ordering')
    query = 'page=1&page_size=10&keyword=60046'
    require(codes(read(query)) == ['600466', '600467', '600468'], 'unknown exchanges')
    for exchange in ('SSE', 'SZSE', 'BSE'):
        data = read(query + '&exchange=' + exchange)
        require(data['applied_exchange'] == exchange and codes(data) == [] and data['total'] == 0,
                'unknown exchange leaked')
    scope = 'page_size=9&exchange=SZSE&keyword=002'
    found = []
    for page, count in [(1, 9), (2, 9), (3, 2)]:
        data = read(scope + '&page=' + str(page))
        require(data['page'] == page and len(data['items']) == count and data['total'] == 20
                and data['applied_exchange'] == 'SZSE'
                and all(r['exchange'] == 'SZSE' for r in data['items']), 'wrong page or exchange')
        found.extend(codes(data))
    require(found == ['002493', '002654'] + ['002%03d' % i for i in range(1, 19)], 'page order')
    for i, step, status, j in [(0, -1, 'boundary', 0), (8, 1, 'found', 9),
                               (9, -1, 'found', 8), (19, 1, 'boundary', 19)]:
        data = read(f'{scope}&anchor_code={found[i]}&step={step}')
        require(data['location'] == dict(anchor_position=i + 1, status=status, position=j + 1)
                and codes(data)[j % 9] == found[j] and data['applied_exchange'] == 'SZSE',
                'wrong adjacent stock')
    data = read(scope + '&anchor_code=600232')
    require(data['location'] == dict(anchor_position=0, position=0, status='missing')
            and codes(data) == found[:9], 'foreign anchor')
    for exchange in ['', 'szse', 'XX', 'SSE&exchange=BSE']:
        read('page=1&page_size=10&exchange=' + exchange, 400)
        read('anchor_code=002493&page_size=9&exchange=' + exchange, 400)
    data = read('limit=15&exchange=XX')
    require(len(data['items']) == 15 and 'applied_exchange' not in data, 'legacy cursor')
    for page, expected in [(317, list(range(602844, 602853))), (586, [605265])]:
        data = read(f'page={page}&page_size=9', server=live)
        require(data['total'] == 5266 and data['page'] == page
                and codes(data) == list(map(str, expected)), 'large directory pagination')
    count = len(probes.read_text().splitlines())
    require(count == 26, 'missing probe')
    return count


def node(a, env, report, name, files, minimum, required=()):
    log = a.out / (name + '.log')
    text = run(log, a.frontend, env, ['node', '--test', '--test-reporter=tap',
               '--test-concurrency=1', *map(str, files)])
    counts = dict(re.findall(r'^# (tests|pass|fail|skipped|cancelled|todo) (\d+)$', text, re.M))
    require(int(counts.get('pass', '0')) >= minimum and counts['pass'] == counts['tests']
            and all(counts.get(k) == '0' for k in ('fail', 'cancelled', 'skipped', 'todo')),
            f'incomplete browser or unit tests: {log}')
    for title in required:
        require(re.search(r'^ok \d+ - ' + re.escape(title) + r'\s*$', text, re.M),
                f'missing live scenario: {title}')
    report[name] = int(counts['pass'])


def browser(names):
    return ['scripts/' + n + '.browser.mjs' for n in names.split()]


def integration(a, env, report):
    with postgres(a, env, report) as pg, tempfile.TemporaryDirectory() as work:
        tmp = Path(work).resolve()
        for name, params, minimum, required in [
            ('sidebar', ['./' + MARKET, './app/market/infrastructure/postgres', './' + HANDLER,
                         '-run', '^TestSidebar'], 16, ['TestSidebarDirectoryIntegration']),
            ('service', ['./app/market/application/market', './app/market/tests'], 39, []),
            ('adjacent', ['-tags', 'integration', './' + HANDLER, '-run',
                          '^(TestCommunityReactionsHTTP|TestPortfolioWorkflow)$'],
             2, ['TestCommunityReactionsHTTP', 'TestPortfolioWorkflow']),
        ]:
            log = a.out / (name + '.log')
            run(log, a.backend, pg, ['go', 'test', '-count=1', '-v', *params])
            report[name] = go_pass(log, minimum, *required)
        packages = ['interfaces/grpc', 'application/market', 'internal/logic', 'internal/server',
                    'infrastructure/postgres', 'pb', 'testdata']
        run(a.out / 'vet.log', a.backend, env,
            ['go', 'vet', *['./app/market/' + p for p in packages], './' + HANDLER])
        report['vet_packages'] = len(packages) + 1
        binary = tmp / 'handler.test'
        run(a.out / 'compile-fixture.log', a.backend, env,
            ['go', 'test', '-c', '-o', str(binary), './' + HANDLER])
        log = a.out / 'gateway-62.log'
        args = [str(binary), '-test.v', '-test.timeout=90m', '-test.run=^TestSidebarDirectoryIntegration$']
        with serving(log, a.backend / HANDLER, dict(pg, SIDEBAR_SERVE='1'), args, log,
                     r'SIDEBAR_ORIGIN=(http://127\.0\.0\.1:\d+)\s') as origin, \
             live_fixture(a, tmp, pg, 'market', MARKET, 'rpc', report) as rpc, \
             live_fixture(a, tmp, dict(pg, LIVE_RPC=rpc), 'gateway', HANDLER, 'http', report) as live:
            report['http_probes'] = directory_probes(a.out, origin, live)
            files = browser('stock-directory stock-navigation stock-sidebar stock-watchlist stock-scope')
            node(a, dict(env, SIDEBAR_ORIGIN=origin, SIDEBAR_LIVE=live), report, 'stock-browser',
                 files, 73, ['4.3 real Gateway, Market and database',
                             'live securities through gateway, market and postgres'])


class Static(SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send_head(self):
        path = urlsplit(self.path).path
        if path.startswith('/api/'):
            self.send_error(404)
            return
        if not path.startswith('/assets/') and not Path(self.translate_path(self.path)).is_file():
            self.path = '/index.html'
        return super().send_head()


SQL_PROBE = r"""
// Check the exact read-only probe before the historical write assertion.
// All other API calls retain their existing handlers and checks.
async function disabledSQL(page) {
  const base = process.env.QUANTLAB_BROWSER_URL;
  assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
  const events = [];
  await page.route(url => url.pathname.startsWith('/api/v1/admin/sql'), async route => {
    const req = route.request();
    const headers = await req.allHeaders();
    if (req.url() !== base + '/api/v1/admin/sql/access' || req.method() !== 'POST' ||
        req.postData() !== '{}' || headers['content-type'] !== 'application/json' ||
        headers['x-quantlab-control'] !== '1' || headers['origin'] !== base ||
        headers['authorization'] !== 'Bearer fixture' || 'x-sql-session' in headers ||
        'cookie' in headers) {
      events.push('unexpected SQL request');
      return route.abort();
    }
    events.push('access');
    return route.fulfill({status:200, headers:{'Cache-Control':'no-store'},
      json:{code:0,request_id:globalThis.crypto.randomUUID(),data:{enabled:false}}});
  });
  return async expected => {
    assert.deepEqual(events, Array(expected).fill('access'), 'one probe per authenticated page load');
    assert.equal(await page.locator('a[href="/admin/sql"]').count(), 0);
    console.log('SQL access disabled, valid POST count', events.length, 'no console link');
  };
}
"""


def guarded_copy(a, report, name, source, edits):
    original = source.read_text()
    report[name + '_fixture_sha256'] = digest(source)
    for anchor, replacement in edits:
        require(original.count(anchor) == 1, f'unexpected {name} fixture')
        original = original.replace(anchor, replacement)
    current = a.out / (name + '-sql-disabled.mjs')
    with current.open('x') as file:
        file.write(SQL_PROBE + original)
    report[name + '_copy_sha256'] = digest(current)
    return current


def navigation_fixture(a, report):
    nav = fixture(a.backend, '2026-12-30-fix-core-web-workflows/evidence/test/navigation-2.mjs')
    require(digest(nav) == '78304b3fb1b3d07ce0797b4161444a061fa2b841ed245559be529f475ff3765c',
            'unexpected navigation evidence')
    guard = '  t.after(async()=>{await p.close();assert.deepEqual(errors,[]);assert.deepEqual(writes,[]);});'
    before = '  const verifyAccess = await disabledSQL(p);\n  t.after(() => verifyAccess(1));\n'
    return guarded_copy(a, report, 'navigation', nav, [(guard, before + guard)])


def loading_fixture(a, report):
    scripts = a.frontend / 'scripts'
    entry = scripts / 'loading.browser.mjs'
    helper = scripts / 'research-fixture.browser.mjs'
    report['research_fixture_sha256'] = digest(helper)
    start = "check('chunk-retry', async ({ p, calls }) => {"
    reload = "  await p.getByRole('button', { name: '重新加载' }).click();"
    guard = "  assert.equal(calls.filter(call => call.method === 'POST').length, 0);"
    return guarded_copy(a, report, 'loading', entry, [
        ("'./research-fixture.browser.mjs'", json.dumps(helper.as_uri())),
        (start, start + '\n  const verifyAccess = await disabledSQL(p);'),
        (reload, '  await verifyAccess(1);\n' + reload),
        (guard, '  await verifyAccess(2);\n' + guard)])


def feedback_fixture(a, report):
    entry = a.frontend / 'scripts/screen-feedback.browser.mjs'
    dependency = "import { createRequire } from 'node:module';\n" + (
        "const { chromium } = createRequire(process.cwd() + '/package.json')('playwright');")
    close = '  t.after(() => page.close());'
    start = "  await page.goto('/formulas/screener' + query, { timeout: 25000 });"
    return guarded_copy(a, report, 'screen-feedback', entry, [
        ("import { chromium } from 'playwright';", dependency),
        ('async function save(page) {', 'async function save(page, invalid = false) {'),
        ("  await page.getByText('选股公式已保存', { exact: true }).first().waitFor();",
         '''  if (invalid) {
    await page.locator('.ant-message-error').filter({hasText:'MA 缺少第二个参数'}).waitFor();
    assert(await page.getByRole('dialog').isVisible());
    await page.getByRole('dialog').getByRole('button', {name:/取\\s*消/}).click();
  } else {
    await page.getByText('选股公式已保存', { exact: true }).first().waitFor();
  }'''),
        ('  await error.waitFor();\n  await save(page);',
         "  await error.waitFor();\n  await save(page, true);\n  assert.equal(calls.filter(c => c.path.endsWith('/formulas/library')).length, 0);"),
        ("  assert.equal(calls.filter((c) => c.path.endsWith('/formulas/library')).length, 2);",
         "  assert.deepEqual(calls.filter(c => c.path.endsWith('/formulas/library')).map(c => c.body.expression), ['C>O']);"),
        (close, "  let verifyAccess;\n  t.after(() => verifyAccess(1));\n" + close),
        (start, '  verifyAccess = await disabledSQL(page);\n' + start)])


def strategy_entry(a, env, report):
    # fix-core-web-workflows ran entry on the Vite development server (5296).
    # Preserve the original script, real mouse interaction and all seven tests.
    source = """import {createServer} from 'vite';
globalThis.__dirname = process.cwd();
const s = await createServer({configLoader:'runner',cacheDir:process.env.CACHE_PATH,
                              server:{host:'127.0.0.1',port:0}});
await s.listen();
console.log('TEST_ORIGIN=' + s.resolvedUrls.local[0]);
"""
    args = ['node', '--input-type=module', '-e', source]
    log = a.out / 'strategy-vite.log'
    with tempfile.TemporaryDirectory(dir=a.out, prefix='vite-cache-') as scratch, \
         process(log, a.frontend, dict(env, CACHE_PATH=scratch), args) as proc:
        for _ in range(600):
            match = re.search(r'^TEST_ORIGIN=(http://127\.0\.0\.1:\d+)/$', log.read_text(), re.M)
            require(proc.poll() is None, f'Vite startup failed: {log}')
            if match:
                break
            time.sleep(.1)
        else:
            raise RuntimeError(f'Vite startup timeout: {log}')
        report['strategy_server'] = 'Vite development, isolated cache'
        report['strategy_fixture_sha256'] = digest(a.frontend / 'scripts/strategy-entry.browser.mjs')
        node(a, dict(env, QUANTLAB_BROWSER_URL=match.group(1)), report, 'strategy-entry',
             browser('strategy-entry'), 7, ['picker'])


def web(a, env, report):
    scripts = a.frontend / 'scripts'
    unit = sorted(scripts.glob('stock-*.test.mjs')) + [
        scripts / (n + '.test.mjs') for n in ('screen-navigation', 'query-display', 'screen-session')]
    if a.core_web:
        # The base before the stock-directory delivery has no exchange filter.
        # All four new cases remain mandatory for the subsequent version.
        original = json.loads((Path(__file__).parent / 'candidates.json').read_text())
        data = json.loads((a.frontend.parent / 'logs' / 'exports.json').read_text())
        for i, root in enumerate((a.backend, a.frontend)):
            bound = data[original[i]['binding']['repo']]
            require(str(root) == bound['test'] and bound['commit'] == original[i]['commit'],
                    'not the pre-directory candidate')
        require(a.part == 'web' and not (scripts / 'stock-exchange.test.mjs').exists(),
                'only the original web suite applies to this baseline')
        report['baseline'] = 'core-web'
        node(a, env, report, 'stock-unit', unit, 25)
    else:
        require((scripts / 'stock-exchange.test.mjs').is_file(), 'missing exchange tests')
        node(a, env, report, 'stock-unit', unit, 29)
    strategy_entry(a, env, report)
    node(a, env, report, 'market-browser',
         browser('market-overview-date screen-return fund-rankings stock-data'), 46)
    nav = navigation_fixture(a, report)
    with ThreadingHTTPServer(('127.0.0.1', 0), partial(Static, directory=str(a.dist))) as server:
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            local = dict(env, QUANTLAB_BROWSER_URL=f'http://127.0.0.1:{server.server_port}')
            node(a, local, report, 'navigation', [nav], 9)
            node(a, local, report, 'loading', [loading_fixture(a, report)], 14)
            node(a, local, report, 'screen-feedback',
                 [feedback_fixture(a, report), *browser('screen-date')], 12)
            # A later, separately approved delivery can add these suites.
            extras = browser('formula-library-state not-found training-records research-language '
                             'metric-display strategy-version')
            report['second_feedback_in_export'] = any((a.frontend / f).exists() for f in extras)
            if report['second_feedback_in_export']:
                node(a, local, report, 'second-feedback', extras, len(extras))
        finally:
            server.shutdown()
            thread.join()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ('backend', 'frontend', 'out'):
        parser.add_argument('--' + name, required=True, type=Path)
    parser.add_argument('--dist', type=Path, help='default: FE-test/dist')
    parser.add_argument('--image', default='postgres:16-alpine')
    parser.add_argument('--part', choices=['all', 'web', 'live'], default='all')
    parser.add_argument('--core-web', action='store_true')
    a = parser.parse_args()
    os.umask(0o077)
    a.backend = a.backend.resolve(strict=True)
    a.frontend = a.frontend.resolve(strict=True)
    a.dist = (a.dist or a.frontend / 'dist').resolve()
    a.out = a.out.resolve()
    for root in (a.backend, a.frontend):
        require(not (root / '.git').exists() and root not in a.out.parents,
                'use independent test exports and a separate output directory')
    require((a.frontend / 'node_modules/playwright').is_dir(), 'install locked FE dependencies offline')
    if a.part != 'live':
        require((a.dist / 'index.html').is_file(), 'missing built frontend')
    if a.part != 'web':
        require((a.backend / HANDLER / 'sidebar_fixture_test.go').is_file(), 'missing BE directory fixture')
    env = {k: os.environ[k] for k in ('HOME', 'PATH', 'USER', 'TMPDIR', 'LANG', 'LC_ALL', 'GOPATH',
           'GOMODCACHE', 'GOCACHE', 'PLAYWRIGHT_BROWSERS_PATH') if k in os.environ}
    env.update(GOPROXY='off', GOSUMDB='off', GOTOOLCHAIN='local', GIN_MODE='release',
               GOTELEMETRY='off', npm_config_offline='true', NO_PROXY='127.0.0.1,localhost')
    locks = [a.backend / p for p in ['go.mod', 'go.sum', 'go.work', 'go.work.sum']]
    locks += [a.frontend / 'package-lock.json']
    hashes = {str(path): digest(path) for path in locks}
    report = dict(part=a.part, backend=str(a.backend), frontend=str(a.frontend), dist=str(a.dist),
                  locks=hashes, script=digest(Path(__file__)), started=time.time())
    if a.part != 'live':
        report['index_sha256'] = digest(a.dist / 'index.html')
    a.out.mkdir()
    (a.out / 'inputs.json').write_text(json.dumps(report, indent=2) + '\n')
    if a.part != 'live':
        web(a, env, report)
    if a.part != 'web':
        integration(a, env, report)
    require(hashes == {str(path): digest(path) for path in locks}, 'dependency lock drift')
    report.update(finished=time.time(), complete_full_run=a.part == 'all')
    (a.out / 'results.json').write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps(report, indent=2))


if __name__ == '__main__':
    main()
