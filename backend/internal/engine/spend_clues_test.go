package engine_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

var (
	spendClue    = engine.Action{Type: engine.ActionSpendClue}
	stopSpending = engine.Action{Type: engine.ActionStopSpending}
)

// loreCheck is "Lore (-1) [1]": +3 money on success, -1 Sanity on failure.
var loreCheck = content.Effect{
	Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1,
	OnSuccess: []content.Effect{{Type: content.EffectGain, Stat: content.StatMoney, Amount: 3}},
	OnFailure: []content.Effect{{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1}},
}

// mandyWithClues is the demo game with Mandy at Lore 3 and the given clues.
func mandyWithClues(t *testing.T, clues int) engine.Game {
	t.Helper()
	game := demoGame(t)
	setLoreLuck(&game, "mandy-thompson", 2)
	setClues(&game, "mandy-thompson", clues)
	return game
}

func rolled(t *testing.T, game engine.Game, faces ...int) engine.Game {
	t.Helper()
	got, err := engine.ApplyEffectsWithDice(loadContent(t), &fixedDice{faces: faces}, game, "mandy-thompson", []content.Effect{loreCheck})
	if err != nil {
		t.Fatalf("ApplyEffectsWithDice returned error: %v", err)
	}
	return got
}

func actionsOf(t *testing.T, game engine.Game) []engine.Action {
	t.Helper()
	return engine.AvailableActions(loadContent(t), game)
}

// Rulebook: "Skill Checks" - after rolling, a player may spend clue tokens;
// each one rolls one more die.
func TestSpendingAClueRollsOneMoreDie(t *testing.T) {
	tests := []struct {
		name        string
		clues       int
		extra       int
		wantRecord  engine.CheckRecord
		wantClues   int
		wantMoney   int
		wantSanity  int
		wantPending bool
	}{
		{"2 clues, 3 2 then a 6 passes with 1 clue left", 2, 6,
			engine.CheckRecord{Investigator: "mandy-thompson", Skill: "lore", Dice: []int{3, 2, 6}, Successes: 1, Passed: true}, 1, 9, 5, false},
		{"2 clues, 3 2 then a 4 still fails and may spend again", 2, 4,
			engine.CheckRecord{Investigator: "mandy-thompson", Skill: "lore", Dice: []int{3, 2, 4}}, 1, 6, 5, true},
		{"1 clue, 3 2 then a 4 fails with no clues left", 1, 4,
			engine.CheckRecord{Investigator: "mandy-thompson", Skill: "lore", Dice: []int{3, 2, 4}}, 0, 6, 4, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := rolled(t, mandyWithClues(t, tt.clues), 3, 2)
			if game.Pending == nil {
				t.Fatalf("pending = nil after a failed roll with %d clues, want a pending check", tt.clues)
			}

			got, err := engine.SpendClue(loadContent(t), &fixedDice{faces: []int{tt.extra}}, game)

			if err != nil {
				t.Fatalf("SpendClue returned error: %v", err)
			}
			mandy := stateOfInvestigator(t, got, "mandy-thompson")
			gotValues := [4]int{mandy.Clues, mandy.Money, mandy.Sanity, btoi(got.Pending != nil)}
			wantValues := [4]int{tt.wantClues, tt.wantMoney, tt.wantSanity, btoi(tt.wantPending)}
			if gotValues != wantValues {
				t.Errorf("clues, money, sanity, pending = %v, want %v", gotValues, wantValues)
			}
			if !reflect.DeepEqual(got.LastCheck, &tt.wantRecord) {
				t.Errorf("last check = %+v, want %+v", got.LastCheck, &tt.wantRecord)
			}
		})
	}
}

