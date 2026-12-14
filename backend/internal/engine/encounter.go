package engine

import (
	"errors"
	"fmt"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// ErrUnknownInvestigator is returned when an investigator is not in the game.
var ErrUnknownInvestigator = errors.New("investigator is not in the game")

// ApplyEffects returns the game after the investigator resolves the effects in
// order. Gains and losses change their values (Stamina and Sanity never go above
// the sheet's maximum, nothing goes below 0); a pending effect changes nothing
// and adds an event saying it was not applied. The given game is not changed.
//
// Rulebook: "Arkham Encounters" - Stamina and Sanity cannot exceed the maximum
// printed on the investigator sheet.
func ApplyEffects(loaded content.Content, game Game, id string, effects []content.Effect) (Game, error) {
	index := slices.IndexFunc(game.Investigators, func(s InvestigatorState) bool { return s.ID == id })
	if index < 0 {
		return game, fmt.Errorf("applying effects: %q: %w", id, ErrUnknownInvestigator)
	}
	sheet, ok := loaded.Investigator(id)
	if !ok {
		return game, fmt.Errorf("applying effects: investigator %q does not exist in the content", id)
	}
	game.Investigators = slices.Clone(game.Investigators)
	game.Events = slices.Clone(game.Events)
	state := &game.Investigators[index]
	for _, effect := range effects {
		switch effect.Type {
		case content.EffectGain:
			change(state, sheet, effect.Stat, effect.Amount)
		case content.EffectLose:
			change(state, sheet, effect.Stat, -effect.Amount)
		case content.EffectPending:
			game.Events = append(game.Events, "effect not implemented yet: "+effect.Text)
		default:
			return game, fmt.Errorf("applying effects: unknown effect type %q", effect.Type)
		}
	}
	return game, nil
}

// change adds delta to a value of the investigator, keeping it between 0 and
// its maximum when it has one.
func change(state *InvestigatorState, sheet content.Investigator, stat content.Stat, delta int) {
	switch stat {
	case content.StatStamina:
		state.Stamina = min(max(state.Stamina+delta, 0), sheet.Stamina)
	case content.StatSanity:
		state.Sanity = min(max(state.Sanity+delta, 0), sheet.Sanity)
	case content.StatMoney:
		state.Money = max(state.Money+delta, 0)
	case content.StatClues:
		state.Clues = max(state.Clues+delta, 0)
	}
}
