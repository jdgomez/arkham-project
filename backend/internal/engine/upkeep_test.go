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

// Rulebook: "Upkeep Phase" - Focus: the investigator may move their sliders,
// one step costing one point of Focus.
func TestShiftingASliderSpendsOneFocusPoint(t *testing.T) {
	game := play(t, shift(engine.SliderSpeedSneak, engine.DirectionRight))

	mandy := investigator(t, game, "mandy-thompson")
	if mandy.Sliders != (engine.SliderSettings{SpeedSneak: 1}) {
		t.Errorf("sliders = %+v, want speed/sneak moved one step", mandy.Sliders)
	}
	view := viewOf(t, game)
	if view.Investigators[0].FocusLeft != 1 {
		t.Errorf("Mandy's focus left = %d, want 1", view.Investigators[0].FocusLeft)
	}
	if view.Investigators[0].Skills.Speed != 2 {
		t.Errorf("Mandy's Speed = %d, want 2 after one step", view.Investigators[0].Skills.Speed)
	}
	if !hasShiftAction(view.AvailableActions) {
		t.Errorf("available actions = %+v, want slider Actions while Focus is left", view.AvailableActions)
	}
}

func TestWithoutFocusLeftOnlyDoneIsAvailable(t *testing.T) {
	game := play(t,
		shift(engine.SliderSpeedSneak, engine.DirectionRight),
		shift(engine.SliderFightWill, engine.DirectionRight),
	)

	got := viewOf(t, game).AvailableActions
	if !slices.Equal(got, []engine.Action{done}) {
		t.Errorf("available actions = %+v, want only Done", got)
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

			got := engine.AvailableActions(game)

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

	_, err := engine.Apply(start, shift(engine.SliderSpeedSneak, engine.DirectionLeft))

	if err == nil {
		t.Error("Apply returned no error, want the Action rejected")
	}
}

// Rulebook: "Turn Sequence" - each phase is resolved investigator by
// investigator, in player order.
func TestDoneHandsUpkeepToTheNextInvestigatorAndThenToMovement(t *testing.T) {
	afterMandy := play(t, done)
	if afterMandy.Phase != engine.PhaseUpkeep || afterMandy.Active != "michael-mcglen" {
		t.Errorf("after Mandy: phase %q, active %q; want Upkeep, michael-mcglen", afterMandy.Phase, afterMandy.Active)
	}
	if got := viewOf(t, afterMandy).Active; got != "michael-mcglen" {
		t.Errorf("view active = %q, want michael-mcglen", got)
	}

	afterMichael := play(t, done, done)
	if afterMichael.Phase != engine.PhaseMovement {
		t.Errorf("after Michael: phase %q, want Movement", afterMichael.Phase)
	}
}

func TestEachInvestigatorHasTheirOwnFocus(t *testing.T) {
	game := play(t, done)

	michael := viewOf(t, game).Investigators[1]
	if michael.FocusLeft != michael.Focus {
		t.Errorf("Michael's focus left = %d, want his Focus %d", michael.FocusLeft, michael.Focus)
	}
}

// Rulebook: "Turn Sequence" - at the end of Mythos the first player marker
// passes to the next investigator.
func TestTheFirstPlayerPassesOnAtTheEndOfMythos(t *testing.T) {
	// Done, Done, then End phase for Movement, Arkham, Other World and Mythos.
	turn := append([]engine.Action{done, done}, endPhases(4)...)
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
			var actions []engine.Action
			for range test.turns {
				actions = append(actions, turn...)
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
	actions = append(actions, endPhases(4)...)

	game := play(t, actions...)

	// Michael is first in turn 2 and has his full Focus; Mandy's was spent in turn 1.
	for _, state := range viewOf(t, game).Investigators {
		if state.FocusLeft != state.Focus {
			t.Errorf("%s focus left = %d, want %d", state.Name, state.FocusLeft, state.Focus)
		}
	}
}
