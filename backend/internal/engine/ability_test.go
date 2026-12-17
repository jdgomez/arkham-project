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
	useAbility = engine.Action{Type: engine.ActionUseAbility}
)

// Rulebook: Mandy's sheet - she may re-roll all dice of a check that did not
// succeed; the dice that succeeded stay where they are.
func TestRerollFailedRollsAgainOnlyTheDiceThatDidNotSucceed(t *testing.T) {
	tests := []struct {
		name         string
		result       engine.CheckResult
		required     int
		faces        []int
		want         engine.CheckResult
		wantRerolled int
	}{
		{"both dice failed and both succeed the second time",
			engine.CheckResult{Dice: []int{4, 2}}, 1, []int{6, 5},
			engine.CheckResult{Dice: []int{6, 5}, Successes: 2, Passed: true}, 2},
		{"a success is kept and only the failed dice are rolled",
			engine.CheckResult{Dice: []int{5, 2, 3}, Successes: 1}, 3, []int{6, 6},
			engine.CheckResult{Dice: []int{5, 6, 6}, Successes: 3, Passed: true}, 2},
		{"the re-roll can fail again",
			engine.CheckResult{Dice: []int{5, 2}, Successes: 1}, 2, []int{4},
			engine.CheckResult{Dice: []int{5, 4}, Successes: 1}, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dice := &fixedDice{faces: test.faces}

			got := engine.RerollFailed(dice, test.result, test.required)

			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("result = %+v, want %+v", got, test.want)
			}
			if dice.rolled != test.wantRerolled {
				t.Errorf("rolled %d dice, want %d", dice.rolled, test.wantRerolled)
			}
		})
	}
}

// loreCheck is Lore with the given modifier, one success needed, +1 Clue on
// success and -1 Sanity on failure.
func loreCheck(modifier, required int) content.Effect {
	return content.Effect{
		Type: content.EffectCheck, Skill: content.SkillLore, Modifier: modifier, Required: required,
		OnSuccess: []content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}},
		OnFailure: []content.Effect{{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1}},
	}
}

// failedCheckOf has the investigator (Lore 3) roll the given failed faces of a
// Lore (-1) check, with Mandy's ability available.
func failedCheckOf(t *testing.T, id string, faces []int) engine.Game {
	t.Helper()
	game := demoGame(t)
	position := 2
	if id == "michael-mcglen" {
		position = 3
	}
	setLoreLuck(&game, id, position)
	setClues(&game, id, 0)
	got, err := engine.BeginEffects(loadContent(t), &fixedDice{faces: faces}, game, id, []content.Effect{loreCheck(-1, 1)})
	if err != nil {
		t.Fatalf("BeginEffects returned error: %v", err)
	}
	return got
}

func actionsOf(t *testing.T, game engine.Game) []engine.Action {
	t.Helper()
	actions, err := engine.AvailableActions(loadContent(t), game)
	if err != nil {
		t.Fatalf("AvailableActions returned error: %v", err)
	}
	return actions
}

// A failed check stops before its branch applies, and the player is offered
// Mandy's ability or keeping the roll.
func TestAFailedCheckWaitsForTheAbilityOrTheRoll(t *testing.T) {
	for _, id := range []string{"mandy-thompson", "michael-mcglen"} {
		t.Run(id, func(t *testing.T) {
			before := demoGame(t)

			got := failedCheckOf(t, id, []int{4, 2})

			if want := []engine.Action{useAbility, keepRoll}; !reflect.DeepEqual(actionsOf(t, got), want) {
				t.Errorf("actions = %v, want %v", actionsOf(t, got), want)
			}
			if after, was := stateOfInvestigator(t, got, id), stateOfInvestigator(t, before, id); after.Sanity != was.Sanity {
				t.Errorf("Sanity = %d, want %d: the failure branch must wait", after.Sanity, was.Sanity)
			}
			if got.LastCheck == nil || !slices.Equal(got.LastCheck.Dice, []int{4, 2}) {
				t.Errorf("last check = %+v, want the dice 4, 2", got.LastCheck)
			}
		})
	}
}

