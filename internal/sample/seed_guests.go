package sample

import (
	"fmt"
	"strings"
)

// guestTotal is the guest list's size across the two events.
const guestTotal = 120

// eventPlan describes how one event's guests are generated. Every figure is
// a fixed formula of the guest's position, so the list never changes between
// applies.
type eventPlan struct {
	ref       string
	guests    int
	tables    int
	sentOn    string
	answerDay func(i int) string
	meals     bool
	firstSeed int
}

var eventPlans = []eventPlan{
	{ref: "launch", guests: 70, tables: 7, sentOn: "2026-09-25", firstSeed: 0, answerDay: func(i int) string { return fmt.Sprintf("2026-10-%02d", i%15+1) }},
	{ref: "wedding", guests: 50, tables: 5, sentOn: "2026-10-31", firstSeed: 70, meals: true, answerDay: func(i int) string { return fmt.Sprintf("2026-11-%02d", i%20+1) }},
}

// dietCycle is the repeating pattern of dietary answers among respondents:
// mostly no special requirement, with each requirement present.
var dietCycle = []string{"none", "none", "vegetarian", "none", "halal", "none", "vegan", "gluten_free", "none", "nut_allergy", "none", "lactose", "shellfish", "none"}

// plateLetters build registration marks that look like Kenyan plates but
// belong to no vehicle: three letters and digits after the K.
var plateLetters = []string{"BAA", "BCD", "BDE", "BFG", "BHJ", "BKL", "BMN", "BPQ"}

func (s *seeder) guests(names seedNames) error {
	for _, plan := range eventPlans {
		event := link("event", plan.ref)
		var seated []string
		for t := 1; t <= plan.tables; t++ {
			if _, err := s.create("seating_table", fmt.Sprintf("%s.t%d", plan.ref, t), "", map[string]any{"name": fmt.Sprintf("Table %d", t), "event": event, "seats": "10", "location": "Main hall"}); err != nil {
				return err
			}
		}
		for n := 0; n < plan.guests; n++ {
			g := plan.firstSeed + n
			first := names.First[(g*7)%len(names.First)]
			last := names.Last[(g*11+g/len(names.First))%len(names.Last)]
			kind := "regular"
			switch {
			case g%17 == 0:
				kind = "vip"
			case g%23 == 5:
				kind = "crew"
			}
			ref := fmt.Sprintf("%s.g%03d", plan.ref, n+1)
			slug := strings.ToLower(first + "." + last)
			if _, err := s.create("guest", ref, "", map[string]any{
				"full_name": first + " " + last, "email": fmt.Sprintf("%s.%03d@example.com", slug, g+1),
				"phone": fmt.Sprintf("+2547000%05d", 1000+g), "event": event, "guest_type": kind,
			}); err != nil {
				return err
			}
			if _, err := s.create("invitation", ref, "", map[string]any{
				"guest": link("guest", ref), "event": event, "status": "sent", "sent_on": plan.sentOn, "plus_ones_allowed": "1",
			}); err != nil {
				return err
			}
			rsvp := s.answer(plan, n, g)
			rsvp["invitation"] = link("invitation", ref)
			rsvp["guest"] = link("guest", ref)
			rsvp["event"] = event
			if _, err := s.create("rsvp", ref, "", rsvp); err != nil {
				return err
			}
			if rsvp["response"] != "yes" {
				continue
			}
			if rsvp["needs_parking"] == true {
				if reg, ok := rsvp["vehicle_registration"].(string); ok && reg != "" {
					if _, err := s.create("parking_pass", ref, "", map[string]any{"rsvp": link("rsvp", ref), "vehicle_registration": reg, "zone": []string{"A", "B", "C"}[g%3], "issued_on": plan.sentOn}); err != nil {
						return err
					}
				}
			}
			seated = append(seated, ref)
		}
		// Seat every yes guest in order, ten to a table.
		for i, ref := range seated {
			table := i/10 + 1
			if table > plan.tables {
				break
			}
			if _, err := s.create("seat_assignment", fmt.Sprintf("%s.s%d", plan.ref, i+1), s.ids["seating_table:"+fmt.Sprintf("%s.t%d", plan.ref, table)], map[string]any{"guest": link("guest", ref), "seat_number": fmt.Sprint(i%10 + 1)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// answer builds one guest's RSVP from fixed formulas. Six in ten say yes,
// one in ten no, one in ten maybe, two in ten have not answered. A
// respondent who names a dietary need or allergy has given consent first,
// as the public page asks; a guest who has not answered holds no personal
// notes at all.
func (s *seeder) answer(plan eventPlan, n, g int) map[string]any {
	rsvp := map[string]any{"plus_ones": "0"}
	switch n % 10 {
	case 0, 1, 2, 3, 4, 5:
		rsvp["response"] = "yes"
	case 6:
		rsvp["response"] = "no"
	case 7:
		rsvp["response"] = "maybe"
	default:
		rsvp["response"] = "invited"
		return rsvp
	}
	rsvp["responded_on"] = plan.answerDay(n)
	if g%5 == 0 && rsvp["response"] == "yes" {
		rsvp["plus_ones"] = "1"
	}
	diet := dietCycle[(g*5+len(plan.ref))%len(dietCycle)]
	// Some yes answers leave the dietary question blank: these are the ones
	// the "missing details" list and Rule catch.
	if rsvp["response"] == "yes" && g%9 == 4 {
		diet = ""
	}
	if diet != "" {
		rsvp["dietary"] = link("dietary_requirement", diet)
		if diet != "none" {
			rsvp["consent_given"] = true
			rsvp["consent_on"] = rsvp["responded_on"]
			switch diet {
			case "nut_allergy":
				rsvp["allergies_note"] = "Carries an auto-injector."
			case "shellfish":
				rsvp["allergies_note"] = "Avoids all seafood."
			}
		}
	}
	if rsvp["response"] != "yes" {
		return rsvp
	}
	if g%4 == 1 {
		rsvp["needs_parking"] = true
		if g%7 != 3 {
			rsvp["vehicle_registration"] = fmt.Sprintf("K%s %03d%s", plateLetters[g%len(plateLetters)], 100+g, string(rune('A'+g%26)))
		}
	}
	if plan.meals {
		meals := []string{"pilau", "tilapia", "pilau"}
		meal := meals[g%len(meals)]
		if diet == "nut_allergy" {
			// Two of the nut-allergy guests are given the cashew dish by
			// mistake: the allergen clash Rule has something to find.
			if g%2 == 0 {
				meal = "cashew_tilapia"
			} else {
				meal = "tilapia"
			}
		}
		rsvp["meal_choice"] = link("dish", meal)
	}
	return rsvp
}
