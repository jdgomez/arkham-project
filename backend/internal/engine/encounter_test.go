package engine_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

func stateOfInvestigator(t *testing.T, game engine.Game, id string) engine.InvestigatorState {
	t.Helper()
	for _, state := range game.Investigators {
		if state.ID == id {
			return state
		}
	}
	t.Fatalf("investigator %q not in the game", id)
	return engine.InvestigatorState{}
}

// Rulebook: "Arkham Encounters" - an encounter can make the investigator gain
// or lose Stamina, Sanity, money and Clue tokens; Stamina and Sanity can never
// go above the maximum on the sheet.
func TestApplyingEffectsChangesTheInvestigatorsValues(t *testing.T) {
	// Mandy: Sanity 5/5, Stamina 5/5, $6, 4 Clue tokens. Michael: Sanity 3/3, Stamina 7/7.
	tests := []struct {
		name         string
		investigator string
		before       func(*engine.InvestigatorState)
		effects      []content.Effect
		want         func(*engine.InvestigatorState)
	}{
		{"gain 1 clue", "mandy-thompson", nil,
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}},
			func(s *engine.InvestigatorState) { s.Clues = 5 }},
		{"lose 1 Stamina", "mandy-thompson", nil,
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatStamina, Amount: 1}},
			func(s *engine.InvestigatorState) { s.Stamina = 4 }},
		{"gain $2", "mandy-thompson", nil,
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatMoney, Amount: 2}},
			func(s *engine.InvestigatorState) { s.Money = 8 }},
		{"lose 1 Sanity", "mandy-thompson", nil,
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1}},
			func(s *engine.InvestigatorState) { s.Sanity = 4 }},
		{"gain Stamina below the maximum", "michael-mcglen",
			func(s *engine.InvestigatorState) { s.Stamina = 4 },
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatStamina, Amount: 2}},
			func(s *engine.InvestigatorState) { s.Stamina = 6 }},
		{"gain Stamina above the maximum stops at it", "michael-mcglen",
			func(s *engine.InvestigatorState) { s.Stamina = 6 },
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatStamina, Amount: 3}},
			func(s *engine.InvestigatorState) { s.Stamina = 7 }},
		{"gain Sanity above the maximum stops at it", "michael-mcglen",
			func(s *engine.InvestigatorState) { s.Sanity = 2 },
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatSanity, Amount: 5}},
			func(s *engine.InvestigatorState) { s.Sanity = 3 }},
		{"lose more money than they have leaves 0", "mandy-thompson", nil,
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatMoney, Amount: 9}},
			func(s *engine.InvestigatorState) { s.Money = 0 }},
		{"several effects apply in order", "mandy-thompson", nil,
			[]content.Effect{
				{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1},
				{Type: content.EffectGain, Stat: content.StatClues, Amount: 1},
			},
			func(s *engine.InvestigatorState) { s.Sanity = 4; s.Clues = 5 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := demoGame(t)
			for i := range game.Investigators {
				if game.Investigators[i].ID == test.investigator && test.before != nil {
					test.before(&game.Investigators[i])
				}
			}
			want := stateOfInvestigator(t, game, test.investigator)
			test.want(&want)

			got, err := engine.ApplyEffects(loadContent(t), game, test.investigator, test.effects)

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			if state := stateOfInvestigator(t, got, test.investigator); !reflect.DeepEqual(state, want) {
				t.Errorf("investigator = %+v, want %+v", state, want)
			}
		})
	}
}

// Both investigators are checked: an effect on one never changes the other.
func TestApplyingEffectsLeavesTheOtherInvestigatorsAlone(t *testing.T) {
	for _, id := range []string{"mandy-thompson", "michael-mcglen"} {
		t.Run(id, func(t *testing.T) {
			game := demoGame(t)
			effects := []content.Effect{{Type: content.EffectLose, Stat: content.StatStamina, Amount: 1}}

			got, err := engine.ApplyEffects(loadContent(t), game, id, effects)

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			for _, before := range game.Investigators {
				if before.ID == id {
					continue
				}
				if after := stateOfInvestigator(t, got, before.ID); !reflect.DeepEqual(after, before) {
					t.Errorf("%s = %+v, want unchanged %+v", before.ID, after, before)
				}
			}
		})
	}
}

