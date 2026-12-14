package engine_test

import (
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

func shift(slider engine.Slider, direction engine.Direction) engine.Action {
	return engine.Action{Type: engine.ActionShiftSlider, Slider: slider, Direction: direction}
}

var done = engine.Action{Type: engine.ActionDone}

func investigator(t *testing.T, game engine.Game, id string) engine.InvestigatorState {
	t.Helper()
	for _, state := range game.Investigators {
		if state.ID == id {
			return state
		}
	}
	t.Fatalf("no investigator %q in the game", id)
	return engine.InvestigatorState{}
}

func hasShiftAction(actions []engine.Action) bool {
	return slices.ContainsFunc(actions, func(a engine.Action) bool { return a.Type == engine.ActionShiftSlider })
}

func checkAvailable(t *testing.T, got []engine.Action, wantShifts, wantOnlyDone bool) {
	t.Helper()
	if hasShiftAction(got) != wantShifts {
		t.Errorf("slider Actions available = %t, want %t (actions %+v)", !wantShifts, wantShifts, got)
	}
	if wantOnlyDone && !slices.Equal(got, []engine.Action{done}) {
		t.Errorf("available actions = %+v, want only Done", got)
	}
}

// Rulebook: "Upkeep Phase" - Focus: the investigator may move their sliders,
// one step costing one point of Focus.
func TestFocusRules(t *testing.T) {
	tests := []struct {
		name            string
		actions         []engine.Action
		wantSliders     engine.SliderSettings
		wantFocusLeft   int
		wantSpeed       int
		wantShiftsAvail bool
		wantOnlyDone    bool
	}{
		{
			name:            "one shift spends one Focus point",
			actions:         []engine.Action{shift(engine.SliderSpeedSneak, engine.DirectionRight)},
			wantSliders:     engine.SliderSettings{SpeedSneak: 1},
			wantFocusLeft:   1,
			wantSpeed:       2,
			wantShiftsAvail: true,
		},
		{
			name: "without Focus left only Done is available",
			actions: []engine.Action{
				shift(engine.SliderSpeedSneak, engine.DirectionRight),
				shift(engine.SliderFightWill, engine.DirectionRight),
			},
			wantSliders:   engine.SliderSettings{SpeedSneak: 1, FightWill: 1},
			wantFocusLeft: 0,
			wantSpeed:     2,
			wantOnlyDone:  true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := play(t, test.actions...)

			mandy := investigator(t, game, "mandy-thompson")
			if mandy.Sliders != test.wantSliders {
				t.Errorf("sliders = %+v, want %+v", mandy.Sliders, test.wantSliders)
			}
			view := viewOf(t, game)
			if view.Investigators[0].FocusLeft != test.wantFocusLeft {
				t.Errorf("Mandy's focus left = %d, want %d", view.Investigators[0].FocusLeft, test.wantFocusLeft)
			}
			if view.Investigators[0].Skills.Speed != test.wantSpeed {
				t.Errorf("Mandy's Speed = %d, want %d", view.Investigators[0].Skills.Speed, test.wantSpeed)
			}
			checkAvailable(t, view.AvailableActions, test.wantShiftsAvail, test.wantOnlyDone)
		})
	}
}

// Rulebook: "Investigator Sheet" - a slider cannot move past its ends.
func TestSlidersDoNotMovePastTheirEnds(t *testing.T) {
	tests := []struct {
		name     string
		position engine.SliderSettings
		absent   []engine.Action
	}{
		{
			"first position",
			engine.SliderSettings{},
			[]engine.Action{
				shift(engine.SliderSpeedSneak, engine.DirectionLeft),
				shift(engine.SliderFightWill, engine.DirectionLeft),
				shift(engine.SliderLoreLuck, engine.DirectionLeft),
			},
		},
		{
			"last position",
			engine.SliderSettings{SpeedSneak: 3, FightWill: 3, LoreLuck: 3},
			[]engine.Action{
				shift(engine.SliderSpeedSneak, engine.DirectionRight),
				shift(engine.SliderFightWill, engine.DirectionRight),
				shift(engine.SliderLoreLuck, engine.DirectionRight),
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := demoGame(t)
			game.Investigators[0].Sliders = test.position

			got := engine.AvailableActions(loadContent(t), game)

			for _, action := range test.absent {
				if slices.Contains(got, action) {
					t.Errorf("available actions contain %+v, want it absent", action)
				}
			}
			if !slices.Contains(got, done) {
				t.Errorf("available actions = %+v, want Done among them", got)
			}
		})
	}
}

