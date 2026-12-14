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
			start.AbilityUsed = []string{"mandy-thompson"}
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
	start.AbilityUsed = []string{"mandy-thompson"} // isolate the clues from Mandy's re-roll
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

// failedRollTwoDice sets up Mandy failing a Lore check with two dice (Lore 3,
// modifier -1) that roll 3 and 4, holding no clues.
func failedRollTwoDice(t *testing.T) engine.Game {
	t.Helper()
	start := demoGame(t)
	start.Investigators[0].Sliders.LoreLuck = 2
	start.Investigators[0].Clues = 0
	check := clueCheck()
	check.Effects[0].Modifier = -1
	return engine.ResolveEntryWith(loadContent(t), start, start.Investigators[0].ID, check,
		func(int) []int { return []int{3, 4} })
}

// Mandy's sheet, Investigation: once per turn, after a skill check, re-roll
// all dice that did not succeed.
func TestMandysAbilityRerollsTheFailedDice(t *testing.T) {
	loaded := loadContent(t)
	game := failedRollTwoDice(t)
	if game.PendingCheck == nil {
		t.Fatalf("a failed roll with the ability available did not wait for the player")
	}
	moneyBefore := game.Investigators[0].Money

	got, err := engine.ApplyWith(loaded, game, engine.Action{Type: "Re-roll failed dice"}, fixed(5, 6))
	if err != nil {
		t.Fatalf("re-roll: %v", err)
	}

	want := engine.LastRoll{Skill: "lore", Dice: []int{5, 6}, Successes: 2, Passed: true}
	if !reflect.DeepEqual(got.LastRoll, &want) {
		t.Errorf("last roll = %+v, want %+v", got.LastRoll, want)
	}
	if got.Investigators[0].Money != moneyBefore+1 || got.PendingCheck != nil {
		t.Errorf("money %d, pending %+v; want the pass branch applied", got.Investigators[0].Money, got.PendingCheck)
	}
}

func TestMandysAbilityKeepsTheSuccessesWhenRerolling(t *testing.T) {
	start := demoGame(t)
	start.Investigators[0].Sliders.LoreLuck = 2
	start.Investigators[0].Clues = 0
	check := clueCheck()
	check.Effects[0].Modifier = -1
	check.Effects[0].Required = 2
	game := engine.ResolveEntryWith(loadContent(t), start, start.Investigators[0].ID, check, fixed(6, 2))

	var rolled int
	got, err := engine.ApplyWith(loadContent(t), game, engine.Action{Type: "Re-roll failed dice"}, func(n int) []int {
		rolled = n
		return []int{5}
	})
	if err != nil {
		t.Fatalf("re-roll: %v", err)
	}

	if rolled != 1 || !slices.Equal(got.LastRoll.Dice, []int{6, 5}) || !got.LastRoll.Passed {
		t.Errorf("rolled %d dice, last roll %+v; want only the failed die re-rolled", rolled, got.LastRoll)
	}
}

func TestMandysAbilityIsSpentForTheTurn(t *testing.T) {
	loaded := loadContent(t)
	game := failedRollTwoDice(t)
	game, err := engine.ApplyWith(loaded, game, engine.Action{Type: "Re-roll failed dice"}, fixed(1, 2))
	if err != nil {
		t.Fatalf("re-roll: %v", err)
	}
	if game.PendingCheck != nil {
		t.Fatalf("pending check %+v after the ability and no clues", game.PendingCheck)
	}

	// A second failed check in the same turn: no waiting, no re-roll.
	start := game
	start.LastRoll = nil
	again := engine.ResolveEntryWith(loaded, start, start.Investigators[0].ID, clueCheck(), fixed(3))
	for _, action := range engine.AvailableActions(loaded, again) {
		if action.Type == "Re-roll failed dice" {
			t.Errorf("re-roll offered again in the same turn")
		}
	}

	// The next turn it is available again.
	again.PendingCheck = nil
	again.Phase = engine.PhaseMythos
	turn2, err := engine.Apply(loaded, again, engine.Action{Type: engine.ActionEndPhase})
	if err != nil {
		t.Fatalf("ending the turn: %v", err)
	}
	next := engine.ResolveEntryWith(loaded, turn2, turn2.Investigators[0].ID, clueCheck(), fixed(3))
	if next.PendingCheck == nil {
		t.Errorf("the ability was not available on the next turn")
	}
}

func TestMichaelsAbilityReducesStaminaLosses(t *testing.T) {
	loaded := loadContent(t)
	tests := []struct {
		name   string
		amount int
		want   int
	}{
		{"loses 3, takes 2", 3, 2},
		{"loses 1, takes 0", 1, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := demoGame(t)
			michael := slices.IndexFunc(start.Investigators, func(i engine.InvestigatorState) bool { return i.ID == "michael-mcglen" })
			entry := content.Entry{Effects: []content.Effect{{Type: "lose", Stat: "stamina", Amount: test.amount}}}

			got := engine.ResolveEntry(loaded, start, "michael-mcglen", entry)

			if lost := start.Investigators[michael].Stamina - got.Investigators[michael].Stamina; lost != test.want {
				t.Errorf("Michael lost %d Stamina, want %d", lost, test.want)
			}
		})
	}
}

