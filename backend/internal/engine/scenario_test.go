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