func TestShiftingPastTheEndIsRejected(t *testing.T) {
	start := demoGame(t)

	_, err := engine.Apply(loadContent(t), start, shift(engine.SliderSpeedSneak, engine.DirectionLeft))

	if err == nil {
		t.Error("Apply returned no error, want the Action rejected")
	}
}

// Rulebook: "Turn Sequence" - each phase is resolved investigator by
// investigator, in player order.
func TestDoneHandsUpkeepToTheNextInvestigatorAndThenToMovement(t *testing.T) {
	tests := []struct {
		name       string
		actions    []engine.Action
		wantPhase  engine.Phase
		wantActive string
	}{
		{"after Mandy", []engine.Action{done}, engine.PhaseUpkeep, "michael-mcglen"},
		{"after Michael", []engine.Action{done, done}, engine.PhaseMovement, "mandy-thompson"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := play(t, test.actions...)

			if game.Phase != test.wantPhase || game.Active != test.wantActive {
				t.Errorf("phase %q, active %q; want %q, %q", game.Phase, game.Active, test.wantPhase, test.wantActive)
			}
			if got := viewOf(t, game).Active; got != test.wantActive {
				t.Errorf("view active = %q, want %q", got, test.wantActive)
			}
		})
	}
}

func TestEachInvestigatorHasTheirOwnFocus(t *testing.T) {
	game := play(t, shift(engine.SliderSpeedSneak, engine.DirectionRight), done)

	investigators := viewOf(t, game).Investigators
	if mandy := investigators[0]; mandy.FocusLeft != mandy.Focus-1 {
		t.Errorf("Mandy's focus left = %d, want %d after one shift", mandy.FocusLeft, mandy.Focus-1)
	}
	if michael := investigators[1]; michael.FocusLeft != michael.Focus {
		t.Errorf("Michael's focus left = %d, want his Focus %d", michael.FocusLeft, michael.Focus)
	}
}

// Rulebook: "Turn Sequence" - at the end of Mythos the first player marker
// passes to the next investigator.
func TestTheFirstPlayerPassesOnAtTheEndOfMythos(t *testing.T) {
	// Done, Done, then End movement twice, then End phase for Arkham, Other World and Mythos.
	turn := append([]engine.Action{done, done}, restOfTurn()...)
	// The second turn of the demo seed ends with Mandy's library choice.
	turnWithChoice := append([]engine.Action{done, done}, restOfTurnWithTheLibraryChoice()...)
	tests := []struct {
		name       string
		turns      int
		wantTurn   int
		wantFirst  string
		wantActive string
	}{
		{"turn 2", 1, 2, "michael-mcglen", "michael-mcglen"},
		{"turn 3", 2, 3, "mandy-thompson", "mandy-thompson"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actions := slices.Clone(turn)
			if test.turns == 2 {
				actions = append(actions, turnWithChoice...)
			}
			game := play(t, actions...)

			if game.Turn != test.wantTurn || game.Phase != engine.PhaseUpkeep {
				t.Fatalf("game = turn %d, %q; want turn %d, Upkeep", game.Turn, game.Phase, test.wantTurn)
			}
			if game.FirstPlayer != test.wantFirst || game.Active != test.wantActive {
				t.Errorf("first player %q, active %q; want %q for both", game.FirstPlayer, game.Active, test.wantFirst)
			}
		})
	}
}

func TestFocusIsRestoredInTheNextUpkeep(t *testing.T) {
	actions := []engine.Action{
		shift(engine.SliderSpeedSneak, engine.DirectionRight),
		shift(engine.SliderSpeedSneak, engine.DirectionRight),
		done, done,
	}
	actions = append(actions, restOfTurn()...)

	game := play(t, actions...)

	// Michael is first in turn 2 and has his full Focus; Mandy's was spent in turn 1.
	for _, state := range viewOf(t, game).Investigators {
		if state.FocusLeft != state.Focus {
			t.Errorf("%s focus left = %d, want %d", state.Name, state.FocusLeft, state.Focus)
		}
	}
}
