// F5 slice 6 checkpoint walkthrough: athena new --sample event-management
// into a throwaway home, then the Desk (records, Reports lists, Rules) and
// the public RSVP and event pages, in one theme per run.
//
//   F5_THEME=light .agents/bin/suite --label "F5 walk light" -- \
//     /abs/.agents/bin/browser /abs/athena-erp-f5/.agents/tasks/beta-f5/walkthrough-scenario.js \
//     --theme light --shots /tmp/f5-walk-light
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
const THEME = process.env.F5_THEME === 'dark' ? 'dark' : 'light';
const NAME = `Test Athena F5 Walk ${THEME}`;
const SLUG = `test_athena_f5_walk_${THEME}`;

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
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'f5-walk-'));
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
    // The RSVP signing key: a reference plus 32 random bytes, never printed.
    athena(root, 'secrets', 'save', '--key', 'rsvp_links', '--ref', 'rsvp_links');
    const keyFile = path.join(scratch, 'rsvp.key');
    fs.writeFileSync(keyFile, crypto.randomBytes(32), { mode: 0o600 });
    athena(root, 'secrets', 'rotate', '--key', 'rsvp_links', '--from', keyFile);
    fs.rmSync(keyFile);
    // Links expire with the event, so take a guest of the wedding (12
    // December 2026), the event still to come.
    const events = JSON.parse(athena(root, 'records', 'list', 'event', '--filter', `doc.event_type == 'social'`, '--json'));
    const wedding = (events.records || events)[0].id;
    const listed = JSON.parse(athena(root, 'records', 'list', 'rsvp', '--filter', `doc.response == 'invited' && doc.event == '${wedding}'`, '--json'));
    const records = listed.records || listed;
    const first = records[0];
    const linkValue = (v) => (v && typeof v === 'object' ? (v.stringValue || v.string_value) : v);
    const invitation = linkValue(first.values.invitation);
    assert(!!invitation, 'no invitation id on an unanswered RSVP');
    const link = athena(root, 'rsvp', 'link', invitation).split('\n')[0].trim();
    assert(link.startsWith('/rsvp/v1.'), `unexpected link ${link.slice(0, 12)}`);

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

    const desk = async (route, text, name) => {
      for (const [w, h] of [[1280, 900], [375, 812]]) {
        await setViewport(w, h);
        await goto(`${base}${route}`);
        await waitFor(`document.documentElement.classList.contains('dark') === ${THEME === 'dark'} && document.body.textContent.includes(${JSON.stringify(text)})`, `${name} at ${w}`, 30000);
        await shot(`${name}-${THEME}-${w}`);
      }
    };
    await desk('/view/rsvp', 'Zuri Tech Product Launch', 'desk-rsvps');
    await desk('/view/sales_invoice', 'Zuri Tech Solutions Ltd', 'desk-sales-invoices');
    await desk('/build/reports', 'Saved lists', 'desk-reports');
    await desk('/build/rules', 'A yes needs a diet answer', 'desk-rules');
    await desk('/build/ledger', 'Circle Space Ltd', 'desk-ledger');

    // Public pages follow the visitor's colour scheme.
    await cdp('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: THEME }] });
    const pub = async (route, text, name) => {
      for (const [w, h] of [[1280, 900], [375, 812]]) {
        await setViewport(w, h);
        await goto(`${base}${route}`);
        await waitFor(`document.body.textContent.includes(${JSON.stringify(text)})`, `${name} at ${w}`);
        await shot(`${name}-${THEME}-${w}`);
      }
    };
    await pub(`${link}/event`, 'shared with guests who have said yes', 'public-event-before-yes');
    await pub(link, 'you are invited', 'public-rsvp-form');
    // Yes with a health-data dietary need but no consent: refused.
    await setViewport(1280, 900);
    const answer = async (consent) => {
      await evaluate(`(() => {
        document.querySelector('input[name=response][value=yes]').checked = true;
        const sel = document.querySelector('#dietary');
        sel.value = [...sel.options].find((o) => o.textContent.trim() === 'Vegetarian').value;
        document.querySelector('input[name=consent]').checked = ${consent};
        document.querySelector('form button[type=submit]').click();
        return true;
      })()`);
    };
    // The refusals below answer 422 and 404 on purpose; Chrome logs those
    // statuses as resource errors, so drop exactly those entries (RSVP URLs,
    // the expected status) and keep every other error fatal.
    const forgive = (status) => {
      const events = cdp.events || [];
      for (let i = events.length - 1; i >= 0; i--) {
        const entry = events[i].method === 'Log.entryAdded' ? events[i].params.entry : null;
        if (entry && String(entry.url || '').includes('/rsvp/') && String(entry.text || '').includes(`status of ${status}`)) events.splice(i, 1);
      }
    };
    await answer(false);
    await waitFor(`document.body.textContent.includes('Tick the consent box')`, 'consent refusal');
    forgive(422);
    await shot(`public-rsvp-needs-consent-${THEME}-1280`);
    await answer(true);
    await waitFor(`document.body.textContent.includes('Your answer is saved')`, 'saved answer');
    await shot(`public-rsvp-saved-${THEME}-1280`);
    await pub(`${link}/event`, 'Schedule', 'public-event-after-yes');
    const tampered = link.replace(/.$/, (c) => (c === 'A' ? 'B' : 'A'));
    await goto(`${base}${tampered}`);
    await waitFor(`document.body.textContent.includes('This link does not work')`, 'tampered link refused');
    await shot(`public-rsvp-tampered-${THEME}-1280`);
    forgive(404);
    const robots = await evaluate(`document.querySelector('meta[name=robots]') ? document.querySelector('meta[name=robots]').content : ''`);
    assert(robots === 'noindex, nofollow', `tampered page robots meta = ${robots}`);
    await expectNoErrors();
  } finally {
    if (server) {
      server.kill('SIGTERM');
      await new Promise((r) => { server.once('exit', r); setTimeout(r, 5000); });
    }
    dropDB();
    fs.rmSync(scratch, { recursive: true, force: true });
  }
};
