# Books ingredients out of stock to an event's kitchen at the moving average
# cost, against food costs, tagged with the event for the event's profit.
def post(doc, ctx):
    stock = []
    for line in find("stock_issue_line", {"parent_id": doc.id}):
        stock.append({
            "company": "circle_space", "owner": "company", "item_type": "ingredient", "item_id": line.ingredient,
            "control_account": "stock_food", "offset_account": "cost_of_food", "location": "main_kitchen",
            "quantity": decimal("0") - line.quantity, "quantity_uom": line.unit, "valued": True,
            "movement_date": doc.issued_on, "dimensions": {"event": doc.event},
        })
    return {"book": "main", "posting_date": doc.issued_on, "lines": [], "stock": stock}

def fixtures():
    return [{
        "name": "one issue",
        "values": {"event": "FIXTURE_EVENT", "issued_on": "2026-11-02"},
        "children": {"stock_issue_line": [{"ingredient": "FIXTURE_INGREDIENT", "quantity": decimal("2"), "unit": "kg"}]},
    }]
