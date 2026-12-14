package engine_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

func effect(kind, stat string) content.Entry {
	return content.Entry{Effects: []content.Effect{{Type: kind, Stat: stat, Amount: 1}}}
}

// Rulebook: "Encounters" - gains and losses change the investigator's tokens;
// Stamina and Sanity never go above the sheet's maximum.
func TestResolveEntryChangesTheInvestigator(t *testing.T) {
	tests := []struct {
		name  string
		entry content.Entry
		check func(engine.InvestigatorState, engine.InvestigatorState) bool
	}{
		{"gain 1 clue", effect("gain", "clues"), func(b, a engine.InvestigatorState) bool { return a.Clues == b.Clues+1 }},
		{"lose 1 Stamina", effect("lose", "stamina"), func(b, a engine.InvestigatorState) bool { return a.Stamina == b.Stamina-1 }},
		{"gain $1", effect("gain", "money"), func(b, a engine.InvestigatorState) bool { return a.Money == b.Money+1 }},
		{"lose 1 Sanity", effect("lose", "sanity"), func(b, a engine.InvestigatorState) bool { return a.Sanity == b.Sanity-1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := demoGame(t)
			id := start.Investigators[0].ID

			got := engine.ResolveEntry(loadContent(t), start, id, test.entry)

			if !test.check(start.Investigators[0], got.Investigators[0]) {
				t.Errorf("investigator = %+v, from %+v", got.Investigators[0], start.Investigators[0])
			}
		})
	}
}

func TestResolveEntryNeverRaisesAboveTheMaximum(t *testing.T) {
	loaded := loadContent(t)
	start := demoGame(t)
	id := start.Investigators[0].ID

	for _, stat := range []string{"stamina", "sanity"} {
		got := engine.ResolveEntry(loaded, start, id, effect("gain", stat))

		if got.Investigators[0] != start.Investigators[0] {
			t.Errorf("gain 1 %s at the maximum: %+v, want %+v", stat, got.Investigators[0], start.Investigators[0])
		}
	}
}

func TestResolveEntryReportsAPendingEffect(t *testing.T) {
	start := demoGame(t)
	entry := content.Entry{Effects: []content.Effect{{Type: "pending", Text: "Draw an Ally."}}}

	got := engine.ResolveEntry(loadContent(t), start, start.Investigators[0].ID, entry)

	if !slices.Equal(got.Investigators, start.Investigators) {
		t.Errorf("investigators = %+v, want them unchanged", got.Investigators)
	}
	if want := "effect not implemented yet: Draw an Ally."; !slices.Contains(viewOf(t, got).Events, want) {
		t.Errorf("events = %v, want %q", viewOf(t, got).Events, want)
	}
}

// Rulebook: "Arkham Encounters" - an investigator in the streets has no
// encounter; the engine skips them and tells the player.
func TestArkhamEncountersSkipsAnInvestigatorInTheStreets(t *testing.T) {
	loaded := loadContent(t)
	game := movementGame(t, 0)
	game.Investigators[0].Location = "miskatonic-u-streets"

	game, err := engine.Apply(loaded, game, engine.Action{Type: "End movement"})
	if err != nil {
		t.Fatalf("Mandy ends movement: %v", err)
	}
	game, err = engine.Apply(loaded, game, engine.Action{Type: "End movement"})
	if err != nil {
		t.Fatalf("Michael ends movement: %v", err)
	}

	if game.Phase != "Arkham Encounters" || game.Active != "michael-mcglen" {
		t.Errorf("phase %q, active %q; want Arkham Encounters, Michael", game.Phase, game.Active)
	}
	if view := viewOf(t, game); !slices.Contains(view.Events, "Mandy Thompson: skipped (no actions)") {
		t.Errorf("events = %q, want Mandy's skip", view.Events)
	}
}

