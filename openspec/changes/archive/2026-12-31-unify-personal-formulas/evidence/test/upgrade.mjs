import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { pathToFileURL } from 'node:url';
const root = process.cwd(),
  req = createRequire(root + '/package.json');
const { check, tdx } = await import(pathToFileURL(root + '/scripts/research-fixture.browser.mjs'));
const sha = (x) => createHash('sha256').update(JSON.stringify(x)).digest('hex');
const legacy = 'quantlab-formulas',
  draft = 'ql-formula-drafts-71';
const old = execFileSync(
  'git',
  ['-C', process.env.SOURCE, 'show', '926455abf8874c4606466f4b774c7cb6608ce57d:src/store/formula.ts'],
  { encoding: 'utf8' },
);
const script = req('esbuild').buildSync({
  stdin: { contents: old, resolveDir: root, loader: 'ts' },
  alias: { '@': root + '/src' },
  format: 'iife',
  globalName: 'previous',
  bundle: true,
  write: false,
}).outputFiles[0].text;
const name = '旧版同名',
  defs = [
    ['stock_select', '选股', 'C>101'],
    ['buy_rule', '买入', 'C>102'],
    ['sell_rule', '卖出', 'C<103'],
    ['position_rule', '仓位', '0.14'],
    ['rebalance_rule', '调仓', 'C>105'],
    ['risk_rule', '风险', 'C<106'],
    ['ranking_rule', '排序', 'C+107'],
  ];
const formula = (id, expression) => ({
  name,
  expression,
  id,
  visibility: 1,
  rule_type: 'stock_select',
  description: '云端原文',
  owner_id: 71,
  formula_profile: tdx,
  created_at: 100,
  updated_at: 200,
});
const records = Array.from({ length: 5 }, (_, i) => formula(11 + i, 'C>' + (201 + i)));
const T = { ...formula('temp-71', 'C>111'), description: '暂存原文' };
const snap = async (p) =>
  p.evaluate(([a, b]) => [localStorage.getItem(a), localStorage.getItem(b)], [legacy, draft]);