func TestMichaelsAbilityDoesNotReduceSanityLosses(t *testing.T) {
	start := demoGame(t)
	entry := content.Entry{Effects: []content.Effect{{Type: "lose", Stat: "sanity", Amount: 1}}}

	got := engine.ResolveEntry(loadContent(t), start, "michael-mcglen", entry)

	i := slices.IndexFunc(start.Investigators, func(i engine.InvestigatorState) bool { return i.ID == "michael-mcglen" })
	if got.Investigators[i].Sanity != start.Investigators[i].Sanity-1 {
		t.Errorf("Sanity = %d, want 1 lost", got.Investigators[i].Sanity)
	}
}

// payOrMove is an entry that asks the investigator to pay $4 or else move to
// the street.
func payOrMove() content.Entry {
	return content.Entry{Location: "library", Effects: []content.Effect{{
		Type: "choice", Amount: 4,
		Decline: []content.Effect{{Type: "move", To: "miskatonic-u-streets"}},
		Accept:  []content.Effect{{Type: "gain", Stat: "clues", Amount: 1}},
	}}}
}

func TestAChoiceOffersToPayOrDecline(t *testing.T) {
	start := demoGame(t)
	start.Investigators[0].Money = 4
	game := engine.ResolveEntry(loadContent(t), start, start.Investigators[0].ID, payOrMove())

	actions := engine.AvailableActions(loadContent(t), game)
	if !reflect.DeepEqual(actions, []engine.Action{{Type: "Accept"}, {Type: "Decline"}}) {
		t.Fatalf("actions = %v, want Accept and Decline", actions)
	}

	paid, err := engine.Apply(loadContent(t), game, engine.Action{Type: "Accept"})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if paid.Investigators[0].Money != 0 || paid.Investigators[0].Clues != start.Investigators[0].Clues+1 {
		t.Errorf("money %d, clues %d; want $4 paid and the accept branch applied", paid.Investigators[0].Money, paid.Investigators[0].Clues)
	}
	if paid.Investigators[0].Location != start.Investigators[0].Location {
		t.Errorf("location = %q, want to stay", paid.Investigators[0].Location)
	}

	declined, err := engine.Apply(loadContent(t), game, engine.Action{Type: "Decline"})
	if err != nil {
		t.Fatalf("decline: %v", err)
	}
	if declined.Investigators[0].Money != 4 || declined.Investigators[0].Location != "miskatonic-u-streets" {
		t.Errorf("money %d, location %q; want $4 kept and moved to the street", declined.Investigators[0].Money, declined.Investigators[0].Location)
	}
}

func TestAChoiceDoesNotOfferToPayWithoutEnoughMoney(t *testing.T) {
	start := demoGame(t)
	start.Investigators[0].Money = 3
	game := engine.ResolveEntry(loadContent(t), start, start.Investigators[0].ID, payOrMove())

	actions := engine.AvailableActions(loadContent(t), game)
	if !reflect.DeepEqual(actions, []engine.Action{{Type: "Decline"}}) {
		t.Errorf("actions = %v, want only Decline", actions)
	}
}

func TestResolveEntryMovesTheInvestigator(t *testing.T) {
	start := demoGame(t)
	entry := content.Entry{Location: "library", Effects: []content.Effect{{Type: "move", To: "miskatonic-u-streets"}}}

	got := engine.ResolveEntry(loadContent(t), start, start.Investigators[0].ID, entry)

	if got.Investigators[0].Location != "miskatonic-u-streets" {
		t.Errorf("location = %q, want miskatonic-u-streets", got.Investigators[0].Location)
	}
}

func TestReachingZeroKnocksUnconsciousOrDrivesInsane(t *testing.T) {
	loaded := loadContent(t)
	tests := []struct {
		name        string
		clues       int
		stamina     int
		sanity      int
		stat        string
		amount      int
		wantClues   int
		wantStamina int
		wantSanity  int
		wantEvent   string
	}{
		{"stamina to 0", 5, 2, 5, "stamina", 3, 3, 1, 5, "Mandy Thompson: knocked unconscious"},
		{"sanity to 0", 3, 5, 1, "sanity", 1, 2, 5, 1, "Mandy Thompson: driven insane"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := demoGame(t)
			i := slices.IndexFunc(start.Investigators, func(s engine.InvestigatorState) bool { return s.ID == "mandy-thompson" })
			start.Investigators = slices.Clone(start.Investigators)
			start.Investigators[i].Clues, start.Investigators[i].Stamina, start.Investigators[i].Sanity = test.clues, test.stamina, test.sanity
			entry := content.Entry{Effects: []content.Effect{{Type: "lose", Stat: test.stat, Amount: test.amount}}}

			got := engine.ResolveEntry(loaded, start, "mandy-thompson", entry)

			state := got.Investigators[i]
			if state.Clues != test.wantClues || state.Stamina != test.wantStamina || state.Sanity != test.wantSanity {
				t.Errorf("clues/stamina/sanity = %d/%d/%d, want %d/%d/%d", state.Clues, state.Stamina, state.Sanity, test.wantClues, test.wantStamina, test.wantSanity)
			}
			if state.Location != start.Investigators[i].Location {
				t.Errorf("location = %q, want unchanged", state.Location)
			}
			if !slices.Contains(got.Events, test.wantEvent) {
				t.Errorf("events = %v, want %q", got.Events, test.wantEvent)
			}
		})
	}
}
