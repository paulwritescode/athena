// Desk Linear slice 1-2 walkthrough (derived from the F5 walkthrough): athena new --sample event-management
// into a throwaway home, then the Desk (records, Reports lists, Rules) and
// the public RSVP and event pages, in one theme per run.
//
//   DESK_THEME=light .agents/bin/suite --label "F5 walk light" -- \
//     /abs/.agents/bin/browser /abs/athena-erp-f5/.agents/tasks/beta-f5/walkthrough-scenario.js \
//     --theme light --shots /tmp/desk-linear-light
//
// The harness's own server and database only carry the sign-in; this
// scenario starts a second server (athena run) on the sample Workspace it
// creates, signs in there through a reset challenge, and drops that
// Workspace's database afterwards. No secret, password or challenge is
// printed.
const { spawn, spawnSync } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const net = require('net');
const os = require('os');
const path = require('path');

const ROOT = path.resolve(__dirname, '..', '..', '..');
const THEME = process.env.DESK_THEME === 'dark' ? 'dark' : 'light';
const NAME = `Test Athena Desk Linear ${THEME}`;
const SLUG = `test_athena_desk_linear_${THEME}`;

function serverDSN() {
  const line = fs.readFileSync(path.join(ROOT, '.env.local'), 'utf8').split('\n').find((l) => l.startsWith('ATHENA_DATABASE_URL='));
  const raw = line.slice('ATHENA_DATABASE_URL='.length).trim().replace(/^'|'$/g, '');
  const m = /^([^:]+):(.*)@tcp\(([^:)]+):(\d+)\)\//.exec(raw);
  if (!m) throw new Error('ATHENA_DATABASE_URL is not in the MariaDB form');
  return { user: m[1], pass: m[2], host: m[3], port: m[4], url: `${m[1]}:${m[2]}@tcp(${m[3]}:${m[4]})/` };
}

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.once('error', reject);
    srv.listen(0, '127.0.0.1', () => { const { port } = srv.address(); srv.close(() => resolve(port)); });
  });
}

