const { chromium } = require('playwright');
const [label, width] = [process.argv[2], parseInt(process.argv[3])];
const out = (n) => `/tmp/qa/${label}-${width}-${n}.png`;
const log = (...a) => console.log(`[${label}@${width}]`, ...a);
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome' });
  const p = await b.newPage({ viewport: { width, height: 900 } });
  p.on('pageerror', (e) => log('PAGEERROR', e.message));
  let mode = 'real';
  await p.route('**/ai/query**', async (route) => {
    const url = route.request().url();
    if (mode === 'many' && url.includes('q=many')) {
      const resp = await route.fetch(); const j = await resp.json();
      const ms = j.api_data.data.movies; const base = ms[0];
      const extra = Array.from({ length: 10 }, (_, i) => ({ ...base, id: base.id.slice(0, -2) + String(10 + i), title: `QA Movie ${i}`, poster_url: i === 0 ? '' : base.poster_url, description: i === 1 ? '' : base.description }));
      extra[2].title = 'An Extremely Long Movie Title That Goes On And On Across Several Lines Of Text';
      extra[3].description = 'Very long description. '.repeat(30);
      j.api_data.data.movies = [...ms, ...extra];
      return route.fulfill({ response: resp, json: j });
    }
    if (mode === 'fallback' && url.includes('timetable')) {
      const resp = await route.fetch(); const j = await resp.json();
      delete j.api_data.movie_details; return route.fulfill({ response: resp, json: j });
    }
    return route.continue();
  });
  await p.goto('http://localhost:8081/', { waitUntil: 'networkidle' });
  const box = p.locator('textarea, input').first();
  const send = async (t) => { await box.fill(t); await box.press('Enter'); await p.waitForTimeout(3000); };
  await send('find a movie');
  await p.getByText('Dune: Part Two', { exact: true }).last().scrollIntoViewIfNeeded();
  await p.screenshot({ path: out('movie-list') });
  // font sizes
  const st = await p.getByText(/^Release date/).first().evaluate((e) => { const c = getComputedStyle(e); return `${c.fontSize}/${c.fontWeight}`; });
  const sd = await p.getByText('A thief who steals secrets through dream-sharing technology.').first().evaluate((e) => { const c = getComputedStyle(e); return `${c.fontSize}/${c.fontWeight}`; });
  log('release date font:', st, 'description font:', sd);
  // tap the arrow of Interstellar (the arrow icon sits in the same pressable); click right edge of the card
  const card = p.getByText('Interstellar', { exact: true }).last().locator('xpath=ancestor::*[@tabindex="0"][1]');
  const bb = await card.boundingBox();
  await p.mouse.click(bb.x + bb.width - 30, bb.y + bb.height / 2); await p.waitForTimeout(3000);
  let t = await p.locator('body').innerText();
  log('arrow tap opened Interstellar showtimes:', /Explorers travel[^]*\d{1,2}:\d{2}\s[AP]M/.test(t.slice(t.lastIndexOf('Interstellar'))));
  const req = []; p.on('request', (r) => r.url().includes('/ai/query') && req.push(decodeURIComponent(r.postData() || '')));
  await p.getByText('Inception', { exact: true }).first().click(); await p.waitForTimeout(3000);
  log('tap title of first-list Inception sent:', req.slice(-1)[0]);
  await p.getByText(/^\d{1,2}:\d{2}\s[AP]M$/).last().scrollIntoViewIfNeeded();
  await p.getByText('A thief who steals secrets through dream-sharing technology.').last().scrollIntoViewIfNeeded();
  await p.screenshot({ path: out('showtimes') });
  mode = 'many'; await send('many movies');
  log('many list count:', await p.getByText(/^QA Movie \d$/).count());
  await p.getByText('QA Movie 0', { exact: true }).scrollIntoViewIfNeeded();
  await p.screenshot({ path: out('many-1-placeholder-empty-desc') });
  await p.getByText(/An Extremely Long/).scrollIntoViewIfNeeded();
  await p.screenshot({ path: out('many-2-long') });
  mode = 'fallback';
  await p.getByText('Dune: Part Two', { exact: true }).last().click(); await p.waitForTimeout(3000);
  log('fallback card renders:', (await p.getByText('Movie details unavailable').count()) > 0);
  await p.getByText('Movie details unavailable').last().scrollIntoViewIfNeeded().catch(() => {});
  await p.screenshot({ path: out('fallback') });
  await b.close();
})().catch((e) => { console.error(e); process.exit(1); });
