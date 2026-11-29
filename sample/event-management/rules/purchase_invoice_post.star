# Posts a supplier invoice for goods already received: clears goods received
# not invoiced, books the input VAT the lines carry and owes the supplier.
def post(doc, ctx):
    lines = find("purchase_invoice_line", {"parent_id": doc.id})
    net = decimal("0")
    vat = decimal("0")
    for line in lines:
        net = net + line.amount.amount
        vat = vat + line.vat_amount.amount
    out = [
        {"company": "circle_space", "account": "grni", "debit": net},
        {"company": "circle_space", "account": "trade_payables", "credit": net + vat, "source_type": "supplier", "source_id": doc.supplier},
    ]
    if vat > decimal("0"):
        out.append({"company": "circle_space", "account": "vat_recoverable", "debit": vat})
    return {"book": "main", "posting_date": doc.issue_date, "lines": out}

def fixtures():
    return [{
        "name": "one line with VAT",
        "values": {"supplier": "FIXTURE_SUPPLIER", "issue_date": "2026-11-01", "total_amount": money(116000, "KES")},
        "children": {"purchase_invoice_line": [
            {"description": "Flour", "quantity": decimal("1"), "unit_price": money(100000, "KES"), "amount": money(100000, "KES"), "vat_category": "standard", "vat_amount": money(16000, "KES")},
        ]},
    }]
