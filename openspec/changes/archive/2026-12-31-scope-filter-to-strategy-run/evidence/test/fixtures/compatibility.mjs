import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';
const { check, tdx } = await import(pathToFileURL(process.cwd() + '/scripts/research-fixture.browser.mjs'));
check('current workbench exposes DSL search and validation', async ({ p, btn, state }) => {
  await p.goto('/strategies/new');
  await p.getByRole('heading', { name: '策略研究工作台' }).waitFor();
  state.invalid = true;
  await p.locator('.cm-content').first().fill('REFX(C,1)');
  await p
    .getByText(/前视函数 REFX 不可用|错误表达式/)
    .first()
    .waitFor();
  await btn('函数参考').click();
  await p.getByRole('region', { name: 'DSL 参考' }).waitFor();
  await p.getByRole('textbox', { name: '按函数名搜索' }).fill('MA');
});
check('stable enabled action contrast and A B A requires re-screen', async ({ p, btn, see }) => {
  const manual = Array.from({ length: 1000 }, (_, i) => String(600000 + i)).join(',');
  await p.goto('/formulas/screener?stocks=' + manual);
  const start = btn('开始选股');
  await start.waitFor();
  await p.waitForFunction(() => document.querySelector('button[aria-label="开始选股"]:enabled'));
  await start.evaluate(async (b) => {
    await Promise.allSettled(b.getAnimations().map((x) => x.finished));
  });
  const ratios = await p
    .locator('.research-page .ant-btn-primary:visible,.research-page .research-actions [role=status]')
    .evaluateAll((nodes) =>
      nodes.map((node) => {
        const lum = (rgb) =>
          rgb
            .match(/[\d.]+/g)
            .slice(0, 3)
            .reduce((acc, v, i) => {
              const x = Number(v) / 255;
              return (
                acc + [0.2126, 0.7152, 0.0722][i] * (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4)
              );
            }, 0);
        let el = node;
        while (el.parentElement && getComputedStyle(el).backgroundColor === 'rgba(0, 0, 0, 0)')
          el = el.parentElement;
        const a = lum(getComputedStyle(el).backgroundColor),
          b = lum(getComputedStyle(node).color);
        return [node.textContent, (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)];
      }),
    );
  console.log('enabled ratios', ratios);
  assert(ratios.length >= 2 && ratios.every((x) => x[1] >= 4.5));
  await start.click();
  await see('样本0');
  const add = p.getByRole('button', { name: /全部加入自选/ });
  assert(await add.isEnabled());
  const input = p.locator('textarea').first();
  const value = await input.inputValue();
  assert.equal(value.match(/\d{6}/g).length, 1000);
  await input.fill(value.slice(7));
  await see(/已修改/);
  assert(await add.isDisabled());
  await input.fill(value);
  assert(await add.isDisabled());
  await start.click();
  await see('执行完成');
  assert(await add.isEnabled());
});
check('403 hides account data in mixed view but still lists shared rows', async ({ p, btn, see }) => {
  const same = { rule_type: 'stock_select', name: '同名', id: '1', formula_profile: tdx, expression: 'C>2' };
  await p.addInitScript((f) => {
    localStorage.setItem('quantlab-formulas', JSON.stringify({ version: 0, state: { formulas: [f] } }));
    localStorage.setItem('ql-formula-drafts-71', JSON.stringify([{ ...f, expression: 'C>3' }]));
  }, same);
  let denied = false;
  await p.route('**/api/v1/formulas/library**', (r) =>
    denied
      ? r.fulfill({ status: 403, json: { message: '拒绝' } })
      : r.fulfill({ json: { code: 0, data: { total: 1, items: [{ ...same, expression: 'C>4' }] } } }),
  );
  await p.goto('/formulas');
  await see('3 个公式');
  denied = true;
  await btn('选股').click();
  await see(/无权读取云端公式/);
  assert.deepEqual(await p.locator('article.entry code').allTextContents(), ['C>2']);
  denied = false;
  await btn('重试').click();
  await see('3 个公式');
  assert.deepEqual((await p.locator('article.entry code').allTextContents()).sort(), ['C>2', 'C>3', 'C>4']);
});
