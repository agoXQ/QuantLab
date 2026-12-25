import assert from 'node:assert/strict'
const { chromium } = await import(process.env.PLAYWRIGHT_PATH || 'playwright')
const main = process.env.TEST_ORIGIN
const child = main.replace('://', '://grafana.')
const b = await chromium.launch({ args: ['--no-proxy-server'] })
try {
  const p = await (await b.newContext({ ignoreHTTPSErrors: true })).newPage()
  p.setDefaultTimeout(13000)
  p.on('request', (r) => {
    if (r.url().endsWith('/_ql/exchange'))
      console.log('origin', r.headers().origin, main)
  })
  p.on('response', (r) => {
    if (r.status() >= 400)
      console.log(r.status(), new URL(r.url()).pathname.slice(0, 90))
  })
  await p.goto(main + '/fixture')
  const bearer = await p.locator('body').innerText()
  assert(bearer.startsWith('ey'), 'fixture unavailable')
  await p.evaluate(
    (token) =>
      localStorage.setItem(
        'quantlab-auth',
        JSON.stringify({
          state: {
            userId: 7,
            accessToken: token,
            refreshToken: 'demo',
            isAuthenticated: true,
          },
          version: 0,
        }),
      ),
    bearer,
  )
  for(const role of ['ordinary','viewer']){
    assert.ok((await p.request.get(main+'/fixture?role='+role)).ok())
    const denied=await p.request.post(main+'/api/v1/admin/grafana/tickets',{
      headers:{Authorization:'Bearer '+bearer,Origin:main,'X-QuantLab-Control':'1'},data:{mode:'embed'}
    })
    assert.equal(denied.status(),403)
    for(const path of ['/api/dashboards/uid/quantlab-database','/api/dashboards/uid/quantlab-backtests','/api/ds/query','/d/quantlab-backtests/']){
      const response=await p.request.get(child+path)
      assert.ok([401,403].includes(response.status()),role+' '+path+' '+response.status())
    }
  }
  await p.request.get(main+'/fixture?role=editor')
  const q = await p.context().newPage()
  await q.setExtraHTTPHeaders({
    'X-WEBAUTH-USER': 'quantlab-ops',
    'X-Grafana-Org-Id': '1',
  })
  assert.equal((await q.goto(child + '/api/user')).status(), 401)
  const navigation = p.waitForEvent('framenavigated', {
    predicate: (f) => f.url().startsWith(child + '/d/'),
  })
  await p.goto(main + '/admin/grafana')
  const f = await navigation
  async function api(path, data, expected = [200], frame = f) {
    const [code, result] = await frame.evaluate(
      async ({ path, data, child }) => {
        const r = await fetch(child + '/api/' + path, {
          method: data ? 'POST' : 'GET',
          body: data ? JSON.stringify(data) : undefined,
          headers: {
            'Content-Type': 'application/json',
            'X-WEBAUTH-USER': 'quantlab-ops',
            'X-Grafana-Org-Id': '1',
          },
        })
        return [r.status, await r.json().catch(() => ({}))]
      },
      { path, data, child },
    )
    assert(
      expected.includes(code),
      path + ' ' + code + ' ' + String(result.message).slice(0, 110),
    )
    return result
  }
  const u = await api('user')
  console.log('native', u.login, u.orgId)
  assert.equal(u.login, 'ql-ops-7')
  assert.equal(u.orgId, 2)
  assert.equal((await api('user/orgs')).length, 1)
  assert.equal(
    (
      await p.request.post(child + '/api/dashboards/db', {
        headers: { Origin: main },
        data: {},
      })
    ).status(),
    403,
  )
  assert.equal((await p.request.get(child + '/api/live/ws')).status(), 403)
  assert.equal(
    (await p.request.get(child + '/api/v1/provisioning/alert-rules')).status(),
    403,
  )
  const page = await p.request.get(child + '/d/quantlab-logs')
  assert(
    page
      .headers()
      ['content-security-policy'].includes('frame-ancestors ' + main),
  )
  assert(!page.headers()['set-cookie'])
  await api('admin/settings', null, [403])
  await api('user/using/1', {}, [403])
  const board = (await api('dashboards/uid/quantlab-backtests')).dashboard
  assert.equal(board.title, 'QuantLab 回测任务')
  assert.equal(board.panels.length, 21)
  assert.equal(board.refresh, '30s')
  const logPanel=board.panels.find(p=>p.datasource?.uid==='quantlab-loki')
  const end=Date.now()+1000
  const log=await api('ds/query',{from:String(end-600000),to:String(end),queries:[{
    ...logPanel.targets[0],queryType:'range',maxLines:20,intervalMs:1000,maxDataPoints:500
  }]})
  const frames=JSON.stringify(log.results.A.frames)
  assert.ok(frames?.includes('00000000-1234-4567-8900-000000000007'),'diagnostic absent')
  assert.ok(!frames.includes('sentinel_secret_token'),'raw diagnostic text leaked')
  console.log('PASS diagnostic log projection')
  assert.equal((await api('dashboards/uid/quantlab-tasks')).dashboard.uid, 'quantlab-tasks')
  const dbBoard=(await api('dashboards/uid/quantlab-database')).dashboard
  assert.equal(dbBoard.panels.length,5)
  assert.ok(dbBoard.panels.every(p=>p.datasource.uid==='quantlab-database'))
  assert.equal((await api('datasources/uid/quantlab-database')).name,'QuantLab Database')
  const uid = 'ql-copy'
  if (process.argv[2]) {
    assert.equal(
      (await api('dashboards/uid/' + uid)).dashboard.title,
      'Isolation copy',
    )
    await p.request.get(main+'/fixture?role=viewer')
    await api('dashboards/uid/quantlab-backtests',null,[401,403])
    await api('ds/query',{queries:[]},[401,403])
    await p.request.get(main+'/fixture?role=editor')
    console.log('PASS persisted and revoked')
  } else {
    const { dashboard } = await api('dashboards/uid/quantlab-logs')
    await api('dashboards/db', { dashboard, overwrite: true }, [400, 403, 412])
    await api('dashboards/db', {
      dashboard: {
        ...dashboard,
        id: null,
        uid,
        title: 'Isolation copy',
        version: 0,
      },
    })
    await api('dashboards/db', {
      dashboard: {
        title: 'New dashboard',
        uid: 'ql-new',
        panels: [],
        schemaVersion: 39,
      },
    })
    for (const [type, expr] of [
      ['prometheus', 'vector(1)'],
      ['loki', '{job="synthetic"}'],
    ]) {
      const r = await api('ds/query', {
        from: String(Date.now() - 60000),
        to: String(Date.now()),
        queries: [
          {
            refId: 'A',
            datasource: { uid: 'quantlab-' + type, type },
            expr,
            queryType: 'range',
            maxDataPoints: 100,
            intervalMs: 1000,
          },
        ],
      })
      assert(!r.results.A.error, r.results.A.error)
    }
    const times = await f.evaluate(async () => {
      const a = []
      for (let i = 0; i < 100; i++) {
        const t = performance.now()
        const r = await fetch('/_ql/status')
        if (r.status !== 204) throw Error(String(r.status))
        a.push(performance.now() - t)
      }
      return a.sort((a, b) => a - b)
    })
    console.log('100 checks p50/p95 ms', times[49], times[94])
    assert(times[94] < 200)
    const [win] = await Promise.all([
      p.waitForEvent('popup'),
      p.getByText('新窗口打开').click(),
    ])
    await win.waitForURL(child + '/d/**')
    assert.equal((await api('user', null, [200], win)).login, 'ql-ops-7')
    await p.evaluate(() => {
      localStorage.removeItem('quantlab-auth')
      dispatchEvent(new StorageEvent('storage', { key: 'quantlab-auth' }))
    })
    await p.waitForURL('**/login**')
    await p.waitForTimeout(300)
    await api('user', null, [401], win)
    await api('dashboards/uid/quantlab-backtests', null, [401], win)
    console.log('PASS native stack')
  }
} finally {
  await b.close()
}
