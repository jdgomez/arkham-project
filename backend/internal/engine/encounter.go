package engine

import (
	"errors"
	"fmt"
	"math"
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
	index := indexOf(game, id)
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
			game.Events = appendChange(game.Events, sheet, effect.Stat, change(state, sheet, effect.Stat, effect.Amount))
		case content.EffectLose:
			game.Events = appendChange(game.Events, sheet, effect.Stat, change(state, sheet, effect.Stat, -effect.Amount))
			if event := collapse(state, sheet, effect.Stat); event != "" {
				game.Events = append(game.Events, event)
			}
		case content.EffectPending:
			game.Events = append(game.Events, "effect not implemented yet: "+effect.Text)
		case content.EffectCheck:
			var err error
			if game, err = resolveCheck(loaded, dice, game, index, sheet, effect); err != nil {
				return game, err
			}
			state = &game.Investigators[index]
		default:
			return game, fmt.Errorf("applying effects: unknown effect type %q", effect.Type)
		}
	}
	return game, nil
}

// change adds delta to a value of the investigator, keeping it between 0 and
// its maximum when it has one. It returns the change that really happened,
// which is 0 when the value was already at its limit.
func change(state *InvestigatorState, sheet content.Investigator, stat content.Stat, delta int) int {
	var value *int
	limit := math.MaxInt
	switch stat {
	case content.StatStamina:
		value, limit = &state.Stamina, sheet.Stamina
	case content.StatSanity:
		value, limit = &state.Sanity, sheet.Sanity
	case content.StatMoney:
		value = &state.Money
	case content.StatClues:
		value = &state.Clues
	default:
		return 0
	}
	before := *value
	*value = min(max(before+delta, 0), limit)
	return *value - before
}

// appendChange adds the event of a change that really happened; a change of 0
// reports nothing.
func appendChange(events []string, sheet content.Investigator, stat content.Stat, real int) []string {
	switch {
	case real > 0:
		return append(events, fmt.Sprintf("%s: gain %d %s", sheet.Name, real, statName(stat)))
	case real < 0:
		return append(events, fmt.Sprintf("%s: lose %d %s", sheet.Name, -real, statName(stat)))
	}
	return events
}

// halves is the divisor of "half their clues".
const halves = 2

// collapse applies the MVP adaptation of being knocked unconscious (Stamina at
// 0) or driven insane (Sanity at 0): the investigator loses half their clues,
// rounded down, the stat is set to 1 and they stay where they are. It returns
// the event, or "" when the stat is not 0.
//
// Rulebook: "Knocked Unconscious" and "Driven Insane". St. Mary's Hospital and
// Arkham Asylum are not on the MVP map, so the move is left out.
func collapse(state *InvestigatorState, sheet content.Investigator, stat content.Stat) string {
	var event string
	switch {
	case stat == content.StatStamina && state.Stamina == 0:
		state.Stamina = 1
		event = sheet.Name + ": knocked unconscious"
	case stat == content.StatSanity && state.Sanity == 0:
		state.Sanity = 1
		event = sheet.Name + ": driven insane"
	default:
		return ""
	}
	state.Clues -= state.Clues / halves
	return event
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
