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
			for turn := 1; turn <= test.turns; turn++ {
				actions = append(actions, engine.Action{Type: "Done"}, engine.Action{Type: "Done"})
				actions = append(actions, restOfTurnNumber(turn)...)
			}

			game := play(t, actions...)

			if game.Turn != test.wantTurn || game.Phase != test.wantPhase {
				t.Errorf("game = turn %d, %q; want turn %d, %q",
					game.Turn, game.Phase, test.wantTurn, test.wantPhase)
			}
		})
	}
}

// Scenario on the demo seed: Michael's Speed check at the River Docks fails on
// turns 2, 9 and 11, and each time the roll is kept and he loses 1 Sanity. On
// turn 11 that takes his Sanity from 1 to 0, so he is driven insane.
func TestDemoSeedDrivesMichaelInsaneOnTurn11(t *testing.T) {
	var actions []engine.Action
	for turn := 1; turn <= 10; turn++ {
		actions = append(actions, done, done)
		switch turn {
		case 1:
			actions = append(actions, restOfTurn()...)
		case 3, 4, 5, 6, 7, 8, 10:
			actions = append(actions, restOfTurnWith(1)...)
		case 2:
			actions = append(actions, restOfTurnTwo()...)
		case 9:
			actions = append(actions, endMovement, endMovement, drawEncounter, keepRoll, endPhase, endPhase)
		}
	}
	actions = append(actions, done, done, endMovement, endMovement, drawEncounter)
	before := play(t, actions...)
	michaelBefore := stateOfInvestigator(t, before, "michael-mcglen")
	if before.Turn != 11 || before.Pending == nil || michaelBefore.Sanity != 1 || michaelBefore.Clues != 0 {
		t.Fatalf("precondition: turn %d, pending %v, Michael Sanity %d and %d clues; want turn 11, a pending check, Sanity 1, 0 clues",
			before.Turn, before.Pending, michaelBefore.Sanity, michaelBefore.Clues)
	}
	wantWaiting := "Michael McGlen: check failed, the failed dice can be re-rolled"
	if last := before.Events[len(before.Events)-1]; last != wantWaiting {
		t.Fatalf("precondition: last event = %q, want %q", last, wantWaiting)
	}

	got, err := engine.Apply(loadContent(t), before, keepRoll)

	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	michael := stateOfInvestigator(t, got, "michael-mcglen")
	// Michael has gained no clue on the way, so half of his 0 clues is still 0.
	if michael.Sanity != 1 || michael.Clues != 0 || michael.Location != "river-docks" {
		t.Errorf("Michael = Sanity %d, %d clues at %q; want Sanity 1, 0 clues at river-docks",
			michael.Sanity, michael.Clues, michael.Location)
	}
	if want := []string{"Michael McGlen: lose 1 Sanity", "Michael McGlen: driven insane"}; !reflect.DeepEqual(got.Events, want) {
		t.Errorf("events = %q, want %q", got.Events, want)
	}
}
