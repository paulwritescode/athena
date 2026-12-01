# Posts a payment by cash, M-Pesa, bank transfer or cheque (a cheque is
# booked to the bank account). A payment received clears what a
# client owes; a payment made clears what is owed to a supplier. Nothing
# here talks to M-Pesa or a bank: the payment is recorded, not collected.
def post(doc, ctx):
    cash = {"m_pesa": "cash_mpesa", "bank": "cash_bank", "cheque": "cash_bank", "cash": "cash_hand"}[doc.method]
    amount = doc.amount.amount
    if doc.direction == "received":
        out = [
            {"company": "circle_space", "account": cash, "debit": amount},
            {"company": "circle_space", "account": "trade_receivables", "credit": amount, "source_type": "client", "source_id": doc.client},
        ]
    else:
        out = [
            {"company": "circle_space", "account": "trade_payables", "debit": amount, "source_type": "supplier", "source_id": doc.supplier},
            {"company": "circle_space", "account": cash, "credit": amount},
        ]
    return {"book": "main", "posting_date": doc.paid_on, "lines": out}

def fixtures():
    return [
        {"name": "received by M-Pesa", "values": {"direction": "received", "method": "m_pesa", "amount": money(50000, "KES"), "paid_on": "2026-11-02", "client": "FIXTURE_CLIENT", "reference": "FIXTURE1"}},
        {"name": "paid by bank", "values": {"direction": "paid", "method": "bank", "amount": money(50000, "KES"), "paid_on": "2026-11-02", "supplier": "FIXTURE_SUPPLIER", "reference": "FIXTURE2"}},
    ]
