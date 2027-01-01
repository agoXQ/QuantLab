import {createRequire} from 'node:module';const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
import assert from 'node:assert/strict';
const baseURL = process.env.COMMUNITY_BASE_URL || 'http://127.0.0.1:5198';
assert.match(baseURL, /^http:\/\/127\.0\.0\.1:\d+$/);
const browser = await chromium.launch();
const page = await browser.newPage({baseURL,viewport:{width:360,height:780}});
const tags = ['趋势','均线','回调'];
const content = {id:42, author_id:2, author:{name:'南风'}, content_type:'formula',title:'多行公式',summary:'CLOSE>0\nAND VOL>0', tags};
await page.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{isAuthenticated:true,userId:1,accessToken:'fixture'},version:0})));
await page.route('**/api/v1/**', r=>{
 const path = new URL(r.request().url()).pathname;
 const data = path.endsWith('/contents/42') ? {content} : path.endsWith('/feed')?{items:[{content}]}:{items:[]};
 return r.fulfill({json:{code:0,data}});
});
page.setDefaultTimeout(6000);
try {
 await page.goto('/community?board=formula');
 await page.getByText('多行公式').click();
 await page.getByRole('heading',{name:'多行公式'}).waitFor();
 assert.deepEqual(await page.locator('.ant-tag').allTextContents(),['公式',...tags]);
 await page.getByRole('button',{name:/返回社区/}).click();
 await page.getByText('发布内容',{exact:true}).click();
 const modal=page.getByRole('dialog');
 await modal.getByText('讨论主题',{exact:false}).first().waitFor();
 await modal.getByRole('combobox').last().click();
 for(const tag of tags)await page.locator('.ant-select-dropdown:visible .ant-select-item-option-content').getByText(tag,{exact:true}).or(page.locator('.ant-select-dropdown:visible .ant-select-item-option-content').filter({hasText:tag})).first().click();
 await modal.getByText(/已选满|已达上限/).waitFor();
 assert.equal(await modal.locator('.ant-select-selection-item-content').count(),3);
 console.log('three tags match detail, selection limit and notice OK');
} finally {await browser.close()}
