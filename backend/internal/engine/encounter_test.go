package engine_test

import (
	"errors"
	"reflect"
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
	game := demoGame(t)
	before := stateOfInvestigator(t, game, "mandy-thompson")

	_, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson",
		[]content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}})

	if err != nil {
		t.Fatalf("ApplyEffects returned error: %v", err)
	}
	if after := stateOfInvestigator(t, game, "mandy-thompson"); !reflect.DeepEqual(after, before) {
		t.Errorf("given game changed to %+v, want %+v", after, before)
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
