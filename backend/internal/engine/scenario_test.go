package engine_test

import (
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
				if turn == 2 {
					actions = append(actions, restOfTurnWithTheLibraryChoice()...)
				} else {
					actions = append(actions, restOfTurn()...)
				}
			}

			game := play(t, actions...)

			if game.Turn != test.wantTurn || game.Phase != test.wantPhase {
				t.Errorf("game = turn %d, %q; want turn %d, %q",
					game.Turn, game.Phase, test.wantTurn, test.wantPhase)
			}
		})
	}
}
