package engine_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

// Rulebook: "Skill Checks" - roll dice equal to the skill plus the modifier; each
// 5 or 6 is a success. Mandy at Lore/Luck position 2 has Lore 3; Michael at
// position 3 has Lore 3.
func TestACheckEffectAppliesTheBranchTheDiceDecide(t *testing.T) {
	check := content.Effect{
		Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1,
		OnSuccess: []content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}},
		OnFailure: []content.Effect{{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1}},
	}
	tests := []struct {
		name         string
		investigator string
		loreLuck     int
		faces        []int
		noClues      bool // a failed check with clues waits for the player (S6)
		want         func(*engine.InvestigatorState)
	}{
		{"Mandy rolls 5, 2 and the success branch applies", "mandy-thompson", 2, []int{5, 2}, false,
			func(s *engine.InvestigatorState) { s.Clues = 5 }},
		{"Mandy rolls 4, 2 and the failure branch applies", "mandy-thompson", 2, []int{4, 2}, true,
			func(s *engine.InvestigatorState) { s.Sanity = 4 }},
		{"Michael rolls 5, 2 and the success branch applies", "michael-mcglen", 3, []int{5, 2}, false,
			func(s *engine.InvestigatorState) { s.Clues = 1 }},
		{"Michael rolls 4, 2 and the failure branch applies", "michael-mcglen", 3, []int{4, 2}, true,
			func(s *engine.InvestigatorState) { s.Sanity = 2 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := demoGame(t)
			setLoreLuck(&game, test.investigator, test.loreLuck)
			if test.noClues {
				setClues(&game, test.investigator, 0)
			}
			want := stateOfInvestigator(t, game, test.investigator)
			test.want(&want)
			dice := &fixedDice{faces: test.faces}

			got, err := engine.ApplyEffectsWithDice(loadContent(t), dice, game, test.investigator, []content.Effect{check})

			if err != nil {
				t.Fatalf("ApplyEffectsWithDice returned error: %v", err)
			}
			if state := stateOfInvestigator(t, got, test.investigator); !reflect.DeepEqual(state, want) {
				t.Errorf("investigator = %+v, want %+v", state, want)
			}
			if dice.rolled != 2 {
				t.Errorf("rolled %d dice, want 2", dice.rolled)
			}
		})
	}
}

func setClues(game *engine.Game, id string, clues int) {
	for i := range game.Investigators {
		if game.Investigators[i].ID == id {
			game.Investigators[i].Clues = clues
		}
	}
}

func setLoreLuck(game *engine.Game, id string, position int) {
	for i := range game.Investigators {
		if game.Investigators[i].ID == id {
			game.Investigators[i].Sliders.LoreLuck = position
		}
	}
}

// The view shows the last roll: die faces, successes and pass or fail.
func TestTheViewShowsTheLastRoll(t *testing.T) {
	check := content.Effect{Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1}
	tests := []struct {
		name         string
		investigator string
		loreLuck     int
		faces        []int
		want         engine.CheckRecord
	}{
		{"Mandy rolls 5, 2 and passes", "mandy-thompson", 2, []int{5, 2},
			engine.CheckRecord{Investigator: "mandy-thompson", Skill: "lore", Dice: []int{5, 2}, Successes: 1, Passed: true}},
		{"Mandy rolls 4, 2 and fails", "mandy-thompson", 2, []int{4, 2},
			engine.CheckRecord{Investigator: "mandy-thompson", Skill: "lore", Dice: []int{4, 2}, Successes: 0, Passed: false}},
		{"Michael rolls 6, 5 and passes", "michael-mcglen", 3, []int{6, 5},
			engine.CheckRecord{Investigator: "michael-mcglen", Skill: "lore", Dice: []int{6, 5}, Successes: 2, Passed: true}},
		{"Michael rolls 1, 3 and fails", "michael-mcglen", 3, []int{1, 3},
			engine.CheckRecord{Investigator: "michael-mcglen", Skill: "lore", Dice: []int{1, 3}, Successes: 0, Passed: false}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := demoGame(t)
			setLoreLuck(&game, test.investigator, test.loreLuck)

			got, err := engine.ApplyEffectsWithDice(loadContent(t), &fixedDice{faces: test.faces}, game, test.investigator, []content.Effect{check})

			if err != nil {
				t.Fatalf("ApplyEffectsWithDice returned error: %v", err)
			}
			view := viewOf(t, got)
			if !reflect.DeepEqual(view.LastCheck, &test.want) {
				t.Errorf("last check = %+v, want %+v", view.LastCheck, &test.want)
			}
		})
	}
}

