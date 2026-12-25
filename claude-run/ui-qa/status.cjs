const { chromium } = require('playwright');
const { execSync } = require('child_process');
const [label, width] = [process.argv[2], parseInt(process.argv[3] || '420')];
const log = (...a) => console.log(`[${label}@${width}]`, ...a);
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome' });
  const p = await b.newPage({ viewport: { width, height: 900 } });
  p.on('pageerror', (e) => log('PAGEERROR', e.message));
  let combo = null;
  await p.route('**/ai/query**', async (route) => {
    if (!combo || !route.request().url().includes('show+my+booking')) return route.continue();
    const resp = await route.fetch(); const j = await resp.json();
    j.api_data.data.status = combo[0]; j.api_data.data.payment_info.payment_status = combo[1];
    return route.fulfill({ response: resp, json: j });
  });
  await p.goto('http://localhost:8081/', { waitUntil: 'networkidle' });
  const box = p.locator('textarea, input').first();
  const send = async (t) => { await box.fill(t); await box.press('Enter'); await p.waitForTimeout(3000); };
  const read = async () => {
    const t = await p.locator('body').innerText(); const last = t.slice(t.lastIndexOf('Booking ID:') - 40);
    const header = (last.match(/Booking (Confirmed|Pending)/) || [])[0];
    const badge = (last.match(/Movie Ticket\n?\s*(\w+)/) || [])[1];
    const icon = await p.locator('text=/^Booking (Confirmed|Pending)$/').last().evaluate((e) => e.previousElementSibling?.textContent?.codePointAt(0)?.toString(16));
    const posterRow = !/\nShow\n/.test(last);
    return { header, badge, posterRow, icon };
  };
  await send('find a movie');
  await p.getByText('Inception', { exact: true }).last().click(); await p.waitForTimeout(3000);
  await p.getByText(/^\d{1,2}:\d{2}\s[AP]M$/).first().click(); await p.waitForTimeout(3000);
  await send('C5, C6');
  await p.getByText('Proceed To Booking').last().click(); await p.waitForTimeout(4000);
  const t = await p.locator('body').innerText();
  const bid = (t.match(/Booking ID\n?\s*([A-Za-z0-9]{12})/) || [])[1];
  await send('show my booking'); log('real pending:', JSON.stringify(await read()));
  await p.screenshot({ path: `/tmp/qa/${label}-${width}-status-real-pending.png` });
  execSync(`curl -s -X POST localhost:8080/webhook/stripe -H 'Content-Type: application/json' -d '{"type":"checkout.session.completed","data":{"object":{"client_reference_id":"${bid}","payment_status":"paid"}}}'`);
  const db = execSync(`docker exec -i jbi-mongo mongosh --quiet ticket-booking-system --eval 'const b=db.booking.findOne({booking_id:"${bid}"}); print(b.status+"/"+b.payment_info.payment_status)'`).toString().trim();
  await send('show my booking'); log(`real after webhook (DB ${db}):`, JSON.stringify(await read()));
  await p.screenshot({ path: `/tmp/qa/${label}-${width}-status-real-confirmed.png` });
  for (const c of [['confirmed', 'pending'], ['pending', 'completed'], ['pending', 'success'], ['pending', 'pending'], ['cancelled', 'pending'], ['pending', 'failed'], ['cancelled', 'failed']]) {
    combo = c; await send('show my booking'); log(`status=${c[0]} payment=${c[1]}:`, JSON.stringify(await read()));
  }
  await b.close();
})().catch((e) => { console.error(e); process.exit(1); });
