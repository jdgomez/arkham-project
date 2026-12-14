package engine_test

import (
	"reflect"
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

func endPhases(count int) []engine.Action {
	actions := make([]engine.Action, count)
	for i := range actions {
		actions[i] = engine.Action{Type: "End phase"}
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
			var actions []engine.Action
			for range test.turns {
				actions = append(actions, engine.Action{Type: "Done"}, engine.Action{Type: "Done"})
				actions = append(actions, restOfTurn()...)
			}

			game := play(t, actions...)

			if game.Turn != test.wantTurn || game.Phase != test.wantPhase {
				t.Errorf("game = turn %d, %q; want turn %d, %q",
					game.Turn, game.Phase, test.wantTurn, test.wantPhase)
			}
		})
	}
}

// Scenario on the demo seed: standing still in the Library, Mandy draws "lose 1
// Sanity" on turn 24 with Sanity already at 1 and 4 clues.
func TestDemoSeedDrivesMandyInsaneOnTurn24(t *testing.T) {
	var actions []engine.Action
	for range 23 {
		actions = append(actions, engine.Action{Type: "Done"}, engine.Action{Type: "Done"})
		actions = append(actions, restOfTurn()...)
	}
	actions = append(actions, engine.Action{Type: "Done"}, engine.Action{Type: "Done"},
		endMovement, endMovement, drawEncounter) // Michael draws first on turn 24
	before := play(t, actions...)
	mandyBefore := stateOfInvestigator(t, before, "mandy-thompson")
	if before.Turn != 24 || mandyBefore.Sanity != 1 || mandyBefore.Clues != 4 {
		t.Fatalf("precondition: turn %d, Mandy Sanity %d and %d clues; want turn 24, Sanity 1, 4 clues",
			before.Turn, mandyBefore.Sanity, mandyBefore.Clues)
	}

	got, err := engine.Apply(loadContent(t), before, drawEncounter)

	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	mandy := stateOfInvestigator(t, got, "mandy-thompson")
	if mandy.Sanity != 1 || mandy.Clues != 2 || mandy.Location != "library" {
		t.Errorf("Mandy = Sanity %d, %d clues at %q; want Sanity 1, 2 clues at library",
			mandy.Sanity, mandy.Clues, mandy.Location)
	}
	want := []string{
		"Mandy Thompson draws: A book in a dark corner of the library whispers terrible things to you. You lose 1 Sanity.",
		"Mandy Thompson: lose 1 Sanity",
		"Mandy Thompson: driven insane",
	}
	if !reflect.DeepEqual(got.Events, want) {
		t.Errorf("events = %q, want %q", got.Events, want)
	}
}
