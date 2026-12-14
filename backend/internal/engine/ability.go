package engine

import (
	"fmt"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// ActionUseAbility re-rolls the failed dice of the check that waits, with an
// investigator's ability.
const ActionUseAbility ActionType = "Use ability"

// ActionKeepRoll resolves the check that waits with the dice as they are.
const ActionKeepRoll ActionType = "Keep roll"

// staminaLossReduction is how much Stamina each loss is reduced by for an
// investigator whose ability has the rule AbilityReduceStaminaLoss.
const staminaLossReduction = 1

// PendingCheck is a failed skill check that waits for the player to use an
// ability on it or keep the roll. The roll itself is Game.LastCheck.
type PendingCheck struct {
	Investigator string           `json:"investigator"`
	Effect       content.Effect   `json:"effect"`
	Rest         []content.Effect `json:"rest"`
}

// RerollFailed rolls again every die of the result that did not succeed, keeping
// the successes where they are, and judges the check against required.
//
// Rulebook: Mandy Thompson's sheet - the chosen investigator may reroll all dice
// of the check that did not succeed.
func RerollFailed(dice Dice, result CheckResult, required int) CheckResult {
	rerolled := CheckResult{Dice: slices.Clone(result.Dice)}
	for i, face := range rerolled.Dice {
		if face < successFace {
			rerolled.Dice[i] = dice.Roll()
		}
		if rerolled.Dice[i] >= successFace {
			rerolled.Successes++
		}
	}
	rerolled.Passed = rerolled.Successes >= required
	return rerolled
}

// BeginEffects is ApplyEffectsWithDice for the effects of an encounter: a failed
// check that an investigator's ability can re-roll stops there, as the game's
// Pending check, until the player uses the ability or keeps the roll.
func BeginEffects(loaded content.Content, dice Dice, game Game, id string, effects []content.Effect) (Game, error) {
	return applyEffects(loaded, dice, game, id, effects, true)
}

// ResumeCheck settles the check that waits: with useAbility the failed dice are
// re-rolled with the ability of the first investigator who can use it and the
// use is spent for the turn. The branch the dice decide and the effects after
// the check are then applied.
func ResumeCheck(loaded content.Content, dice Dice, game Game, useAbility bool) (Game, error) {
	pending := game.Pending
	if pending == nil {
		return game, ErrActionNotAvailable
	}
	game.Pending = nil
	record := *game.LastCheck
	if useAbility {
		index, ok := rerollerIndex(loaded, game)
		if !ok {
			return game, ErrActionNotAvailable
		}
		result := RerollFailed(dice, CheckResult{Dice: record.Dice, Successes: record.Successes}, pending.Effect.Required)
		record.Dice, record.Successes, record.Passed = result.Dice, result.Successes, result.Passed
		game.LastCheck = &record
		game.Investigators = slices.Clone(game.Investigators)
		game.Investigators[index].AbilityUsedTurn = game.Turn
		game.Events = append(slices.Clone(game.Events), fmt.Sprintf("%s: re-rolls the failed dice", investigatorName(loaded, game.Investigators[index].ID)))
	}
	branch := pending.Effect.OnFailure
	if record.Passed {
		branch = pending.Effect.OnSuccess
	}
	game, err := applyEffects(loaded, dice, game, pending.Investigator, branch, false)
	if err != nil {
		return game, err
	}
	return applyEffects(loaded, dice, game, pending.Investigator, pending.Rest, true)
}

// rerollerIndex finds the first investigator whose ability re-rolls failed dice
// and who has not used it this turn.
func rerollerIndex(loaded content.Content, game Game) (int, bool) {
	index := slices.IndexFunc(game.Investigators, func(state InvestigatorState) bool {
		sheet, ok := loaded.Investigator(state.ID)
		return ok && sheet.Ability.Rule == content.AbilityRerollFailedDice && state.AbilityUsedTurn != game.Turn
	})
	return index, index >= 0
}

// hasRule says whether the investigator's ability has the rule.
func hasRule(sheet content.Investigator, rule content.AbilityRule) bool {
	return sheet.Ability.Rule == rule
}

func investigatorName(loaded content.Content, id string) string {
	if sheet, ok := loaded.Investigator(id); ok {
		return sheet.Name
	}
	return id
}
