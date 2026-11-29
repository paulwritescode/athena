// C5 slice 7 browser scenario: settle a submitted receipt against open invoices.
//
//   SETTLE_DB=test_athena_c5_settle .agents/bin/suite --label "C5 s7 browser light" -- \
//     /abs/.agents/bin/browser /abs/.agents/tasks/beta-c5/settle-scenario.js \
//     --db test_athena_c5_settle --theme light --shots /tmp/c5-shots-light
//
// Everything is real (no stubs): ledger masters, two posting Rules, a customer,
// two submitted invoices that create open items, and a submitted receipt are
// seeded through the CLI into the harness's throwaway database; the Desk then
// settles the receipt. Run once per theme; each run checks 375/768/1280/1440.
const { spawnSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

const ROOT = path.resolve(__dirname, '..', '..', '..');
const DB = process.env.SETTLE_DB || 'test_athena_c5_settle';
const WIDTHS = [[375, 812], [768, 1024], [1280, 900], [1440, 900]];

function dsn() {
  const line = fs.readFileSync(path.join(ROOT, '.env.local'), 'utf8').split('\n').find((l) => l.startsWith('ATHENA_DATABASE_URL='));
  const raw = line.slice('ATHENA_DATABASE_URL='.length).replace(/^'|'$/g, '');
  return raw.replace(/\/[^/?]+(\?|$)/, `/${DB}$1`);
}

module.exports = async ({ goto, shot, waitFor, evaluate, setViewport, setTheme, click, fill, assert, assertVisible, expectNoErrors }) => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'c5-settle-home-'));
  const env = { ...process.env, ATHENA_DATABASE_URL: dsn(), HOME: home, XDG_CONFIG_HOME: path.join(home, '.config') };
  const files = fs.mkdtempSync(path.join(os.tmpdir(), 'c5-settle-files-'));
  const athena = (...args) => {
    const res = spawnSync(path.join(ROOT, 'bin', 'athena'), args, { cwd: ROOT, env, encoding: 'utf8' });
    if (res.status !== 0) throw new Error(`athena ${args.join(' ')}: ${res.stderr || res.stdout}`);
    return res.stdout;
  };
  const write = (name, text) => {
    const file = path.join(files, name);
    fs.writeFileSync(file, text);
    return file;
  };
  const createdId = (out) => /"id":\s*"([0-9a-f-]{36})"/.exec(out)[1];

  const clickButton = (text) => evaluate(`(() => { const b = [...document.querySelectorAll('button')].find((x) => x.textContent.trim() === ${JSON.stringify(text)} && !x.disabled); if (!b) throw new Error('no enabled button ${text}'); b.click(); return true; })()`);
  const pickOption = async (text) => {
    await waitFor(`[...document.querySelectorAll('[role="option"]')].some((o) => o.textContent.includes(${JSON.stringify(text)}))`, `option ${text}`);
    await evaluate(`[...document.querySelectorAll('[role="option"]')].find((o) => o.textContent.includes(${JSON.stringify(text)})).click()`);
  };
  const pickSelect = async (id, value, label) => {
    if (await evaluate(`document.getElementById(${JSON.stringify(id)}).tagName === 'SELECT'`)) {
      await fill(`#${id}`, value);
    } else {
      await click(`#${id}`);
      await pickOption(label);
    }
  };
  const pickRecord = async (id, label) => {
    await click(`#${id}`);
    await pickOption(label);
  };
  const setAmount = (index, value) => evaluate(`(() => { const el = document.querySelectorAll('[id^="settle-amount-"]')[${index}]; el.focus(); el.value = ${JSON.stringify(value)}; el.dispatchEvent(new Event('input', { bubbles: true })); return true; })()`);

  // Masters.
  athena('ledger', 'currency', 'save', '--code', 'USD', '--label', 'Dollar');
  athena('ledger', 'company', 'save', '--name', 'acme', '--label', 'Acme', '--base-currency', 'USD');
  athena('ledger', 'period', 'save', '--company', 'acme', '--name', 'fy2026', '--label', 'FY 2026', '--start', '2026-01-01', '--end', '2026-12-31');
  athena('ledger', 'account', 'type-save', '--name', 'asset', '--label', 'Asset', '--normal-balance', 'debit');
  athena('ledger', 'account', 'type-save', '--name', 'income', '--label', 'Income', '--normal-balance', 'credit');
  athena('ledger', 'account', 'save', '--name', 'receivable', '--label', 'Receivable', '--type', 'asset', '--control-role', 'receivable');
  athena('ledger', 'account', 'save', '--name', 'cash', '--label', 'Cash', '--type', 'asset');
  athena('ledger', 'account', 'save', '--name', 'revenue', '--label', 'Revenue', '--type', 'income');
  // Record Types.
  const type = (key, label, kind, extra, fields) => write(`${key}.json`,
    JSON.stringify({ key, label, kind, ...extra, fields }));
  athena('record-types', 'save', '--file', type('customer', 'Customer', 'master', {}, [{ key: 'title', label: 'Title', type: 'Text' }]));
  const docFields = [{ key: 'customer', label: 'Customer', type: 'Text' }, { key: 'total', label: 'Total', type: 'Number' }];
  athena('record-types', 'save', '--file', type('invoice', 'Invoice', 'document', { class: 'posting', submittable: true }, docFields));
  athena('record-types', 'save', '--file', type('receipt', 'Receipt', 'document', { class: 'posting', submittable: true }, docFields));
  const rule = (debit, credit, date) => write(`${debit}-${credit}.star`, `
def post(doc, ctx):
    return {
        "book": "main",
        "posting_date": "${date}",
        "lines": [
            {"company": "acme", "account": "${debit}", "debit": doc.total, "txn_currency": "USD", "txn_debit": doc.total${debit === 'receivable' ? ', "source_type": "customer", "source_id": doc.customer' : ''}},
            {"company": "acme", "account": "${credit}", "credit": doc.total, "txn_currency": "USD", "txn_credit": doc.total${credit === 'receivable' ? ', "source_type": "customer", "source_id": doc.customer' : ''}},
        ],
    }
def fixtures():
    return [{"name": "standard", "values": {"total": decimal("100"), "customer": "c"}}]
`);
  athena('rules', 'save', 'invoice_post', '--file', rule('receivable', 'revenue', '2026-11-10'), '--type', 'posting', '--record-type', 'invoice', '--event', 'on_submit', '--enable');
  athena('rules', 'save', 'receipt_post', '--file', rule('cash', 'receivable', '2026-11-20'), '--type', 'posting', '--record-type', 'receipt', '--event', 'on_submit', '--enable');
  // Data: one customer, two invoices of 60 and 40, a receipt of 70.
  const customer = createdId(athena('records', 'create', 'customer', '--values', '{"title":"Njoroge Traders"}', '--json'));
  const submit = (typeKey, total) => {
    const id = createdId(athena('records', 'create', typeKey, '--values', JSON.stringify({ customer, total }), '--json'));
    athena('post', 'submit', typeKey, id, '--revision', '1');
    return id;
  };
  submit('invoice', '60');
  submit('invoice', '40');
  const receipt = submit('receipt', '70');

  for (const [width, height] of WIDTHS) {
    await setViewport(width, height);
    // Record view: the toolbar button, then the sheet prefilled from the posting.
    await goto(`/view/receipt/${receipt}`);
    await waitFor(`[...document.querySelectorAll('button')].some((b) => b.textContent.includes('Settle against invoices'))`, `settle button at ${width}`);
    await shot(`receipt-${width}`);
    await evaluate(`[...document.querySelectorAll('button')].find((b) => b.textContent.includes('Settle against invoices')).click()`);
    await waitFor(`document.querySelector('#settle-company') && document.querySelector('#settle-company').value === 'acme'`, `company prefilled at ${width}`);
    await waitFor(`document.querySelector('#settle-payment').value === '70'`, `prefill finished at ${width}`);
    assert(await evaluate(`document.querySelector('#settle-control').value === 'receivable'`), 'control account prefilled');
    assert(await evaluate(`document.querySelector('#settle-currency').value === 'USD'`), 'currency prefilled');
    assert(await evaluate(`document.querySelector('#settle-payment').value === '70'`), 'payment amount prefilled with 70');
    assert(await evaluate(`document.body.textContent.includes('Settling money owed to us.')`), 'side sentence');
    assert(await evaluate(`!/Books entry|Control account/.test(document.body.textContent)`), 'no builder words in the settle sheet');
    assert(await evaluate(`document.body.textContent.includes('acme · main · USD')`), 'read-only payment summary');
    // Pick the party (native select and drawer on phones, popovers on desktop).
    await pickSelect('settle-party-type', 'customer', 'Customer');
    await pickRecord('settle-party-id', 'Njoroge Traders');
    await waitFor(`document.querySelectorAll('[id^="settle-amount-"]').length === 2`, `two open invoices at ${width}`);
    assert(await evaluate(`document.body.textContent.includes('Open invoices') && document.body.textContent.includes('Left to pay')`), 'glossary words');
    await shot(`sheet-items-${width}`);
    // Proportional split of 70 across 60 and 40 fills 42 and 28 into the inputs.
    await clickButton('Split remainder');
    await waitFor(`[...document.querySelectorAll('[id^="settle-amount-"]')].map((i) => i.value).join() === '42,28'`, 'proportional split 42,28');
    // Explicit first, then proportional: 50 typed, second emptied, split gives 20.
    await setAmount(0, '50');
    await setAmount(1, '');
    await clickButton('Split remainder');
    await waitFor(`[...document.querySelectorAll('[id^="settle-amount-"]')].map((i) => i.value).join() === '50,20'`, 'explicit then proportional 50,20');
    await shot(`sheet-split-${width}`);
    if (width === 1440) {
      assert(await evaluate(`![...document.querySelectorAll('button')].some((b) => b.textContent.trim() === 'Settle' && b.disabled)`), 'Settle enabled for the books writer');
      await clickButton('Settle');
      await waitFor(`document.body.textContent.includes('Settled 2 lines')`, 'settled toast');
      await shot(`settled-${width}`);
    }
    // The toolbar entry opens the same sheet unprefilled, asking for the payment.
    await goto('/view/receipt');
    await waitFor(`[...document.querySelectorAll('button')].some((b) => b.textContent.trim() === 'Settle')`, `toolbar Settle at ${width}`);
    await waitFor(`document.body.textContent.includes('Submitted')`, `receipt rows at ${width}`);
    await shot(`toolbar-${width}`);
    await evaluate(`[...document.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Settle').click()`);
    await waitFor(`document.querySelector('#settle-voucher-type')`, `standalone sheet at ${width}`);
    await shot(`standalone-${width}`);
    await goto('/view/customer');
    await waitFor(`document.body.textContent.includes('Njoroge Traders')`, `customer rows at ${width}`);
    assert(await evaluate(`![...document.querySelectorAll('button')].some((b) => b.textContent.trim() === 'Settle')`), 'no Settle toolbar button on a non-document type');
    await expectNoErrors();
  }
};