const entry = (p, v) => p.locator('article.entry').filter({ has: p.getByText(v, { exact: true }) });
const menu = (p) => p.locator('.ant-select-dropdown:visible:not(.ant-slide-up)');
async function setup(p) {
  const writes = [],
    cloud = structuredClone(records),
    trainings = [];
  await p.route('**/api/v1/**', async (r) => {
    const request = r.request(),
      u = new URL(request.url()),
      path = u.pathname;
    if (request.method() !== 'GET') writes.push([request.method(), path]);
    if (path.endsWith('/trainings') && request.method() === 'POST') {
      trainings.push(request.postDataJSON());
      return r.fulfill({ status: 422, json: { message: '隔离训练，仅检查请求' } });
    }
    if (path.endsWith('/formulas/library') && request.method() === 'GET') {
      const q = u.searchParams,
        start = Number(q.get('offset')),
        data = cloud.filter(
          (f) =>
            f.name.includes(q.get('q') || '') && (!q.get('rule_type') || f.rule_type === q.get('rule_type')),
        );
      return r.fulfill({
        json: {
          code: 0,
          data: { items: data.slice(start, start + Number(q.get('limit'))), total: data.length },
        },
      });
    }
    return r.fallback();
  });
  await p.route('**/fixture.html', (r) =>
    r.fulfill({ contentType: 'text/html', body: '<title>isolated</title>' }),
  );
  await p.goto('/fixture.html');
  await p.addScriptTag({ content: script });
  await p.evaluate(
    ({ name, defs, tdx, T, draft }) => {
      const store = window.previous.useFormulaStore.getState();
      for (const [rule_type, label, expression] of defs)
        store.add({
          name: label === '选股' ? name : '旧' + label,
          rule_type,
          description: '旧版样本 ' + label,
          expression,
          formula_profile: tdx,
        });
      store.add({ name: '缺口径', rule_type: 'stock_select', expression: 'C>108', description: '旧格式' });
      store.update('seed-price-volume', { name: '改写示例', expression: 'C>109' });
      localStorage.setItem(draft, JSON.stringify([T]));
    },
    { name, defs, tdx, T, draft },
  );
  const before = await snap(p);
  await p.addInitScript(
    ({ legacy, draft }) => {
      const set = Storage.prototype.setItem;
      window.written = [];
      Storage.prototype.setItem = function (k, v) {
        if ([legacy, draft].includes(k)) window.written.push(k);
        return set.call(this, k, v);
      };
    },
    { legacy, draft },
  );
  return { writes, cloud, trainings, before };
}
async function list(p, btn) {
  await p.goto('/formulas');
  await btn('本地').click();
  await p.getByText('10 个公式', { exact: true }).waitFor();
  const values = [];
  for (let i = 0; i < 2; i++) {
    const page = await p.locator('article.entry code').allTextContents();
    assert.equal(page.length, 5);
    values.push(...page);
    if (!i) await btn('下一页').first().click();
  }
  assert.deepEqual(values.sort(), [...defs.map((x) => x[2]), 'C>108', 'C>109', 'C>111'].sort());
  assert.deepEqual(await p.evaluate(() => window.written), []);
}
check('upgrade: seven rule types, edited seed, missing profile and draft survive', async ({ p, btn }) => {
  const { writes, before } = await setup(p);
  await list(p, btn);
  await p.reload();
  await p.getByText('15 个公式', { exact: true }).waitFor();
  assert.deepEqual(await snap(p), before);
  assert.deepEqual(await p.evaluate(() => window.written), []);
  await list(p, btn);
  for (const [, label, expr] of defs) {
    await btn(label).first().click();
    await entry(p, expr).waitFor();
    assert.match(await entry(p, expr).innerText(), /本机共享/);
  }
  assert.deepEqual(await snap(p), before);
  assert.deepEqual(writes, []);
  console.log(
    '10 local records, 5 cloud records, 4 unmodified seeds separate, raw storage before/after',
    sha(before),
    sha(await snap(p)),
  );
});
async function train(p, btn, expr, absent = []) {
  await p.goto('/trainings');
  await btn('自定义设置').click();
  const input = p.getByRole('combobox', { name: '选择选股公式' });
  await input.click();
  await input.fill(name);
  await menu(p).locator('.ant-select-item-option').filter({ hasText: 'C>201' }).waitFor();
  for (const x of absent)
    assert.equal(await menu(p).locator('.ant-select-item-option').filter({ hasText: x }).count(), 0);
  await input.fill(expr);
  await menu(p).locator('.ant-select-item-option').filter({ hasText: expr }).click();
  const sent = p.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/trainings'));
  await p.getByText('查找可练习的行情', { exact: true }).click();
  const body = (await sent).postDataJSON();
  assert.equal(body.formula_text, expr);
  assert.equal(body.formula_id, undefined);
  assert.equal(body.formulaKey, undefined);
}
check('upgrade: load exact shared and draft expressions in screener and sandbox', async ({ p }) => {
  const { before } = await setup(p);
  for (const [url, placeholder] of [
    ['/formulas/screener', '从公式库加载选股公式'],
    ['/formulas/sandbox', '选择已保存的公式…'],
  ]) {
    for (const expr of url.endsWith('sandbox')
      ? [...defs.map((x) => x[2]), 'C>111', 'C>108', 'C>109']
      : ['C>101', 'C>111']) {
      await p.goto(url);
      await p.locator('.ant-select').filter({ hasText: placeholder }).first().click();
      await menu(p).waitFor();
      const option = menu(p).locator('.ant-select-item-option').filter({ hasText: expr });
      for (let i = 0; i < 8 && !(await option.count()); i++) {
        await menu(p).hover();
        await p.mouse.wheel(0, 150);
        await p.waitForTimeout(150);
      }
      console.log(
        'choose',
        url,
        expr,
        (await menu(p).innerText()).split('\n').filter((x) => x.includes(expr)),
      );
      await option.click();
      await p.locator('.cm-content').filter({ hasText: expr }).first().waitFor();
    }
  }
  assert.deepEqual(await snap(p), before);
});
check('upgrade: remove both local namesakes and reuse cloud original', async ({ p, btn }) => {
  const { writes, cloud, before, trainings } = await setup(p);
  const original = JSON.parse(before[0]);
  const absent = [];
  for (const [expr, label] of [
    ['C>101', '本机共享'],
    ['C>111', '本机暂存'],
  ]) {
    await train(p, btn, expr, absent);
    await p.goto('/formulas');
    await btn('本地').click();
    await p.getByPlaceholder('搜索公式名称、表达式').fill(name);
    await entry(p, expr).getByLabel('删除公式').click();
    const panel = p.locator('.ant-popconfirm:visible');
    const text = await panel.innerText();
    for (const field of [name, label, expr]) assert(text.includes(field), text);
    if (!absent.length) assert.match(text, /其他账号/);
    await panel.locator('.ant-btn-primary').click();
    await entry(p, expr).waitFor({ state: 'hidden' });
    absent.push(expr);
    await p.reload();
    await entry(p, 'C>201').waitFor();
    const [s, t] = await snap(p);
    assert.deepEqual(JSON.parse(s), {
      ...original,
      state: { ...original.state, formulas: original.state.formulas.filter((x) => x.expression !== 'C>101') },
    });
    assert.deepEqual(JSON.parse(t), absent.length === 1 ? [T] : []);
    assert.deepEqual(cloud, records);
    await train(p, btn, 'C>201', absent);
  }
  assert.deepEqual(
    writes.filter((x) => !x[1].endsWith('/trainings')),
    [],
  );
  assert.deepEqual(
    trainings.map((t) => t.formula_text),
    ['C>101', 'C>201', 'C>111', 'C>201'],
  );
  console.log(
    'cloud SHA-256 before/after',
    sha(records),
    sha(cloud),
    'writes',
    writes,
    'requests',
    trainings.map((t) => t.formula_text),
  );
});

