package engine

import (
	"fmt"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// movesLeft is how many movement points the investigator has left: their
// current Speed minus the points spent. It fails if the content does not know
// the investigator or their sliders are outside the sheet.
//
// Rulebook: "Movement Phase" - an investigator may move up to their Speed.
func movesLeft(loaded content.Content, state InvestigatorState) (int, error) {
	sheet, ok := loaded.Investigator(state.ID)
	if !ok {
		return 0, fmt.Errorf("investigator %q does not exist", state.ID)
	}
	skills, err := skillsAt(sheet.Sliders, state.Sliders)
	if err != nil {
		return 0, fmt.Errorf("investigator %q: %w", state.ID, err)
	}
	return max(skills.Speed-state.MovesSpent, 0), nil
}

// movementActions lists what the active investigator can do in Movement: move
// to any area connected to theirs while they have points left, or end their
// movement.
//
// Rulebook: "Movement Phase" - moving to a connected area costs one point.
func movementActions(loaded content.Content, game Game) []Action {
	var actions []Action
	// ViewOf rejects content errors before the actions are listed, so here an
	// error only means the investigator has no moves to offer.
	active, err := stateOf(game, game.Active)
	if err != nil {
		return append(actions, Action{Type: ActionEndMovement})
	}
	if left, err := movesLeft(loaded, active); err == nil && left > 0 {
		for _, area := range loaded.Areas() {
			if area.ID == active.Location {
				for _, connection := range area.Connections {
					actions = append(actions, Action{Type: ActionMove, To: connection})
				}
			}
		}
	}
	return append(actions, Action{Type: ActionEndMovement})
}

// moveActive moves the active investigator to the area of the Action and
// spends one movement point. The Action must be available.
func moveActive(game Game, action Action) Game {
	game.Investigators = slices.Clone(game.Investigators)
	index := indexOf(game, game.Active)
	game.Investigators[index].Location = action.To
	game.Investigators[index].MovesSpent++
	return game
}

// endMovementOf hands Movement to the next investigator in player order, or
// moves on to Arkham Encounters after the last one. Unused points are lost.
//
// Rulebook: "Turn Sequence" - each phase is resolved investigator by
// investigator, in player order starting with the first player.
func endMovementOf(loaded content.Content, game Game) (Game, error) {
	next := nextInvestigator(game, game.Active)
	if next == game.FirstPlayer {
		game.Phase = PhaseArkhamEncounters
		game.Active = ""
		game, err := skipStreets(loaded, game)
		if err != nil {
			return game, err
		}
		return advanceWhenNobodyEncounters(loaded, game)
	}
	game.Active = next
	return game, nil
}

// beginMovement makes the first player the active investigator with all their
// movement points.
func beginMovement(game Game) Game {
	game.Investigators = slices.Clone(game.Investigators)
	for i := range game.Investigators {
		game.Investigators[i].MovesSpent = 0
	}
	game.Active = game.FirstPlayer
	return game
}

// skipStreets adds the event "<name>: skipped (no actions)" for every
// investigator standing in a street, in player order starting with the first
// player. It fails if the content does not know an investigator.
//
// Rulebook: "Arkham Encounters" - only an investigator in a location has an
// encounter; in a street there is nothing to do.
func skipStreets(loaded content.Content, game Game) (Game, error) {
	inStreet := map[string]bool{}
	for _, street := range loaded.Streets {
		inStreet[street.ID] = true
	}
	game.Events = slices.Clone(game.Events)
	id := game.FirstPlayer
	for range game.Investigators {
		state, err := stateOf(game, id)
		if err != nil {
			return game, fmt.Errorf("skipping streets: %w", err)
		}
		if inStreet[state.Location] {
			sheet, ok := loaded.Investigator(id)
			if !ok {
				return game, fmt.Errorf("skipping streets: investigator %q does not exist", id)
			}
			game.Events = append(game.Events, sheet.Name+": skipped (no actions)")
		}
		id = nextInvestigator(game, id)
	}
	return game, nil
}
