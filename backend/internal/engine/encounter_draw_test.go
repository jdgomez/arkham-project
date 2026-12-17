package engine_test

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

var drawEncounter = engine.Action{Type: engine.ActionEncounter}

// Turn 1: Mandy and Michael stay in the library and the river docks, draw, and
// the turn is played to its end. Turn 2 repeats it.
func twoTurnsOfEncounters() []engine.Action {
	actions := []engine.Action{done, done}
	actions = append(actions, restOfTurn()...)
	actions = append(actions, done, done)
	return append(actions, restOfTurnTwo()...)
}

var keepRoll = engine.Action{Type: engine.ActionKeepRoll}

var endPhase = engine.Action{Type: engine.ActionEndPhase}

func drawnCards(game engine.Game) []string {
	var cards []string
	for _, record := range game.Encounters {
		cards = append(cards, record.Card)
	}
	return cards
}

// Rulebook: "Arkham Encounters" - the investigator draws the top card of their
// district's deck, and it is shuffled back into the deck afterwards.
func TestTheDemoSeedDrawsTheSameCardsOnEveryRun(t *testing.T) {
	first := play(t, twoTurnsOfEncounters()...)
	second := play(t, twoTurnsOfEncounters()...)

	if len(first.Encounters) != 4 {
		t.Fatalf("encounters = %+v, want 4 (two investigators, two turns)", first.Encounters)
	}
	if !reflect.DeepEqual(first.Encounters, second.Encounters) {
		t.Errorf("encounters differ between runs: %+v and %+v", first.Encounters, second.Encounters)
	}
	// Turn 2 starts with Michael: the first player passes on after Mythos.
	want := []string{"miskatonic-u-5", "merchant-district-3", "merchant-district-2", "miskatonic-u-3"}
	if got := drawnCards(first); !slices.Equal(got, want) {
		t.Errorf("drawn cards = %q, want %q", got, want)
	}
}

func TestEveryDrawnCardIsBackInItsDeck(t *testing.T) {
	loaded := loadContent(t)
	game := play(t, twoTurnsOfEncounters()...)

	for _, district := range []string{"merchant-district", "miskatonic-u"} {
		var want []string
		for _, card := range loaded.Deck(district) {
			want = append(want, card.ID)
		}
		got := slices.Sorted(slices.Values(game.Decks[district]))
		if !slices.Equal(got, slices.Sorted(slices.Values(want))) {
			t.Errorf("deck of %s = %q, want the cards %q", district, got, want)
		}
	}
}

// The record says where and when each card was drawn, and the card is one of
// the investigator's district.
func TestEachEncounterIsRecordedWithItsInvestigatorLocationAndCard(t *testing.T) {
	loaded := loadContent(t)
	game := play(t, twoTurnsOfEncounters()...)

	if len(game.Encounters) != 4 {
		t.Fatalf("encounters = %+v, want 4", game.Encounters)
	}
	tests := []struct {
		index        int
		turn         int
		investigator string
		location     string
	}{
		{0, 1, "mandy-thompson", "library"},
		{1, 1, "michael-mcglen", "river-docks"},
		{2, 2, "michael-mcglen", "river-docks"},
		{3, 2, "mandy-thompson", "library"},
	}
	for _, test := range tests {
		record := game.Encounters[test.index]
		if record.Turn != test.turn || record.Investigator != test.investigator || record.Location != test.location {
			t.Errorf("encounter %d = %+v, want turn %d, %s at %s", test.index, record, test.turn, test.investigator, test.location)
		}
		if !slices.ContainsFunc(loaded.Deck(loaded.DistrictOf(test.location)), func(c content.EncounterCard) bool { return c.ID == record.Card }) {
			t.Errorf("encounter %d: card %q is not in the deck of %s", test.index, record.Card, test.location)
		}
	}
}

// The entry of the drawn card for the investigator's location is applied to
// them, and only to them. The demo game draws "A book in a dark corner" (lose 1
// Sanity) for Mandy and a Will check for Michael that the seeded dice pass
// (5, 5, 2, 6, 2), so Michael loses nothing.
func TestTheDrawnEntryIsAppliedToItsInvestigatorOnly(t *testing.T) {
	before := intoMovementWithoutShifting(t)
	before = playOn(t, before, endMovement, endMovement)

	after := playOn(t, before, drawEncounter, drawEncounter)

	mandyBefore := stateOfInvestigator(t, before, "mandy-thompson")
	wantMandy := mandyBefore
	wantMandy.Sanity = mandyBefore.Sanity - 1
	if got := stateOfInvestigator(t, after, "mandy-thompson"); got != wantMandy {
		t.Errorf("mandy-thompson = %+v, want %+v", got, wantMandy)
	}
	wantMichael := stateOfInvestigator(t, before, "michael-mcglen")
	if got := stateOfInvestigator(t, after, "michael-mcglen"); got != wantMichael {
		t.Errorf("michael-mcglen = %+v, want %+v", got, wantMichael)
	}
}

