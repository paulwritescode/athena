// Record hub and hover card walkthrough for .agents/bin/browser (FEAT-003, plan item 12).
//
//   .agents/bin/suite --label "record-hub" -- /abs/.agents/bin/browser \
//     /abs/.worktrees/record-hub-hover/.agents/tasks/record-hub-hover/harness.js \
//     --shots /abs/.worktrees/record-hub-hover/.agents/tasks/record-hub-hover/shots
//
// Two Workspaces run one after the other, each in its own throwaway home and
// database, behind a second `athena run` server (the harness's own server only
// carries its sign-in, as in the desk-linear scenario):
//   1. the event-management sample (scope type from the pack),
//   2. a workshop Workspace built from internal/server/testdata/workshop_types.json
//      with the same shapes (a scope type, linked types, a rollup and an action).
// For each: hover a linked value, open the scope record (the hub), check the
// secondary sidebar and the collapsed primary one for duplicates, then leave
// the hub with "All". The event run also checks the hub's invoice flow and the
// effect line after "Receive payment". Screenshots at 375, 768, 1280 and 1440
// in light and dark. No secret, password or challenge is printed.
const { spawn, spawnSync } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const net = require('net');
const os = require('os');
const path = require('path');

// The driver runs from the checkout under test (the worktree), and builds and serves that tree.
const ROOT = process.cwd();
const bin = path.join(ROOT, 'bin', 'athena');
const WIDTHS = [[375, 812], [768, 1024], [1280, 900], [1440, 900]];

function serverDSN() {
  if (process.env.ATHENA_TEST_DATABASE_URL) {
    const m = /^([^:]+):(.*)@tcp\(([^:)]+):(\d+)\)\//.exec(process.env.ATHENA_TEST_DATABASE_URL);
    if (m) return { user: m[1], pass: m[2], host: m[3], port: m[4], url: `${m[1]}:${m[2]}@tcp(${m[3]}:${m[4]})/` };
  }
  const line = fs.readFileSync(path.join(ROOT, '.env.local'), 'utf8').split('\n').find((l) => l.startsWith('ATHENA_DATABASE_URL='));
  const raw = line.slice('ATHENA_DATABASE_URL='.length).trim().replace(/^'|'$/g, '');
  const m = /^([^:]+):(.*)@tcp\(([^:)]+):(\d+)\)\//.exec(raw);
  if (!m) throw new Error('the database URL is not in the MariaDB form');
  return { user: m[1], pass: m[2], host: m[3], port: m[4], url: `${m[1]}:${m[2]}@tcp(${m[3]}:${m[4]})/` };
}

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.once('error', reject);
    srv.listen(0, '127.0.0.1', () => { const { port } = srv.address(); srv.close(() => resolve(port)); });
  });
}

