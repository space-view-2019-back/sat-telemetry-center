// 通过覆盖 __webpack_require__ 拦截 PluginManager 构造函数，拿到 validKeys
const puppeteer = require('puppeteer-core');

(async () => {
  const browser = await puppeteer.launch({
    executablePath: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    headless: 'new',
    args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage'],
  });
  const page = await browser.newPage();

  // 在页面加载前 hook 一些全局
  await page.evaluateOnNewDocument(() => {
    window.__validKeys = null;
  });

  page.on('console', (m) => {
    const t = m.text();
    if (t.startsWith('[CUSTOM]')) console.log(t);
  });
  page.on('pageerror', () => {}); // suppress

  try {
    await page.goto('http://localhost:8000/login', { waitUntil: 'domcontentloaded', timeout: 30000 });
  } catch (e) {}

  // 在错误抛出前已经 fail 了，validKeys 没法直接拿；改从 umi.js 源代码里搜
  const result = await page.evaluate(async () => {
    // 直接拉取 umi.js 源码搜 validKeys
    const resp = await fetch('/umi.js');
    const text = await resp.text();
    // 找包含 "register failed, invalid key" 上下文的 validKeys 定义
    const idx = text.indexOf('register failed, invalid key');
    if (idx < 0) return 'not found';
    // 向前 5000 字符内找 validKeys 数组
    const before = text.substring(Math.max(0, idx - 10000), idx);
    const m = before.match(/validKeys\s*[:=]\s*\[([^\]]*)\]/);
    return m ? m[1] : 'no match';
  });
  console.log('[validKeys array]:', result);

  await browser.close();
})();
