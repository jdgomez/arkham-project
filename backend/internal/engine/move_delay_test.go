package engine_test

import (
	"errors"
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
func TestAMoveEffect(t *testing.T) {
	tests := []struct {
		name      string
		to        string
		wantErr   bool
		wantAreas [2]string // Mandy, Michael
	}{
		{"to an area that exists", "miskatonic-u-streets", false, [2]string{"miskatonic-u-streets", "river-docks"}},
		{"to an area that does not exist", "nowhere", true, [2]string{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := demoGame(t)

			got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson",
				[]content.Effect{{Type: content.EffectMove, To: test.to}})

			if (err != nil) != test.wantErr {
				t.Fatalf("ApplyEffects error = %v, want error: %t", err, test.wantErr)
			}
			if test.wantErr {
				return
			}
			areas := [2]string{
				stateOfInvestigator(t, got, "mandy-thompson").Location,
				stateOfInvestigator(t, got, "michael-mcglen").Location,
			}
			if areas != test.wantAreas {
				t.Errorf("areas of Mandy and Michael = %q, want %q", areas, test.wantAreas)
			}
		})
	}
}

// Rulebook: "Delayed" - a Delayed investigator loses their next Movement.
func TestADelayEffect(t *testing.T) {
	tests := []struct {
		name       string
		before     []string
		wantAfter  [2]bool // Mandy, Michael
		wantBefore [2]bool
	}{
		{"on an investigator who is not Delayed", nil, [2]bool{true, false}, [2]bool{false, false}},
		{"on an investigator who is already Delayed", []string{"mandy-thompson"}, [2]bool{true, false}, [2]bool{true, false}},
		{"while the other investigator is Delayed", []string{"michael-mcglen"}, [2]bool{true, true}, [2]bool{false, true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := delayed(t, test.before...)
			state := func(g engine.Game) [2]bool {
				return [2]bool{
					stateOfInvestigator(t, g, "mandy-thompson").Delayed,
					stateOfInvestigator(t, g, "michael-mcglen").Delayed,
				}
			}
			if got := state(game); got != test.wantBefore {
				t.Fatalf("Delayed before = %t, want %t", got, test.wantBefore)
			}

			got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson",
				[]content.Effect{{Type: content.EffectDelay}})

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			if after := state(got); after != test.wantAfter {
				t.Errorf("Delayed after = %t, want %t", after, test.wantAfter)
			}
		})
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
	// The real turn from Upkeep: Mandy is skipped, Michael ends his Movement,
	// and the Arkham Encounters, Other World and Mythos phases end the turn.
	turn := []engine.Action{done, done, endMovement, drawEncounter, drawEncounter, endPhase, endPhase}
	// Turn 2 starts with Michael as the first player: both Upkeeps, then Movement.
	game := playOn(t, delayed(t, "mandy-thompson"), turn...)
	if game.Turn != 2 || game.Phase != engine.PhaseUpkeep {
		t.Fatalf("game = turn %d, %q; want turn 2, Upkeep", game.Turn, game.Phase)
	}

	got := playOn(t, game, done, done, endMovement)

	if got.Phase != engine.PhaseMovement || got.Active != "mandy-thompson" {
		t.Fatalf("phase = %q, active = %q; want Movement with Mandy, who moves after Michael", got.Phase, got.Active)
	}
	if stateOfInvestigator(t, got, "mandy-thompson").Delayed {
		t.Errorf("mandy-thompson is still Delayed, want not")
	}
	if len(got.Events) != 0 {
		t.Errorf("events = %q, want none: Mandy is not Delayed any more", got.Events)
	}
}

// Guard: a first player who is not in the game is an error, not a crash.
func TestBeginningMovementWithAnUnknownFirstPlayerFails(t *testing.T) {
	game := demoGame(t)
	game.Active = "ghost"
	game.FirstPlayer = "ghost"

	got, err := engine.Apply(loadContent(t), game, done)

	if !errors.Is(err, engine.ErrUnknownInvestigator) {
		t.Errorf("error = %v, want ErrUnknownInvestigator", err)
	}
	if got.Phase != engine.PhaseUpkeep {
		t.Errorf("phase = %q, want %q unchanged", got.Phase, engine.PhaseUpkeep)
	}
}
