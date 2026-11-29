# Books every received ingredient into stock at the unit cost on its line,
# against goods received not invoiced. One line per ingredient.
def post(doc, ctx):
    stock = []
    for line in find("goods_receipt_line", {"parent_id": doc.id}):
        stock.append({
            "company": "circle_space", "owner": "company", "item_type": "ingredient", "item_id": line.ingredient,
            "control_account": "stock_food", "offset_account": "grni", "location": "main_kitchen",
            "quantity": line.quantity, "quantity_uom": line.unit, "unit_cost": line.unit_cost.amount,
            "valued": True, "movement_date": doc.received_on,
        })
    return {"book": "main", "posting_date": doc.received_on, "lines": [], "stock": stock}

def fixtures():
    return [{
        "name": "one receipt",
        "values": {"supplier": "FIXTURE_SUPPLIER", "received_on": "2026-11-02"},
        "children": {"goods_receipt_line": [{"ingredient": "FIXTURE_INGREDIENT", "quantity": decimal("5"), "unit": "kg", "unit_cost": money(21000, "KES")}]},
    }]
