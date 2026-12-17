package engine

import (
	"fmt"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// sliderPairs lists the slider pairs in sheet order.
var sliderPairs = []Slider{SliderSpeedSneak, SliderFightWill, SliderLoreLuck}

// upkeepActions lists what the active investigator can do in Upkeep: shift a
// slider while they have Focus left and the slider has room, or be Done.
//
// Rulebook: "Upkeep Phase" - Focus: the investigator may move their sliders,
// each step costing one point of Focus, up to their Focus.
func upkeepActions(game Game) ([]Action, error) {
	active, err := stateOf(game, game.Active)
	if err != nil {
		return nil, fmt.Errorf("listing upkeep actions: %w", err)
	}
	var actions []Action
	if active.FocusSpent < active.Focus {
		for _, slider := range sliderPairs {
			position := *sliderPosition(&active.Sliders, slider)
			if position > 0 {
				actions = append(actions, Action{Type: ActionShiftSlider, Slider: slider, Direction: DirectionLeft})
			}
			if position < content.SliderPositions-1 {
				actions = append(actions, Action{Type: ActionShiftSlider, Slider: slider, Direction: DirectionRight})
			}
		}
	}
	return append(actions, Action{Type: ActionDone}), nil
}

// shiftSlider moves the active investigator's slider one step and spends one
// Focus point. The Action must be available.
//
// Rulebook: "Upkeep Phase" - Focus.
func shiftSlider(game Game, action Action) Game {
	game.Investigators = slices.Clone(game.Investigators)
	state := &game.Investigators[indexOf(game, game.Active)]
	step := 1
	if action.Direction == DirectionLeft {
		step = -1
	}
	*sliderPosition(&state.Sliders, action.Slider) += step
	state.FocusSpent++
	return game
}

// finishUpkeepOf hands Upkeep to the next investigator in player order, or
// moves on to Movement after the last one.
//
// Rulebook: "Turn Sequence" - each phase is resolved investigator by
// investigator, in player order starting with the first player.
func finishUpkeepOf(loaded content.Content, game Game) (Game, error) {
	next := nextInvestigator(game, game.Active)
	if next == game.FirstPlayer {
		game.Phase = PhaseMovement
		return beginMovement(loaded, game)
	}
	game.Active = next
	return game, nil
}

// beginUpkeep gives everyone their full Focus back and makes the first player
// the active investigator.
//
// Rulebook: "Upkeep Phase" - Focus.
func beginUpkeep(game Game) Game {
	game.Investigators = slices.Clone(game.Investigators)
	for i := range game.Investigators {
		game.Investigators[i].FocusSpent = 0
	}
	game.Active = game.FirstPlayer
	return game
}

// nextInvestigator is the investigator after the given one in player order,
// wrapping around. With no investigators it returns the given id.
func nextInvestigator(game Game, id string) string {
	index := indexOf(game, id)
	if index < 0 {
		return id
	}
	return game.Investigators[(index+1)%len(game.Investigators)].ID
}

// indexOf is the position of the investigator in the game, or -1.
func indexOf(game Game, id string) int {
	return slices.IndexFunc(game.Investigators, func(s InvestigatorState) bool { return s.ID == id })
}

// stateOf is the state of the investigator, or ErrUnknownInvestigator.
func stateOf(game Game, id string) (InvestigatorState, error) {
	index := indexOf(game, id)
	if index < 0 {
		return InvestigatorState{}, fmt.Errorf("%q: %w", id, ErrUnknownInvestigator)
	}
	return game.Investigators[index], nil
}

// sliderPosition points at the position of the given slider pair. An unknown
// slider is a programming error, so it panics instead of picking a pair.
func sliderPosition(settings *SliderSettings, slider Slider) *int {
	switch slider {
	case SliderSpeedSneak:
		return &settings.SpeedSneak
	case SliderFightWill:
		return &settings.FightWill
	case SliderLoreLuck:
		return &settings.LoreLuck
	default:
		panic("engine: unknown slider " + string(slider))
	}
}