check('upgrade: editor preview and replace preserve the old expression', async ({ p, btn }) => {
  const { before } = await setup(p);
  await p.goto('/strategies/new?blank=upgrade');
  await p.locator('#title').fill('纯本地预览');
  for (const expr of ['C>101', 'C>111']) {
    await p.locator('.wb-preview[title="' + expr + '"]').click();
    await p.locator('.ant-modal:visible pre').filter({ hasText: expr }).waitFor();
    await btn('替换当前规则').click();
    await p.locator('.cm-content').filter({ hasText: expr }).first().waitFor();
  }
  assert.deepEqual(await snap(p), before);
});

check('library service: same ID, name and text deletion keeps cloud revision intact', async ({ p, btn }) => {
  const { spawn } = await import('node:child_process');
  const { once } = await import('node:events');
  const child = spawn(process.env.FIXTURE, [], { stdio: ['ignore', 'pipe', 'inherit'] });
  try {
    const endpoint = String((await once(child.stdout, 'data'))[0]).trim();
    assert.match(endpoint, /^http:\/\/127\.0\.0\.1:\d+$/);
    const base = endpoint + '/api/v1/formulas/library';
    for (let i = 0; i < 5; i++) {
      const response = await fetch(base, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          name: i ? '其他' + i : name,
          rule_type: 'stock_select',
          expression: 'C>' + (201 + i),
          formula_profile: tdx,
          visibility: 1,
        }),
      });
      assert.equal(response.status, 201, await response.text());
    }
    const read = async () =>
      Promise.all(
        ['?scope=mine&limit=5', '/1'].map(async (suffix) => {
          const r = await fetch(base + suffix);
          assert.equal(r.status, 200);
          return r.json();
        }),
      );
    const before = await read();
    assert.equal(before[0].total, 5);
    assert.equal(before[1].formula.expression, 'C>201');
    assert.equal(before[1].formula.visibility, 1);
    const { trainings } = await setup(p);
    const writes = [];
    await p.route('**/api/v1/formulas/library**', async (r) => {
      const req = r.request(),
        u = new URL(req.url());
      if (req.method() !== 'GET') writes.push([req.method(), u.pathname]);
      const response = await fetch(endpoint + u.pathname + u.search, {
        method: req.method(),
        body: req.postData() ?? undefined,
      });
      if (response.status === 204) return r.fulfill({ status: 204 });
      return r.fulfill({ status: response.status, json: { code: 0, data: await response.json() } });
    });
    await p.evaluate(
      ({ legacy, draft, cloud }) => {
        const obj = JSON.parse(localStorage.getItem(legacy));
        const f = obj.state.formulas.find((x) => x.expression === 'C>101');
        Object.assign(f, { id: '1', name: cloud.name, expression: cloud.expression });
        localStorage.setItem(legacy, JSON.stringify(obj));
        localStorage.setItem(draft, JSON.stringify([{ ...f, id: '1' }]));
      },
      { legacy, draft, cloud: before[1].formula },
    );
    for (const label of ['本机共享', '本机暂存']) {
      await p.goto('/formulas');
      await btn('本地').click();
      await p.getByPlaceholder('搜索公式名称、表达式').fill(name);
      await entry(p, 'C>201').filter({ hasText: label }).getByLabel('删除公式').click();
      await p.locator('.ant-popconfirm:visible .ant-btn-primary').click();
      await entry(p, 'C>201').filter({ hasText: label }).waitFor({ state: 'hidden' });
      assert.deepEqual(await read(), before);
      assert.deepEqual(writes, []);
      await p.reload();
      await btn('云端').click();
      await entry(p, 'C>201').filter({ hasText: '私有' }).waitFor();
    }
    await train(p, btn, 'C>201');
    assert.equal(trainings[0].formula_text, 'C>201');
    assert.deepEqual(writes, []);
    console.log(
      '5 server rows + cloud detail before/after',
      sha(before),
      sha(await read()),
      'formula writes from browser',
      writes,
    );
  } finally {
    child.kill();
  }
});

