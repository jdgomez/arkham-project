package engine_test

import (
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

// fixedDice rolls the given faces in order and counts how many were rolled.
type fixedDice struct {
	faces  []int
	rolled int
}

func (f *fixedDice) Roll() int {
	face := f.faces[f.rolled]
	f.rolled++
	return face
}

func TestRollCheck(t *testing.T) {
	tests := []struct {
		name          string
		skill, mod    int
		required      int
		faces         []int
		wantDice      []int
		wantSuccesses int
		wantPassed    bool
	}{
		{"Lore 3 (-1) [1] with 5, 2 passes", 3, -1, 1, []int{5, 2}, []int{5, 2}, 1, true},
		{"Lore 3 (-1) [1] with 4, 2 fails", 3, -1, 1, []int{4, 2}, []int{4, 2}, 0, false},
		{"6 and 5 both count, 4 does not", 3, 0, 2, []int{6, 4, 5}, []int{6, 4, 5}, 2, true},
		{"one success short of two", 3, 0, 2, []int{6, 4, 1}, []int{6, 4, 1}, 1, false},
		{"skill 1 (-1) rolls no dice and fails", 1, -1, 1, nil, []int{}, 0, false},
		{"skill 0 rolls no dice and fails", 0, 0, 1, nil, []int{}, 0, false},
		{"skill 1 (-3) rolls no dice and fails", 1, -3, 1, nil, []int{}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dice := &fixedDice{faces: tt.faces}
			got := engine.RollCheck(dice, tt.skill, tt.mod, tt.required)
			if !slices.Equal(got.Dice, tt.wantDice) {
				t.Errorf("dice = %v, want %v", got.Dice, tt.wantDice)
			}
			if got.Successes != tt.wantSuccesses {
				t.Errorf("successes = %d, want %d", got.Successes, tt.wantSuccesses)
			}
			if got.Passed != tt.wantPassed {
				t.Errorf("passed = %v, want %v", got.Passed, tt.wantPassed)
			}
			if dice.rolled != len(tt.wantDice) {
				t.Errorf("rolled %d dice, want %d", dice.rolled, len(tt.wantDice))
			}
		})
	}
}