func playOn(t *testing.T, game engine.Game, actions ...engine.Action) engine.Game {
	t.Helper()
	for i, action := range actions {
		var err error
		game, err = engine.Apply(loadContent(t), game, action)
		if err != nil {
			t.Fatalf("action %d (%q): %v", i+1, action.Type, err)
		}
	}
	return game
}

// Rulebook: "Arkham Encounters" - only investigators in a location draw, and
// each draws once per turn.
func TestDrawingAnEncounterIsRejectedWhenNobodyCanDraw(t *testing.T) {
	tests := []struct {
		name    string
		actions []engine.Action
	}{
		{"during Upkeep", nil},
		{"during Movement", []engine.Action{done, done}},
		{"after both have drawn", []engine.Action{done, done, endMovement, endMovement, drawEncounter, drawEncounter}},
		{"with both in streets", []engine.Action{done, done, move("miskatonic-u-streets"), endMovement, move("merchant-district-streets"), endMovement}},
		{"a third time with one in a street", []engine.Action{done, done, move("miskatonic-u-streets"), endMovement, endMovement, drawEncounter}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := play(t, test.actions...)

			got, err := engine.Apply(loadContent(t), game, drawEncounter)

			if !errors.Is(err, engine.ErrActionNotAvailable) {
				t.Errorf("error = %v, want ErrActionNotAvailable", err)
			}
			if !reflect.DeepEqual(got, game) {
				t.Errorf("the game changed after a rejected action")
			}
		})
	}
}

// An investigator in a street is passed over: the next one in a location draws.
func TestAnInvestigatorInAStreetDoesNotDraw(t *testing.T) {
	game := play(t, done, done, move("miskatonic-u-streets"), endMovement, endMovement, drawEncounter)

	if len(game.Encounters) != 1 || game.Encounters[0].Investigator != "michael-mcglen" {
		t.Errorf("encounters = %+v, want only Michael's", game.Encounters)
	}
}

// withTopCard puts the card on top of the deck of the district, so a test does
// not depend on what the seed draws.
func withTopCard(t *testing.T, game engine.Game, district, card string) engine.Game {
	t.Helper()
	deck := slices.Clone(game.Decks[district])
	at := slices.Index(deck, card)
	if at < 0 {
		t.Fatalf("card %q is not in the deck of %q", card, district)
	}
	deck[0], deck[at] = deck[at], deck[0]
	decks := maps.Clone(game.Decks)
	decks[district] = deck
	game.Decks = decks
	return game
}

// The player sees the entry's text, then the changes it applied, then what was
// not applied yet. The cards are fixed on top of their decks: Mandy draws
// miskatonic-u-5 at the library (lose 1 Sanity); Michael draws, at the river
// docks, merchant-district-1 (a pending effect) or merchant-district-2 (a Speed
// (-1) check, lose 1 Sanity on failure) with the dice the test states.
func TestADrawnEncounterReportsItsTextAndItsChangesAsEvents(t *testing.T) {
	const speedCheckText = "You notice a piece of wood floating in the water; it bears the name of a ship that sank long ago. As you touch it, your mind fills with visions of the last moments of the drowned passengers. Make a Speed (-1) check to throw it far from you. If you fail, you let out a scream and collapse on the ground, losing 1 Sanity."
	tests := []struct {
		name  string
		card  string
		draws int
		dice  []int
		after []engine.Action
		want  []string
		// checkPassed is only read when dice are fixed: the check they roll.
		checkPassed bool
	}{
		{"mandy", "merchant-district-1", 1, nil, nil, []string{
			"Mandy Thompson draws: A book in a dark corner of the library whispers terrible things to you. You lose 1 Sanity.",
			"Mandy Thompson: lose 1 Sanity",
		}, false},
		{"michael", "merchant-district-1", 2, nil, nil, []string{
			"Michael McGlen draws: You open some crates on the dock. Inside you find useful things; draw 2 Common Items. Then make a Luck (-1) check. If you pass, you manage to escape without being seen. If you fail, you are arrested and taken to the Police Station.",
			"effect not implemented yet: You open some crates on the dock. Inside you find useful things; draw 2 Common Items. Then make a Luck (-1) check. If you pass, you manage to escape without being seen. If you fail, you are arrested and taken to the Police Station.",
		}, false},
		{"michael passes a check", "merchant-district-2", 2, []int{6}, nil, []string{
			"Michael McGlen draws: " + speedCheckText,
		}, true},
		{"michael fails a check", "merchant-district-2", 2, []int{1}, []engine.Action{keepRoll}, []string{
			"Michael McGlen: lose 1 Sanity",
		}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine.FixRolls(t, test.dice...)
			game := withTopCard(t, demoGame(t), "miskatonic-u", "miskatonic-u-5")
			game = withTopCard(t, game, "merchant-district", test.card)
			actions := []engine.Action{done, done, endMovement, endMovement}
			for range test.draws {
				actions = append(actions, drawEncounter)
			}
			got := playOn(t, game, actions...)
			if test.dice != nil {
				assertTheCheck(t, got, test.dice, test.checkPassed)
			}
			got = playOn(t, got, test.after...)
			if events := viewOf(t, got).Events; !slices.Equal(events, test.want) {
				t.Errorf("events = %q, want %q", events, test.want)
			}
		})
	}
}

