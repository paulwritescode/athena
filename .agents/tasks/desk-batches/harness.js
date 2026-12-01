// Desk batches walkthrough for .agents/bin/browser: the record hub and hover card pass plus the Batch 1 section (FEAT-001, header scope chip) and the Batch 2 section (FEAT-002, context column donut and Home tiles) and the Batch 3 section (FEAT-004, live updates and tidy activity) and the Batch 4 section (FEAT-005, lists stay tables on phones; B4_ONLY=1).
// Run from the worktree root.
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
const B2_ONLY = process.env.B2_ONLY === '1'; // run only the Batch 2 section
const B3_ONLY = process.env.B3_ONLY === '1'; // run only the Batch 3 section (FEAT-004)
const B4_ONLY = process.env.B4_ONLY === '1'; // run only the Batch 4 section (FEAT-005)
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
    // Leave the page first so it stops calling a server that is about to go away.
    try { await evaluate(`location.href = 'about:blank'`); await new Promise((r) => setTimeout(r, 500)); } catch { /* the page may already be gone */ }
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

  // ---- Batch 1 (FEAT-001): the scope control is a header chip ---------------------------
  const chipText = () => evaluate(`(() => { const el = document.querySelector('[data-scope-chip]') || document.querySelector('[data-scope-strip]'); return el ? el.innerText.replace(/\\s+/g, ' ').trim() : null; })()`);
  // WCAG 1.4.11: the chip's outline against the header, resolved to sRGB through a canvas.
  const edgeContrast = () => evaluate(`(() => {
    const chip = document.querySelector('[data-scope-chip]'); const header = document.querySelector('header');
    if (!chip || !header) return null;
    const rgb = (css) => { const c = document.createElement('canvas'); c.width = c.height = 1; const x = c.getContext('2d', { willReadFrequently: true }); x.fillStyle = '#000'; x.fillStyle = css; x.fillRect(0, 0, 1, 1); return [...x.getImageData(0, 0, 1, 1).data].slice(0, 3); };
    const lum = ([r, g, b]) => { const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
    const a = lum(rgb(getComputedStyle(chip).borderTopColor)); const b = lum(rgb(getComputedStyle(header).backgroundColor));
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
  })()`);
  const clickChip = () => evaluate(`(document.querySelector('[data-scope-chip]') || document.querySelector('[data-scope-strip]')).click()`);
  const options = () => evaluate(`[...document.querySelectorAll('[role="option"], [role="menuitemradio"]')].map((o) => o.innerText.replace(/\\s+/g, ' ').trim())`);
  const escape = () => evaluate(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`);
  // The Workspace's per-session write limit counts each page's heartbeat, so loads are paced to stay under it (the limit itself is left as configured).
  const paced = async (url) => { await goto(url); await new Promise((r) => setTimeout(r, 2500)); };
  async function batch1(ws, scopeType, recordId, listType, sharedType) {
    for (const t of ['light', 'dark']) {
      await theme(t);
      for (const [w, hgt] of WIDTHS) {
        await setViewport(w, hgt);
        await paced(`${ws.base}/view/${scopeType}`);
        await waitFor(`!!document.querySelector('[data-scope-chip], [data-scope-strip]')`, `the scope chip at ${w} ${t}`, 40000);
        const text = await chipText();
        assert(/^\S.*: All$/.test(text) || /^Viewing\b.* All$/.test(text), `the closed chip should read "{Label}: All": ${text}`);
        assert(!/scope/i.test(text), `the chip says Scope: ${text}`);
        const overflow = await evaluate(`document.documentElement.scrollWidth > document.documentElement.clientWidth + 1`);
        assert(!overflow, `the page scrolls sideways at ${w} ${t}`);
        if (w >= 640) {
          const ratio = await edgeContrast();
          assert(ratio >= 3, `the chip outline is ${ratio} to 1 on the header at ${w} ${t}`);
          assert(await evaluate(`!!document.querySelector('header [data-scope-chip]')`), 'the chip is not in the header');
        } else {
          const h = await evaluate(`Math.round(document.querySelector('[data-scope-strip]').getBoundingClientRect().height)`);
          assert(h === 40, `the phone strip is ${h}px, not 40`);
        }
        assert(await evaluate(`!document.querySelector('[data-scope-switcher]')`), 'the old sidebar switcher is still there');
        if (w === 375) assert(await evaluate(`![...document.querySelectorAll('[data-bottom-nav] button')].some((b) => /^(All|Viewing)/.test(b.innerText.trim()))`), 'the phone bar still has a scope destination');
        await shot(`${ws.tag}-b1-closed-${t}-${w}`);
      }
    }
    await expectNoErrors();
    await theme('light');
    // Open, pick, recent, page chips and the shortcut at desktop width.
    await setViewport(1440, 900);
    await paced(`${ws.base}/view/${scopeType}`);
    await waitFor(`!!document.querySelector('[data-scope-chip]')`, 'chip', 40000);
    await clickChip();
    await waitFor(`document.querySelectorAll('[role="option"]').length > 1`, 'popover options', 8000);
    const opts = await options();
    assert(/^All /.test(opts[0]), `the first option should be All: ${opts[0]}`);
    await shot(`${ws.tag}-b1-open-light`);
    const pick = opts.find((o) => !/^All /.test(o));
    await evaluate(`[...document.querySelectorAll('[role="option"]')].find((o) => o.innerText.trim().startsWith(${JSON.stringify(pick)})).click()`);
    await waitFor(`document.querySelector('[data-scope-chip]').innerText.includes(${JSON.stringify(pick)})`, 'the chip shows the pick', 20000);
    await clickChip();
    await waitFor(`[...document.querySelectorAll('[role="group"]')].some((g) => /Recent/.test(g.innerText))`, 'a Recent group', 8000);
    await shot(`${ws.tag}-b1-recent-light`);
    await escape();
    await paced(`${ws.base}/view/${listType}`);
    await waitFor(`!!document.querySelector('[data-scope-filter]')`, 'the page filter chip', 40000);
    const page = await evaluate(`document.querySelector('[data-scope-filter]').innerText.trim()`);
    assert(/^Showing .+ only$/.test(page), `the page chip should say Showing ... only: ${page}`);
    await shot(`${ws.tag}-b1-page-chip-light`);
    if (sharedType) {
      await paced(`${ws.base}/view/${sharedType}`);
      await waitFor(`!!document.querySelector('[data-scope-filter]')`, 'the page filter chip on a shared list', 40000);
      const shared = await evaluate(`document.querySelector('[data-scope-filter]').innerText.trim()`);
      assert(/^Not narrowed by .+: showing all( [\d,]+)?$/.test(shared), `the shared page chip says: ${shared}`);
      await shot(`${ws.tag}-b1-shared-chip-light`);
    }
    await paced(`${ws.base}/view/${listType}`);
    await waitFor(`!!document.querySelector('[data-scope-chip]')`, 'chip', 40000);
    await evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'K', ctrlKey: true, shiftKey: true, bubbles: true }))`);
    await waitFor(`document.querySelectorAll('[role="option"]').length > 1`, 'the picker opened by Ctrl+Shift+K', 8000);
    await escape();
    await expectNoErrors();
    // The hub keeps the chip, with a lock cue.
    for (const t of ['light', 'dark']) {
      await theme(t);
      for (const [w, hgt] of WIDTHS) {
        await setViewport(w, hgt);
        await paced(`${ws.base}/view/${scopeType}/${recordId}`);
        await waitFor(`!!document.querySelector('[data-record-hub]') && !!document.querySelector('[data-scope-chip], [data-scope-strip]')`, `hub chip at ${w} ${t}`, 40000);
        const label = await evaluate(`(document.querySelector('[data-scope-chip]') || document.querySelector('[data-scope-strip]')).getAttribute('aria-label')`);
        assert(/You are on the page of/.test(label), `the hub chip has no lock cue: ${label}`);
        assert(await evaluate(`!!document.querySelector('[data-scope-chip] svg.lucide-lock, [data-scope-strip] svg.lucide-lock')`), 'no lock icon in the hub chip');
        await shot(`${ws.tag}-b1-hub-${t}-${w}`);
      }
    }
    await expectNoErrors();
    await theme('light');
    // Phone sheet, then back to All.
    await setViewport(375, 812);
    await paced(`${ws.base}/view/${listType}`);
    await waitFor(`!!document.querySelector('[data-scope-strip]')`, 'phone strip', 40000);
    await clickChip();
    await waitFor(`document.querySelectorAll('[role="menuitemradio"]').length > 1`, 'phone sheet', 8000);
    await shot(`${ws.tag}-b1-sheet-light-375`);
    await evaluate(`[...document.querySelectorAll('[role="menuitemradio"]')][0].click()`);
    await waitFor(`/All$/.test(document.querySelector('[data-scope-strip]').innerText.trim())`, 'All picked again', 10000);
  }
  // ---- Batch 2 (FEAT-002): context column donut and Home tiles ---------------------------
  const palette = (p) => evaluate(`document.documentElement.dataset.charts = ${JSON.stringify(p)}`);
  // Opens one record of `listType` in the context column that draws a donut; returns false when none does.
  async function openDonutRecord(ws, listType) {
    await goto(`${ws.base}/view/${listType}`);
    await waitFor(`document.querySelectorAll('tbody tr[tabindex]').length > 0`, `${listType} rows`, 40000);
    const rows = await evaluate(`document.querySelectorAll('tbody tr[tabindex]').length`);
    for (let i = 0; i < Math.min(rows, 12); i++) {
      await evaluate(`document.querySelectorAll('tbody tr[tabindex]')[${i}]?.click()`);
      await new Promise((r) => setTimeout(r, 1500));
      if (await evaluate(`!!document.querySelector('[data-donut]')`)) return true;
    }
    await shot(`${ws.tag}-b2-nodonut`);
    return false;
  }
  async function donutChecks(ws, label) {
    const info = await evaluate(`(() => {
      const donut = document.querySelector('[data-donut]');
      const amounts = [...donut.querySelectorAll('[data-donut-amount]')];
      const box = donut.closest('[data-record-context]') || donut.parentElement;
      const edge = box.getBoundingClientRect().right;
      const clipped = amounts.filter((a) => a.scrollWidth > a.clientWidth + 1 || a.getBoundingClientRect().right > edge + 1).map((a) => a.textContent);
      const fills = [...donut.querySelectorAll('[data-donut-slice]')].map((c) => getComputedStyle(c).stroke);
      return { clipped, fills, bars: !!document.querySelector('[role="progressbar"]'), slices: fills.length, amounts: amounts.map((a) => a.textContent) };
    })()`);
    assert(info.clipped.length === 0, `${label}: clipped amounts ${info.clipped.join(' | ')}`);
    assert(!info.bars, `${label}: a progress bar is left in the context column`);
    assert(new Set(info.fills).size === info.slices, `${label}: slice colours repeat: ${info.fills.join(' ')}`);
    return info;
  }
  async function batch2Column(ws, listType) {
    for (const t of ['dark', 'light']) {
      await theme(t);
      for (const pal of ['match', 'vivid']) {
        // The context column exists from 1280 px; narrower screens keep the page's own sheet.
        for (const [w, hgt] of WIDTHS.filter(([width]) => width >= 1280)) {
          await setViewport(w, hgt);
          const found = await openDonutRecord(ws, listType);
          assert(found, `no ${listType} record draws a donut in its context column at ${w} ${t}`);
          await palette(pal);
          await new Promise((r) => setTimeout(r, 400));
          const info = await donutChecks(ws, `${listType} ${pal} ${t} ${w}`);
          assert(info.slices >= 2, 'a donut with fewer than two slices');
          if (pal === 'match' || w === 1440) await shot(`${ws.tag}-b2-column-${pal}-${t}-${w}`);
        }
      }
    }
    await palette('match');
    await theme('light');
    await expectNoErrors();
  }
  async function batch2Home(ws) {
    for (const t of ['light', 'dark']) {
      await theme(t);
      for (const [w, hgt] of WIDTHS) {
        await setViewport(w, hgt);
        await paced(`${ws.base}/view`);
        await waitFor(`document.querySelectorAll('section[aria-label="Home"] .grid > button').length >= 2`, `Home tiles at ${w} ${t}`, 40000);
        await new Promise((r) => setTimeout(r, 2500));
        const tiles = await evaluate(`[...document.querySelectorAll('section[aria-label="Home"] .grid > button')].filter((b) => b.querySelector('.text-3xl')).map((b) => ({ h: Math.round(b.getBoundingClientRect().height), facts: [...b.querySelectorAll('[data-stat-facts]')].map((f) => ({ h: Math.round(f.getBoundingClientRect().height), text: f.innerText.trim(), all: f.title })) }))`);
        assert(tiles.length >= 2, `only ${tiles.length} count tiles at ${w} ${t}`);
        assert(new Set(tiles.map((x) => x.h)).size === 1, `Home tiles differ in height at ${w} ${t}: ${tiles.map((x) => x.h).join(',')}`);
        for (const tile of tiles) for (const f of tile.facts) assert(f.h === 16, `a fact line is ${f.h}px tall at ${w} ${t}`);
        const overflow = await evaluate(`document.documentElement.scrollWidth > document.documentElement.clientWidth + 1`);
        assert(!overflow, `Home scrolls sideways at ${w} ${t}`);
        await shot(`${ws.tag}-b2-home-${t}-${w}`);
      }
    }
    await theme('light');
    await expectNoErrors();
  }
  // ---- Batch 3 (FEAT-004): live updates and tidy activity -------------------------------
  // Edits go through an in-page fetch to the Connect JSON endpoints, which bypasses the
  // Desk's own cache, so only the change stream can update the open page.
  // evaluate does not wait for promises: start the fetch, park its answer on window, poll for it.
  async function call(procedure, body) {
    await evaluate(`(() => { window.__call = null; (async () => {
      const csrf = window.__athenaCsrf || (window.__athenaCsrf = await (async () => {
        const res = await fetch('/athena.v1.AuthService/GetSession', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'Connect-Protocol-Version': '1' }, body: '{}' });
        return (/"csrfToken"\\s*:\\s*"([^"]+)"/.exec(await res.text()) || [])[1] || '';
      })());
      const res = await fetch('/athena.v1.' + ${JSON.stringify(procedure)}, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'Connect-Protocol-Version': '1', 'X-CSRF-Token': csrf }, body: ${JSON.stringify(JSON.stringify(body))} });
      window.__call = { status: res.status, body: await res.json() };
    })().catch((e) => { window.__call = { status: -1, body: { error: String(e) } }; }); return true; })()`);
    for (let i = 0; i < 100; i++) {
      const out = await evaluate(`JSON.stringify(window.__call)`);
      if (out && out !== 'null') return JSON.parse(out);
      await new Promise((r) => setTimeout(r, 50));
    }
    throw new Error(`no answer from ${procedure}`);
  }
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  // The time from the write until `expr` is true in the page, or -1 after `limit` ms.
  async function within(expr, limit) {
    const t0 = Date.now();
    while (Date.now() - t0 < limit) {
      if (await evaluate(expr)) return Date.now() - t0;
      await sleep(50);
    }
    return -1;
  }
  async function batch3(ws, listType, field, field2, recordId) {
    for (const t of ['light', 'dark']) {
      await theme(t);
      await setViewport(1440, 900);
      await goto(`${ws.base}/view/${listType}`);
      await waitFor(`document.querySelectorAll('tbody tr[tabindex]').length > 0`, `${listType} rows`, 40000);
      await evaluate(`document.querySelector('tbody tr[data-row-id="${recordId}"]')?.click()`);
      await waitFor(`!!document.querySelector('[data-record-context]')`, 'context column', 20000);
      await sleep(1500);
      const before = await call('RecordService/GetRecord', { recordTypeKey: listType, id: recordId });
      assert(before.status === 200, `GetRecord answered ${before.status}`);
      const revision = before.body.record.revision;
      const mark = `Live ${t} ${Date.now() % 100000}`;
      const edit = await call('RecordService/UpdateRecord', { recordTypeKey: listType, id: recordId, expectedRevision: String(revision), values: { [field]: { stringValue: mark } } });
      assert(edit.status === 200, `UpdateRecord answered ${edit.status} ${JSON.stringify(edit.body).slice(0, 200)}`);
      const rowMs = await within(`!![...document.querySelectorAll('tbody tr[data-row-id="${recordId}"]')].find((r) => r.textContent.includes(${JSON.stringify(mark)}))`, 4000);
      const ctxMs = await within(`(document.querySelector('[data-record-context]')?.textContent || '').includes(${JSON.stringify(mark)})`, 4000);
      console.log(`[batch3] ${ws.tag} ${t}: row changed after ${rowMs} ms, context column after ${ctxMs} ms`);
      assert(rowMs >= 0 && rowMs <= 1000, `the table row did not change within 1 s (${rowMs})`);
      assert(ctxMs >= 0 && ctxMs <= 1000, `the context column did not change within 1 s (${ctxMs})`);
      await shot(`${ws.tag}-b3-row-${t}`);
      // A new record: the quick counts, the sidebar count and Home move without a reload.
      const made = await call('RecordService/CreateRecord', { recordTypeKey: listType, values: { [field]: { stringValue: `New ${mark}` } } });
      assert(made.status === 200, `CreateRecord answered ${made.status} ${JSON.stringify(made.body).slice(0, 200)}`);
      const newMs = await within(`!!document.querySelector('[data-new-records]')`, 4000);
      assert(newMs >= 0 && newMs <= 1000, `no "N new" notice within 1 s (${newMs})`);
      const shown = await evaluate(`document.querySelectorAll('tbody tr[tabindex]').length`);
      await shot(`${ws.tag}-b3-new-${t}`);
      // Quick counts: a type with a stored choice field of 2 to 6 choices whose required fields are text or that choice.
      const types = (await call('RecordTypeService/ListRecordTypes', {})).body.recordTypes || [];
      const pillType = types.find((rt) => rt.kind !== 'child' && !rt.submittable && (rt.fields || []).some((f) => f.type === 'Enum' && !f.live && (f.enumValues || []).length >= 2 && (f.enumValues || []).length <= 6)
        && (rt.fields || []).every((f) => !f.required || f.type === 'Text' || f.type === 'Enum'));
      if (pillType) {
        await goto(`${ws.base}/view/${pillType.key}`);
        await waitFor(`document.querySelectorAll('[aria-label="Quick counts"] button').length > 1 && !(document.querySelector('[aria-label="Quick counts"]').textContent.includes('—'))`, 'quick counts', 40000);
        await sleep(1200);
        const pills = () => evaluate(`[...document.querySelectorAll('[aria-label="Quick counts"] button')].map((b) => b.textContent.trim()).join(' | ')`);
        const pillsBefore = await pills();
        const choice = pillType.fields.find((f) => f.type === 'Enum' && (f.enumValues || []).length >= 2);
        const values = {};
        for (const f of pillType.fields) if (f.required && f.type === 'Text') values[f.key] = { stringValue: `Pill ${mark}` };
        values[choice.key] = { stringValue: choice.enumValues[0].value };
        const pm = await call('RecordService/CreateRecord', { recordTypeKey: pillType.key, values });
        assert(pm.status === 200, `CreateRecord on ${pillType.key} answered ${pm.status} ${JSON.stringify(pm.body).slice(0, 200)}`);
        const pillMs = await within(`[...document.querySelectorAll('[aria-label="Quick counts"] button')].map((b) => b.textContent.trim()).join(' | ') !== ${JSON.stringify(pillsBefore)}`, 4000);
        console.log(`[batch3] ${ws.tag} ${t}: quick counts on ${pillType.key} changed after ${pillMs} ms (${pillsBefore} -> ${await pills()})`);
        assert(pillMs >= 0 && pillMs <= 1000, `the quick counts did not change within 1 s (${pillMs})`);
        await shot(`${ws.tag}-b3-pills-${t}`);
      } else console.log(`[batch3] ${ws.tag}: no type with quick counts to check`);
      // Home: the lead line counts every record.
      await goto(`${ws.base}/view`);
      await waitFor(`!!document.querySelector('section[aria-label="Home"] .lead')`, 'Home lead line', 40000);
      await sleep(2500);
      const lead = () => evaluate(`document.querySelector('section[aria-label="Home"] .lead').textContent`);
      const leadBefore = await lead();
      const second = await call('RecordService/CreateRecord', { recordTypeKey: listType, values: { [field]: { stringValue: `Home ${mark}` } } });
      assert(second.status === 200, `CreateRecord answered ${second.status}`);
      const homeMs = await within(`document.querySelector('section[aria-label="Home"] .lead').textContent !== ${JSON.stringify(leadBefore)}`, 4000);
      console.log(`[batch3] ${ws.tag} ${t}: Home changed after ${homeMs} ms (${leadBefore.trim()} -> ${(await lead()).trim()})`);
      assert(homeMs >= 0 && homeMs <= 1000, `Home did not change within 1 s (${homeMs})`);
      await shot(`${ws.tag}-b3-home-${t}`);
      assert(shown > 0, 'the list emptied');
    }
    // Tidy activity: a very long value never prints, the list is capped and nothing overflows the column.
    await theme('light');
    await goto(`${ws.base}/view/${listType}`);
    await waitFor(`document.querySelectorAll('tbody tr[data-row-id="${recordId}"]').length > 0`, 'the edited row', 40000);
    const cur = await call('RecordService/GetRecord', { recordTypeKey: listType, id: recordId });
    let rev = cur.body.record.revision;
    const long = 'Welcome all '.repeat(10).trim();
    // Two fields in turn, so neighbouring edits do not merge into one line; the last edit is long.
    const plan = [[field2, '+254700000001'], [field, 'Short one'], [field2, '+254700000002'], [field, 'Short two'], [field2, '+254700000003'], [field, 'Short three'], [field2, '+254700000004'], [field, long]];
    for (const [key, text] of plan) {
      const r = await call('RecordService/UpdateRecord', { recordTypeKey: listType, id: recordId, expectedRevision: String(rev), values: { [key]: { stringValue: text } } });
      assert(r.status === 200, `UpdateRecord answered ${r.status}`);
      rev = r.body.record.revision;
    }
    await evaluate(`document.querySelector('tbody tr[data-row-id="${recordId}"]')?.click()`);
    await waitFor(`document.querySelectorAll('[data-record-context] ol > li').length > 0`, 'activity lines', 20000);
    await sleep(800);
    const activity = await evaluate(`(() => {
      const column = document.querySelector('[data-record-context]').getBoundingClientRect();
      const lines = [...document.querySelectorAll('[data-record-context] ol > li')];
      return { count: lines.length, text: lines.map((l) => l.innerText), over: lines.filter((l) => l.getBoundingClientRect().right > column.right + 1 || l.getBoundingClientRect().height > column.height).length, tall: Math.max(...lines.map((l) => Math.round(l.getBoundingClientRect().height))) };
    })()`);
    console.log(`[batch3] ${ws.tag} activity: ${activity.count} lines, tallest ${activity.tall}px`);
    assert(activity.count === 5, `${activity.count} activity lines, expected the cap of 5`);
    assert(activity.over === 0, 'an activity line is wider or taller than the column');
    assert(!activity.text.some((line) => line.includes(long)), 'a long value is printed in the activity list');
    assert(activity.text.some((line) => /edited/.test(line)), `no "edited" line: ${activity.text.join(' | ')}`);
    await shot(`${ws.tag}-b3-activity-light`);
    await theme('dark');
    await goto(`${ws.base}/view/${listType}`);
    await waitFor(`document.querySelectorAll('tbody tr[data-row-id="${recordId}"]').length > 0`, 'the edited row', 40000);
    await evaluate(`document.querySelector('tbody tr[data-row-id="${recordId}"]')?.click()`);
    await waitFor(`document.querySelectorAll('[data-record-context] ol > li').length > 0`, 'activity lines', 20000);
    await sleep(600);
    await shot(`${ws.tag}-b3-activity-dark`);
    await theme('light');
    await expectNoErrors();
  }
  // ---- Batch 4 (FEAT-005): lists stay tables on phones ---------------------------------
  const sleepB4 = (ms) => new Promise((r) => setTimeout(r, ms));
  async function listState(type) {
    await goto(`${B4.ws.base}/view/${type}`);
    await waitFor(`document.querySelectorAll('tbody tr[data-row-id]').length > 0`, `${type} rows`, 40000);
    await sleepB4(2500);
  }
  const rowTexts = () => evaluate(`[...document.querySelectorAll('tbody tr[data-row-id]')].slice(0, 3).map((tr) => [...tr.querySelectorAll('td[data-cell="data"]')].map((td) => td.textContent.trim()).sort())`);
  const B4 = { ws: null };
  async function batch4(ws, types) {
    B4.ws = ws; console.log('[batch4] start ' + ws.tag);
    for (const type of types) {
      await theme('light');
      await setViewport(1280, 900);
      await listState(type);
      const desktop = await rowTexts();
            for (const t of ['light', 'dark']) {
        await theme(t);
        for (const [w, hgt] of [[375, 812], [390, 844], [768, 1024]]) {
          await setViewport(w, hgt);
          await listState(type);
          const tag = `${type} ${t} ${w}`;
          const info = await evaluate(`(() => {
            const frame = document.querySelector('.datatable-frame');
            const table = frame.querySelector('table');
            const heads = [...frame.querySelectorAll('thead tr')].length;
            const stacked = !!document.querySelector('.datatable-stacked') || getComputedStyle(frame.querySelector('tbody tr')).display === 'block';
            const doc = document.documentElement;
            const stockCells = [...frame.querySelectorAll('td[data-cell="data"]')].filter((td) => { const i = [...td.parentElement.children].indexOf(td); const th = frame.querySelectorAll('thead th')[i]; return th && /^(On hand|Available)/.test(th.textContent.trim()); }).map((td) => td.textContent.trim());
            return { heads, stacked, pageScroll: doc.scrollWidth > doc.clientWidth + 1, frameScrolls: frame.scrollWidth > frame.clientWidth + 1 || table.parentElement.scrollWidth > table.parentElement.clientWidth + 1, rowH: Math.round(frame.querySelector('tbody tr[data-row-id]').getBoundingClientRect().height), stockCells };
          })()`);
          assert(info.heads === 1, `${tag}: ${info.heads} header rows`);
          assert(!info.stacked, `${tag}: rows still stack as cards`);
          assert(!info.pageScroll, `${tag}: the page scrolls sideways`);
          assert(info.rowH >= 40 && info.rowH <= 60, `${tag}: row height ${info.rowH}px`);
          assert(info.stockCells.every((c) => c !== ''), `${tag}: an empty stock cell`);
          const phone = await rowTexts();
          assert(JSON.stringify(phone) === JSON.stringify(desktop), `${tag}: values differ from desktop ${JSON.stringify(phone).slice(0, 200)} vs ${JSON.stringify(desktop).slice(0, 200)}`);
          // Scroll the frame sideways: the pinned first column stays at the left edge.
          const pin = await evaluate(`(() => {
            const scrollers = [document.querySelector('.datatable-frame'), document.querySelector('.datatable-frame [data-slot="table-container"]')].filter(Boolean);
            const s = scrollers.find((el) => el.scrollWidth > el.clientWidth + 1);
            if (s) s.scrollLeft = 400;
            const th = document.querySelector('.datatable-frame thead th[data-pinned]');
            const td = document.querySelector('.datatable-frame tbody td[data-pinned]');
            const edge = (s || document.querySelector('.datatable-frame')).getBoundingClientRect().left;
            return { scrolled: s ? s.scrollLeft : 0, thLeft: Math.round(th.getBoundingClientRect().left - edge), tdLeft: Math.round(td.getBoundingClientRect().left - edge), page: document.documentElement.scrollWidth > document.documentElement.clientWidth + 1, heads: [...document.querySelectorAll('.datatable-frame thead th')].filter((x) => x.getBoundingClientRect().width > 0).length };
          })()`);
          console.log(`[batch4] ${tag}: row ${info.rowH}px, frame scrolls ${info.frameScrolls}, scrolled ${pin.scrolled}, pinned th ${pin.thLeft} td ${pin.tdLeft}, columns ${pin.heads}`);
          if (w < 640 && pin.scrolled > 0) {
            assert(Math.abs(pin.thLeft) <= 34 && Math.abs(pin.tdLeft) <= 34, `${tag}: first column not pinned (${pin.thLeft}, ${pin.tdLeft})`);
          }
          assert(!pin.page, `${tag}: the page scrolls sideways after scrolling the table`);
          await shot(`${ws.tag}-b4-${type}-${t}-${w}`);
          if (w < 640) {
            await evaluate(`document.querySelectorAll('.datatable-frame').forEach((f) => { f.scrollLeft = 0; f.querySelector('[data-slot="table-container"]')?.scrollTo?.(0, 0); })`);
            // A row tap opens the record (its route and form), and nothing scrolls the page sideways.
            const rowId = await evaluate(`document.querySelector('tbody tr[data-row-id]').dataset.rowId`);
            await evaluate(`document.querySelector('tbody tr[data-row-id]').click()`);
            await waitFor(`location.pathname.endsWith(${JSON.stringify('/' + rowId)}) && !!document.querySelector('form, [data-record-form], .entry-form-sections')`, `${tag}: the row opens its record`, 15000);
            await sleepB4(800);
            const after = await evaluate(`document.documentElement.scrollWidth > document.documentElement.clientWidth + 1`);
            if (after) {
              const wide = await evaluate(`[...document.querySelectorAll('body *')].filter((el) => el.getBoundingClientRect().right > document.documentElement.clientWidth + 1).slice(0, 6).map((el) => el.tagName + '.' + String(el.className).slice(0, 60) + ' ' + Math.round(el.getBoundingClientRect().right)).join(' | ')`);
              console.log(`[batch4] ${tag}: wide elements ${wide}`);
              await shot(`${ws.tag}-b4-${type}-open-${t}-${w}-wide`);
            }
            assert(!after, `${tag}: the record view made the page scroll sideways`);
            await shot(`${ws.tag}-b4-${type}-open-${t}-${w}`);
          }
        }
      }
    }
    await theme('light');
    await expectNoErrors();
  }
  // ---- 1. the event-management sample ------------------------------------------------
  const events = await openWorkspace('event', 'Test Athena Hub Event', async () => {});
  events.tag = 'event';
  events.theme = 'light';
  try {
    assert(events.created.includes('Applied the event-management sample'), 'the sample did not apply');
    const clientId = idOf(events.athena('records', 'list', 'client', '--json'));
    await theme('light');
    if (!B2_ONLY && !B3_ONLY && !B4_ONLY) {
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
      await batch1(events, 'client', clientId, 'sales_invoice', 'supplier');

    }
    if (!B3_ONLY && !B4_ONLY) {
      await batch2Column(events, 'goods_receipt');
      await batch2Home(events);
    }
    if (!B4_ONLY) await batch3(events, 'client', 'name', 'phone', clientId);
    if (!B2_ONLY && !B3_ONLY) await batch4(events, ['payment', 'sales_invoice', 'client', 'goods_receipt']);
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
  await expectNoErrors();
  shop.theme = 'light';
  try {
    await theme('light');
    if (!B2_ONLY && !B3_ONLY && !B4_ONLY) {
      await checkHover(shop, 'wk_job');
      await expectNoErrors();
      await checkHub(shop, 'wk_customer', customerId, 'Job');
      await matrix(shop, `/view/wk_customer/${customerId}`, 'hub');
      await leaveHub(shop, 'wk_customer');
      await expectNoErrors();
      await batch1(shop, 'wk_customer', customerId, 'wk_job', 'wk_catalog');
    }
    if (!B3_ONLY && !B4_ONLY) await batch2Home(shop);
    if (!B4_ONLY) await batch3(shop, 'wk_customer', 'name', 'phone', customerId);
    if (!B2_ONLY && !B3_ONLY) await batch4(shop, ['wk_job', 'wk_customer', 'wk_bill']);
    await expectNoErrors();
  } finally {
    await closeWorkspace(shop);
  }
};
