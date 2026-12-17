package engine

import (
	"errors"
	"fmt"
	"github.com/jdgomez/arkham-project/backend/internal/content"
	"slices"
)

// ActionType says what an Action does.
type ActionType string

// ActionEndPhase ends the current phase. It is provisional: each phase gets
// its own Actions from milestone (b) on.
const ActionEndPhase ActionType = "End phase"

// ActionShiftSlider moves one slider pair of the active investigator one step
// during Upkeep.
const ActionShiftSlider ActionType = "Shift slider"

// ActionDone closes the active investigator's part of Upkeep.
const ActionDone ActionType = "Done"

// ActionMove moves the active investigator to a connected area during Movement.
const ActionMove ActionType = "Move"

// ActionEndMovement closes the active investigator's part of Movement.
const ActionEndMovement ActionType = "End movement"

// ActionEncounter has the next investigator in a location draw their Arkham
// Encounter during Arkham Encounters.
const ActionEncounter ActionType = "Draw encounter"

// ActionAccept takes up the choice an encounter offers; it costs what the
// choice says.
const ActionAccept ActionType = "Accept"

// ActionDecline turns down the choice an encounter offers.
const ActionDecline ActionType = "Decline"

// ActionSpendClue spends one clue of the investigator whose check just failed
// to roll one more die.
const ActionSpendClue ActionType = "Spend clue"

// ActionStopSpending keeps the dice rolled so far and resolves the check.
const ActionStopSpending ActionType = "Stop spending clues"

// Slider names a slider pair of an investigator sheet.
type Slider string

// The three slider pairs of an investigator sheet.
const (
	SliderSpeedSneak Slider = "speed-sneak"
	SliderFightWill  Slider = "fight-will"
	SliderLoreLuck   Slider = "lore-luck"
)

// Direction says which way a slider moves along the sheet.
type Direction string

// The two ways a slider can move.
const (
	DirectionLeft  Direction = "left"
	DirectionRight Direction = "right"
)

// Action is a choice the player makes. Slider and Direction are only used by
// ActionShiftSlider.
type Action struct {
	Type      ActionType `json:"type"`
	Slider    Slider     `json:"slider,omitempty"`
	Direction Direction  `json:"direction,omitempty"`
	To        string     `json:"to,omitempty"`
}

// ErrActionNotAvailable is returned when an Action is not among the Available
// Actions of the game.
var ErrActionNotAvailable = errors.New("action not available")

// phaseOrder is the play order of a turn.
//
// Rulebook: "Turn Sequence".
var phaseOrder = []Phase{
	PhaseUpkeep,
	PhaseMovement,
	PhaseArkhamEncounters,
	PhaseOtherWorldEncounters,
	PhaseMythos,
}

// AvailableActions lists what the player can do in the game.
// It fails if the game does not hold the investigators it refers to.
func AvailableActions(loaded content.Content, game Game) ([]Action, error) {
	if game.Pending != nil {
		return pendingActions(loaded, game)
	}
	if game.Choice != nil {
		return choiceActions(game)
	}
	if game.Phase == PhaseUpkeep && game.Active != "" {
		return upkeepActions(game)
	}
	if game.Phase == PhaseMovement && game.Active != "" {
		return movementActions(loaded, game)
	}
	if game.Phase == PhaseArkhamEncounters {
		_, ok, err := nextToEncounter(loaded, game)
		if err != nil {
			return nil, err
		}
		if ok {
			return []Action{{Type: ActionEncounter}}, nil
		}
	}
	return []Action{{Type: ActionEndPhase}}, nil
}

// Apply returns the game after the Action. The given game is not changed.
func Apply(loaded content.Content, game Game, action Action) (Game, error) {
	available, err := AvailableActions(loaded, game)
	if err != nil {
		return game, err
	}
	if !slices.Contains(available, action) {
		return game, ErrActionNotAvailable
	}
	// The view carries the events since the player's last Action, so each
	// Action starts from none.
	original := game
	game.Events = nil
	next, err := step(loaded, game, action)
	if err != nil {
		return original, err
	}
	return next, nil
}

// step carries out an available Action on the game.
func step(loaded content.Content, game Game, action Action) (Game, error) {
	switch action.Type {
	case ActionShiftSlider:
		return shiftSlider(game, action), nil
	case ActionMove:
		return moveActive(game, action), nil
	case ActionEndMovement:
		return endMovementOf(loaded, game)
	case ActionEncounter:
		return drawEncounterOf(loaded, game)
	case ActionAccept, ActionDecline:
		return resolveChoice(loaded, game, action)
	case ActionUseAbility, ActionKeepRoll:
		return resumeCheckOf(loaded, game, action.Type == ActionUseAbility)
	case ActionSpendClue:
		return spendClueOf(loaded, game, SpendClue)
	case ActionStopSpending:
		return spendClueOf(loaded, game, StopSpending)
	case ActionDone:
		return finishUpkeepOf(loaded, game)
	default:
		return endPhase(game)
	}
}

// endPhase moves to the next phase; after Mythos, to Upkeep of the next turn.
//
// Rulebook: "Turn Sequence" - the phases follow one another in order, and a
// new turn begins with Upkeep once Mythos is over.
func endPhase(game Game) (Game, error) {
	current := slices.Index(phaseOrder, game.Phase)
	if current < 0 {
		return game, fmt.Errorf("ending phase: unknown phase %q", game.Phase)
	}
	next := current + 1
	if next == len(phaseOrder) {
		game.Turn++
		game.FirstPlayer = nextInvestigator(game, game.FirstPlayer)
		next = 0
	}
	game.Phase = phaseOrder[next]
	if next == 0 {
		game = beginUpkeep(game)
	}
	return game, nil
}

// pendingActions lists what the player can do about the check that waits: spend
// clues or stop, and use an ability on the failed dice or keep the roll.
// It fails if the check has no record or its investigator is not in the game.
func pendingActions(loaded content.Content, game Game) ([]Action, error) {
	if game.LastCheck == nil {
		return nil, ErrNoPendingCheck
	}
	if _, err := stateOf(game, game.LastCheck.Investigator); err != nil {
		return nil, fmt.Errorf("listing pending check actions: %w", err)
	}
	var actions []Action
	if cluesLeft(game) {
		actions = append(actions, Action{Type: ActionSpendClue}, Action{Type: ActionStopSpending})
	}
	if game.Pending.Abilities && canReroll(loaded, game) {
		actions = append(actions, Action{Type: ActionUseAbility}, Action{Type: ActionKeepRoll})
	}
	return actions, nil
}