// assertTheCheck checks the roll of the last check, whether it passed, and that
// a failed check waits for the player (Keep roll is offered) while a passed one
// does not.
func assertTheCheck(t *testing.T, game engine.Game, dice []int, passed bool) {
	t.Helper()
	if game.LastCheck == nil {
		t.Fatal("no check was rolled")
	}
	if !slices.Equal(game.LastCheck.Dice, dice) {
		t.Errorf("dice of the check = %v, want %v", game.LastCheck.Dice, dice)
	}
	if game.LastCheck.Passed != passed {
		t.Errorf("check passed = %v, want %v", game.LastCheck.Passed, passed)
	}
	if offered := slices.Contains(actionsOf(t, game), keepRoll); offered == passed {
		t.Errorf("Keep roll offered = %v after a check with passed = %v", offered, passed)
	}
}

// Plan, "Per-investigator flow": a phase with decisions advances on its own
// after the last investigator's Action; End phase is not offered.
func TestArkhamEncountersAdvancesByItselfAfterTheLastDraw(t *testing.T) {
	game := play(t, done, done, endMovement, endMovement, drawEncounter)

	if game.Phase != engine.PhaseArkhamEncounters {
		t.Fatalf("phase after the first draw = %q, want %q", game.Phase, engine.PhaseArkhamEncounters)
	}
	if slices.Contains(actionsOf(t, game), endPhase) {
		t.Errorf("End phase is offered in Arkham Encounters, want only the encounter")
	}

	game = play(t, done, done, endMovement, endMovement, drawEncounter, drawEncounter)

	if game.Phase != engine.PhaseOtherWorldEncounters {
		t.Errorf("phase after the last draw = %q, want %q", game.Phase, engine.PhaseOtherWorldEncounters)
	}
	if got := actionsOf(t, game); !slices.Equal(got, []engine.Action{endPhase}) {
		t.Errorf("actions in Other World Encounters = %v, want only End phase", got)
	}
}

func TestArkhamEncountersIsSkippedAtOnceWhenNobodyIsInALocation(t *testing.T) {
	game := intoMovement(t, move("miskatonic-u-streets"), endMovement, move("merchant-district-streets"), endMovement)

	if game.Phase != engine.PhaseOtherWorldEncounters {
		t.Errorf("phase = %q, want %q", game.Phase, engine.PhaseOtherWorldEncounters)
	}
}

// Plan S5: the roll of the demo seed is the recorded one (the E2E replays it in
// a fresh server). Turn 1: Mandy
// draws miskatonic-u-5 (no check), then Michael draws merchant-district-3 at the
// river docks: a Will (+1) check, and the seeded dice decide his roll.
func TestTheDemoSeedRollsMichaelsRiverDocksCheckAsRecorded(t *testing.T) {
	want := engine.CheckRecord{
		Investigator: "michael-mcglen", Skill: "will", Dice: []int{5, 5, 2, 6, 2}, Successes: 3, Passed: true,
	}
	game := play(t, done, done, endMovement, endMovement, drawEncounter, drawEncounter)

	got := viewOf(t, game).LastCheck
	if got == nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("last check = %+v, want %+v", got, want)
	}
}

// Rulebook: "Driven Insane" - the encounter is over: the log announces only the
// gains and losses that were applied. The Unvisited Isle card loses 1 Sanity
// and then gains 1 Clue token.
func TestTheLogDoesNotAnnounceEffectsTheCollapseSkips(t *testing.T) {
	game := withInvestigator(t, demoGame(t), "mandy-thompson", func(s *engine.InvestigatorState) {
		s.Sanity = 1
		s.Clues = 0
	})
	effects := []content.Effect{
		{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1},
		{Type: content.EffectGain, Stat: content.StatClues, Amount: 1},
	}

	got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson", effects)

	if err != nil {
		t.Fatalf("ApplyEffects returned error: %v", err)
	}
	want := []string{
		"Mandy Thompson: lose 1 Sanity",
		"Mandy Thompson: driven insane",
		"Mandy Thompson: the rest of the encounter is skipped",
	}
	if !reflect.DeepEqual(got.Events, want) {
		t.Errorf("events = %q, want %q", got.Events, want)
	}
	if state := stateOfInvestigator(t, got, "mandy-thompson"); state.Clues != 0 {
		t.Errorf("clues = %d, want 0: the gain was skipped", state.Clues)
	}
}
