package engine_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

// Phase order: Rulebook, "Turn Sequence".
func TestEndPhaseMovesToTheNextPhase(t *testing.T) {
	tests := []struct {
		name  string
		start engine.Game
		want  engine.Game
	}{
		{
			name:  "Upkeep goes to Movement",
			start: engine.Game{Turn: 1, Phase: "Upkeep"},
			want:  engine.Game{Turn: 1, Phase: "Movement"},
		},
		{
			name:  "Movement goes to Arkham Encounters",
			start: engine.Game{Turn: 1, Phase: "Movement"},
			want:  engine.Game{Turn: 1, Phase: "Arkham Encounters"},
		},
		{
			name:  "Arkham Encounters goes to Other World Encounters",
			start: engine.Game{Turn: 1, Phase: "Arkham Encounters"},
			want:  engine.Game{Turn: 1, Phase: "Other World Encounters"},
		},
		{
			name:  "Other World Encounters goes to Mythos",
			start: engine.Game{Turn: 1, Phase: "Other World Encounters"},
			want:  engine.Game{Turn: 1, Phase: "Mythos"},
		},
		{
			name:  "Mythos goes to Upkeep of the next turn",
			start: engine.Game{Turn: 1, Phase: "Mythos"},
			want:  engine.Game{Turn: 2, Phase: "Upkeep"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := engine.Apply(loadContent(t), test.start, engine.Action{Type: "End phase"})

			if err != nil {
				t.Fatalf("Apply returned error: %v", err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("game = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestApplyRejectsAnActionThatIsNotAvailable(t *testing.T) {
	tests := []struct {
		name   string
		action engine.Action
	}{
		{"an unknown kind of Action", engine.Action{Type: "Dance"}},
		{"an Action without a type", engine.Action{}},
		{"the right type in the wrong case", engine.Action{Type: "end phase"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := demoGame(t)

			got, err := engine.Apply(loadContent(t), start, test.action)

			if !errors.Is(err, engine.ErrActionNotAvailable) {
				t.Errorf("error = %v, want ErrActionNotAvailable", err)
			}
			if !reflect.DeepEqual(got, start) {
				t.Errorf("game = %+v, want it unchanged: %+v", got, start)
			}
		})
	}
}

func TestApplyFailsOnAPhaseThatDoesNotExist(t *testing.T) {
	start := engine.Game{Turn: 1, Phase: "Teatime"}

	got, err := engine.Apply(loadContent(t), start, engine.Action{Type: "End phase"})

	if err == nil || errors.Is(err, engine.ErrActionNotAvailable) {
		t.Errorf("error = %v, want an error about the unknown phase", err)
	}
	if !reflect.DeepEqual(got, start) {
		t.Errorf("game = %+v, want it unchanged: %+v", got, start)
	}
}

func TestAvailableActions(t *testing.T) {
	tests := []struct {
		name string
		game engine.Game
		want []engine.Action
	}{
		{"Upkeep of the demo game, Mandy active", demoGame(t), []engine.Action{
			{Type: "Shift slider", Slider: "speed-sneak", Direction: "right"},
			{Type: "Shift slider", Slider: "fight-will", Direction: "right"},
			{Type: "Shift slider", Slider: "lore-luck", Direction: "right"},
			{Type: "Done"},
		}},
		{"Movement without investigators", engine.Game{Turn: 1, Phase: "Movement"}, []engine.Action{{Type: "End phase"}}},
		{"Mythos of a later turn", engine.Game{Turn: 7, Phase: "Mythos"}, []engine.Action{{Type: "End phase"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := actionsOf(t, test.game)

			if !slices.Equal(got, test.want) {
				t.Errorf("available actions = %+v, want %+v", got, test.want)
			}
		})
	}
}

// A game whose Active, First player or Choice names an investigator who is not
// in the game is corrupt: listing the Actions reports it, in AvailableActions
// and through ViewOf and Apply, instead of offering a normal-looking End phase.
func TestAGameThatNamesAnUnknownInvestigatorFailsInsteadOfOfferingActions(t *testing.T) {
	tests := []struct {
		name    string
		corrupt func(*engine.Game)
	}{
		{"Upkeep with an unknown active investigator", func(g *engine.Game) {
			g.Phase, g.Active = engine.PhaseUpkeep, "ghost"
		}},
		{"Movement with an unknown active investigator", func(g *engine.Game) {
			g.Phase, g.Active = engine.PhaseMovement, "ghost"
		}},
		{"Arkham Encounters with an unknown first player", func(g *engine.Game) {
			g.Phase, g.Active, g.FirstPlayer = engine.PhaseArkhamEncounters, "", "ghost"
		}},
		{"a pending check of an unknown investigator", func(g *engine.Game) {
			g.Pending = &engine.PendingCheck{}
			g.LastCheck = &engine.CheckRecord{Investigator: "ghost"}
		}},
		{"a choice offered to an unknown investigator", func(g *engine.Game) {
			g.Choice = &engine.Choice{Investigator: "ghost", Cost: 1}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := demoGame(t)
			test.corrupt(&game)

			actions, err := engine.AvailableActions(loadContent(t), game)
			if !errors.Is(err, engine.ErrUnknownInvestigator) {
				t.Errorf("AvailableActions = %v, %v; want ErrUnknownInvestigator", actions, err)
			}
			if _, err := engine.ViewOf(loadContent(t), game); !errors.Is(err, engine.ErrUnknownInvestigator) {
				t.Errorf("ViewOf error = %v, want ErrUnknownInvestigator", err)
			}
			if _, err := engine.Apply(loadContent(t), game, endPhase); !errors.Is(err, engine.ErrUnknownInvestigator) {
				t.Errorf("Apply error = %v, want ErrUnknownInvestigator", err)
			}
		})
	}
}

// Settling a check that waits for an investigator who is not in the game
// reports that, not that the Action is unavailable; with no check waiting the
// Action is unavailable.
func TestResumingACheckReportsWhyItCannot(t *testing.T) {
	corrupt := demoGame(t)
	corrupt.Pending = &engine.PendingCheck{}
	corrupt.LastCheck = &engine.CheckRecord{Investigator: "ghost"}

	_, err := engine.ResumeCheck(loadContent(t), &fixedDice{}, corrupt, false)
	if !errors.Is(err, engine.ErrUnknownInvestigator) {
		t.Errorf("error with an unknown investigator = %v, want ErrUnknownInvestigator", err)
	}
	_, err = engine.ResumeCheck(loadContent(t), &fixedDice{}, demoGame(t), false)
	if !errors.Is(err, engine.ErrActionNotAvailable) {
		t.Errorf("error with no check waiting = %v, want ErrActionNotAvailable", err)
	}
}
