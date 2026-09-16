// 探查 umi PluginManager 的 validKeys
const puppeteer = require('puppeteer-core');

(async () => {
  const browser = await puppeteer.launch({
    executablePath: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    headless: 'new',
    args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage'],
  });
  const page = await browser.newPage();

  page.on('console', (m) => console.log(`[browser ${m.type()}] ${m.text()}`));
  page.on('pageerror', (e) => console.log(`[PAGE_ERROR] ${e.message}`));

  await page.evaluateOnNewDocument(() => {
    // Hook console.error 来打印 validKeys 上下文
    const origErr = console.error;
    console.error = function (...args) {
      try {
        // 在第一个 arg 是 Error 时打印 stack
        const e = args[0];
        if (e && e.message && /invalid key/.test(e.message)) {
          origErr.call(console, '[caught]', e.message);
          origErr.call(console, '[stack]', e.stack);
        }
      } catch {}
      return origErr.apply(console, args);
    };
  });

  try {
    await page.goto('http://localhost:8000/login', { waitUntil: 'domcontentloaded', timeout: 30000 });
  } catch (e) {
    console.log('NAV_ERR', e.message);
  }

  await new Promise((r) => setTimeout(r, 5000));
  await browser.close();
})();
