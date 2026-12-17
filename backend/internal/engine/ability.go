package engine

import (
	"errors"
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
	return applyQueue(loaded, dice, game, index, sheet, effects, true)
}

// ResumeCheck settles the check that waits: with useAbility the failed dice are
// re-rolled with the ability of the first investigator who can use it and the
// use is spent for the turn. If the check still fails and the investigator has
// clues, it keeps waiting for them; otherwise the branch the dice decide and the
// effects after the check are applied.
//
// Rulebook: Mandy Thompson's sheet - she may reroll the dice that did not
// succeed, once per turn; "Skill Checks" - after rolling, clue tokens can still
// be spent, and then the success or failure branch is applied.
func ResumeCheck(loaded content.Content, dice Dice, game Game, useAbility bool) (Game, error) {
	_, index, sheet, err := pendingOf(loaded, game)
	if errors.Is(err, ErrNoPendingCheck) {
		return game, ErrActionNotAvailable
	}
	if err != nil {
		return game, fmt.Errorf("resuming the check: %w", err)
	}
	if !useAbility {
		return resolvePending(loaded, dice, game, index, sheet)
	}
	rerollerAt, ok := rerollerIndex(loaded, game)
	if !ok {
		return game, ErrActionNotAvailable
	}
	record := *game.LastCheck
	result := RerollFailed(dice, CheckResult{Dice: record.Dice, Successes: record.Successes}, game.Pending.Check.Required)
	record.Dice, record.Successes, record.Passed = result.Dice, result.Successes, result.Passed
	game.LastCheck = &record
	game.Investigators = slices.Clone(game.Investigators)
	game.Investigators[rerollerAt].AbilityUsedTurn = game.Turn
	game.Events = append(slices.Clone(game.Events), fmt.Sprintf("%s: re-rolls the failed dice", investigatorName(loaded, game.Investigators[rerollerAt].ID)))
	if !record.Passed && cluesLeft(game) {
		return game, nil
	}
	return resolvePending(loaded, dice, game, index, sheet)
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
