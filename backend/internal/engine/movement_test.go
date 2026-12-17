package engine_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

func move(to string) engine.Action {
	return engine.Action{Type: engine.ActionMove, To: to}
}

var endMovement = engine.Action{Type: engine.ActionEndMovement}

// restOfTurn closes Movement for both investigators, has both draw their
// encounter (Arkham Encounters advances by itself after the last one) and ends
// the two phases that still take End phase.
func restOfTurn() []engine.Action {
	return restOfTurnWith(2)
}

// restOfTurnWith is restOfTurn when only the given number of investigators
// stand in a location and so draw an encounter.
func restOfTurnWith(draws int) []engine.Action {
	actions := []engine.Action{endMovement, endMovement}
	for range draws {
		actions = append(actions, drawEncounter)
	}
	return append(actions, endPhases(2)...)
}

// restOfTurnTwo is restOfTurn for turn 2 of the demo seed: Michael draws first
// and his check fails, so the roll is kept before Mandy draws the library card,
// a choice she declines.
func restOfTurnTwo() []engine.Action {
	return []engine.Action{endMovement, endMovement, drawEncounter, keepRoll, drawEncounter, decline, endPhase, endPhase}
}

// restOfTurnNumber is the rest of the given turn of the demo seed.
func restOfTurnNumber(turn int) []engine.Action {
	if turn == 2 {
		return restOfTurnTwo()
	}
	return restOfTurn()
}

// intoMovement plays Upkeep with Mandy shifting Speed once (Speed 2) and
// Michael leaving his sliders alone (Speed 2), then plays the given Actions.
func intoMovementWithoutShifting(t *testing.T) engine.Game {
	t.Helper()
	return play(t, done, done)
}

func intoMovement(t *testing.T, actions ...engine.Action) engine.Game {
	t.Helper()
	upkeep := []engine.Action{shift(engine.SliderSpeedSneak, engine.DirectionRight), done, done}
	return play(t, append(upkeep, actions...)...)
}

// Rulebook: "Movement Phase" - an investigator may move up to as many areas as
// their Speed, one connection at a time.
func TestMovementActions(t *testing.T) {
	tests := []struct {
		name    string
		actions []engine.Action
		want    []engine.Action
	}{
		{"Mandy at the Library with Speed 2", nil, []engine.Action{
			move("miskatonic-u-streets"), endMovement,
		}},
		{"Mandy one step into the streets", []engine.Action{move("miskatonic-u-streets")}, []engine.Action{
			move("administration"), move("library"), move("science-building"), move("merchant-district-streets"),
			endMovement,
		}},
		{"Mandy with her points spent", []engine.Action{
			move("miskatonic-u-streets"), move("merchant-district-streets"),
		}, []engine.Action{endMovement}},
		{"Michael at River Docks with Speed 2", []engine.Action{endMovement}, []engine.Action{
			move("merchant-district-streets"), endMovement,
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := intoMovement(t, test.actions...)

			got := engine.AvailableActions(loadContent(t), game)

			if !slices.Equal(got, test.want) {
				t.Errorf("available actions = %+v, want %+v", got, test.want)
			}
		})
	}
}

// Mandy has Speed 1 at her first slider position: exactly one move, then only
// End movement.
func TestMovementActionsAtSpeedOne(t *testing.T) {
	game := intoMovementWithoutShifting(t)
	want := []engine.Action{move("miskatonic-u-streets"), endMovement}
	if got := engine.AvailableActions(loadContent(t), game); !slices.Equal(got, want) {
		t.Fatalf("available actions = %+v, want %+v", got, want)
	}
	after, err := engine.Apply(loadContent(t), game, move("miskatonic-u-streets"))
	if err != nil {
		t.Fatal(err)
	}
	want = []engine.Action{endMovement}
	if got := engine.AvailableActions(loadContent(t), after); !slices.Equal(got, want) {
		t.Errorf("available actions after one move = %+v, want %+v", got, want)
	}
}

