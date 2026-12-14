package engine_test

import (
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

// delayed returns the demo game with the given investigators Delayed.
func delayed(t *testing.T, ids ...string) engine.Game {
	t.Helper()
	game := demoGame(t)
	for i := range game.Investigators {
		game.Investigators[i].Delayed = slices.Contains(ids, game.Investigators[i].ID)
	}
	return game
}

// Rulebook: "Arkham Encounters" - an encounter can send the investigator to
// another area.
func TestAMoveEffectPutsTheInvestigatorInThatArea(t *testing.T) {
	game := demoGame(t)
	if got := stateOfInvestigator(t, game, "mandy-thompson").Location; got != "library" {
		t.Fatalf("Mandy starts at %q, want %q", got, "library")
	}

	got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson",
		[]content.Effect{{Type: content.EffectMove, To: "miskatonic-u-streets"}})

	if err != nil {
		t.Fatalf("ApplyEffects returned error: %v", err)
	}
	if loc := stateOfInvestigator(t, got, "mandy-thompson").Location; loc != "miskatonic-u-streets" {
		t.Errorf("Mandy is at %q, want %q", loc, "miskatonic-u-streets")
	}
	if loc := stateOfInvestigator(t, got, "michael-mcglen").Location; loc != "river-docks" {
		t.Errorf("Michael is at %q, want %q", loc, "river-docks")
	}
}

func TestAMoveEffectToAnAreaThatDoesNotExistFails(t *testing.T) {
	_, err := engine.ApplyEffects(loadContent(t), demoGame(t), "mandy-thompson",
		[]content.Effect{{Type: content.EffectMove, To: "nowhere"}})

	if err == nil {
		t.Error("ApplyEffects returned no error, want one")
	}
}

// Rulebook: "Delayed" - a Delayed investigator loses their next Movement.
func TestADelayEffectMakesTheInvestigatorDelayed(t *testing.T) {
	game := demoGame(t)
	if stateOfInvestigator(t, game, "mandy-thompson").Delayed {
		t.Fatal("Mandy starts Delayed, want not")
	}

	got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson",
		[]content.Effect{{Type: content.EffectDelay}})

	if err != nil {
		t.Fatalf("ApplyEffects returned error: %v", err)
	}
	if !stateOfInvestigator(t, got, "mandy-thompson").Delayed {
		t.Error("Mandy is not Delayed, want Delayed")
	}
	if stateOfInvestigator(t, got, "michael-mcglen").Delayed {
		t.Error("Michael is Delayed, want not")
	}
}

// Rulebook: "Movement" - a Delayed investigator does not move; they stand up
// and are no longer Delayed.
func TestADelayedInvestigatorIsSkippedInTheNextMovement(t *testing.T) {
	tests := []struct {
		name       string
		delayed    []string
		actions    []engine.Action
		wantPhase  engine.Phase
		wantActive string
		wantEvents []string
	}{
		{
			"the first player", []string{"mandy-thompson"}, []engine.Action{done, done},
			engine.PhaseMovement, "michael-mcglen", []string{"Mandy Thompson: skipped (delayed)"},
		},
		{
			"the second player", []string{"michael-mcglen"}, []engine.Action{done, done, endMovement},
			engine.PhaseArkhamEncounters, "", []string{"Michael McGlen: skipped (delayed)"},
		},
		{
			"both, in player order", []string{"mandy-thompson", "michael-mcglen"}, []engine.Action{done, done},
			engine.PhaseArkhamEncounters, "", []string{"Mandy Thompson: skipped (delayed)", "Michael McGlen: skipped (delayed)"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := delayed(t, test.delayed...)

			got := playOn(t, game, test.actions...)

			if got.Phase != test.wantPhase || got.Active != test.wantActive {
				t.Errorf("phase = %q, active = %q; want %q, %q", got.Phase, got.Active, test.wantPhase, test.wantActive)
			}
			if events := viewOf(t, got).Events; !slices.Equal(events, test.wantEvents) {
				t.Errorf("view events = %q, want %q", events, test.wantEvents)
			}
			for _, id := range test.delayed {
				if stateOfInvestigator(t, got, id).Delayed {
					t.Errorf("%s is still Delayed, want not", id)
				}
			}
		})
	}
}

func TestADelayedInvestigatorMissesOnlyOneMovement(t *testing.T) {
	game := playOn(t, delayed(t, "mandy-thompson"), done, done)
	if game.Active != "michael-mcglen" {
		t.Fatalf("active = %q, want Michael: Mandy is skipped", game.Active)
	}
	// The rest of the turn is not what this test is about: jump to its end.
	game.Phase = engine.PhaseMythos

	got := playOn(t, game, endPhase, done, done, endMovement)

	if got.Phase != engine.PhaseMovement || got.Active != "mandy-thompson" {
		t.Fatalf("phase = %q, active = %q; want Movement with Mandy, who moves this turn", got.Phase, got.Active)
	}
	if len(got.Events) != 0 {
		t.Errorf("events = %q, want none: Mandy is not Delayed any more", got.Events)
	}
}