func TestApplyingEffectsDoesNotChangeTheGivenGame(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		before  func(*engine.InvestigatorState)
		effects []content.Effect
	}{
		{"a gain", "mandy-thompson", func(*engine.InvestigatorState) {},
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}}},
		{"a pending effect, which adds an event", "mandy-thompson", func(*engine.InvestigatorState) {},
			[]content.Effect{{Type: content.EffectPending, Text: "Not done yet."}}},
		{"a Stamina loss that Tough reduces, which adds events", "michael-mcglen", func(*engine.InvestigatorState) {},
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatStamina, Amount: 2}}},
		{"a loss down to 0, which collapses and adds events", "mandy-thompson",
			func(s *engine.InvestigatorState) { s.Stamina = 1; s.Clues = 4 },
			[]content.Effect{
				{Type: content.EffectLose, Stat: content.StatStamina, Amount: 1},
				{Type: content.EffectGain, Stat: content.StatMoney, Amount: 1},
			}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := withInvestigator(t, demoGame(t), test.id, test.before)
			game.Events = []string{"earlier event"}
			wantInvestigators := slices.Clone(game.Investigators)
			wantEvents := slices.Clone(game.Events)

			got, err := engine.ApplyEffects(loadContent(t), game, test.id, test.effects)

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			if !reflect.DeepEqual(game.Investigators, wantInvestigators) {
				t.Errorf("given investigators changed to %+v, want %+v", game.Investigators, wantInvestigators)
			}
			if !reflect.DeepEqual(game.Events, wantEvents) {
				t.Errorf("given events changed to %q, want %q", game.Events, wantEvents)
			}
			if reflect.DeepEqual(got, game) {
				t.Errorf("the effects changed nothing in the returned game either: %+v", got)
			}
		})
	}
}

func TestApplyingEffectsFailsForAnInvestigatorNotInTheGame(t *testing.T) {
	game := demoGame(t)

	_, err := engine.ApplyEffects(loadContent(t), game, "nobody", nil)

	if !errors.Is(err, engine.ErrUnknownInvestigator) {
		t.Errorf("error = %v, want ErrUnknownInvestigator", err)
	}
}

// A pending effect changes nothing and tells the player it was not applied.
func TestAPendingEffectLeavesTheStateAndReportsAnEvent(t *testing.T) {
	for _, id := range []string{"mandy-thompson", "michael-mcglen"} {
		t.Run(id, func(t *testing.T) {
			game := demoGame(t)
			effects := []content.Effect{{Type: content.EffectPending, Text: "Pass a Will (-1) check to avoid losing 1 Sanity as well."}}

			got, err := engine.ApplyEffects(loadContent(t), game, id, effects)

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			if !reflect.DeepEqual(got.Investigators, game.Investigators) {
				t.Errorf("investigators = %+v, want unchanged %+v", got.Investigators, game.Investigators)
			}
			want := []string{"effect not implemented yet: Pass a Will (-1) check to avoid losing 1 Sanity as well."}
			if view := viewOf(t, got); !reflect.DeepEqual(view.Events, want) {
				t.Errorf("events = %q, want %q", view.Events, want)
			}
		})
	}
}

func TestAGameStartsWithNoEvents(t *testing.T) {
	if events := viewOf(t, demoGame(t)).Events; events == nil || len(events) != 0 {
		t.Errorf("events = %#v, want an empty list", events)
	}
}

