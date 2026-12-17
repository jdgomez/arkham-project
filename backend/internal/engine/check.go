package engine

import (
	"errors"
	"fmt"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// successFace is the lowest face that counts as a success (5 or 6).
const successFace = 5

// CheckResult is the outcome of a skill check: the faces rolled, how many are
// successes and whether that is enough.
type CheckResult struct {
	Dice      []int `json:"dice"`
	Successes int   `json:"successes"`
	Passed    bool  `json:"passed"`
}

// RollCheck rolls as many dice as skill plus modifier; each 5 or 6 is a
// success and the check passes with at least the required successes. With zero
// or fewer dice nothing is rolled and the check fails.
//
// Rulebook: "Skill Checks" - roll a number of dice equal to the skill plus the
// modifier; each 5 or 6 is a success. If the total is 0 or less, the check
// fails.
func RollCheck(dice Dice, skill, modifier, required int) CheckResult {
	count := skill + modifier
	if count <= 0 {
		return CheckResult{Dice: []int{}}
	}
	result := CheckResult{Dice: make([]int, 0, count)}
	for range count {
		face := dice.Roll()
		result.Dice = append(result.Dice, face)
		if face >= successFace {
			result.Successes++
		}
	}
	result.Passed = result.Successes >= required
	return result
}

// CheckRecord is a skill check that was rolled: who rolled which skill, the
// faces, the successes and the outcome.
type CheckRecord struct {
	Investigator string        `json:"investigator"`
	Skill        content.Skill `json:"skill"`
	Dice         []int         `json:"dice"`
	Successes    int           `json:"successes"`
	Passed       bool          `json:"passed"`
}

// PendingCheck is a failed check waiting for the investigator to spend clues
// or stop, and, with Abilities, for the player to use an ability on its failed
// dice or keep the roll. Rest holds the effects still to apply after the check.
type PendingCheck struct {
	Check     content.Effect   `json:"check"`
	Rest      []content.Effect `json:"rest"`
	Abilities bool             `json:"abilities"`
}

// SpendClue spends one clue of the investigator whose check is pending and rolls
// one more die. The check resolves once it passes or no clues are left;
// otherwise it stays pending.
//
// Rulebook: "Skill Checks" - after rolling, spend any number of clue tokens;
// each one rolls one more die (even when skill plus modifier is 0 or less).
func SpendClue(loaded content.Content, dice Dice, game Game) (Game, error) {
	pending, index, sheet, err := pendingOf(loaded, game)
	if err != nil {
		return game, err
	}
	if dice == nil {
		return game, errors.New("spending a clue: a die is needed")
	}
	game.Investigators = slices.Clone(game.Investigators)
	game.Investigators[index].Clues--
	record := *game.LastCheck
	face := dice.Roll()
	record.Dice = append(slices.Clone(record.Dice), face)
	if face >= successFace {
		record.Successes++
	}
	record.Passed = record.Successes >= pending.Check.Required
	game.LastCheck = &record
	if !record.Passed && game.Investigators[index].Clues > 0 {
		return game, nil
	}
	return resolvePending(loaded, dice, game, index, sheet)
}

// StopSpending keeps the dice rolled so far and resolves the pending check.
//
// Rulebook: "Skill Checks" - after rolling, the investigator may spend any
// number of clue tokens, including none; stopping keeps the dice rolled so far.
func StopSpending(loaded content.Content, dice Dice, game Game) (Game, error) {
	_, index, sheet, err := pendingOf(loaded, game)
	if err != nil {
		return game, err
	}
	game.Investigators = slices.Clone(game.Investigators)
	return resolvePending(loaded, dice, game, index, sheet)
}

func pendingOf(loaded content.Content, game Game) (PendingCheck, int, content.Investigator, error) {
	if game.Pending == nil || game.LastCheck == nil {
		return PendingCheck{}, 0, content.Investigator{}, ErrNoPendingCheck
	}
	id := game.LastCheck.Investigator
	index := slices.IndexFunc(game.Investigators, func(s InvestigatorState) bool { return s.ID == id })
	sheet, ok := loaded.Investigator(id)
	if index < 0 || !ok {
		return PendingCheck{}, 0, content.Investigator{}, fmt.Errorf("pending check: %q: %w", id, ErrUnknownInvestigator)
	}
	return *game.Pending, index, sheet, nil
}

// resolvePending applies the branch the dice rolled so far decide, then the
// effects that were waiting behind the check.
func resolvePending(loaded content.Content, dice Dice, game Game, index int, sheet content.Investigator) (Game, error) {
	pending := *game.Pending
	game.Pending = nil
	game.Investigators = slices.Clone(game.Investigators)
	game.Events = slices.Clone(game.Events)
	queue := slices.Concat(branchOf(pending.Check, game.LastCheck.Passed), pending.Rest)
	return applyQueue(loaded, dice, game, index, sheet, queue, pending.Abilities)
}

// ErrNoPendingCheck is returned when clues are spent with no check waiting.
var ErrNoPendingCheck = errors.New("no check is waiting for clues")
