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
			got, err := engine.Apply(test.start, engine.Action{Type: "End phase"})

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

			got, err := engine.Apply(start, test.action)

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

	got, err := engine.Apply(start, engine.Action{Type: "End phase"})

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
		{"Movement of the demo game", engine.Game{Turn: 1, Phase: "Movement"}, []engine.Action{{Type: "End phase"}}},
		{"Mythos of a later turn", engine.Game{Turn: 7, Phase: "Mythos"}, []engine.Action{{Type: "End phase"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := engine.AvailableActions(test.game)

			if !slices.Equal(got, test.want) {
				t.Errorf("available actions = %+v, want %+v", got, test.want)
			}
		})
	}
}

func upkeepGame(t *testing.T) engine.Game {
	t.Helper()
	game := demoGame(t)
	if game.Phase != "Upkeep" || game.Active != "mandy-thompson" {
		t.Fatalf("demo game = %q, active %q; want Upkeep with Mandy active", game.Phase, game.Active)
	}
	return game
}

func moveSlider(slider engine.Slider, direction engine.Direction) engine.Action {
	return engine.Action{Type: "Move slider", Slider: slider, Direction: direction}
}

// Rulebook: "Upkeep" - the player may spend Focus to move sliders.
func TestUpkeepSliderStepsCostFocus(t *testing.T) {
	game := upkeepGame(t)
	first := moveSlider(engine.SliderSpeedSneak, engine.Right)

	game, err := engine.Apply(game, first)
	if err != nil {
		t.Fatalf("first step: %v", err)
	}
	mandy := game.Investigators[0]
	if mandy.Sliders.SpeedSneak != 1 || game.FocusSpent != 1 {
		t.Errorf("after one step: slider %d, spent %d; want 1, 1", mandy.Sliders.SpeedSneak, game.FocusSpent)
	}
	if !slices.Contains(engine.AvailableActions(game), first) {
		t.Errorf("with 1 Focus left, slider Actions should remain: %+v", engine.AvailableActions(game))
	}

	game, err = engine.Apply(game, moveSlider(engine.SliderLoreLuck, engine.Right))
	if err != nil {
		t.Fatalf("second step: %v", err)
	}
	want := []engine.Action{{Type: "Done"}}
	if got := engine.AvailableActions(game); !slices.Equal(got, want) {
		t.Errorf("with no Focus left, actions = %+v, want %+v", got, want)
	}
}

func TestUpkeepSlidersStopAtTheirEnds(t *testing.T) {
	tests := []struct {
		name     string
		position int
		missing  engine.Direction
		present  engine.Direction
	}{
		{"first position", 0, engine.Left, engine.Right},
		{"middle position", 1, "", engine.Left},
		{"last position", 3, engine.Right, engine.Left},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := upkeepGame(t)
			game.Investigators[0].Sliders.FightWill = test.position

			actions := engine.AvailableActions(game)

			if test.missing != "" && slices.Contains(actions, moveSlider(engine.SliderFightWill, test.missing)) {
				t.Errorf("moving %s should not be available at position %d", test.missing, test.position)
			}
			if !slices.Contains(actions, moveSlider(engine.SliderFightWill, test.present)) {
				t.Errorf("moving %s should be available at position %d", test.present, test.position)
			}
		})
	}
}

func TestUpkeepDoneHandsOverThenMovesOn(t *testing.T) {
	game := upkeepGame(t)

	game, err := engine.Apply(game, engine.Action{Type: "Done"})
	if err != nil {
		t.Fatalf("Mandy Done: %v", err)
	}
	if game.Phase != "Upkeep" || game.Active != "michael-mcglen" || game.FocusSpent != 0 {
		t.Errorf("after Mandy: %q, active %q, spent %d; want Upkeep, Michael, 0", game.Phase, game.Active, game.FocusSpent)
	}

	game, err = engine.Apply(game, engine.Action{Type: "Done"})
	if err != nil {
		t.Fatalf("Michael Done: %v", err)
	}
	if game.Phase != "Movement" || game.Active != "mandy-thompson" {
		t.Errorf("after Michael: %q, active %q; want Movement, Mandy", game.Phase, game.Active)
	}
}
