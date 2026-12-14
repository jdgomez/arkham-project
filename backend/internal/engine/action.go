package engine

import (
	"errors"
	"fmt"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// ActionType says what an Action does.
type ActionType string

// ActionEndPhase ends the current phase. It is provisional: each phase gets
// its own Actions from milestone (b) on.
const ActionEndPhase ActionType = "End phase"

// Action is a choice the player makes.
type Action struct {
	Type ActionType `json:"type"`
	// Slider and Direction say which slider pair a "Move slider" Action shifts
	// and which way.
	Slider    Slider    `json:"slider,omitempty"`
	Direction Direction `json:"direction,omitempty"`
	// To is the id of the area a "Move" Action goes to.
	To string `json:"to,omitempty"`
}

// Slider names a slider pair of an investigator sheet.
type Slider string

// The slider pairs of a sheet.
const (
	SliderSpeedSneak Slider = "speedSneak"
	SliderFightWill  Slider = "fightWill"
	SliderLoreLuck   Slider = "loreLuck"
)

// Direction is the way a slider pair moves: Left towards its first position,
// Right towards its last.
type Direction string

// The two ways a slider pair moves.
const (
	Left  Direction = "left"
	Right Direction = "right"
)

// ActionMoveSlider shifts one slider pair one step during Upkeep.
const ActionMoveSlider ActionType = "Move slider"

// ActionDone closes the active investigator's part of a phase.
const ActionDone ActionType = "Done"

// ActionMove moves the active investigator to a connected area during
// Movement.
const ActionMove ActionType = "Move"

// ActionEndMovement closes the active investigator's Movement.
const ActionEndMovement ActionType = "End movement"

// ActionEncounter has the active investigator draw and resolve their
// district's encounter card during Arkham Encounters.
const ActionEncounter ActionType = "Encounter"

// ActionSpendClue spends one clue to roll one more die on a failed check.
const ActionSpendClue ActionType = "Spend clue"

// ActionKeepRoll keeps the dice rolled so far and resolves the check.
const ActionKeepRoll ActionType = "Keep roll"

// ActionReroll uses Mandy's ability to re-roll the dice of a check that did
// not succeed.
const ActionReroll ActionType = "Re-roll failed dice"

// ActionAccept pays the cost of a pending choice; ActionDecline refuses it.
const (
	ActionAccept  ActionType = "Accept"
	ActionDecline ActionType = "Decline"
)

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
func AvailableActions(loaded content.Content, game Game) []Action {
	if game.PendingChoice != nil {
		return pendingChoiceActions(game)
	}
	if game.PendingCheck != nil {
		return pendingCheckActions(game)
	}
	if game.Phase == PhaseUpkeep {
		return upkeepActions(game)
	}
	if game.Phase == PhaseMovement {
		return movementActions(loaded, game)
	}
	actions := []Action{{Type: ActionEndPhase}}
	if game.Phase == PhaseArkhamEncounters {
		if active, ok := game.investigator(game.Active); ok && !loaded.IsStreet(active.Location) {
			actions = append(actions, Action{Type: ActionEncounter})
		}
	}
	return actions
}

// pendingChoiceActions are Accept, only when the investigator can pay the
// cost, and Decline.
func pendingChoiceActions(game Game) []Action {
	var actions []Action
	if active, ok := game.investigator(game.Active); ok && active.Money >= game.PendingChoice.Choice.Amount {
		actions = append(actions, Action{Type: ActionAccept})
	}
	return append(actions, Action{Type: ActionDecline})
}

// pendingCheckActions are the ways to rescue a failed check: a clue for an
// extra die, Mandy's re-roll, or keeping the roll.
func pendingCheckActions(game Game) []Action {
	var actions []Action
	if active, ok := game.investigator(game.Active); ok && active.Clues > 0 {
		actions = append(actions, Action{Type: ActionSpendClue})
	}
	if canReroll(game) {
		actions = append(actions, Action{Type: ActionReroll})
	}
	return append(actions, Action{Type: ActionKeepRoll})
}

// upkeepActions are the Actions of the active investigator: each slider step
// that Focus and the slider's ends allow, and Done.
//
// Rulebook: "Upkeep" - the investigator may spend Focus to move sliders, one
// point per step; a slider cannot move past its first or last position.
func upkeepActions(game Game) []Action {
	var actions []Action
	active, ok := game.investigator(game.Active)
	if ok && game.FocusSpent < active.Focus {
		for _, slider := range []Slider{SliderSpeedSneak, SliderFightWill, SliderLoreLuck} {
			position := *active.Sliders.position(slider)
			if position > 0 {
				actions = append(actions, Action{Type: ActionMoveSlider, Slider: slider, Direction: Left})
			}
			if position < lastSliderPosition {
				actions = append(actions, Action{Type: ActionMoveSlider, Slider: slider, Direction: Right})
			}
		}
	}
	return append(actions, Action{Type: ActionDone})
}

// movementActions are the Actions of the active investigator: a step to each
// connected area while movement points remain, and End movement.
//
// Rulebook: "Movement" - an investigator may move up to as many areas as their
// Speed, along connections.
func movementActions(loaded content.Content, game Game) []Action {
	var actions []Action
	active, ok := game.investigator(game.Active)
	sheet, known := loaded.Investigator(game.Active)
	if ok && known && game.MovementSpent < skillsOf(sheet.Sliders, active.Sliders).Speed {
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

// Apply returns the game after the Action. The given game is not changed.
func Apply(loaded content.Content, game Game, action Action) (Game, error) {
	return ApplyWith(loaded, game, action, nil)
}

// ApplyWith is Apply rolling dice with the given source; nil means the game's
// seeded generator.
func ApplyWith(loaded content.Content, game Game, action Action, dice Dice) (Game, error) {
	if !slices.Contains(AvailableActions(loaded, game), action) {
		return game, ErrActionNotAvailable
	}
	var next Game
	var err error
	switch action.Type {
	case ActionMoveSlider:
		next = moveSlider(game, action)
	case ActionMove:
		next = step(game, action)
	case ActionEncounter:
		next, err = encounter(loaded, game, dice)
	case ActionAccept, ActionDecline:
		next, err = continueChoice(loaded, game, action, dice)
	case ActionSpendClue, ActionKeepRoll, ActionReroll:
		next, err = continueCheck(loaded, game, action, dice)
	case ActionDone, ActionEndMovement:
		next, err = done(game)
	default:
		next, err = endPhase(game)
	}
	if err != nil {
		return game, err
	}
	next, err = skipDelayed(loaded, next)
	if err != nil {
		return game, err
	}
	return skipStreets(loaded, next)
}

// moveSlider shifts the active investigator's slider pair one step and spends
// one Focus.
//
// Rulebook: "Upkeep" - each step costs 1 Focus.
func moveSlider(game Game, action Action) Game {
	game.Investigators = slices.Clone(game.Investigators)
	index := slices.IndexFunc(game.Investigators, func(i InvestigatorState) bool { return i.ID == game.Active })
	step := 1
	if action.Direction == Left {
		step = -1
	}
	*game.Investigators[index].Sliders.position(action.Slider) += step
	game.FocusSpent++
	return game
}

// step moves the active investigator to the area and spends one movement
// point.
func step(game Game, action Action) Game {
	game.Investigators = slices.Clone(game.Investigators)
	index := slices.IndexFunc(game.Investigators, func(i InvestigatorState) bool { return i.ID == game.Active })
	game.Investigators[index].Location = action.To
	game.MovementSpent++
	return game
}

// done hands the phase to the next investigator in player order, or moves to
// the next phase after the last one.
//
// Rulebook: "Turn Sequence" - each investigator in turn, starting with the
// first player.
func done(game Game) (Game, error) {
	order := playerOrder(game)
	next := slices.Index(order, game.Active) + 1
	if next == len(order) {
		return endPhase(game)
	}
	game.Active = order[next]
	game.FocusSpent = 0
	game.MovementSpent = 0
	return game, nil
}

// playerOrder lists the investigator ids starting with the first player.
func playerOrder(game Game) []string {
	var order []string
	start := slices.IndexFunc(game.Investigators, func(i InvestigatorState) bool { return i.ID == game.FirstPlayer })
	for offset := range game.Investigators {
		order = append(order, game.Investigators[(start+offset)%len(game.Investigators)].ID)
	}
	return order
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
		game.AbilityUsed = nil
		next = 0
		if order := playerOrder(game); len(order) > 1 {
			game.FirstPlayer = order[1]
		}
	}
	game.Phase = phaseOrder[next]
	game.Active = game.FirstPlayer
	game.FocusSpent = 0
	game.MovementSpent = 0
	return game, nil
}