func TestTheViewHasNoLastRollBeforeAnyCheck(t *testing.T) {
	if view := viewOf(t, demoGame(t)); view.LastCheck != nil {
		t.Errorf("last check = %+v, want none", view.LastCheck)
	}
}

// A failed check reports the pending effect of its failure branch as an event.
func TestAFailedCheckReportsThePendingEffectOfItsFailureBranch(t *testing.T) {
	check := content.Effect{
		Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1,
		OnFailure: []content.Effect{{Type: content.EffectPending, Text: "lost in time and space"}},
	}
	game := demoGame(t)
	setLoreLuck(&game, "mandy-thompson", 2)
	setClues(&game, "mandy-thompson", 0) // with clues a failed check waits for the player (S6)

	got, err := engine.ApplyEffectsWithDice(loadContent(t), &fixedDice{faces: []int{4, 2}}, game, "mandy-thompson", []content.Effect{check})

	if err != nil {
		t.Fatalf("ApplyEffectsWithDice returned error: %v", err)
	}
	want := []string{"effect not implemented yet: lost in time and space"}
	if !slices.Equal(got.Events, want) {
		t.Errorf("events = %q, want %q", got.Events, want)
	}
}

// A check inside the branch of another check is rolled too, and the view shows
// the last roll of the two.
func TestACheckInsideABranchIsRolledAndItsRollIsTheLastOne(t *testing.T) {
	inner := content.Effect{Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1}
	outer := content.Effect{
		Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1,
		OnSuccess: []content.Effect{inner},
	}
	game := demoGame(t)
	setLoreLuck(&game, "mandy-thompson", 2)
	dice := &fixedDice{faces: []int{5, 2, 1, 3}}

	got, err := engine.ApplyEffectsWithDice(loadContent(t), dice, game, "mandy-thompson", []content.Effect{outer})

	if err != nil {
		t.Fatalf("ApplyEffectsWithDice returned error: %v", err)
	}
	want := engine.CheckRecord{Investigator: "mandy-thompson", Skill: "lore", Dice: []int{1, 3}, Successes: 0, Passed: false}
	if !reflect.DeepEqual(got.LastCheck, &want) {
		t.Errorf("last check = %+v, want %+v", got.LastCheck, &want)
	}
	if dice.rolled != 4 {
		t.Errorf("rolled %d dice, want 4", dice.rolled)
	}
}

// Owner decision: the last roll stays in the view until the next check replaces it.
func TestTheLastRollSurvivesLaterActionsUntilTheNextCheckReplacesIt(t *testing.T) {
	rolled := play(t, done, done, endMovement, endMovement, drawEncounter, drawEncounter)
	want := engine.CheckRecord{
		Investigator: "michael-mcglen", Skill: "will", Dice: []int{5, 5, 2, 6, 2}, Successes: 3, Passed: true,
	}

	later := playOn(t, rolled, endPhase)

	if got := viewOf(t, later).LastCheck; !reflect.DeepEqual(got, &want) {
		t.Errorf("last check after a later Action = %+v, want %+v", got, &want)
	}
	next := content.Effect{Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1}
	setLoreLuck(&later, "mandy-thompson", 2)
	replaced, err := engine.ApplyEffectsWithDice(loadContent(t), &fixedDice{faces: []int{4, 2}}, later, "mandy-thompson", []content.Effect{next})
	if err != nil {
		t.Fatalf("ApplyEffectsWithDice returned error: %v", err)
	}
	wantNext := engine.CheckRecord{Investigator: "mandy-thompson", Skill: "lore", Dice: []int{4, 2}}
	if got := viewOf(t, replaced).LastCheck; !reflect.DeepEqual(got, &wantNext) {
		t.Errorf("last check after the next check = %+v, want %+v", got, &wantNext)
	}
}
