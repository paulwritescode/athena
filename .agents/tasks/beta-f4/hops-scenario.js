// F4 slice 4 browser scenario: author a builder Rule that hops two links
// (Guest → Event → Venue → Capacity) and compares it with a field on the
// same record (Party size), save it, and check the stored expression.
//
//   HOPS_DB=test_athena_f4_hops .agents/bin/suite --label "F4 s4 browser light" -- \
//     /abs/.agents/bin/browser /abs/.agents/tasks/beta-f4/hops-scenario.js \
//     --db test_athena_f4_hops --theme light --shots /tmp/f4s4-shots-light
//
// Record Types are seeded through the CLI into the harness's throwaway
// database. Run once per theme; each run shoots 375/768/1280/1440.
const { spawnSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

const ROOT = path.resolve(__dirname, '..', '..', '..');
const DB = process.env.HOPS_DB || 'test_athena_f4_hops';
const WIDTHS = [[375, 812], [768, 1024], [1280, 900], [1440, 900]];

function dsn() {
  const line = fs.readFileSync(path.join(ROOT, '.env.local'), 'utf8').split('\n').find((l) => l.startsWith('ATHENA_DATABASE_URL='));
  const raw = line.slice('ATHENA_DATABASE_URL='.length).replace(/^'|'$/g, '');
  return raw.replace(/\/[^/?]+(\?|$)/, `/${DB}$1`);
}

module.exports = async ({ goto, shot, waitFor, evaluate, setViewport, fill, assert, expectNoErrors }) => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'f4-hops-home-'));
  const files = fs.mkdtempSync(path.join(os.tmpdir(), 'f4-hops-files-'));
  const env = { ...process.env, ATHENA_DATABASE_URL: dsn(), HOME: home, XDG_CONFIG_HOME: path.join(home, '.config') };
  const athena = (...args) => {
    const res = spawnSync(path.join(ROOT, 'bin', 'athena'), args, { cwd: ROOT, env, encoding: 'utf8' });
    if (res.status !== 0) throw new Error(`athena ${args.join(' ')}: ${res.stderr || res.stdout}`);
    return res.stdout;
  };
  const saveType = (def) => {
    const file = path.join(files, `${def.key}.json`);
    fs.writeFileSync(file, JSON.stringify(def));
    athena('record-types', 'save', '--file', file);
  };
  saveType({ key: 'venue', label: 'Venue', kind: 'master', fields: [
    { key: 'name', label: 'Name', type: 'Text' },
    { key: 'capacity', label: 'Capacity', type: 'Number' },
  ] });
  saveType({ key: 'event', label: 'Event', kind: 'master', fields: [
    { key: 'title', label: 'Title', type: 'Text' },
    { key: 'venue', label: 'Venue', type: 'Link', target_record_type_key: 'venue' },
  ] });
  saveType({ key: 'guest', label: 'Guest', kind: 'document', class: 'non_posting', fields: [
    { key: 'name', label: 'Name', type: 'Text' },
    { key: 'party_size', label: 'Party size', type: 'Number' },
    { key: 'event', label: 'Event', type: 'Link', target_record_type_key: 'event' },
  ] });

  const pickOption = async (text) => {
    await waitFor(`[...document.querySelectorAll('[role="option"]')].some((o) => o.textContent.trim() === ${JSON.stringify(text)})`, `option ${text}`);
    await evaluate(`(() => {
      const o = [...document.querySelectorAll('[role="option"]')].find((x) => x.textContent.trim() === ${JSON.stringify(text)});
      o.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0, pointerType: 'mouse' }));
      o.click();
      return true;
    })()`);
    await waitFor(`!document.querySelector('[role="option"]')`, `list closed after ${text}`);
  };
  const selectNative = (label, index, value) => evaluate(`(() => {
    const el = [...document.querySelectorAll('select[aria-label=${JSON.stringify(label)}]')][${index}];
    if (!el) throw new Error('no select ${label}');
    el.value = ${JSON.stringify(value)};
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
    return el.value;
  })()`);
  const clickButton = (text) => evaluate(`(() => { const b = [...document.querySelectorAll('button')].find((x) => x.textContent.trim() === ${JSON.stringify(text)} && !x.disabled); if (!b) throw new Error('no enabled button ${text}'); b.click(); return true; })()`);

  await setViewport(1280, 900);
  await goto('/build/rules');
  await waitFor(`[...document.querySelectorAll('button')].some((b) => b.textContent.trim() === 'New Rule')`, 'rules page');
  await clickButton('New Rule');
  await waitFor(`!!document.getElementById('rule-key')`, 'rule editor');
  await fill('#rule-key', 'venue_fits');
  await fill('#rule-label', 'Venue fits the party');
  // Reka Select opens on a mouse pointerdown, not a bare click().
  await evaluate(`document.getElementById('rule-record-type').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0, pointerType: 'mouse' }))`);
  await pickOption('Guest');
  await waitFor(`[...document.querySelectorAll('button')].some((b) => b.textContent.includes('Add condition'))`, 'condition builder');
  await evaluate(`[...document.querySelectorAll('button')].find((b) => b.textContent.includes('Add condition')).click()`);
  await waitFor(`!!document.querySelector('[data-testid="condition-row"] select')`, 'condition row');

  // The field picker offers two-link hops with "Link → Field" labels.
  const hopLabel = await evaluate(`[...document.querySelector('select[aria-label="Field for condition"]').options].map((o) => o.textContent.trim()).find((t) => t === 'Event → Venue → Capacity') || ''`);
  assert(hopLabel === 'Event → Venue → Capacity', `hop option missing, got ${hopLabel}`);
  await selectNative('Field for condition', 0, 'doc.event.venue.capacity');
  await waitFor(`[...document.querySelectorAll('select[aria-label="Comparison"] option')].some((o) => o.value === 'at_least')`, 'number operators');
  await selectNative('Comparison', 0, 'at_least');
  await waitFor(`[...document.querySelectorAll('[aria-label="Compare with"] button')].some((b) => b.textContent.trim() === 'Field')`, 'value/field toggle');
  await evaluate(`[...document.querySelectorAll('[aria-label="Compare with"] button')].find((b) => b.textContent.trim() === 'Field').click()`);
  await waitFor(`!!document.querySelector('select[aria-label="Field to compare with"]')`, 'compare picker');
  await selectNative('Field to compare with', 0, 'doc.party_size');
  await fill('#rule-message', 'The venue is too small for this party.');
  await clickButton('Show as expression');
  await waitFor(`document.body.textContent.includes('doc.event.venue.capacity >= doc.party_size')`, 'compiled expression');

  for (const [w, h] of WIDTHS) {
    await setViewport(w, h);
    await waitFor(`!!document.querySelector('[data-testid="condition-row"]')`, `row at ${w}`);
    await evaluate(`document.querySelector('[data-testid="condition-row"]').scrollIntoView({ block: 'center' })`);
    await shot(`hop-compare-${w}`);
  }

  await setViewport(1280, 900);
  await clickButton('Save');
  await waitFor(`document.body.textContent.includes('venue_fits') && ![...document.querySelectorAll('button')].some((b) => b.textContent.trim() === 'Save' && !b.disabled)`, 'saved rule');
  const stored = JSON.parse(athena('rules', 'show', 'venue_fits', '--json'));
  const expr = JSON.stringify(stored);
  assert(expr.includes('doc.event.venue.capacity >= doc.party_size'), `stored rule lacks the expression: ${expr.slice(0, 400)}`);
  await shot('hop-compare-saved');
  await expectNoErrors();
};