// Using the ability re-rolls the failed dice and then applies the branch the new
// dice decide; the use is spent for the turn.
func TestUsingMandysAbilityRerollsTheFailedDiceAndSpendsTheUse(t *testing.T) {
	tests := []struct {
		name      string
		check     string
		faces     []int
		reroll    []int
		wantDice  []int
		wantClues int
		wantSan   int
	}{
		{"the re-roll passes, so the success branch applies", "mandy-thompson", []int{4, 2}, []int{6, 3}, []int{6, 3}, 1, 5},
		{"the re-roll fails too, so the failure branch applies", "mandy-thompson", []int{4, 2}, []int{1, 3}, []int{1, 3}, 0, 4},
		{"Mandy re-rolls Michael's check", "michael-mcglen", []int{4, 2}, []int{5, 5}, []int{5, 5}, 1, 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			waiting := failedCheckOf(t, test.check, test.faces)
			if waiting.Pending == nil {
				t.Fatal("precondition: the failed check is not waiting")
			}
			dice := &fixedDice{faces: test.reroll}

			got, err := engine.ResumeCheck(loadContent(t), dice, waiting, true)

			if err != nil {
				t.Fatalf("ResumeCheck returned error: %v", err)
			}
			if got.Pending != nil {
				t.Errorf("pending = %+v, want none", got.Pending)
			}
			if got.LastCheck == nil || !slices.Equal(got.LastCheck.Dice, test.wantDice) {
				t.Errorf("last check = %+v, want the dice %v", got.LastCheck, test.wantDice)
			}
			assertCluesAndSanity(t, got, test.check, test.wantClues, test.wantSan)
		})
	}
}

func assertCluesAndSanity(t *testing.T, game engine.Game, id string, clues, sanity int) {
	t.Helper()
	state := stateOfInvestigator(t, game, id)
	if state.Clues != clues || state.Sanity != sanity {
		t.Errorf("clues, Sanity = %d, %d; want %d, %d", state.Clues, state.Sanity, clues, sanity)
	}
	if used := stateOfInvestigator(t, game, "mandy-thompson").AbilityUsedTurn; used != 1 {
		t.Errorf("Mandy's ability used on turn %d, want 1", used)
	}
}

// Keeping the roll applies the failure branch with the dice as they are and does
// not spend the ability.
func TestKeepingTheRollAppliesTheFailureBranchAndKeepsTheAbility(t *testing.T) {
	waiting := failedCheckOf(t, "mandy-thompson", []int{4, 2})
	dice := &fixedDice{}

	got, err := engine.ResumeCheck(loadContent(t), dice, waiting, false)

	if err != nil {
		t.Fatalf("ResumeCheck returned error: %v", err)
	}
	state := stateOfInvestigator(t, got, "mandy-thompson")
	if state.Sanity != 4 || state.AbilityUsedTurn != 0 {
		t.Errorf("Sanity, ability used turn = %d, %d; want 4, 0", state.Sanity, state.AbilityUsedTurn)
	}
	if got.Pending != nil || dice.rolled != 0 {
		t.Errorf("pending = %+v, rolled %d dice; want none, 0", got.Pending, dice.rolled)
	}
}

// Keeping the roll returns a new game: the one it was given stays as it was.
func TestKeepingTheRollDoesNotChangeTheGameItWasGiven(t *testing.T) {
	waiting := failedCheckOf(t, "mandy-thompson", []int{4, 2})
	before := slices.Clone(waiting.Investigators)

	if _, err := engine.Apply(loadContent(t), waiting, keepRoll); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}

	if !reflect.DeepEqual(waiting.Investigators, before) {
		t.Errorf("investigators = %+v, want %+v", waiting.Investigators, before)
	}
}

// Once spent, the ability is not offered again that turn: a second failed check
// resolves at once. On the next turn it is offered again.
func TestMandysAbilityIsNotOfferedAgainUntilTheNextTurn(t *testing.T) {
	waiting := failedCheckOf(t, "mandy-thompson", []int{4, 2})
	spent, err := engine.ResumeCheck(loadContent(t), &fixedDice{faces: []int{1, 1}}, waiting, true)
	if err != nil {
		t.Fatalf("ResumeCheck returned error: %v", err)
	}
	if stateOfInvestigator(t, spent, "mandy-thompson").AbilityUsedTurn != 1 {
		t.Fatal("precondition: the ability is not spent")
	}
	nextTurn := spent
	nextTurn.Turn = 2

	same, err := engine.BeginEffects(loadContent(t), &fixedDice{faces: []int{4, 2}}, spent, "mandy-thompson", []content.Effect{loreCheck(-1, 1)})
	later, err2 := engine.BeginEffects(loadContent(t), &fixedDice{faces: []int{4, 2}}, nextTurn, "mandy-thompson", []content.Effect{loreCheck(-1, 1)})

	if err != nil || err2 != nil {
		t.Fatalf("BeginEffects returned errors: %v, %v", err, err2)
	}
	if same.Pending != nil || slices.Contains(actionsOf(t, same), useAbility) {
		t.Errorf("same turn: pending = %+v, actions = %v; want no offer", same.Pending, actionsOf(t, same))
	}
	if sanity := stateOfInvestigator(t, same, "mandy-thompson").Sanity; sanity != 3 {
		t.Errorf("same turn: Sanity = %d, want 3 (the failure branch applied at once)", sanity)
	}
	if later.Pending == nil || !slices.Contains(actionsOf(t, later), useAbility) {
		t.Errorf("next turn: pending = %+v, actions = %v; want the offer", later.Pending, actionsOf(t, later))
	}
}

