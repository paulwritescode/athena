// Low-glare palette, squircle geometry and flat elevation walkthrough for .agents/bin/browser (desk-low-glare FEAT-005).
//
//   .agents/bin/suite --label "low-glare browser" -- /abs/.agents/bin/browser \
//     /abs/.agents/tasks/desk-low-glare/harness.js --shots /tmp/low-glare-shots
//
// Two Workspaces run one after the other (the event-management sample, then a
// workshop Workspace from internal/server/testdata/workshop_types.json), each
// in its own throwaway home and database behind a second `athena run` server.
// For each page type at 375, 768, 1280 and 1440 px in light and dark it asserts
// the computed tokens (--bg-canvas, --radius-card, the card radius), that no
// element has a box-shadow other than --shadow-popover, and that the page has at
// most one vertical scroller (the sidebar, context column and overlays excluded),
// then takes a screenshot. No secret, password or challenge is printed.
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
    const slug = `test_athena_low_glare_${tag}`;
    const scratch = fs.mkdtempSync(path.join(os.tmpdir(), `low-glare-${tag}-`));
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
      await shot(`${tag}-sign-in-light`);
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
  const settle = () => new Promise((r) => setTimeout(r, 500));

  // The token, geometry, shadow and scroller checks one page must pass.
  async function checkPage(label, mode) {
    const r = JSON.parse(await evaluate(`(() => {
      const root = getComputedStyle(document.documentElement);
      const dark = document.documentElement.classList.contains('dark');
      const alpha = (c) => { const m = /rgba?\\(([^)]+)\\)/.exec(c); if (!m) return 1; const p = m[1].split(/[ ,\\/]+/).filter(Boolean); return p.length > 3 ? parseFloat(p[3]) : 1; };
      const shadows = new Set();
      const bad = [];
      let scrollers = 0;
      const outsideMain = (el) => el.closest('[data-context-panel],[data-slot="sidebar-container"],[data-hub-sidebar],[role="dialog"],[data-slot="popover-content"],[data-slot="dropdown-menu-content"],[data-slot="select-content"],[data-slot="sheet-content"],[data-slot="drawer-content"],[data-sonner-toaster]');
      for (const el of document.querySelectorAll('*')) {
        const cs = getComputedStyle(el);
        if (cs.boxShadow && cs.boxShadow !== 'none') {
          // Drop transparent layers (Tailwind's empty ring and shadow stack) and compare the rest.
          const layers = cs.boxShadow.split(/,\\s*(?![^(]*\\))/).filter((l) => alpha(l) > 0 && !/ 0px 0px 0px 0px/.test(l));
          for (const l of layers) {
            if (/0px 6px 20px/.test(l) && /rgba\\(30, 30, 29, 0\\.05\\)/.test(l)) shadows.add('popover');
            else if (dark && /0px 6px 20px/.test(l)) shadows.add('popover');
            else bad.push((el.getAttribute('data-slot') || el.tagName) + ': ' + l);
          }
        }
        if (el !== document.documentElement && el !== document.body && /(auto|scroll)/.test(cs.overflowY) && el.scrollHeight > el.clientHeight + 1 && el.clientHeight > 0 && !outsideMain(el)) scrollers++;
      }
      const de = document.documentElement;
      if (de.scrollHeight > de.clientHeight + 1 && /(auto|scroll|visible)/.test(root.overflowY)) scrollers++;
      const card = document.querySelector('[data-slot="card"], .datatable-frame, [data-context-panel]');
      return JSON.stringify({
        canvasToken: root.getPropertyValue('--bg-canvas').trim(),
        popoverToken: root.getPropertyValue('--shadow-popover').trim(),
        radiusCard: root.getPropertyValue('--radius-card').trim(),
        cardRadius: card ? getComputedStyle(card).borderTopLeftRadius : null,
        cornerShape: card ? getComputedStyle(card).cornerShape || '' : '',
        sidebarBg: (() => { const s = document.querySelector('[data-slot="sidebar-inner"]'); return s ? getComputedStyle(s).backgroundColor : ''; })(),
        bad: bad.slice(0, 5), shadows: [...shadows], scrollers,
      });
    })()`));
    const dark = await evaluate(`document.documentElement.classList.contains('dark')`);
    if (!dark) {
      assert(r.canvasToken === '#f8f8f5', `${label}: --bg-canvas is ${r.canvasToken}`);
      assert(r.sidebarBg === '' || r.sidebarBg === 'rgb(248, 248, 245)', `${label}: sidebar paints ${r.sidebarBg}`);
    }
    assert(r.radiusCard === '18px', `${label}: --radius-card is ${r.radiusCard}`);
    assert(r.cardRadius === null || r.cardRadius === '18px', `${label}: card radius is ${r.cardRadius}`);
    assert(r.bad.length === 0, `${label}: shadows other than --shadow-popover: ${r.bad.join(' | ')}`);
    assert(r.scrollers <= 1, `${label}: ${r.scrollers} vertical scrollers`);
    return r;
  }

  // Visit a path at every width in both themes, check it and shoot it.
  async function visit(ws, name, path0, ready, opts = {}) {
    for (const t of ['light', 'dark']) {
      await theme(t);
      for (const [w, hgt] of (opts.widths || WIDTHS)) {
        await setViewport(w, hgt);
        await goto(`${ws.base}${path0}`);
        await waitFor(ready, `${name} at ${w} ${t}`, 40000);
        await settle();
        if (opts.before) await opts.before(w);
        await checkPage(`${ws.tag} ${name} ${w} ${t}`);
        await shot(`${ws.tag}-${name}-${t}-${w}`);
      }
    }
    await theme('light');
  }

  async function tour(ws, listType, formType, hubType, hubId) {
    const rows = `!!document.querySelector('tbody tr[tabindex]')`;
    await visit(ws, 'home', '/view', `document.body.innerText.length > 80`);
    await visit(ws, 'list', `/view/${listType}`, rows);
    await visit(ws, 'form', `/view/${formType}/new`, `!!document.querySelector('form input, form textarea, form [role="combobox"]')`);
    await visit(ws, 'hub', `/view/${hubType}/${hubId}`, `!!document.querySelector('[data-record-hub]')`);
    await visit(ws, 'labels', '/build/labels', `document.body.innerText.toLowerCase().includes('group record types')`);
    await visit(ws, 'reports', '/build/reports', `document.body.innerText.toLowerCase().includes('reports')`);
    await visit(ws, 'record-types', '/build/record-types', `document.body.innerText.toLowerCase().includes('each record type defines')`);
    await visit(ws, 'settings', '/build/settings', `document.body.innerText.toLowerCase().includes('appearance')`);
    await visit(ws, 'access', '/build/access', `document.body.innerText.toLowerCase().includes('users')`);
    await visit(ws, 'not-found', '/view/no_such_type', `document.body.innerText.length > 40`);
    // The record in the context column: click the first row.
    await visit(ws, 'record-context', `/view/${listType}`, rows, {
      before: async () => {
        await evaluate(`document.querySelector('tbody tr[tabindex]').click()`);
        await waitFor(`!!document.querySelector('[data-context-panel]') || location.pathname.split('/').filter(Boolean).length >= 3`, 'context column or record page', 20000);
        await settle();
      },
    });
    // A hover card over a linked value, a popover (notifications) and a dialog (the command palette).
    await setViewport(1440, 900);
    await goto(`${ws.base}/view/${listType}`);
    await waitFor(rows, `${listType} rows`, 40000);
    const hasHover = await evaluate(`!!document.querySelector('tbody [data-slot="hover-card-trigger"]')`);
    if (hasHover) {
      await evaluate(`(() => { const el = document.querySelector('tbody [data-slot="hover-card-trigger"]'); for (const type of ['pointerenter', 'pointerover', 'mouseover']) el.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerType: 'mouse' })); })()`);
      await waitFor(`!!document.querySelector('[data-record-card]') && document.querySelector('[data-record-card]').getAttribute('data-phase') !== 'loading'`, 'hover card', 20000);
      await settle();
      const cs = JSON.parse(await evaluate(`(() => { const c = document.querySelector('[data-record-card]'); const s = getComputedStyle(c.closest('[data-slot="hover-card-content"]') || c); const t = getComputedStyle(document.querySelector('tbody [data-slot="hover-card-trigger"]')); return JSON.stringify({ shadow: s.boxShadow, radius: s.borderTopLeftRadius, cursor: t.cursor, underline: t.textDecorationStyle }); })()`));
      assert(cs.cursor === 'pointer', `${ws.tag}: hover card trigger cursor is ${cs.cursor}`);
      assert(cs.underline === 'dotted', `${ws.tag}: hover card trigger underline is ${cs.underline}`);
      assert(/0px 6px 20px/.test(cs.shadow), `${ws.tag}: hover card shadow is ${cs.shadow}`);
      await shot(`${ws.tag}-hovercard-light`);
      await evaluate(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`);
    }
    await goto(`${ws.base}/view`);
    await waitFor(`document.body.innerText.length > 80`, 'home for overlays', 40000);
    await settle();
    await evaluate(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, metaKey: true, bubbles: true }))`);
    await settle();
    await shot(`${ws.tag}-palette-light`);
    await evaluate(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`);
    // Appearance in each preset (the accent only changes tokens, so check the focus ring and primary button).
    await goto(`${ws.base}/build/settings`);
    await waitFor(`document.body.innerText.toLowerCase().includes('appearance')`, 'settings for presets', 40000);
    for (const preset of ['ink', 'slate', 'blue', 'sky', 'green', 'amber', 'orange', 'brown', 'red']) {
      await evaluate(`document.documentElement.dataset.accent = ${JSON.stringify(preset)}`);
      await settle();
      await checkPage(`${ws.tag} preset ${preset}`);
      if (preset === 'ink' || preset === 'blue' || preset === 'red') await shot(`${ws.tag}-preset-${preset}-light`);
    }
    await evaluate(`document.documentElement.dataset.accent = 'ink'`);
  }

  // ---- 1. the event-management sample ------------------------------------------------
  const events = await openWorkspace('event', 'Test Athena Low Glare Event', async () => {});
  events.tag = 'event';
  try {
    assert(events.created.includes('Applied the event-management sample'), 'the sample did not apply');
    const clientId = idOf(events.athena('records', 'list', 'client', '--json'));
    await tour(events, 'sales_invoice', 'client', 'client', clientId);
    // Toast: save an empty-able form is not needed; a conflict-free edit shows the saved toast.
    await expectNoErrors();
  } finally {
    await closeWorkspace(events);
  }
  // ---- 2. a workshop Workspace on the same shapes -------------------------------------
  const fixture = JSON.parse(fs.readFileSync(path.join(ROOT, 'internal', 'server', 'testdata', 'workshop_types.json'), 'utf8'));
  let customerId = '';
  const shop = await openWorkspace('shop', 'Test Athena Low Glare Shop', async (ws) => {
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
  try {
    await tour(shop, 'wk_job', 'wk_customer', 'wk_customer', customerId);
    await expectNoErrors();
  } finally {
    await closeWorkspace(shop);
  }
};
