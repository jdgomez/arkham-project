package engine_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

// Rulebook: "Arkham Encounters" - an investigator in a street has no encounter,
// so the engine skips them and says so.
func TestInvestigatorsInAStreetAreSkippedInArkhamEncounters(t *testing.T) {
	tests := []struct {
		name       string
		actions    []engine.Action
		wantEvents []string
		wantPhase  engine.Phase
	}{
		{"both in locations", []engine.Action{endMovement, endMovement}, []string{}, engine.PhaseArkhamEncounters},
		{
			"only Mandy in a street",
			[]engine.Action{move("miskatonic-u-streets"), endMovement, endMovement},
			[]string{"Mandy Thompson: skipped (no actions)"},
			engine.PhaseArkhamEncounters,
		},
		{
			"only Michael in a street",
			[]engine.Action{endMovement, move("merchant-district-streets"), endMovement},
			[]string{"Michael McGlen: skipped (no actions)"},
			engine.PhaseArkhamEncounters,
		},
		{
			"both in streets, in player order",
			[]engine.Action{move("miskatonic-u-streets"), endMovement, move("merchant-district-streets"), endMovement},
			[]string{"Mandy Thompson: skipped (no actions)", "Michael McGlen: skipped (no actions)"},
			engine.PhaseOtherWorldEncounters,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := intoMovement(t, test.actions...)

			if game.Phase != test.wantPhase {
				t.Fatalf("phase = %q, want %q", game.Phase, test.wantPhase)
			}
			if got := viewOf(t, game).Events; !slices.Equal(got, test.wantEvents) {
				t.Errorf("view events = %q, want %q", got, test.wantEvents)
			}
		})
	}
}

func TestNobodyIsSkippedBeforeArkhamEncountersBegin(t *testing.T) {
	game := intoMovement(t, move("miskatonic-u-streets"))

	if got := viewOf(t, game).Events; len(got) != 0 {
		t.Errorf("events during Movement = %q, want none", got)
	}
}

// A player order that names an investigator who is not in the game is a broken
// game: ending Movement reports it instead of skipping the missing one.
func TestEndingMovementWithAnUnknownFirstPlayerFails(t *testing.T) {
	game := demoGame(t)
	game.Phase = engine.PhaseMovement
	game.FirstPlayer = "ghost"
	game.Active = "ghost"

	got, err := engine.Apply(loadContent(t), game, endMovement)

	if !errors.Is(err, engine.ErrUnknownInvestigator) {
		t.Fatalf("error = %v, want ErrUnknownInvestigator (phase %q)", err, got.Phase)
	}
}