// The re-roll is only offered on a failed check with failed dice to re-roll, and
// the Actions cannot be applied when nothing waits.
func TestTheAbilityIsNotOfferedOnAPassedCheckOrWhenNothingWaits(t *testing.T) {
	game := demoGame(t)
	setLoreLuck(&game, "mandy-thompson", 2)

	passed, err := engine.BeginEffects(loadContent(t), &fixedDice{faces: []int{5, 2}}, game, "mandy-thompson", []content.Effect{loreCheck(-1, 1)})
	if err != nil {
		t.Fatalf("BeginEffects returned error: %v", err)
	}
	_, useErr := engine.Apply(loadContent(t), passed, useAbility)
	_, keepErr := engine.Apply(loadContent(t), game, keepRoll)

	if passed.Pending != nil {
		t.Errorf("pending = %+v, want none after a passed check", passed.Pending)
	}
	if !errors.Is(useErr, engine.ErrActionNotAvailable) || !errors.Is(keepErr, engine.ErrActionNotAvailable) {
		t.Errorf("errors = %v, %v; want ErrActionNotAvailable for both", useErr, keepErr)
	}
}

// Rulebook: Michael's sheet - he reduces all Stamina loss he suffers by 1, to a
// minimum of 0. Sanity loss is not reduced: losing his 3 Sanity drives him
// insane, which sets it to 1 ("Driven Insane").
func TestMichaelsToughReducesEveryStaminaLossByOne(t *testing.T) {
	tests := []struct {
		name         string
		investigator string
		effect       content.Effect
		wantStamina  int
		wantSanity   int
		wantEvents   []string
	}{
		{"Michael loses 2 Stamina and 1 is left to lose", "michael-mcglen", loseOf(content.StatStamina, 2), 6, 3,
			[]string{"Michael McGlen: Tough prevents 1 Stamina loss", "Michael McGlen: lose 1 Stamina"}},
		{"Michael loses 1 Stamina and loses none", "michael-mcglen", loseOf(content.StatStamina, 1), 7, 3,
			[]string{"Michael McGlen: Tough prevents 1 Stamina loss"}},
		{"Michael loses 3 Sanity and is not reduced", "michael-mcglen", loseOf(content.StatSanity, 3), 7, 1,
			[]string{"Michael McGlen: lose 3 Sanity", "Michael McGlen: driven insane"}},
		{"Mandy loses 2 Stamina in full", "mandy-thompson", loseOf(content.StatStamina, 2), 3, 5,
			[]string{"Mandy Thompson: lose 2 Stamina"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := engine.ApplyEffects(loadContent(t), demoGame(t), test.investigator, []content.Effect{test.effect})

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			state := stateOfInvestigator(t, got, test.investigator)
			if state.Stamina != test.wantStamina || state.Sanity != test.wantSanity {
				t.Errorf("Stamina, Sanity = %d, %d; want %d, %d", state.Stamina, state.Sanity, test.wantStamina, test.wantSanity)
			}
			if !slices.Equal(got.Events, test.wantEvents) {
				t.Errorf("events = %q, want %q", got.Events, test.wantEvents)
			}
		})
	}
}

func loseOf(stat content.Stat, amount int) content.Effect {
	return content.Effect{Type: content.EffectLose, Stat: stat, Amount: amount}
}

// Scenario on the demo seed: on turn 2 Michael's Speed check at the River Docks
// rolls a 1 and fails; Mandy re-rolls it and the next die of the game is a 3.
func TestOnTheDemoSeedMandyRerollsMichaelsFailedCheck(t *testing.T) {
	waiting := play(t, done, done, endMovement, endMovement, drawEncounter, drawEncounter, endPhase, endPhase,
		done, done, endMovement, endMovement, drawEncounter)
	if waiting.Pending == nil {
		t.Fatal("precondition: the check is not waiting")
	}
	wantRoll := engine.CheckRecord{Investigator: "michael-mcglen", Skill: "speed", Dice: []int{1}}
	if !reflect.DeepEqual(waiting.LastCheck, &wantRoll) {
		t.Fatalf("roll before the ability = %+v, want %+v", waiting.LastCheck, &wantRoll)
	}

	got := playOn(t, waiting, useAbility)

	wantReroll := engine.CheckRecord{Investigator: "michael-mcglen", Skill: "speed", Dice: []int{3}}
	if !reflect.DeepEqual(got.LastCheck, &wantReroll) {
		t.Errorf("roll after the ability = %+v, want %+v", got.LastCheck, &wantReroll)
	}
	if sanity := stateOfInvestigator(t, got, "michael-mcglen").Sanity; sanity != 2 {
		t.Errorf("Michael's Sanity = %d, want 2", sanity)
	}
	if want := []string{"Mandy Thompson: re-rolls the failed dice", "Michael McGlen: lose 1 Sanity"}; !slices.Equal(got.Events, want) {
		t.Errorf("events = %q, want %q", got.Events, want)
	}
	if want := []engine.Action{drawEncounter}; !reflect.DeepEqual(actionsOf(t, got), want) {
		t.Errorf("actions = %v, want %v", actionsOf(t, got), want)
	}
}