// Rulebook: "Knocked Unconscious" / "Driven Insane" - at 0 Stamina (or Sanity)
// the investigator loses half their Clue tokens, rounded down. MVP adaptation:
// the stat is set to 1 and they stay where they are.
func TestReachingZeroStaminaOrSanityKnocksOutOrDrivesInsane(t *testing.T) {
	tests := []struct {
		name       string
		before     func(*engine.InvestigatorState)
		effects    []content.Effect
		want       func(*engine.InvestigatorState)
		wantEvents []string
	}{
		{"5 clues and Stamina 2, losing 3 Stamina",
			func(s *engine.InvestigatorState) { s.Clues = 5; s.Stamina = 2 },
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatStamina, Amount: 3}},
			func(s *engine.InvestigatorState) { s.Clues = 3; s.Stamina = 1 },
			[]string{"Mandy Thompson: lose 2 Stamina", "Mandy Thompson: knocked unconscious"}},
		{"3 clues and Sanity 1, losing 1 Sanity",
			func(s *engine.InvestigatorState) { s.Clues = 3; s.Sanity = 1 },
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1}},
			func(s *engine.InvestigatorState) { s.Clues = 2; s.Sanity = 1 },
			[]string{"Mandy Thompson: lose 1 Sanity", "Mandy Thompson: driven insane"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := withInvestigator(t, demoGame(t), "mandy-thompson", test.before)
			want := stateOfInvestigator(t, game, "mandy-thompson")
			if want.Location != "library" {
				t.Fatalf("precondition: Mandy is at %q, want library", want.Location)
			}
			test.want(&want)

			got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson", test.effects)

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			if state := stateOfInvestigator(t, got, "mandy-thompson"); !reflect.DeepEqual(state, want) {
				t.Errorf("investigator = %+v, want %+v", state, want)
			}
			if !reflect.DeepEqual(got.Events, test.wantEvents) {
				t.Errorf("events = %q, want %q", got.Events, test.wantEvents)
			}
		})
	}
}

// Reaching 1 or more is not 0: nothing happens beyond the loss.
func TestLosingToAboveZeroDoesNotKnockOut(t *testing.T) {
	game := demoGame(t)
	got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson",
		[]content.Effect{{Type: content.EffectLose, Stat: content.StatStamina, Amount: 4}})
	if err != nil {
		t.Fatalf("ApplyEffects returned error: %v", err)
	}
	state := stateOfInvestigator(t, got, "mandy-thompson")
	if state.Stamina != 1 || state.Clues != 4 || !slices.Equal(got.Events, []string{"Mandy Thompson: lose 4 Stamina"}) {
		t.Errorf("state = %+v, events = %q; want Stamina 1, 4 clues, only the loss event", state, got.Events)
	}
}

// withInvestigator returns the game after changing one investigator's state.
func withInvestigator(t *testing.T, game engine.Game, id string, change func(*engine.InvestigatorState)) engine.Game {
	t.Helper()
	game.Investigators = slices.Clone(game.Investigators)
	for i := range game.Investigators {
		if game.Investigators[i].ID == id {
			change(&game.Investigators[i])
			return game
		}
	}
	t.Fatalf("investigator %q not in the game", id)
	return game
}

// An effect reports what it really changed: a gain that changes nothing because
// the value is at its maximum says so (S11, superseding S10's "no event"), and
// a gain or loss that is cut short by a limit reports the amount actually
// changed.
func TestEffectEventsReportTheRealChange(t *testing.T) {
	// Michael: Stamina 7/7, Sanity 3/3. Mandy: $6.
	tests := []struct {
		name         string
		investigator string
		before       func(*engine.InvestigatorState)
		effects      []content.Effect
		wantEvents   []string
	}{
		{"gain of Stamina at the maximum says so", "michael-mcglen", nil,
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatStamina, Amount: 2}},
			[]string{"Michael McGlen: Stamina already at maximum"}},
		{"gain of Sanity at the maximum says so", "michael-mcglen", nil,
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatSanity, Amount: 1}},
			[]string{"Michael McGlen: Sanity already at maximum"}},
		{"gain cut short by the maximum reports the real gain", "michael-mcglen",
			func(s *engine.InvestigatorState) { s.Stamina = 6 },
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatStamina, Amount: 3}},
			[]string{"Michael McGlen: gain 1 Stamina"}},
		{"gain below the maximum reports the full gain", "michael-mcglen",
			func(s *engine.InvestigatorState) { s.Sanity = 1 },
			[]content.Effect{{Type: content.EffectGain, Stat: content.StatSanity, Amount: 2}},
			[]string{"Michael McGlen: gain 2 Sanity"}},
		{"loss of more money than they have reports the real loss", "mandy-thompson", nil,
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatMoney, Amount: 9}},
			[]string{"Mandy Thompson: lose 6 Money"}},
		{"loss of nothing to lose reports no event", "mandy-thompson",
			func(s *engine.InvestigatorState) { s.Money = 0 },
			[]content.Effect{{Type: content.EffectLose, Stat: content.StatMoney, Amount: 2}},
			nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := withInvestigator(t, demoGame(t), test.investigator, func(s *engine.InvestigatorState) {
				if test.before != nil {
					test.before(s)
				}
			})

			got, err := engine.ApplyEffects(loadContent(t), game, test.investigator, test.effects)

			if err != nil {
				t.Fatalf("ApplyEffects returned error: %v", err)
			}
			if !slices.Equal(got.Events, test.wantEvents) {
				t.Errorf("events = %q, want %q", got.Events, test.wantEvents)
			}
		})
	}
}

