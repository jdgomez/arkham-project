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
	return ApplyEffectsWithDice(loaded, nil, game, id, effects)
}

// ApplyEffectsWithDice is ApplyEffects with the dice a check effect rolls.
func ApplyEffectsWithDice(loaded content.Content, dice Dice, game Game, id string, effects []content.Effect) (Game, error) {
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
		case content.EffectCheck:
			var err error
			if game, err = resolveCheck(loaded, dice, game, index, sheet, effect); err != nil {
				return game, err
			}
			state = &game.Investigators[index]
		case content.EffectChoice:
			game.Choice = &Choice{Investigator: id, Text: effect.Text, Cost: effect.Cost, OnAccept: effect.OnAccept, OnDecline: effect.OnDecline}
		case content.EffectMove:
			if !slices.ContainsFunc(loaded.Areas(), func(a content.Area) bool { return a.ID == effect.To }) {
				return game, fmt.Errorf("applying effects: move to %q, which is not an area", effect.To)
			}
			state.Location = effect.To
		case content.EffectDelay:
			state.Delayed = true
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

// skillValue is the investigator's value of a skill at their slider positions.
func skillValue(sheet content.Investigator, state InvestigatorState, skill content.Skill) (int, error) {
	if !slices.Contains(content.Skills, skill) {
		return 0, fmt.Errorf("unknown skill %q", skill)
	}
	skills, err := skillsAt(sheet.Sliders, state.Sliders)
	if err != nil {
		return 0, err
	}
	switch skill {
	case content.SkillSpeed:
		return skills.Speed, nil
	case content.SkillSneak:
		return skills.Sneak, nil
	case content.SkillFight:
		return skills.Fight, nil
	case content.SkillWill:
		return skills.Will, nil
	case content.SkillLore:
		return skills.Lore, nil
	default:
		return skills.Luck, nil
	}
}

// resolveCheck rolls the check for the investigator at index, whose sheet is
// given, and applies the branch the dice decide.
//
// Rulebook: "Skill Checks" - the success or failure branch is applied to the
// dice rolled.
func resolveCheck(loaded content.Content, dice Dice, game Game, index int, sheet content.Investigator, effect content.Effect) (Game, error) {
	if dice == nil {
		return game, errors.New("applying effects: a check needs dice")
	}
	state := game.Investigators[index]
	skill, err := skillValue(sheet, state, effect.Skill)
	if err != nil {
		return game, fmt.Errorf("applying effects: %w", err)
	}
	result := RollCheck(dice, skill, effect.Modifier, effect.Required)
	game.LastCheck = &CheckRecord{
		Investigator: state.ID, Skill: effect.Skill,
		Dice: result.Dice, Successes: result.Successes, Passed: result.Passed,
	}
	branch := effect.OnFailure
	if result.Passed {
		branch = effect.OnSuccess
	}
	return ApplyEffectsWithDice(loaded, dice, game, state.ID, branch)
}

// choiceActions lists what the player can do about the pending choice: decline
// it, or accept it when the investigator can pay its cost.
func choiceActions(game Game) []Action {
	actions := []Action{}
	if state, ok := stateOf(game, game.Choice.Investigator); ok && state.Money >= game.Choice.Cost {
		actions = append(actions, Action{Type: ActionAccept})
	}
	return append(actions, Action{Type: ActionDecline})
}

// resolveChoice settles the pending choice: accepting pays its cost and applies
// the OnAccept effects, declining applies the OnDecline ones. The Action must be
// available.
//
// Rulebook: "Arkham Encounters" - when a card lets you pay for an outcome, you
// may decline; you cannot pay more money than you have.
func resolveChoice(loaded content.Content, game Game, action Action) (Game, error) {
	original := game
	choice := *game.Choice
	game.Choice = nil
	effects := choice.OnDecline
	if action.Type == ActionAccept {
		effects = append([]content.Effect{{Type: content.EffectLose, Stat: content.StatMoney, Amount: choice.Cost}}, choice.OnAccept...)
	}
	dice := &seededDice{seed: game.Seed, rolled: game.Rolls}
	game, err := ApplyEffectsWithDice(loaded, dice, game, choice.Investigator, effects)
	if err != nil {
		return original, err
	}
	game.Rolls = dice.rolled
	if game.Phase == PhaseArkhamEncounters && game.Choice == nil {
		game = advanceWhenNobodyEncounters(loaded, game)
	}
	return game, nil
}