// Rulebook: "Skill Checks" - clues can be spent even when skill plus modifier
// is 0 or less; each one rolls one die.
func TestCluesCanBeSpentWhenSkillPlusModifierIsZeroOrLess(t *testing.T) {
	game := mandyWithClues(t, 1)
	setLoreLuck(&game, "mandy-thompson", 0) // Lore 1 (see the sheet), so Lore (-1) rolls nothing
	game = rolled(t, game)
	if game.Pending == nil {
		t.Fatalf("pending = nil after a failed check with 1 clue, want a pending check")
	}
	if len(game.LastCheck.Dice) != 0 {
		t.Fatalf("dice = %v, want none rolled", game.LastCheck.Dice)
	}

	got, err := engine.SpendClue(loadContent(t), &fixedDice{faces: []int{6}}, game)

	if err != nil {
		t.Fatalf("SpendClue returned error: %v", err)
	}
	if !got.LastCheck.Passed || !slices.Equal(got.LastCheck.Dice, []int{6}) {
		t.Errorf("last check = %+v, want a pass with the die 6", got.LastCheck)
	}
	if clues := stateOfInvestigator(t, got, "mandy-thompson").Clues; clues != 0 {
		t.Errorf("clues = %d, want 0", clues)
	}
}

func TestWithNoCluesAfterARollNothingCanBeSpent(t *testing.T) {
	got := rolled(t, mandyWithClues(t, 0), 3, 2)

	if got.Pending != nil {
		t.Errorf("pending = %+v, want none", got.Pending)
	}
	if actions := actionsOf(t, got); slices.Contains(actions, spendClue) || slices.Contains(actions, stopSpending) {
		t.Errorf("actions = %v, want no clue Actions", actions)
	}
	if sanity := stateOfInvestigator(t, got, "mandy-thompson").Sanity; sanity != 4 {
		t.Errorf("sanity = %d, want 4 (the failure branch applies at once)", sanity)
	}
}

func TestAPassedRollOffersNoClues(t *testing.T) {
	got := rolled(t, mandyWithClues(t, 2), 5, 2)

	if got.Pending != nil {
		t.Errorf("pending = %+v, want none after a pass", got.Pending)
	}
}

func TestStoppingKeepsTheDiceRolledSoFar(t *testing.T) {
	game := rolled(t, mandyWithClues(t, 2), 3, 2)
	if game.Pending == nil {
		t.Fatalf("pending = nil after a failed roll with 2 clues, want a pending check")
	}

	got, err := engine.StopSpending(loadContent(t), &fixedDice{}, game)

	if err != nil {
		t.Fatalf("StopSpending returned error: %v", err)
	}
	mandy := stateOfInvestigator(t, got, "mandy-thompson")
	if mandy.Clues != 2 || mandy.Sanity != 4 {
		t.Errorf("clues = %d, sanity = %d, want 2 and 4", mandy.Clues, mandy.Sanity)
	}
	if got.Pending != nil {
		t.Errorf("pending = %+v, want none", got.Pending)
	}
	if !slices.Equal(got.LastCheck.Dice, []int{3, 2}) {
		t.Errorf("dice = %v, want [3 2]", got.LastCheck.Dice)
	}
}

func TestWhileAChoiceIsPendingOnlyTheClueActionsAreAvailable(t *testing.T) {
	game := rolled(t, mandyWithClues(t, 2), 3, 2)

	want := []engine.Action{spendClue, stopSpending}
	if got := actionsOf(t, game); !reflect.DeepEqual(got, want) {
		t.Errorf("actions = %v, want %v", got, want)
	}
}

func TestClueActionsAreRejectedWhenNothingIsPending(t *testing.T) {
	for _, action := range []engine.Action{spendClue, stopSpending} {
		t.Run(string(action.Type), func(t *testing.T) {
			game := demoGame(t)

			got, err := engine.Apply(loadContent(t), game, action)

			if !errors.Is(err, engine.ErrActionNotAvailable) {
				t.Errorf("error = %v, want ErrActionNotAvailable", err)
			}
			if !reflect.DeepEqual(got, game) {
				t.Errorf("game changed by a rejected Action")
			}
		})
	}
	for _, fn := range []func(content.Content, engine.Dice, engine.Game) (engine.Game, error){engine.SpendClue, engine.StopSpending} {
		if _, err := fn(loadContent(t), &fixedDice{faces: []int{6}}, demoGame(t)); !errors.Is(err, engine.ErrNoPendingCheck) {
			t.Errorf("error = %v, want ErrNoPendingCheck", err)
		}
	}
}