// Rulebook: "Knocked Unconscious" / "Driven Insane" - the investigator is moved
// to St. Mary's Hospital / Arkham Asylum, so the encounter is over: no effect
// left in the card entry is applied, and nobody collapses twice in one entry.
// MVP adaptation: they stay where they are, but the encounter still ends.
func TestCollapsingEndsTheEncounter(t *testing.T) {
	lose := func(amount int) content.Effect {
		return content.Effect{Type: content.EffectLose, Stat: content.StatStamina, Amount: amount}
	}
	gainMoney := content.Effect{Type: content.EffectGain, Stat: content.StatMoney, Amount: 1}
	failedCheck := content.Effect{
		Type: content.EffectCheck, Skill: content.SkillLore, Modifier: -1, Required: 1,
		OnFailure: []content.Effect{lose(1), gainMoney},
	}
	tests := []struct {
		name        string
		clues       int
		effects     []content.Effect
		wantClues   int
		wantMoney   int
		wantEvents  []string
		wantStamina int
	}{
		{"two losses in one entry collapse once", 4,
			[]content.Effect{lose(1), lose(1)}, 2, 0,
			[]string{"Mandy Thompson: lose 1 Stamina", "Mandy Thompson: knocked unconscious", "Mandy Thompson: the rest of the encounter is skipped"}, 1},
		{"a gain after the collapse is not applied", 0,
			[]content.Effect{lose(1), gainMoney}, 0, 0,
			[]string{"Mandy Thompson: lose 1 Stamina", "Mandy Thompson: knocked unconscious", "Mandy Thompson: the rest of the encounter is skipped"}, 1},
		{"a collapse inside a check branch skips the effects of the outer list", 0,
			[]content.Effect{failedCheck, gainMoney}, 0, 0,
			[]string{"Mandy Thompson: lose 1 Stamina", "Mandy Thompson: knocked unconscious", "Mandy Thompson: the rest of the encounter is skipped"}, 1},
		{"a choice waiting in the entry is dropped by the collapse", 0,
			[]content.Effect{{Type: content.EffectChoice, Text: "Pay?", Cost: 1, OnAccept: []content.Effect{gainMoney}}, lose(1)}, 0, 0,
			[]string{"Mandy Thompson: lose 1 Stamina", "Mandy Thompson: knocked unconscious", "Mandy Thompson: the rest of the encounter is skipped"}, 1},
		{"a collapse with nothing left to apply reports no skip", 4,
			[]content.Effect{lose(1)}, 2, 0,
			[]string{"Mandy Thompson: lose 1 Stamina", "Mandy Thompson: knocked unconscious"}, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := withInvestigator(t, demoGame(t), "mandy-thompson", func(s *engine.InvestigatorState) {
				s.Stamina = 1
				s.Clues = test.clues
				s.Money = 0
			})
			dice := &fixedDice{faces: []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 1}}

			got, err := engine.ApplyEffectsWithDice(loadContent(t), dice, game, "mandy-thompson", test.effects)

			if err != nil {
				t.Fatalf("ApplyEffectsWithDice returned error: %v", err)
			}
			state := stateOfInvestigator(t, got, "mandy-thompson")
			if state.Stamina != test.wantStamina || state.Clues != test.wantClues || state.Money != test.wantMoney {
				t.Errorf("Stamina, Clues, Money = %d, %d, %d; want %d, %d, %d",
					state.Stamina, state.Clues, state.Money, test.wantStamina, test.wantClues, test.wantMoney)
			}
			if !reflect.DeepEqual(got.Events, test.wantEvents) {
				t.Errorf("events = %q, want %q", got.Events, test.wantEvents)
			}
			if got.Choice != nil {
				t.Errorf("choice = %+v, want none after the encounter ended", got.Choice)
			}
		})
	}
}
