// Redirect only the screenshots written to /tmp by the original workspace tests.
const path = require('node:path');
const { chromium } = require(path.join(process.cwd(), 'node_modules/playwright'));
const launch = chromium.launch.bind(chromium);
chromium.launch = async options => {
  const browser = await launch(options);
  const newPage = browser.newPage.bind(browser);
  browser.newPage = async options => {
    const page = await newPage(options);
    const screenshot = page.screenshot.bind(page);
    page.screenshot = opts => screenshot({
      ...opts,
      path: path.join(__dirname, (process.argv[2] || 'default') + '-' + path.basename(opts.path)),
    });
    return page;
  };
  return browser;
};