check('evaluation: same-name old selections produce opposite outcomes at close 105', async ({ p, btn }) => {
  const { spawn } = await import('node:child_process');
  const { once } = await import('node:events');
  const child = spawn(process.env.FIXTURE, [], { stdio: ['ignore', 'pipe', 'inherit'] });
  try {
    const endpoint = String((await once(child.stdout, 'data'))[0]).trim();
    assert.match(endpoint, /^http:\/\/127\.0\.0\.1:\d+$/);
    const { before } = await setup(p);
    await p.route('**/api/v1/markets/securities**', (r) =>
      r.fulfill({
        json: { code: 0, data: { items: [{ stock_code: '600001.SH', stock_name: '样本证券' }] } },
      }),
    );
    await p.route('**/api/v1/formulas/evaluate', async (r) => {
      const result = await fetch(endpoint + '/api/v1/formulas/evaluate', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: r.request().postData(),
      });
      await r.fulfill({ status: result.status, json: { code: 0, data: await result.json() } });
    });
    for (const expr of ['C>101', 'C>111', 'C>108', 'C>109']) {
      await p.goto('/formulas/sandbox');
      await p.locator('.ant-select').filter({ hasText: '选择已保存的公式…' }).first().click();
      await menu(p).waitFor();
      const option = menu(p).locator('.ant-select-item-option').filter({ hasText: expr });
      for (let i = 0; i < 8 && !(await option.count()); i++) {
        await menu(p).hover();
        await p.mouse.wheel(0, 150);
        await p.waitForTimeout(150);
      }
      await option.click();
      await p.getByRole('combobox', { name: '搜索股票代码或名称' }).click();
      await p.getByText('600001.SH 样本证券', { exact: true }).click();
      await p.keyboard.press('Escape');
      const sent = p.waitForResponse((r) => r.url().endsWith('/formulas/evaluate'));
      await p.getByRole('button', { name: '执行试算' }).click();
      const response = await sent,
        data = (await response.json()).data;
      console.log('engine', expr, response.status(), data);
      assert.equal(response.request().postDataJSON().formula, expr);
      assert.equal(response.status(), 200);
      assert.equal(data.plan_type, 'FILTER');
      assert.deepEqual(data.selection ?? [], expr === 'C>101' ? ['600001.SH'] : []);
      await p.getByRole('region', { name: '试算结果' }).waitFor();
    }
    assert.deepEqual(await snap(p), before);
  } finally {
    child.kill();
  }
});

