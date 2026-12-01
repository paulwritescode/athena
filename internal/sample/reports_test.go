package sample

import (
	"testing"

	"athena-erp/internal/types"
)

// TestSampleReports checks the report lists hold what the guide says and
// that the guide's worked figures (ingredient needs against stock, unpaid
// invoices) match the seeded data.
func TestSampleReports(t *testing.T) {
	k, ctx, db, _ := applied(t)

	t.Run("guest list by RSVP adds up", func(t *testing.T) {
		total := 0
		for _, name := range []string{"Guest list: yes", "Guest list: no", "Guest list: maybe", "Invited, not responded"} {
			_, n := listRun(t, k, ctx, name)
			if n == 0 {
				t.Errorf("%s is empty", name)
			}
			total += n
		}
		if total != guestTotal {
			t.Fatalf("the four RSVP lists hold %d guests, want %d", total, guestTotal)
		}
	})

	t.Run("dietary summary holds only consented answers", func(t *testing.T) {
		want := count(t, db, `SELECT COUNT(*) FROM p_workspace__rsvp WHERE dietary IS NOT NULL AND consent_given = 1`)
		if _, got := listRun(t, k, ctx, "Dietary needs (consent given)"); got != want || want == 0 {
			t.Fatalf("list shows %d, the data holds %d", got, want)
		}
	})

	t.Run("event lists split by event", func(t *testing.T) {
		for name, want := range map[string]int{"Launch: sales invoices": 2, "Wedding: sales invoices": 2, "Launch: vendor bookings": 3, "Wedding: vendor bookings": 4, "Launch: rental bookings": 3, "Wedding: rental bookings": 3} {
			if _, got := listRun(t, k, ctx, name); got != want {
				t.Errorf("%s: %d, want %d", name, got, want)
			}
		}
	})

	t.Run("event income carries the event dimension", func(t *testing.T) {
		for event, want := range map[string]string{"Zuri%": "635000", "Kamau%": "495000"} {
			got := scalar(t, db, `SELECT SUM(g.credit_base) FROM l_gl g JOIN p_workspace__event e ON e.id = JSON_VALUE(g.dimensions, '$.event')
				WHERE g.account_name = 'event_income' AND e.name LIKE ?`, event)
			sameDecimal(t, got, want)
		}
	})

	t.Run("wedding ingredient needs leave a tilapia and beef shortfall", func(t *testing.T) {
		rows, err := db.Query(`SELECT i.name, SUM(r.quantity_per_serving * m.servings), COALESCE(MAX(b.on_hand), 0)
			FROM p_workspace__menu m
			JOIN p_workspace__event e ON e.id = m.event
			JOIN p_workspace__menu_line ml ON ml.parent_id = m.id
			JOIN p_workspace__recipe_line r ON r.parent_id = ml.dish
			JOIN p_workspace__ingredient i ON i.id = r.ingredient
			LEFT JOIN athena_stock_bins b ON b.item_id = i.id
			WHERE e.name LIKE 'Kamau%' GROUP BY i.name ORDER BY i.name`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		short := map[string]string{}
		for rows.Next() {
			var name, need, have string
			if err := rows.Scan(&name, &need, &have); err != nil {
				t.Fatal(err)
			}
			gap := types.MustDecimal(need).Sub(types.MustDecimal(have))
			if gap.Sign() > 0 {
				rounded, _ := gap.Round(3, types.HalfUp)
				short[name] = rounded.String()
			}
		}
		if len(short) != 2 || short["Tilapia fillet"] != "6.000" || short["Beef"] != "1.000" {
			t.Fatalf("shortfall = %v, want Tilapia fillet 6.000 and Beef 1.000", short)
		}
	})
}
