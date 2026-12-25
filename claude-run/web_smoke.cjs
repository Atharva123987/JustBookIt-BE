const { chromium } = require('playwright');
(async () => {
const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome' });
const p = await b.newPage();
await p.goto('http://localhost:8081/', { waitUntil: 'networkidle' });
const box = p.locator('textarea, input').first();
await box.fill('find a movie about dreams'); await box.press('Enter');
await p.waitForTimeout(4000);
console.log((await p.locator('body').innerText()).slice(0, 600));
await p.screenshot({ path: '/tmp/qa/smoke.png' });
await b.close();
})();