func TestMovingAlongConnectionsSpendsOnePointEach(t *testing.T) {
	game := intoMovement(t, move("miskatonic-u-streets"), move("merchant-district-streets"))

	mandy := viewOf(t, game).Investigators[0]
	if mandy.Location != "merchant-district-streets" || mandy.MovesLeft != 0 {
		t.Errorf("Mandy at %q with %d points left; want merchant-district-streets with 0", mandy.Location, mandy.MovesLeft)
	}
	if got := investigator(t, game, "michael-mcglen").Location; got != "river-docks" {
		t.Errorf("Michael at %q, want river-docks", got)
	}
}

func TestMovingToAnAreaThatIsNotConnectedIsRejected(t *testing.T) {
	tests := []struct {
		name string
		to   string
	}{
		{"two steps away", "merchant-district-streets"},
		{"the same area", "library"},
		{"an area that does not exist", "nowhere"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := intoMovement(t)

			got, err := engine.Apply(loadContent(t), start, move(test.to))

			if !errors.Is(err, engine.ErrActionNotAvailable) {
				t.Errorf("error = %v, want ErrActionNotAvailable", err)
			}
			if !reflect.DeepEqual(got, start) {
				t.Errorf("game changed to %+v, want it unchanged %+v", got, start)
			}
		})
	}
}

func TestMovesAreOnlyAvailableInMovement(t *testing.T) {
	start := demoGame(t)

	_, err := engine.Apply(loadContent(t), start, move("miskatonic-u-streets"))

	if !errors.Is(err, engine.ErrActionNotAvailable) {
		t.Errorf("error = %v, want ErrActionNotAvailable for a move in Upkeep", err)
	}
}

// Rulebook: "Turn Sequence" - each phase is resolved investigator by
// investigator, in player order.
func TestEndMovementHandsMovementToTheNextInvestigator(t *testing.T) {
	tests := []struct {
		name       string
		actions    []engine.Action
		wantPhase  engine.Phase
		wantActive string
	}{
		{"before anyone ends", nil, engine.PhaseMovement, "mandy-thompson"},
		{"after Mandy", []engine.Action{endMovement}, engine.PhaseMovement, "michael-mcglen"},
		{"after Michael", []engine.Action{endMovement, endMovement}, engine.PhaseArkhamEncounters, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := intoMovement(t, test.actions...)

			if game.Phase != test.wantPhase || game.Active != test.wantActive {
				t.Errorf("phase %q, active %q; want %q, %q", game.Phase, game.Active, test.wantPhase, test.wantActive)
			}
			view := viewOf(t, game)
			if view.Active != test.wantActive {
				t.Errorf("view active = %q, want %q", view.Active, test.wantActive)
			}
		})
	}
}

func TestTheActiveInvestigatorStartsMovementWithTheirSpeedInPoints(t *testing.T) {
	for _, actions := range [][]engine.Action{nil, {endMovement}} {
		game := intoMovement(t, actions...)

		for _, state := range viewOf(t, game).Investigators {
			if state.ID == game.Active && state.MovesLeft != state.Skills.Speed {
				t.Errorf("%s points left = %d, want Speed %d", state.Name, state.MovesLeft, state.Skills.Speed)
			}
		}
	}
}

func TestUnusedMovementPointsAreLostAndRestoredNextTurn(t *testing.T) {
	actions := []engine.Action{shift(engine.SliderSpeedSneak, engine.DirectionRight), done, done}
	actions = append(actions, move("miskatonic-u-streets"))
	actions = append(actions, restOfTurnWith(1)...)
	// Turn 2: Michael is first; both end Upkeep without shifting.
	actions = append(actions, done, done)

	game := play(t, actions...)

	if game.Phase != engine.PhaseMovement || game.Active != "michael-mcglen" {
		t.Fatalf("phase %q, active %q; want Movement with Michael", game.Phase, game.Active)
	}
	for _, state := range viewOf(t, game).Investigators {
		if state.MovesLeft != state.Skills.Speed {
			t.Errorf("%s points left = %d, want Speed %d", state.Name, state.MovesLeft, state.Skills.Speed)
		}
	}
	if got := investigator(t, game, "mandy-thompson").Location; got != "miskatonic-u-streets" {
		t.Errorf("Mandy at %q, want to stay in miskatonic-u-streets", got)
	}
}