// Rulebook: "Skill Checks" - each clue spent rolls one more die. On a known
// pending check (dice 3 and 2 failed, 4 clues) the extra die is a 5: it joins
// the dice rolled, the check passes and its success branch applies.
func TestSpendingAClueAddsTheRolledDieToThePendingCheck(t *testing.T) {
	game := rolled(t, mandyWithClues(t, 4), 3, 2)
	if game.Pending == nil {
		t.Fatalf("pending = nil after a failed roll with 4 clues, want a pending check")
	}
	before := stateOfInvestigator(t, game, "mandy-thompson")

	got, err := engine.SpendClue(loadContent(t), &fixedDice{faces: []int{5}}, game)

	if err != nil {
		t.Fatalf("SpendClue returned error: %v", err)
	}
	mandy := stateOfInvestigator(t, got, "mandy-thompson")
	gotValues := [5]int{mandy.Clues, mandy.Money - before.Money, mandy.Sanity - before.Sanity, got.Rolls - game.Rolls, btoi(got.Pending != nil)}
	if wantValues := [5]int{3, 3, 0, 0, 0}; gotValues != wantValues {
		t.Errorf("clues, money gained, sanity change, rolls added, pending = %v, want %v", gotValues, wantValues)
	}
	if !slices.Equal(got.LastCheck.Dice, []int{3, 2, 5}) {
		t.Errorf("dice = %v, want [3 2 5]", got.LastCheck.Dice)
	}
	if got.LastCheck.Successes != 1 || !got.LastCheck.Passed {
		t.Errorf("successes, passed = %d, %v, want 1, true", got.LastCheck.Successes, got.LastCheck.Passed)
	}
}

// A whole scenario on the real seeded dice, with no fixed dice: from the
// seed's fifth roll on the dice are 2, 1 and so on. Lore 1 with the -1 modifier
// rolls nothing, so the first clue rolls a 2 and fails, the second rolls a 1
// and fails, and stopping keeps both dice and applies the failure.
func TestSpendingTwoCluesOnTheSeededDiceThenStopping(t *testing.T) {
	game := play(t, done, done, endMovement, endMovement)
	setLoreLuck(&game, "mandy-thompson", 0)
	game.Rolls = 4
	game = rolled(t, game)
	if game.Pending == nil {
		t.Fatalf("pending = nil after a failed check with 4 clues, want a pending check")
	}

	game = playOn(t, game, spendClue)
	if !slices.Equal(game.LastCheck.Dice, []int{2}) || game.Pending == nil {
		t.Fatalf("after the first clue: dice = %v, pending = %v, want [2] and a pending check", game.LastCheck.Dice, game.Pending)
	}
	game = playOn(t, game, spendClue)
	if !slices.Equal(game.LastCheck.Dice, []int{2, 1}) || game.Pending == nil {
		t.Fatalf("after the second clue: dice = %v, pending = %v, want [2 1] and a pending check", game.LastCheck.Dice, game.Pending)
	}
	game = playOn(t, game, stopSpending)

	mandy := stateOfInvestigator(t, game, "mandy-thompson")
	gotValues := [5]int{mandy.Clues, mandy.Money, mandy.Sanity, game.Rolls, btoi(game.Pending != nil)}
	if wantValues := [5]int{2, 6, 4, 6, 0}; gotValues != wantValues {
		t.Errorf("clues, money, sanity, rolls, pending = %v, want %v", gotValues, wantValues)
	}
	if !slices.Equal(game.LastCheck.Dice, []int{2, 1}) {
		t.Errorf("dice = %v, want [2 1]", game.LastCheck.Dice)
	}
	if want := []engine.Action{drawEncounter}; !reflect.DeepEqual(actionsOf(t, game), want) {
		t.Errorf("actions = %v, want %v once the clues are settled", actionsOf(t, game), want)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