module.exports = async (h) => {
  const { goto, shot, waitFor, evaluate, setViewport, assert, expectNoErrors } = h;
  const db = serverDSN();

  // One Workspace: create it, serve it, sign in as its root administrator.
  async function openWorkspace(tag, name, setup) {
    const slug = `test_athena_hub_${tag}`;
    const scratch = fs.mkdtempSync(path.join(os.tmpdir(), `record-hub-${tag}-`));
    const home = path.join(scratch, 'home');
    const fakeHome = path.join(scratch, 'user');
    const keyDir = path.join(scratch, 'keys');
    fs.mkdirSync(home); fs.mkdirSync(fakeHome); fs.mkdirSync(keyDir, { mode: 0o700 });
    const env = { ...process.env, HOME: fakeHome, XDG_CONFIG_HOME: path.join(fakeHome, '.config'), ATHENA_SECRETS_DIR: keyDir };
    delete env.ATHENA_DATABASE_URL;
    delete env.OTEL_EXPORTER_OTLP_ENDPOINT;
    const athena = (cwd, ...args) => {
      const res = spawnSync(bin, args, { cwd, env, encoding: 'utf8' });
      if (res.status !== 0) throw new Error(`athena ${args.slice(0, 2).join(' ')} failed: ${(res.stderr || res.stdout).slice(0, 400)}`);
      return res.stdout + res.stderr;
    };
    const dropDB = () => spawnSync('mariadb', ['-h', db.host, '-P', db.port, '-u', db.user, '-e', `DROP DATABASE IF EXISTS \`${slug}\``], { env: { ...process.env, MYSQL_PWD: db.pass } });
    dropDB();
    fs.writeFileSync(path.join(home, 'athena-home.yaml'), 'format_version: 1\ndatabase:\n  driver: mariadb\n  credentials_env: ATHENA_SERVER_URL\n');
    fs.writeFileSync(path.join(home, '.env.local'), `ATHENA_SERVER_URL='${db.url}'\n`, { mode: 0o600 });
    const root = path.join(home, slug);
    const ws = { athena: (...args) => athena(root, ...args), scratch, root, server: null };
    try {
      const created = athena(home, 'new', name, ...(tag === 'event' ? ['--sample', 'event-management'] : []));
      ws.created = created;
      await setup(ws);
      const port = await freePort();
      const log = fs.openSync(path.join(scratch, 'run.log'), 'w');
      ws.server = spawn(bin, ['run', '--addr', `127.0.0.1:${port}`], { cwd: root, env, stdio: ['ignore', log, log] });
      for (let i = 0; ; i++) {
        try { if ((await fetch(`http://127.0.0.1:${port}/healthz`)).ok) break; } catch { /* not up yet */ }
        if (i > 120) throw new Error(`the ${tag} Workspace server did not start`);
        await new Promise((r) => setTimeout(r, 500));
      }
      // A host of its own under .localhost (Chrome resolves it to loopback): cookies
      // ignore ports, so neither the harness's session nor the other Workspace's collides.
      ws.base = `http://${tag}.localhost:${port}`;
      const reset = ws.athena('user', 'reset', 'administrator');
      const challenge = /(?:Invite|Reset) challenge, shown once: (\S+)/.exec(reset)[1];
      const password = crypto.randomBytes(15).toString('base64url');
      await goto(`${ws.base}/`);
      await waitFor(`!!document.querySelector('.sign-in')`, `${tag} sign-in`);
      await evaluate(`[...document.querySelectorAll('button')].find((b) => (b.textContent || '').includes('First login')).click()`);
      await waitFor(`!!document.querySelector('#complete-username')`, 'challenge form');
      await evaluate(`[...document.querySelectorAll('button')].find((b) => (b.textContent || '').trim() === 'Password reset').click()`);
      await waitFor(`document.body.textContent.includes('Reset code')`, 'reset purpose');
      for (const [id, value] of [['#complete-username', 'administrator'], ['#complete-challenge', challenge], ['#complete-password', password], ['#complete-confirm', password]]) {
        await evaluate(`(() => { const el = document.querySelector('${id}'); el.focus(); el.value = ${JSON.stringify(value)}; el.dispatchEvent(new Event('input', { bubbles: true })); return true; })()`);
      }
      await evaluate(`document.querySelector('form button[type="submit"]').click()`);
      await waitFor(`!document.querySelector('.sign-in')`, `signed in on ${tag}`);
    } catch (err) {
      await closeWorkspace(ws, dropDB);
      throw err;
    }
    ws.dropDB = dropDB;
    return ws;
  }
  async function closeWorkspace(ws, dropDB) {
    if (ws.server) ws.server.kill('SIGTERM');
    (dropDB || ws.dropDB)();
    fs.rmSync(ws.scratch, { recursive: true, force: true });
  }

  const theme = async (t) => {
    await evaluate(`localStorage.setItem('athena-theme', '${t}')`);
  };
  const idOf = (out) => /\b([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\b/.exec(out)[1];
  const hover = (sel) => evaluate(`(() => { const el = document.querySelector(${JSON.stringify(sel)}); if (!el) return false; for (const type of ['pointerenter', 'pointerover', 'mouseover']) el.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerType: 'mouse' })); return true; })()`);
  const clickEntry = (text) => evaluate(`[...document.querySelectorAll('[data-hub-entry]')].find((b) => b.textContent.trim().startsWith(${JSON.stringify(text)})).click()`);

  // The checks every Workspace must pass, whatever its types are called.
  async function checkHub(ws, scopeType, recordId, linkedLabel) {
    await setViewport(1440, 900);
    await goto(`${ws.base}/view/${scopeType}/${recordId}`);
    await waitFor(`!!document.querySelector('[data-record-hub]') && !!document.querySelector('[data-hub-sidebar]')`, 'hub and secondary sidebar', 40000);
    const entries = await evaluate(`[...document.querySelectorAll('[data-hub-sidebar] [data-hub-entry]')].map((b) => b.textContent.trim().replace(/\\s*\\d+\\+?$/, ''))`);
    assert(entries.some((e) => e.startsWith(linkedLabel)), `the hub sidebar lacks ${linkedLabel}: ${entries.join(' | ')}`);
    // The primary sidebar collapsed to the rail and repeats nothing the hub lists.
    const primary = await evaluate(`[...document.querySelectorAll('[data-slot="sidebar"] [data-sidebar="menu-button"], [data-slot="sidebar"] button, [data-slot="sidebar"] a')].map((b) => (b.getAttribute('aria-label') || b.textContent || '').trim())`);
    for (const label of entries.filter((e) => e && e !== 'Overview' && !e.startsWith('Back'))) {
      assert(!primary.some((p) => p === label), `"${label}" shows in both sidebars`);
    }
    const dup = entries.filter((e, i) => entries.indexOf(e) !== i);
    assert(dup.length === 0, `the hub sidebar repeats ${dup.join(', ')}`);
    await shot(`${ws.tag}-hub-1440-${ws.theme}`);
  }

  async function checkHover(ws, listType, text) {
    await setViewport(1440, 900);
    await goto(`${ws.base}/view/${listType}`);
    await waitFor(`!!document.querySelector('tbody tr[tabindex]')`, `${listType} rows`, 40000);
    await waitFor(`!!document.querySelector('tbody [data-slot="hover-card-trigger"]')`, `a linked value in ${listType}`, 20000);
    await hover('tbody [data-slot="hover-card-trigger"]');
    await waitFor(`!!document.querySelector('[data-record-card]')`, 'hover card', 8000);
    await waitFor(`document.querySelector('[data-record-card]').getAttribute('data-phase') !== 'loading'`, 'hover card loaded', 15000);
    const card = await evaluate(`document.querySelector('[data-record-card]').innerText`);
    assert(text === undefined || card.includes(text), `the hover card lacks ${text}: ${card.slice(0, 120)}`);
    assert((await evaluate(`document.querySelectorAll('[data-record-card]').length`)) === 1, 'one hover card shows for one hover');
    assert(!/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-/.test(card), 'an id shows in the hover card');
    await shot(`${ws.tag}-hover-${ws.theme}`);
    await evaluate(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`);
  }

  // Leave the hub in the page (its back control), as a person would: the hub
  // sidebar goes and the primary sidebar comes back from the rail.
  async function leaveHub(ws, scopeType) {
    await setViewport(1440, 900);
    await goto(`${ws.base}/view/${scopeType}`);
    await waitFor(`!!document.querySelector('tbody tr[tabindex]')`, `${scopeType} rows`, 40000);
    const before = await evaluate(`document.querySelector('[data-slot="sidebar-container"]').getBoundingClientRect().width`);
    // A row click shows the record in the context column; its Open opens the hub.
    await evaluate(`document.querySelector('tbody tr[tabindex]').click()`);
    await waitFor(`[...document.querySelectorAll('button')].some((b) => /^Open( hub)?$/.test(b.textContent.trim()) && !b.closest('tbody'))`, 'Open in the context column', 20000);
    await evaluate(`[...document.querySelectorAll('button')].find((b) => /^Open( hub)?$/.test(b.textContent.trim()) && !b.closest('tbody')).click()`);
    await waitFor(`!!document.querySelector('[data-hub-sidebar]')`, 'hub opened in the page', 20000);
    await waitFor(`document.querySelector('[data-slot="sidebar-container"]').getBoundingClientRect().width < 100`, 'primary sidebar on the rail in the hub', 5000);
    await evaluate(`document.querySelector('[data-hub-sidebar] [data-hub-entry]').click()`);
    await waitFor(`!document.querySelector('[data-hub-sidebar]')`, 'hub sidebar gone outside the hub', 20000);
    await waitFor(`document.querySelector('[data-slot="sidebar-container"]').getBoundingClientRect().width >= ${before} - 1`, 'primary sidebar back as it was', 5000);
    await shot(`${ws.tag}-left-hub`);
  }

  async function matrix(ws, path0, name) {
    for (const t of ['light', 'dark']) {
      await theme(t);
      for (const [w, hgt] of WIDTHS) {
        await setViewport(w, hgt);
        await goto(`${ws.base}${path0}`);
        await waitFor(`!!document.querySelector('[data-record-hub]')`, `hub at ${w} ${t}`, 40000);
        await shot(`${ws.tag}-${name}-${t}-${w}`);
      }
    }
    await theme('light');
  }

  // ---- 1. the event-management sample ------------------------------------------------
  const events = await openWorkspace('event', 'Test Athena Hub Event', async () => {});
  events.tag = 'event';
  events.theme = 'light';
  try {
    assert(events.created.includes('Applied the event-management sample'), 'the sample did not apply');
    const clientId = idOf(events.athena('records', 'list', 'client', '--json'));
    await theme('light');
    await checkHover(events, 'sales_invoice');
    await checkHub(events, 'client', clientId, 'Sales invoice');
    // The hub: a related list, New is linked to this client, and the effect line after a payment.
    await clickEntry('Sales invoice');
    await waitFor(`location.pathname.endsWith('/sales_invoice')`, 'related route');
    await shot('event-hub-related-light');
    const invoice = events.athena('records', 'list', 'sales_invoice', '--json');
    const invoiceId = idOf(invoice);
    await goto(`${events.base}/view/client/${clientId}/sales_invoice`);
    await waitFor(`!!document.querySelector('[data-record-hub] tbody tr[tabindex]')`, 'invoice rows in the hub', 40000);
    const failed = await evaluate(`JSON.stringify(performance.getEntriesByType('resource').filter((e) => e.responseStatus >= 400).map((e) => e.name.replace(location.origin, '') + ' ' + e.responseStatus))`);
    assert(failed === '[]', `the hub's related list made failing calls: ${failed}`);
    // Open invoices until one still owes money, so its "Receive payment" is enabled.
    const rowCount = await evaluate(`document.querySelectorAll('[data-record-hub] tbody tr[tabindex]').length`);
    let enabled = false;
    for (let i = 0; i < rowCount && !enabled; i++) {
      await goto(`${events.base}/view/client/${clientId}/sales_invoice`);
      await waitFor(`document.querySelectorAll('[data-record-hub] tbody tr[tabindex]').length > ${i}`, 'invoice rows in the hub', 40000);
      await evaluate(`document.querySelectorAll('[data-record-hub] tbody tr[tabindex]')[${i}].click()`);
      await waitFor(`[...document.querySelectorAll('button')].some((b) => b.textContent.includes('Receive payment'))`, 'Receive payment action', 30000);
      await new Promise((r) => setTimeout(r, 800));
      enabled = await evaluate(`[...document.querySelectorAll('button')].some((b) => b.textContent.includes('Receive payment') && !b.disabled && b.getAttribute('aria-disabled') !== 'true')`);
    }
    assert(enabled, 'no invoice of this client owes money');
    await evaluate(`[...document.querySelectorAll('button')].find((b) => b.textContent.includes('Receive payment') && !b.disabled).click()`);
    await waitFor(`!!document.querySelector('[role="dialog"] button[type="submit"]')`, 'action form', 15000);
    // Fill any empty text box the action asks for (the sample's Reference), as a person would.
    await evaluate(`(() => { for (const input of document.querySelectorAll('[role="dialog"] input')) { if (input.type !== 'hidden' && !input.readOnly && !input.disabled && input.value === '' && (input.type === 'text' || input.type === '')) { input.value = 'HUB-TEST-1'; input.dispatchEvent(new Event('input', { bubbles: true })); } } })()`);
    await evaluate(`document.querySelector('[role="dialog"] button[type="submit"]').click()`);
    await waitFor(`!!document.querySelector('[data-hub-change]')`, 'effect line after the payment', 30000);
    const effect = await evaluate(`document.querySelector('[data-hub-change]').textContent`);
    assert(/remaining|Paid/.test(effect), `the effect line has no figures: ${effect}`);
    assert(invoiceId.length > 0, 'no invoice found');
    await shot('event-hub-effect-light');
    // The payment is a record of its own too: it lists under its type.
    await goto(`${events.base}/view/payment`);
    await waitFor(`document.querySelectorAll('tbody tr[tabindex]').length > 0`, 'payment rows', 40000);
    await matrix(events, `/view/client/${clientId}`, 'hub');
    await leaveHub(events, 'client');
    await expectNoErrors();
  } finally {
    await closeWorkspace(events);
  }

  // ---- 2. a workshop Workspace on the same shapes -------------------------------------
  const fixture = JSON.parse(fs.readFileSync(path.join(ROOT, 'internal', 'server', 'testdata', 'workshop_types.json'), 'utf8'));
  let customerId = '';
  const shop = await openWorkspace('shop', 'Test Athena Hub Shop', async (ws) => {
    const save = (type) => {
      const file = path.join(ws.scratch, `${type.key}.json`);
      fs.writeFileSync(file, JSON.stringify(type));
      ws.athena('record-types', 'save', '--file', file);
    };
    fixture.recordTypes.forEach(save);
    fixture.derived.forEach(save);
    ws.athena('workspace', 'scope', 'set', '--type', 'wk_customer');
    const make = (type, values) => idOf(ws.athena('records', 'create', type, '--values', JSON.stringify(values), '--json'));
    customerId = make('wk_customer', { name: 'Ada' });
    const bob = make('wk_customer', { name: 'Bob' });
    const job = make('wk_job', { title: 'Gearbox', customer: customerId, due: '2026-12-01', state: 'open' });
    make('wk_job', { title: 'Clutch', customer: bob, due: '2026-12-02', state: 'open' });
    make('wk_part', { name: 'Gasket', job });
    make('wk_bill', { customer: customerId, total: '100.00', due: '2026-12-10' });
    make('wk_catalog', { name: 'Oil' });
  });
  shop.tag = 'shop';
  shop.theme = 'light';
  try {
    await theme('light');
    await checkHover(shop, 'wk_job');
    await checkHub(shop, 'wk_customer', customerId, 'Job');
    await matrix(shop, `/view/wk_customer/${customerId}`, 'hub');
    await leaveHub(shop, 'wk_customer');
    await expectNoErrors();
  } finally {
    await closeWorkspace(shop);
  }
};
