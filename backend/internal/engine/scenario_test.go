package engine_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

// play applies the Actions in order, starting from the demo game.
func play(t *testing.T, actions ...engine.Action) engine.Game {
	t.Helper()
	game := demoGame(t)
	for i, action := range actions {
		var err error
		game, err = engine.Apply(loadContent(t), game, action)
		if err != nil {
			t.Fatalf("action %d (%q): %v", i+1, action.Type, err)
		}
	}
	return game
}

// wholeTurns ends each phase of the given turns: both investigators are Done
// in Upkeep, both end movement, and the other phases end with "End phase".
// Arkham Encounters still ends with "End phase" until its slice lands.
func wholeTurns(count int) []engine.Action {
	var actions []engine.Action
	for range count {
		actions = append(actions, engine.Action{Type: "Done"}, engine.Action{Type: "Done"})
		actions = append(actions, engine.Action{Type: "End movement"}, engine.Action{Type: "End movement"})
		for range 3 {
			actions = append(actions, engine.Action{Type: "End phase"})
		}
	}
	return actions
}

func TestEndingPhasesAdvancesTurnAfterTurn(t *testing.T) {
	tests := []struct {
		name      string
		turns     int
		wantTurn  int
		wantPhase engine.Phase
	}{
		{"a whole turn", 1, 2, "Upkeep"},
		{"two whole turns", 2, 3, "Upkeep"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := play(t, wholeTurns(test.turns)...)

			if game.Turn != test.wantTurn || game.Phase != test.wantPhase {
				t.Errorf("game = turn %d, %q; want turn %d, %q",
					game.Turn, game.Phase, test.wantTurn, test.wantPhase)
			}
		})
	}
}

// Rulebook: "Mythos" - at the end of the Mythos phase the first player token
// passes to the next investigator.
func TestFirstPlayerPassesOnAtTheEndOfMythos(t *testing.T) {
	tests := []struct {
		name  string
		turns int
		want  string
	}{
		{"turn 1", 0, "mandy-thompson"},
		{"turn 2", 1, "michael-mcglen"},
		{"turn 3", 2, "mandy-thompson"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := play(t, wholeTurns(test.turns)...)

			if game.FirstPlayer != test.want || game.Active != test.want {
				t.Errorf("first player %q, active %q; want both %q", game.FirstPlayer, game.Active, test.want)
			}
		})
	}
}

// encounterTurns plays the demo game through the Arkham Encounters of the
// given number of turns, with both investigators drawing their encounter.
func encounterTurns(count int) []engine.Action {
	var actions []engine.Action
	for turn := range count {
		actions = append(actions, engine.Action{Type: "Done"}, engine.Action{Type: "Done"})
		actions = append(actions, engine.Action{Type: "End movement"}, engine.Action{Type: "End movement"})
		actions = append(actions, engine.Action{Type: "Encounter"})
		if turn == 0 {
			// Mandy's Lore check fails with no dice and she keeps the roll.
			actions = append(actions, engine.Action{Type: "Keep roll"})
		}
		actions = append(actions, engine.Action{Type: "Encounter"})
		if turn < count-1 {
			actions = append(actions, engine.Action{Type: "End phase"}, engine.Action{Type: "End phase"})
		}
	}
	return actions
}

func drawnCards(game engine.Game) []string {
	var drawn []string
	for _, event := range game.Events {
		if strings.Contains(event, " draws ") {
			drawn = append(drawn, event)
		}
	}
	return drawn
}

// Rulebook: "Arkham Encounters" - the card is returned to its deck, which is
// shuffled, so the same card can come up again.
func TestEncountersWithTheDemoSeedDrawTheSameCardsAndReturnThem(t *testing.T) {
	first := play(t, encounterTurns(2)...)
	second := play(t, encounterTurns(2)...)

	if got := drawnCards(first); !slices.Equal(got, drawnCards(second)) || len(got) != 4 {
		t.Errorf("draws = %q and %q, want 4 identical draws", got, drawnCards(second))
	}
	want := []string{
		"Mandy Thompson draws miskatonic-u-1", "Michael McGlen draws merchant-district-2",
		"Michael McGlen draws merchant-district-3", "Mandy Thompson draws miskatonic-u-4",
	}
	for i, draw := range drawnCards(first) {
		if !strings.HasPrefix(draw, want[i]+":") {
			t.Errorf("draw %d = %q, want it to start with %q", i+1, draw, want[i])
		}
	}
	if len(first.Decks) != 2 {
		t.Errorf("decks = %v, want 2 districts", first.Decks)
	}
	for district, deck := range first.Decks {
		if len(deck) != 5 {
			t.Errorf("deck of %s has %d cards, want 5: %v", district, len(deck), deck)
		}
	}
}

// Rulebook: "Skill Checks" - with the demo seed, Michael's encounter at the
// River Docks (merchant-district-2: Speed (-1) check) rolls the same dice on
// every run.
func TestSkillCheckWithTheDemoSeedRollsTheSameDice(t *testing.T) {
	first := play(t, encounterTurns(1)...)
	second := play(t, encounterTurns(1)...)

	if first.LastRoll == nil || !reflect.DeepEqual(first.LastRoll, second.LastRoll) {
		t.Fatalf("last roll = %+v and %+v, want the same roll twice", first.LastRoll, second.LastRoll)
	}
	want := engine.LastRoll{Skill: "speed", Dice: []int{6}, Successes: 1, Passed: true}
	if !reflect.DeepEqual(*first.LastRoll, want) {
		t.Errorf("last roll = %+v, want %+v", *first.LastRoll, want)
	}
}
