// usage: node seatmap.cjs <label> <width> <variant: normal|small|full|aisle>
const { chromium } = require('playwright');
const [label, width, variant] = [process.argv[2], parseInt(process.argv[3]), process.argv[4] || 'normal'];
const out = (n) => `/tmp/qa/${label}-${width}-${variant}-${n}.png`;
const log = (...a) => console.log(`[${label}@${width}/${variant}]`, ...a);
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome' });
  const p = await b.newPage({ viewport: { width, height: 900 } });
  p.on('pageerror', (e) => log('PAGEERROR', e.message));
  await p.route('**/ai/query**', async (route) => {
    const url = route.request().url();
    if (!url.includes('q=show+seats') || variant === 'normal') return route.continue();
    const resp = await route.fetch(); const j = await resp.json(); const d = j.api_data.data;
    if (variant === 'small') {
      d.seat_rows = d.seat_rows.slice(0, 4).map((r) => ({ ...r, seats: r.seats.slice(0, 6) }));
      d.aisles = { vertical_after_seat_indexes: [3], horizontal_after_rows: ['B'] };
      d.exits = ['top-left', 'top-right', 'middle-left', 'middle-right', 'bottom-left', 'bottom-right'];
    }
    if (variant === 'full') d.seat_rows.forEach((r) => r.seats.forEach((s) => { if (!['A1', 'A2'].includes(s.seat_number)) s.status = 'reserved'; }));
    if (variant === 'aisle') { d.seat_rows[2].seats.splice(3, 0, { type: 'AISLE', status: 'available', seat_number: '', cost: 0 }); d.exits = ['top-left', 'bottom-right', 'middle-left']; }
    await route.fulfill({ response: resp, json: j });
  });
  await p.goto('http://localhost:8081/', { waitUntil: 'networkidle' });
  const box = p.locator('textarea, input').first();
  const send = async (t) => { await box.fill(t); await box.press('Enter'); await p.waitForTimeout(3000); };
  await send('find a movie');
  await p.getByText('Inception', { exact: true }).last().click(); await p.waitForTimeout(3000);
  await p.getByText(/^\d{1,2}:\d{2}\s[AP]M$/).first().click(); await p.waitForTimeout(3000);
  const card = p.getByText('Choose Your Seats').last();
  await card.scrollIntoViewIfNeeded();
  const inView = async (loc, name) => { const bb = await loc.boundingBox(); const ok = !!bb && bb.x >= 0 && bb.x + bb.width <= width; log(`${name} fully within width:`, ok, bb && `x=${bb.x.toFixed(0)} w=${bb.width.toFixed(0)}`); return ok; };
  const proceed = p.getByText('Proceed To Booking').last();
  await inView(proceed, 'Proceed');
  await inView(p.getByText('Booked', { exact: true }).last(), 'Legend "Booked"');
  await inView(p.getByText('Tap seats or type A1, A2').last(), 'Selected summary');
  // Is proceed disabled with no seats? click should do nothing
  const reqs = []; p.on('request', (r) => { if (r.url().includes('/ai/query')) reqs.push(r.url()); });
  await proceed.click({ force: true }); await p.waitForTimeout(1500);
  log('Proceed with 0 seats sent request:', reqs.length > 0);
  await proceed.scrollIntoViewIfNeeded();
  await p.screenshot({ path: out('seatmap') });
  if (variant === 'small') { log('EXIT chips:', await p.getByText('EXIT', { exact: true }).count()); }
  if (variant === 'full') { await p.getByText('A3', { exact: true }).last().click({ force: true }); await p.waitForTimeout(500); log('reserved A3 tap ignored:', !(await p.locator('body').innerText()).match(/Selected\n\s*A3/)); }
  if (variant === 'normal') {
    await p.getByText('A5', { exact: true }).last().click(); await p.waitForTimeout(500);
    let t = await p.locator('body').innerText();
    log('after tap A5:', t.match(/SELECTED\n?\s*([^\n]+)\n?\s*Total: ([^\n]+)/i)?.slice(1).join(' | '));
    await send('A5, A6');
    t = await p.locator('body').innerText();
    log('after typing "A5, A6":', [...t.matchAll(/SELECTED\n?\s*([^\n]+)\n?\s*Total: ([^\n]+)/gi)].slice(-1)[0]?.slice(1).join(' | '));
    await send('A7, A8, B4, B5, B6, B7, C4, C5');
    t = await p.locator('body').innerText();
    log('many selected:', [...t.matchAll(/SELECTED\n?\s*([^\n]+)\n?\s*Total: ([^\n]+)/gi)].slice(-1)[0]?.slice(1).join(' | '));
    await proceed.scrollIntoViewIfNeeded(); await inView(proceed, 'Proceed (many selected)');
    await p.screenshot({ path: out('many-selected') });
    await send('A5, A6');
    await proceed.click(); await p.waitForTimeout(4000);
    t = await p.locator('body').innerText();
    log('booking summary after proceed:', t.includes('Booking Summary'), (t.match(/Seats\n?\s*([A-H0-9, ]+)\n/g) || []).slice(-1)[0]);
    await p.getByText('Booking Summary').last().scrollIntoViewIfNeeded();
    await p.screenshot({ path: out('summary') });
  }
  await b.close();
})().catch((e) => { console.error(e); process.exit(1); });
