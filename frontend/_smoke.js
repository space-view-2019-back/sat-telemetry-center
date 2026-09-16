// 一次性脚本：访问前端登录页，抓取 console / page errors，确认没有 __webpack_require__.nmd 等错误。
const puppeteer = require('puppeteer-core');

(async () => {
  const browser = await puppeteer.launch({
    executablePath: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    headless: 'new',
    args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage'],
  });
  const page = await browser.newPage();
  const consoleMsgs = [];
  const pageErrors = [];
  page.on('console', (m) => consoleMsgs.push(`[${m.type()}] ${m.text()}`));
  page.on('pageerror', (e) => pageErrors.push(`PAGE_ERROR: ${e.message}`));
  page.on('requestfailed', (req) => pageErrors.push(`REQ_FAILED: ${req.url()} ${req.failure()?.errorText}`));

  try {
    await page.goto('http://localhost:8000/login', { waitUntil: 'networkidle2', timeout: 30000 });
  } catch (e) {
    console.log('NAV_ERR', e.message);
  }

  await new Promise((r) => setTimeout(r, 3000));

  const title = await page.title();
  const rootHtml = await page.evaluate(() => {
    const r = document.getElementById('root');
    return r ? r.innerHTML.slice(0, 300) : '<no root>';
  });

  console.log('=== TITLE ===', title);
  console.log('=== ROOT (first 300 chars) ===', rootHtml);
  console.log('=== CONSOLE ===');
  consoleMsgs.forEach((m) => console.log(m));
  console.log('=== PAGE ERRORS ===');
  pageErrors.forEach((m) => console.log(m));

  await browser.close();
})();
