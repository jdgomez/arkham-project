package engine

import "github.com/jdgomez/arkham-project/backend/internal/content"

// Dice is the source of die rolls. The engine takes it as a seam so rule tests
// can state their dice explicitly (D17).
type Dice interface {
	// Roll returns one six-sided die, from 1 to 6.
	Roll() int
}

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
