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

    await setViewport(1440, 900);
    for (const t of ['dish', 'guest', 'event']) {
      await goto(`${base}/view/${t}`);
      await waitFor(`document.body.textContent.includes('Recent')`, `${t} open`, 30000);
    }
    await waitFor(`document.body.textContent.includes('Recent')`, 'recent group');
    await waitFor(`[...document.querySelectorAll('[data-slot="sidebar"] button')].some((b) => b.textContent.includes('Saved lists'))`, 'saved lists caption', 30000);
    const captions = await evaluate(`[...document.querySelectorAll('[data-slot="sidebar"] button[aria-expanded]')].map((b) => b.textContent.trim())`);
    for (const word of ['Records', 'Saved lists', 'Related records']) assert(captions.some((c) => c.startsWith(word)), `caption ${word} missing: ${captions.join(' | ')}`);
    assert(!(await evaluate(`document.querySelector('[data-slot="sidebar"] [data-slot="sidebar-footer"]').textContent.includes('administrator')`)), 'user card still in the footer');
    assert(!(await evaluate(`[...document.querySelectorAll('header button')].some((b) => b.textContent.trim().startsWith('Administrator'))`)), 'name still in the header');
    await shot(`sidebar-view-${THEME}`);
    await evaluate(`(() => { const c = document.querySelector('[data-slot="sidebar-content"]'); const r = [...c.querySelectorAll('button[aria-expanded]')].find((b) => b.textContent.includes('Saved lists')); c.scrollTop = r.offsetTop - 80; return true })()`);
    await shot(`sidebar-view-lists-${THEME}`);
    await evaluate(`(() => { const c = document.querySelector('[data-slot="sidebar-content"]'); c.scrollTop = c.scrollHeight; return true })()`);
    await shot(`sidebar-view-related-${THEME}`);
    const labels = await evaluate(`[...document.querySelectorAll('[data-slot="sidebar"] [data-sidebar="menu-button"]')].map((b) => b.textContent.trim().replace(/\\s+/g, ' '))`);
    console.log('LABELS', JSON.stringify(labels));
    await evaluate(`[...document.querySelectorAll('[data-slot="sidebar"] [data-sidebar="menu-button"]')].find((b) => b.textContent.includes('RSVP yes, details missing')).click()`);
    await waitFor(`location.pathname.endsWith('/rsvp')`, 'saved list opens its record type');
    await waitFor(`[...document.querySelectorAll('button[aria-pressed="true"]')].some((b) => b.textContent.includes('RSVP yes, details missing'))`, 'saved list applied', 30000);
    await shot(`sidebar-list-applied-${THEME}`);
    await goto(`${base}/view/event`);
    await waitFor(`document.body.textContent.includes('Recent')`, 'back on event');
    assert(await evaluate(`[...document.querySelectorAll('[data-slot="sidebar"] p')].some((p) => p.textContent.trim() === 'Recent')`), 'recent caption');
    await goto(`${base}/build/settings`);
    await waitFor(`document.body.textContent.includes('Workspace preferences')`, 'settings', 30000);
    await shot(`sidebar-build-${THEME}`);
    await setViewport(800, 900);
    await goto(`${base}/view/guest`);
    await waitFor(`!!document.querySelector('[data-slot="sidebar"]')`, 'rail', 30000);
    await shot(`sidebar-rail-${THEME}`);
    await expectNoErrors();
  } finally {
    if (server) server.kill('SIGTERM');
    dropDB();
    fs.rmSync(scratch, { recursive: true, force: true });
  }
};
