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
	return applyEffects(loaded, dice, game, id, effects, false)
}

// applyEffects applies the effects in order. With pausing, a failed check that
// an ability can re-roll stops the effects and waits as the game's Pending check.
func applyEffects(loaded content.Content, dice Dice, game Game, id string, effects []content.Effect, pausing bool) (Game, error) {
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
	for i, effect := range effects {
		switch effect.Type {
		case content.EffectGain:
			change(state, sheet, effect.Stat, effect.Amount)
		case content.EffectLose:
			change(state, sheet, effect.Stat, -lossAfterAbility(sheet, effect))
		case content.EffectPending:
			game.Events = append(game.Events, "effect not implemented yet: "+effect.Text)
		case content.EffectCheck:
			var paused bool
			var err error
			if game, paused, err = applyCheck(loaded, dice, game, index, effects[i:], pausing); err != nil || paused {
				return game, err
			}
			state = &game.Investigators[index]
		default:
			return game, fmt.Errorf("applying effects: unknown effect type %q", effect.Type)
		}
	}
	return game, nil
}

// applyCheck rolls the first of the effects, a check, for the investigator at
// index and applies its branch; with pausing, a failed check that an ability can
// re-roll waits instead, with the effects after it, and paused is true.
func applyCheck(loaded content.Content, dice Dice, game Game, index int, effects []content.Effect, pausing bool) (_ Game, paused bool, _ error) {
	sheet, ok := loaded.Investigator(game.Investigators[index].ID)
	if !ok {
		return game, false, fmt.Errorf("applying effects: investigator %q does not exist in the content", game.Investigators[index].ID)
	}
	id, check := sheet.ID, effects[0]
	game, err := rollCheck(dice, game, index, sheet, check)
	if err != nil {
		return game, false, err
	}
	if pausing && waitsForAbility(loaded, game) {
		game.Pending = &PendingCheck{Investigator: id, Effect: check, Rest: slices.Clone(effects[1:])}
		game.Events = append(game.Events, investigatorName(loaded, id)+": check failed, the failed dice can be re-rolled")
		return game, true, nil
	}
	game, err = applyBranch(loaded, dice, game, id, check)
	return game, false, err
}

// lossAfterAbility is the amount an investigator loses of a stat once their
// ability is applied: Tough reduces each Stamina loss, to a minimum of 0.
//
// Rulebook: Michael McGlen's sheet - he reduces all Stamina loss he suffers by 1.
func lossAfterAbility(sheet content.Investigator, effect content.Effect) int {
	if effect.Stat == content.StatStamina && hasRule(sheet, content.AbilityReduceStaminaLoss) {
		return max(effect.Amount-staminaLossReduction, 0)
	}
	return effect.Amount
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

// rollCheck rolls the check for the investigator at index, whose sheet is
// given, and records the roll as the game's last check.
func rollCheck(dice Dice, game Game, index int, sheet content.Investigator, effect content.Effect) (Game, error) {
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
	return game, nil
}

// applyBranch applies the branch of the check that the last roll decides.
//
// Rulebook: "Skill Checks" - the success or failure branch is applied to the
// dice rolled.
func applyBranch(loaded content.Content, dice Dice, game Game, id string, check content.Effect) (Game, error) {
	branch := check.OnFailure
	if game.LastCheck.Passed {
		branch = check.OnSuccess
	}
	return applyEffects(loaded, dice, game, id, branch, false)
}

// waitsForAbility says whether the check just rolled failed with at least one
// die that did not succeed, which an ability that nobody has spent yet can
// re-roll.
func waitsForAbility(loaded content.Content, game Game) bool {
	if game.LastCheck == nil || game.LastCheck.Passed {
		return false
	}
	if !slices.ContainsFunc(game.LastCheck.Dice, func(face int) bool { return face < successFace }) {
		return false
	}
	_, ok := rerollerIndex(loaded, game)
	return ok
}
