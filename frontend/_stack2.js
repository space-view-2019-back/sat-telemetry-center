// 探查错误的真实来源：捕获 page error stack
const puppeteer = require('puppeteer-core');

(async () => {
  const browser = await puppeteer.launch({
    executablePath: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    headless: 'new',
    args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage'],
  });
  const page = await browser.newPage();

  page.on('console', (m) => console.log(`[browser ${m.type()}] ${m.text()}`));
  page.on('pageerror', (e) => console.log(`[PAGE_ERROR]\n  message: ${e.message}\n  stack: ${e.stack}\n  name: ${e.name}`));

  try {
    await page.goto('http://localhost:8000/login', { waitUntil: 'domcontentloaded', timeout: 30000 });
  } catch (e) {
    console.log('NAV_ERR', e.message);
  }

  await new Promise((r) => setTimeout(r, 5000));
  await browser.close();
})();