// Rulebook: "Skill Checks" - roll as many dice as the skill plus the modifier;
// each 5 or 6 is a success; the check passes with the required successes.
func TestResolveEntryRollsASkillCheck(t *testing.T) {
	check := content.Entry{Effects: []content.Effect{{
		Type: "check", Skill: "lore", Modifier: -1, Required: 1,
		Pass: []content.Effect{{Type: "gain", Stat: "clues", Amount: 1}},
		Fail: []content.Effect{{Type: "lose", Stat: "sanity", Amount: 1}},
	}}}
	tests := []struct {
		name      string
		dice      []int
		wantRoll  engine.LastRoll
		wantClues int
		wantSan   int
	}{
		{"rolls 5, 2", []int{5, 2}, engine.LastRoll{Skill: "lore", Dice: []int{5, 2}, Successes: 1, Passed: true}, 1, 0},
		{"rolls 4, 2", []int{4, 2}, engine.LastRoll{Skill: "lore", Dice: []int{4, 2}, Successes: 0, Passed: false}, 0, -1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := demoGame(t)
			start.Investigators[0].Sliders.LoreLuck = 2 // Mandy's Lore is 3
			start.Investigators[0].Clues = 0            // a failure resolves at once
			id := start.Investigators[0].ID

			asked := 0
			got := engine.ResolveEntryWith(loadContent(t), start, id, check, func(count int) []int {
				asked = count
				return test.dice
			})

			if asked != 2 {
				t.Errorf("dice asked = %d, want 2 (Lore 3, modifier -1)", asked)
			}

			if !reflect.DeepEqual(got.LastRoll, &test.wantRoll) {
				t.Errorf("last roll = %+v, want %+v", got.LastRoll, test.wantRoll)
			}
			if got.Investigators[0].Clues != start.Investigators[0].Clues+test.wantClues ||
				got.Investigators[0].Sanity != start.Investigators[0].Sanity+test.wantSan {
				t.Errorf("investigator = %+v, from %+v", got.Investigators[0], start.Investigators[0])
			}
			if view := viewOf(t, got); !reflect.DeepEqual(view.LastRoll, &test.wantRoll) {
				t.Errorf("view last roll = %+v, want %+v", view.LastRoll, test.wantRoll)
			}
		})
	}
}

// Rulebook: "Skill Checks" - with a skill plus modifier of 0 or less no dice
// are rolled and the check fails.
func TestResolveEntryFailsACheckWithoutDice(t *testing.T) {
	check := content.Entry{Effects: []content.Effect{{
		Type: "check", Skill: "lore", Modifier: -5, Required: 1,
		Fail: []content.Effect{{Type: "lose", Stat: "sanity", Amount: 1}},
	}}}
	start := demoGame(t)
	start.Investigators[0].Clues = 0 // a failure resolves at once

	got := engine.ResolveEntryWith(loadContent(t), start, start.Investigators[0].ID, check, func(int) []int {
		t.Error("dice were rolled")
		return nil
	})

	if got.LastRoll == nil || got.LastRoll.Passed || len(got.LastRoll.Dice) != 0 {
		t.Errorf("last roll = %+v, want a failure with no dice", got.LastRoll)
	}
	if got.Investigators[0].Sanity != start.Investigators[0].Sanity-1 {
		t.Errorf("Sanity = %d, want the failure branch applied", got.Investigators[0].Sanity)
	}
}

func clueCheck() content.Entry {
	return content.Entry{Effects: []content.Effect{{
		Type: "check", Skill: "lore", Modifier: -2, Required: 1,
		Pass: []content.Effect{{Type: "gain", Stat: "money", Amount: 1}},
		Fail: []content.Effect{{Type: "lose", Stat: "sanity", Amount: 1}},
	}}}
}

