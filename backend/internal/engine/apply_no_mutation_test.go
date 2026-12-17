package engine_test

import (
	"encoding/json"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

// snapshot is the game as the JSON the API would send, so a later change to
// anything it holds, even through a shared slice or map, shows.
func snapshot(t *testing.T, game engine.Game) string {
	t.Helper()
	encoded, err := json.Marshal(game)
	if err != nil {
		t.Fatalf("encoding the game: %v", err)
	}
	return string(encoded)
}

// Apply returns a new game and leaves the given one as it was, on the paths
// that change investigators, decks and records in place if they do not clone.
func TestApplyDoesNotChangeTheGivenGame(t *testing.T) {
	tests := []struct {
		name   string
		game   func(*testing.T) engine.Game
		action engine.Action
	}{
		{"the last Done in Upkeep, which skips a Delayed first player in Movement",
			func(t *testing.T) engine.Game {
				return playOn(t, delayed(t, "mandy-thompson"), done)
			}, done},
		{"the last Done in Upkeep of a turn after movement points were spent",
			func(t *testing.T) engine.Game {
				game := demoGame(t)
				for i := range game.Investigators {
					game.Investigators[i].MovesSpent = 2
				}
				return playOn(t, game, done)
			}, done},
		{"ending Movement while the next investigator is Delayed",
			func(t *testing.T) engine.Game {
				game := delayed(t, "michael-mcglen")
				return playOn(t, game, done, done)
			}, endMovement},
		{"Draw encounter",
			func(t *testing.T) engine.Game {
				return intoMovement(t, endMovement, endMovement)
			}, drawEncounter},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := test.game(t)
			before := snapshot(t, game)

			if _, err := engine.Apply(loadContent(t), game, test.action); err != nil {
				t.Fatalf("Apply returned error: %v", err)
			}

			if after := snapshot(t, game); after != before {
				t.Errorf("the given game changed:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
