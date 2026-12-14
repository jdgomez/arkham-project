package engine_test

import (
	"reflect"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

func TestDemoGameStartsAtTurn1Upkeep(t *testing.T) {
	game := demoGame(t)

	if game.Turn != 1 {
		t.Errorf("turn = %d, want 1", game.Turn)
	}
	if game.Phase != engine.PhaseUpkeep {
		t.Errorf("phase = %q, want %q", game.Phase, engine.PhaseUpkeep)
	}
}

func TestDemoGameHasAFixedSeed(t *testing.T) {
	first := demoGame(t)
	second := demoGame(t)

	if first.Seed == 0 {
		t.Error("seed is zero, want a fixed non-zero seed")
	}
	if first.Seed != second.Seed {
		t.Errorf("seeds differ between demo games: %d and %d", first.Seed, second.Seed)
	}
}

func TestDemoSetupPlacesTheInvestigatorsAtFullHealthWithSlidersAtTheirFirstPosition(t *testing.T) {
	game := demoGame(t)

	want := []engine.InvestigatorState{
		{
			ID: "mandy-thompson", Location: "library", Sanity: 5, Stamina: 5,
			Money: 6, Clues: 4, Sliders: engine.SliderSettings{}, Focus: 2,
		},
		{
			ID: "michael-mcglen", Location: "river-docks", Sanity: 3, Stamina: 7,
			Money: 8, Clues: 0, Sliders: engine.SliderSettings{}, Focus: 1,
		},
	}
	if !reflect.DeepEqual(game.Investigators, want) {
		t.Errorf("investigators = %+v, want %+v", game.Investigators, want)
	}
}

func TestDemoSetupMakesMandyTheFirstPlayer(t *testing.T) {
	game := demoGame(t)

	if game.FirstPlayer != "mandy-thompson" {
		t.Errorf("first player = %q, want %q", game.FirstPlayer, "mandy-thompson")
	}
}