// failedRoll sets up Mandy failing a check with one die (Lore 3, modifier -2)
// that rolls 3, holding the given clues.
func failedRoll(t *testing.T, clues int) engine.Game {
	t.Helper()
	start := demoGame(t)
	start.Investigators[0].Sliders.LoreLuck = 2
	start.Investigators[0].Clues = clues
	return engine.ResolveEntryWith(loadContent(t), start, start.Investigators[0].ID, clueCheck(),
		func(int) []int { return []int{3} })
}

func fixed(faces ...int) engine.Dice { return func(int) []int { return faces } }

// Rulebook: "Skill Checks" - after rolling, spend clue tokens for one extra
// die each.
func TestSpendingAClueRollsAnExtraDie(t *testing.T) {
	loaded := loadContent(t)
	game := failedRoll(t, 2)
	if game.LastRoll.Passed {
		t.Fatalf("the first roll passed: %+v", game.LastRoll)
	}
	moneyBefore := game.Investigators[0].Money

	got, err := engine.ApplyWith(loaded, game, engine.Action{Type: "Spend clue"}, fixed(6))
	if err != nil {
		t.Fatalf("spend clue: %v", err)
	}

	want := engine.LastRoll{Skill: "lore", Dice: []int{3, 6}, Successes: 1, Passed: true}
	if !reflect.DeepEqual(got.LastRoll, &want) {
		t.Errorf("last roll = %+v, want %+v", got.LastRoll, want)
	}
	if got.Investigators[0].Clues != 1 || got.Investigators[0].Money != moneyBefore+1 {
		t.Errorf("investigator = %+v, want 1 clue left and the pass branch applied", got.Investigators[0])
	}
	if got.PendingCheck != nil {
		t.Errorf("pending check = %+v, want none", got.PendingCheck)
	}
}

func TestAFailedCheckWithoutCluesOffersNoSpending(t *testing.T) {
	game := failedRoll(t, 0)

	for _, action := range engine.AvailableActions(loadContent(t), game) {
		if action.Type == "Spend clue" || action.Type == "Keep roll" {
			t.Errorf("action %q offered with 0 clues", action.Type)
		}
	}
	if game.Investigators[0].Sanity != demoGame(t).Investigators[0].Sanity-1 {
		t.Errorf("Sanity = %d, want the failure branch applied at once", game.Investigators[0].Sanity)
	}
}

func TestSpendingTheLastClueWithoutSuccessResolvesTheCheck(t *testing.T) {
	game := failedRoll(t, 1)

	got, err := engine.ApplyWith(loadContent(t), game, engine.Action{Type: "Spend clue"}, fixed(2))
	if err != nil {
		t.Fatalf("spend clue: %v", err)
	}

	if got.PendingCheck != nil || got.Investigators[0].Clues != 0 || got.LastRoll.Passed {
		t.Errorf("pending %+v, clues %d, roll %+v; want a resolved failure with 0 clues",
			got.PendingCheck, got.Investigators[0].Clues, got.LastRoll)
	}
	if got.Investigators[0].Sanity != demoGame(t).Investigators[0].Sanity-1 {
		t.Errorf("Sanity = %d, want the failure branch applied", got.Investigators[0].Sanity)
	}
}

func TestKeepingTheRollResolvesTheCheckWithTheDiceSoFar(t *testing.T) {
	game := failedRoll(t, 2)

	got, err := engine.Apply(loadContent(t), game, engine.Action{Type: "Keep roll"})
	if err != nil {
		t.Fatalf("keep roll: %v", err)
	}

	if got.PendingCheck != nil || got.Investigators[0].Clues != 2 || !slices.Equal(got.LastRoll.Dice, []int{3}) {
		t.Errorf("pending %+v, clues %d, roll %+v; want the roll kept and 2 clues", got.PendingCheck, got.Investigators[0].Clues, got.LastRoll)
	}
	if got.Investigators[0].Sanity != demoGame(t).Investigators[0].Sanity-1 {
		t.Errorf("Sanity = %d, want the failure branch applied", got.Investigators[0].Sanity)
	}
}
