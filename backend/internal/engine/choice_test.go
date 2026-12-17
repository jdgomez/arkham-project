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
	accept  = engine.Action{Type: engine.ActionAccept}
	decline = engine.Action{Type: engine.ActionDecline}
)

// payFee is "pay $4 to gain 1 Clue; otherwise lose 1 Sanity".
var payFee = content.Effect{
	Type: content.EffectChoice, Text: "Pay the $4 fee?", Cost: 4,
	OnAccept:  []content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}},
	OnDecline: []content.Effect{{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1}},
}

// offered applies the effects to Mandy ($6) with the given money.
func offered(t *testing.T, money int, effects ...content.Effect) engine.Game {
	t.Helper()
	game := demoGame(t)
	for i := range game.Investigators {
		if game.Investigators[i].ID == "mandy-thompson" {
			game.Investigators[i].Money = money
		}
	}
	got, err := engine.ApplyEffects(loadContent(t), game, "mandy-thompson", effects)
	if err != nil {
		t.Fatalf("ApplyEffects returned error: %v", err)
	}
	return got
}

// Rulebook: "Arkham Encounters" - an encounter may let the investigator pay
// money for an outcome; they cannot pay what they do not have.
func TestAChoiceOffersAcceptOnlyToWhoCanPay(t *testing.T) {
	tests := []struct {
		name  string
		money int
		want  []engine.Action
	}{
		{"with exactly the cost", 4, []engine.Action{accept, decline}},
		{"with more than the cost", 6, []engine.Action{accept, decline}},
		{"with less than the cost", 3, []engine.Action{decline}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			game := offered(t, test.money, payFee)

			if game.Choice == nil {
				t.Fatal("game has no choice pending, want one")
			}
			if got := engine.AvailableActions(loadContent(t), game); !slices.Equal(got, test.want) {
				t.Errorf("available actions = %v, want %v", got, test.want)
			}
		})
	}
}

func TestAcceptingAChoicePaysItsCostAndAppliesItsEffects(t *testing.T) {
	game := offered(t, 6, payFee)

	got, err := engine.Apply(loadContent(t), game, accept)

	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	mandy := stateOfInvestigator(t, got, "mandy-thompson")
	if mandy.Money != 2 || mandy.Clues != 5 || mandy.Sanity != 5 {
		t.Errorf("Mandy = $%d, %d clues, Sanity %d; want $2, 5 clues, Sanity 5", mandy.Money, mandy.Clues, mandy.Sanity)
	}
	if got.Choice != nil {
		t.Errorf("choice = %+v, want none once decided", got.Choice)
	}
}

func TestDecliningAChoiceAppliesItsDeclineEffectsAndKeepsTheMoney(t *testing.T) {
	game := offered(t, 6, payFee)

	got, err := engine.Apply(loadContent(t), game, decline)

	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	mandy := stateOfInvestigator(t, got, "mandy-thompson")
	if mandy.Money != 6 || mandy.Clues != 4 || mandy.Sanity != 4 {
		t.Errorf("Mandy = $%d, %d clues, Sanity %d; want $6, 4 clues, Sanity 4", mandy.Money, mandy.Clues, mandy.Sanity)
	}
	if got.Choice != nil {
		t.Errorf("choice = %+v, want none once decided", got.Choice)
	}
}

// Guard: what the player cannot pay for is rejected and nothing changes.
func TestAcceptingWithLessMoneyThanTheCostIsRejected(t *testing.T) {
	game := offered(t, 3, payFee)

	got, err := engine.Apply(loadContent(t), game, accept)

	if !errors.Is(err, engine.ErrActionNotAvailable) {
		t.Errorf("error = %v, want ErrActionNotAvailable", err)
	}
	if !reflect.DeepEqual(got, game) {
		t.Errorf("game = %+v, want unchanged %+v", got, game)
	}
}

func TestAChoiceHoldsEveryOtherActionBack(t *testing.T) {
	game := offered(t, 6, payFee)

	// Upkeep is on and Mandy is active, so without the choice "Done" is available.
	if !slices.Contains(engine.AvailableActions(loadContent(t), demoGame(t)), done) {
		t.Fatal("precondition: Done is not available in the demo game")
	}
	_, err := engine.Apply(loadContent(t), game, done)

	if !errors.Is(err, engine.ErrActionNotAvailable) {
		t.Errorf("error = %v, want ErrActionNotAvailable", err)
	}
}

func TestTheViewShowsTheChoiceToTheirInvestigator(t *testing.T) {
	game := offered(t, 6, payFee)

	view := viewOf(t, game)

	want := &engine.Choice{
		Investigator: "mandy-thompson", Text: "Pay the $4 fee?", Cost: 4,
		OnAccept: payFee.OnAccept, OnDecline: payFee.OnDecline,
	}
	if !reflect.DeepEqual(view.Choice, want) {
		t.Errorf("view choice = %+v, want %+v", view.Choice, want)
	}
}

func TestACostlessChoiceIsAlwaysOffered(t *testing.T) {
	free := content.Effect{Type: content.EffectChoice, Text: "Read it?"}

	game := offered(t, 0, free)

	want := []engine.Action{accept, decline}
	if got := engine.AvailableActions(loadContent(t), game); !slices.Equal(got, want) {
		t.Errorf("available actions = %v, want %v", got, want)
	}
}

// Guard: a decision whose effects fail is an error and the game is returned
// as it was, with the choice still pending.
func TestADecisionThatFailsKeepsTheChoicePending(t *testing.T) {
	broken := content.Effect{
		Type: content.EffectChoice, Text: "Go?", Cost: 0,
		OnDecline: []content.Effect{{Type: content.EffectMove, To: "nowhere"}},
	}
	game := offered(t, 6, broken)

	got, err := engine.Apply(loadContent(t), game, decline)

	if err == nil {
		t.Fatal("Apply returned no error, want one")
	}
	if got.Choice == nil || got.Choice.Text != "Go?" {
		t.Errorf("choice = %+v, want the pending choice \"Go?\"", got.Choice)
	}
}

// Rulebook: "Skill Checks" - after rolling, a player may spend clue tokens; a
// check inside the branch of a choice is a check like any other.
func TestAFailedCheckInAChoiceBranchWaitsForTheCluesOfThePlayer(t *testing.T) {
	impossible := content.Effect{
		Type: content.EffectCheck, Skill: content.SkillLore, Modifier: 3, Required: 20,
		OnFailure: []content.Effect{{Type: content.EffectLose, Stat: content.StatSanity, Amount: 1}},
	}
	game := offered(t, 6, content.Effect{Type: content.EffectChoice, Text: "Risk it?", OnAccept: []content.Effect{impossible}})

	got, err := engine.Apply(loadContent(t), game, accept)

	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	if got.Pending == nil {
		t.Fatal("game has no pending check, want the failed check to wait for the player")
	}
	want := []engine.Action{spendClue, stopSpending, {Type: engine.ActionUseAbility}, keepRoll}
	if !reflect.DeepEqual(actionsOf(t, got), want) {
		t.Errorf("actions = %v, want %v", actionsOf(t, got), want)
	}
	if mandy := stateOfInvestigator(t, got, "mandy-thompson"); mandy.Sanity != 5 {
		t.Errorf("Mandy Sanity = %d, want 5 until the check is settled", mandy.Sanity)
	}
	if game.Choice == nil || game.Pending != nil {
		t.Errorf("the game given to Apply changed: choice %v, pending %v", game.Choice, game.Pending)
	}
}
