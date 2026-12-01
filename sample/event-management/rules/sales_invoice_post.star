# Posts a sales invoice: receivable for the whole invoice, event income for
# the net lines and VAT payable for the VAT the lines already carry. The
# lines hold the VAT worked out from the ledger tax setting; this Rule adds
# them up and never multiplies by a rate.
def post(doc, ctx):
    lines = find("sales_invoice_line", {"parent_id": doc.id})
    net = decimal("0")
    vat = decimal("0")
    for line in lines:
        net = net + line.amount.amount
        vat = vat + line.vat_amount.amount
    dims = {}
    if doc.event:
        dims = {"event": doc.event}
    out = [
        {"company": "circle_space", "account": "trade_receivables", "debit": net + vat, "source_type": "client", "source_id": doc.client},
        {"company": "circle_space", "account": "event_income", "credit": net, "dimensions": dims},
    ]
    if vat > decimal("0"):
        out.append({"company": "circle_space", "account": "vat_payable", "credit": vat})
    return {"book": "main", "posting_date": doc.issue_date, "lines": out}

def fixtures():
    return [{
        "name": "two lines with VAT",
        "values": {"client": "FIXTURE_CLIENT", "issue_date": "2026-11-01", "total_amount": money(116000, "KES")},
        "children": {"sales_invoice_line": [
            {"description": "Venue hire", "quantity": decimal("1"), "unit_price": money(100000, "KES"), "amount": money(100000, "KES"), "vat_category": "standard", "vat_amount": money(16000, "KES")},
        ]},
    }]