check(
  'save as: reject invalid and duplicate writes; keep shared original on private retry',
  async ({ p, btn, state }) => {
    const { before, writes } = await setup(p);
    let reject = true;
    const saves = [];
    await p.route('**/api/v1/formulas/library**', async (r) => {
      if (r.request().method() !== 'POST') return r.fallback();
      const body = r.request().postDataJSON();
      saves.push(body);
      if (reject) return r.fulfill({ status: 409, json: { code: 409, message: '名称重复，请重命名' } });
      return r.fulfill({
        json: { code: 0, data: { formula: { ...body, id: 99, owner_id: 71, visibility: 1 } } },
      });
    });
    await p.goto('/formulas');
    await btn('本地').click();
    await p.getByPlaceholder('搜索公式名称、表达式').fill(name);
    await entry(p, 'C>101').getByText('另存到我的云端').click();
    const modal = p.locator('.ant-modal:visible'),
      save = modal.locator('.ant-modal-footer .ant-btn-primary');
    assert.equal(saves.length, 0);
    state.invalid = true;
    await save.click();
    await p
      .getByText(/错误表达式/)
      .first()
      .waitFor();
    assert.equal(saves.length, 0);
    state.invalid = false;
    await save.click();
    await p
      .getByText(/名称重复/)
      .first()
      .waitFor();
    assert.equal(saves.length, 1);
    assert.deepEqual(await snap(p), before);
    reject = false;
    await modal.locator('input').first().fill('新副本');
    await save.evaluate((b) => {
      b.click();
      b.click();
    });
    await modal.waitFor({ state: 'hidden' });
    assert.equal(saves.length, 2);
    assert.equal(saves[1].name, '新副本');
    assert.equal(saves[1].expression, 'C>101');
    assert.equal(saves[1].id, undefined);
    assert.equal(saves[1].visibility ?? 1, 1);
    assert.deepEqual(await snap(p), before);
    assert.deepEqual(
      writes.filter((x) => x[0] === 'DELETE'),
      [],
    );
  },
);
check('corrupt and ambiguous legacy identifiers stay readable and cannot be deleted', async ({ p, btn }) => {
  const { writes } = await setup(p);
  const raw = JSON.stringify({
    version: 0,
    state: {
      formulas: [
        { ...T, id: 'same', expression: 'C>10' },
        { ...T, id: 'same', expression: 'C>20' },
        { ...T, id: undefined, expression: 'C>30' },
      ],
    },
  });
  await p.evaluate(([k, v]) => localStorage.setItem(k, v), [legacy, raw]);
  await p.goto('/formulas');
  await btn('本地').click();
  for (const expr of ['C>10', 'C>20', 'C>30']) {
    await entry(p, expr).getByLabel('删除公式').click();
    await p.locator('.ant-popconfirm:visible .ant-btn-primary').click();
    await p
      .getByText(/无法唯一识别/)
      .first()
      .waitFor();
    await p.locator('.ant-popconfirm:visible').waitFor({ state: 'hidden' });
    await entry(p, expr).waitFor();
    assert.equal((await snap(p))[0], raw);
  }
  assert.deepEqual(writes, []);
  assert.deepEqual(await p.evaluate(() => window.written), []);
});