module.exports = async ({ goto, shot, waitFor, evaluate, setViewport, assert, cdp, expectNoErrors }) => {
  const db = serverDSN();
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'desk-linear-'));
  const home = path.join(scratch, 'home');
  const fakeHome = path.join(scratch, 'user');
  const keyDir = path.join(scratch, 'keys');
  fs.mkdirSync(home); fs.mkdirSync(fakeHome); fs.mkdirSync(keyDir, { mode: 0o700 });
  const env = { ...process.env, HOME: fakeHome, XDG_CONFIG_HOME: path.join(fakeHome, '.config'), ATHENA_SECRETS_DIR: keyDir };
  delete env.ATHENA_DATABASE_URL;
  delete env.OTEL_EXPORTER_OTLP_ENDPOINT;
  const bin = path.join(ROOT, 'bin', 'athena');
  const athena = (cwd, ...args) => {
    const res = spawnSync(bin, args, { cwd, env, encoding: 'utf8' });
    if (res.status !== 0) throw new Error(`athena ${args[0]} ${args[1] || ''} failed: ${(res.stderr || res.stdout).slice(0, 400)}`);
    return res.stdout + res.stderr;
  };
  const dropDB = () => spawnSync('mariadb', ['-h', db.host, '-P', db.port, '-u', db.user, '-e', `DROP DATABASE IF EXISTS \`${SLUG}\``], { env: { ...process.env, MYSQL_PWD: db.pass } });
  dropDB();
  let server = null;
  try {
    // The home's server login, as athena init writes it (owner-only file).
    fs.writeFileSync(path.join(home, 'athena-home.yaml'), 'format_version: 1\ndatabase:\n  driver: mariadb\n  credentials_env: ATHENA_SERVER_URL\n');
    fs.writeFileSync(path.join(home, '.env.local'), `ATHENA_SERVER_URL='${db.url}'\n`, { mode: 0o600 });
    const created = athena(home, 'new', NAME, '--sample', 'event-management');
    assert(created.includes('Applied the event-management sample'), 'the sample did not apply');
    console.log(created.split('\n').filter((l) => l.startsWith('Applied')).join('\n'));
    const root = path.join(home, SLUG);
    const port = await freePort();
    // localhost, not 127.0.0.1: cookies ignore ports, so the harness's own
    // session on 127.0.0.1 must not collide with this one.
    const base = `http://localhost:${port}`;
    const log = fs.openSync(path.join(scratch, 'run.log'), 'w');
    server = spawn(bin, ['run', '--addr', `127.0.0.1:${port}`], { cwd: root, env, stdio: ['ignore', log, log] });
    for (let i = 0; ; i++) {
      try { if ((await fetch(`http://127.0.0.1:${port}/healthz`)).ok) break; } catch { /* not up yet */ }
      if (i > 120) throw new Error('the sample Workspace server did not start');
      await new Promise((r) => setTimeout(r, 500));
    }

    // Sign in on the sample Workspace as its root administrator.
    const reset = athena(root, 'user', 'reset', 'administrator');
    const challenge = /(?:Invite|Reset) challenge, shown once: (\S+)/.exec(reset)[1];
    const password = crypto.randomBytes(15).toString('base64url');
    await goto(`${base}/`);
    await waitFor(`!!document.querySelector('.sign-in')`, 'sample sign-in');
    await evaluate(`[...document.querySelectorAll('button')].find((b) => (b.textContent || '').includes('First login')).click()`);
    await waitFor(`!!document.querySelector('#complete-username')`, 'challenge form');
    await evaluate(`[...document.querySelectorAll('button')].find((b) => (b.textContent || '').trim() === 'Password reset').click()`);
    await waitFor(`document.body.textContent.includes('Reset code')`, 'reset purpose');
    for (const [id, value] of [['#complete-username', 'administrator'], ['#complete-challenge', challenge], ['#complete-password', password], ['#complete-confirm', password]]) {
      await evaluate(`(() => { const el = document.querySelector('${id}'); el.focus(); el.value = ${JSON.stringify(value)}; el.dispatchEvent(new Event('input', { bubbles: true })); return true; })()`);
    }
    await evaluate(`document.querySelector('form button[type="submit"]').click()`);
    await waitFor(`!document.querySelector('.sign-in')`, 'signed in on the sample');
    await evaluate(`localStorage.setItem('athena-theme', '${THEME}')`);

    // Home: the bento grid with real figures, and labels grouping the sidebar.
    await setViewport(1440, 900);
    await goto(`${base}/view`);
    await waitFor(`!!document.querySelector('section[aria-label="Home"]') && document.querySelectorAll('section[aria-label="Home"] svg').length >= 1`, 'home with a donut', 40000);
    const homeText = await evaluate(`document.querySelector('section[aria-label="Home"]').innerText`);
    assert(/Good (morning|afternoon|evening)/.test(homeText), `no greeting: ${homeText.slice(0, 80)}`);
    assert(homeText.includes('Records by list') && homeText.includes('Saved lists') && homeText.includes('Recently opened'), 'a home tile is missing');
    assert(!/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-/.test(homeText), 'an id shows on Home');
    await shot(`home-${THEME}`);
    const captions = await evaluate(`[...document.querySelectorAll('[data-slot="sidebar"] button[aria-expanded]')].map((b) => b.textContent.trim())`);
    for (const label of ['Events', 'Guests', 'Catering']) assert(captions.some((c) => c.startsWith(label)), `label group ${label} missing: ${captions.join(' | ')}`);
    const rowSel = `document.querySelector('tbody tr[tabindex]')`;
    const widths = [[1440, 900], [1280, 900], [1024, 768], [768, 1024], [375, 812]];
    for (const [w, h] of widths) {
      await setViewport(w, h);
      await goto(`${base}/view/event_registrations`.replace('event_registrations', 'rsvp'));
      await waitFor(`!!${rowSel}`, `rows at ${w}`, 30000);
      if (w === 1440) {
        await waitFor(`[...document.querySelectorAll('[aria-label="Quick counts"] button')].length > 3`, 'quick counts', 30000);
        await waitFor(`[...document.querySelectorAll('[aria-label="Quick counts"] button')].every((b) => !b.textContent.includes('—'))`, 'counts loaded', 30000);
        const first = await evaluate(`[...document.querySelectorAll('tbody tr')].slice(0, 5).map((r) => r.cells[2] ? r.cells[2].textContent.trim() : '')`);
        assert(first.every((t) => !/^[0-9a-f]{8}-[0-9a-f]{4}-/.test(t)), `an id leads the first column: ${first.join(' | ')}`);
        console.log('FIRST COLUMN', JSON.stringify(first));
      }
      await shot(`records-${THEME}-${w}`);
      await evaluate(`${rowSel}.click()`);
      if (w >= 1280) {
        await waitFor(`!!document.querySelector('[data-record-context]')`, `context column at ${w}`);
        await waitFor(`document.querySelector('[data-record-context]').textContent.includes('created this record')`, `activity sentence at ${w}`);
        assert(await evaluate(`[...document.querySelectorAll('[data-record-context] dt')].every((dt) => dt.getBoundingClientRect().height < 22)`), 'a property label wraps to two lines');
        assert(await evaluate(`[...document.querySelectorAll('[data-record-context] dd')].every((dd) => dd.getBoundingClientRect().height < 22)`), 'a property value wraps to two lines');
        const open = await evaluate(`getComputedStyle(document.querySelector('[data-context-column]')).display`);
        assert(open !== 'none', `column hidden at ${w}`);
        await shot(`records-selected-${THEME}-${w}`);
        const before = await evaluate(`document.querySelector('[data-record-context] h3').textContent`);
        await evaluate(`document.querySelector('[aria-label="Next record"]').click()`);
        await waitFor(`document.querySelector('[data-record-context] h3').textContent !== ${JSON.stringify(before)}`, `next record at ${w}`);
        assert(await evaluate(`document.querySelector('[aria-label="Previous record"]').disabled === false`), 'previous enabled after next');
        await evaluate(`[...document.querySelectorAll('button')].find((b) => b.textContent.includes('Close details') || b.getAttribute('aria-label') === 'Close details').click()`);
        await waitFor(`!document.querySelector('[data-record-context]')`, `context closed at ${w}`);
        const gone = await evaluate(`getComputedStyle(document.querySelector('[data-context-column]')).display`);
        assert(gone === 'none', `column still takes space at ${w}`);
      } else {
        await waitFor(`!document.querySelector('[data-record-context]')`, `no column at ${w}`);
        assert(await evaluate(`location.pathname.split('/').length > 3`), `row did not open the record at ${w}`);
        await shot(`records-opened-${THEME}-${w}`);
      }
    }
    // Children: an Event opens to show its schedule items, with names and no ids.
    await setViewport(1440, 900);
    await goto(`${base}/view/event`);
    await waitFor(`!!document.querySelector('tbody tr[data-row-id] button[aria-expanded]')`, 'expand toggle', 30000);
    await evaluate(`document.querySelector('tbody tr[data-row-id] button[aria-expanded]').click()`);
    await waitFor(`!!document.querySelector('[data-child-records] tbody tr')`, 'child rows', 30000);
    const kids = await evaluate(`document.querySelector('[data-child-records]').textContent`);
    assert(kids.includes('Event schedule item'), `child heading missing: ${kids.slice(0, 120)}`);
    assert(!/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-/.test(kids), 'an id shows in the child rows');
    await shot(`children-${THEME}`);
    // A detail sheet lands in the right column on desktop.
    await setViewport(1440, 900);
    await goto(`${base}/build/access`);
    await waitFor(`document.querySelectorAll('tbody tr[data-row-id]').length > 0`, 'access rows', 30000);
    await evaluate(`document.querySelector('tbody tr[data-row-id]').click()`);
    await waitFor(`!!document.querySelector('[data-context-column] [data-detail-sheet], [data-context-column] [data-context-panel]')`, 'detail in the column', 15000);
    assert(!(await evaluate(`!!document.querySelector('[data-slot="sheet-content"]')`)), 'a right sheet opened over the page on desktop');
    await shot(`detail-in-column-${THEME}`);
    // Phone: labelled groups in the nav, swipeable, a group opens its lists.
    await setViewport(375, 812);
    await goto(`${base}/view`);
    await waitFor(`!!document.querySelector('[data-bottom-nav-track]')`, 'bottom nav', 30000);
    const navLabels = await evaluate(`[...document.querySelectorAll('[data-bottom-nav-track] button')].map((b) => b.textContent.trim())`);
    for (const label of ['Home', 'Events', 'Guests', 'Catering']) assert(navLabels.includes(label), `phone nav lacks ${label}: ${navLabels.join(' | ')}`);
    assert(await evaluate(`(() => { const t = document.querySelector('[data-bottom-nav-track]'); return t.scrollWidth > t.clientWidth + 4 })()`), 'the phone nav does not swipe');
    await shot(`phone-nav-${THEME}`);
    await evaluate(`[...document.querySelectorAll('[data-bottom-nav-track] button')].find((b) => b.textContent.trim() === 'Guests').click()`);
    await waitFor(`[...document.querySelectorAll('[role="menuitem"]')].some((b) => b.textContent.includes('Invitation'))`, 'group drawer lists', 15000);
    await shot(`phone-group-${THEME}`);
    await setViewport(1440, 900);
    // Shell checks on other screens: a Build page, the new-record form, a stub.
    await setViewport(1440, 900);
    await goto(`${base}/build/settings`);
    await waitFor(`document.body.textContent.includes('Workspace preferences')`, 'settings', 30000);
    await shot(`build-settings-${THEME}`);
    await goto(`${base}/view/guest/new`);
    await waitFor(`document.querySelector('form') !== null`, 'new guest form', 30000);
    await shot(`new-record-${THEME}`);
    await expectNoErrors();
  } finally {
    if (server) server.kill('SIGTERM');
    dropDB();
    fs.rmSync(scratch, { recursive: true, force: true });
  }
};