// A check can fail with every die succeeding (more successes needed than dice),
// and then there is no failed die to re-roll: the ability is not offered and
// cannot be applied, so its use for the turn is not wasted.
func TestTheAbilityIsNotOfferedWhenEveryDieSucceeded(t *testing.T) {
	game := demoGame(t)
	setLoreLuck(&game, "mandy-thompson", 2)
	setClues(&game, "mandy-thompson", 0)

	got, err := engine.BeginEffects(loadContent(t), &fixedDice{faces: []int{6}}, game, "mandy-thompson", []content.Effect{loreCheck(-2, 2)})
	if err != nil {
		t.Fatalf("BeginEffects returned error: %v", err)
	}
	_, useErr := engine.Apply(loadContent(t), got, useAbility)

	if got.LastCheck == nil || got.LastCheck.Passed || !slices.Equal(got.LastCheck.Dice, []int{6}) {
		t.Fatalf("precondition: last check = %+v, want a failed check with the die 6", got.LastCheck)
	}
	if got.Pending != nil {
		t.Errorf("pending = %+v, want none: no die failed", got.Pending)
	}
	if !errors.Is(useErr, engine.ErrActionNotAvailable) {
		t.Errorf("use ability error = %v, want ErrActionNotAvailable", useErr)
	}
}

// An investigator with clues and an ability can do both on one failed check:
// after the re-roll fails too, the clues can still be spent, and the use of the
// ability is gone.
func TestAFailedCheckOffersCluesAndTheAbilityTogether(t *testing.T) {
	game := demoGame(t)
	setLoreLuck(&game, "mandy-thompson", 2)
	setClues(&game, "mandy-thompson", 1)
	waiting, err := engine.BeginEffects(loadContent(t), &fixedDice{faces: []int{4, 2}}, game, "mandy-thompson", []content.Effect{loreCheck(-1, 1)})
	if err != nil {
		t.Fatalf("BeginEffects returned error: %v", err)
	}
	if want := []engine.Action{spendClue, stopSpending, useAbility, keepRoll}; !reflect.DeepEqual(actionsOf(t, waiting), want) {
		t.Fatalf("actions = %v, want %v", actionsOf(t, waiting), want)
	}

	got, err := engine.ResumeCheck(loadContent(t), &fixedDice{faces: []int{1, 3}}, waiting, true)
	if err != nil {
		t.Fatalf("ResumeCheck returned error: %v", err)
	}

	if want := []engine.Action{spendClue, stopSpending}; !reflect.DeepEqual(actionsOf(t, got), want) {
		t.Errorf("after the failed re-roll: actions = %v, want %v", actionsOf(t, got), want)
	}
	if want := []int{1, 3}; !slices.Equal(got.LastCheck.Dice, want) {
		t.Errorf("dice = %v, want %v", got.LastCheck.Dice, want)
	}
}

// A skill check inside a branch of another check pauses like any other check:
// the clues can be spent and the ability used on it.
//
// Rulebook: "Skill Checks" - clue tokens can be spent on any skill check.
func TestACheckNestedInABranchPausesLikeAnyOtherCheck(t *testing.T) {
	game := demoGame(t)
	setLoreLuck(&game, "mandy-thompson", 2)
	setClues(&game, "mandy-thompson", 1)
	outer := loreCheck(-2, 1)
	outer.OnSuccess = []content.Effect{loreCheck(-1, 1)}

	got, err := engine.BeginEffects(loadContent(t), &fixedDice{faces: []int{6, 4, 2}}, game, "mandy-thompson", []content.Effect{outer})

	if err != nil {
		t.Fatalf("BeginEffects returned error: %v", err)
	}
	if want := []engine.Action{spendClue, stopSpending, useAbility, keepRoll}; !reflect.DeepEqual(actionsOf(t, got), want) {
		t.Errorf("actions = %v, want %v", actionsOf(t, got), want)
	}
	if want := []int{4, 2}; got.LastCheck == nil || !slices.Equal(got.LastCheck.Dice, want) {
		t.Errorf("last check = %+v, want the nested check with dice %v", got.LastCheck, want)
	}
}
