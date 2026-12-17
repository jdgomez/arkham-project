package content_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// districtOf puts each location of validParts in its own district.
var districtOf = map[string]string{"library": "university", "docks": "waterfront"}

func validCards() []content.EncounterCard {
	gain := content.Effect{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}
	return []content.EncounterCard{
		{ID: "university-1", District: "university", Entries: []content.EncounterEntry{
			{Location: "library", Text: "You find a clue.", Effects: []content.Effect{gain}},
		}},
		{ID: "waterfront-1", District: "waterfront", Entries: []content.EncounterEntry{
			{Location: "docks", Text: "A strange tide.", Effects: []content.Effect{
				{Type: content.EffectPending, Text: "Draw 1 Spell."},
			}},
		}},
	}
}

func loadedWithLocations(t *testing.T) content.Content {
	t.Helper()
	loaded, err := validParts().build()
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return loaded
}

func TestWithEncountersAcceptsValidCardsAndGroupsThemByDistrict(t *testing.T) {
	loaded, err := loadedWithLocations(t).WithEncounters(districtOf, validCards())
	if err != nil {
		t.Fatalf("WithEncounters returned error: %v", err)
	}

	for district, want := range map[string]string{"university": "university-1", "waterfront": "waterfront-1"} {
		deck := loaded.Deck(district)
		if len(deck) != 1 || deck[0].ID != want {
			t.Errorf("deck of %q = %v, want only card %q", district, deck, want)
		}
	}
}

func TestWithEncountersFailsOnInvalidCards(t *testing.T) {
	tests := []struct {
		name   string
		break_ func(*[]content.EncounterCard)
		want   []string
	}{
		{
			"an entry for a location of another district",
			func(c *[]content.EncounterCard) { (*c)[0].Entries[0].Location = "docks" },
			[]string{"university-1", "docks", "district"},
		},
		{
			"a card missing the entry of a location of its district",
			func(c *[]content.EncounterCard) { (*c)[1].Entries = nil },
			[]string{"waterfront-1", "docks", "no entry"},
		},
		{
			"a card with two entries for the same location",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries = append((*c)[0].Entries, (*c)[0].Entries[0])
			},
			[]string{"university-1", "library", "twice"},
		},
		{
			"an entry for a location that does not exist",
			func(c *[]content.EncounterCard) { (*c)[0].Entries[0].Location = "nowhere" },
			[]string{"university-1", "nowhere"},
		},
		{
			"a card of a district that has no locations",
			func(c *[]content.EncounterCard) { (*c)[0].District = "atlantis" },
			[]string{"university-1", "atlantis"},
		},
		{
			"two cards with the same id",
			func(c *[]content.EncounterCard) { (*c)[1].ID = "university-1" },
			[]string{"duplicate", "university-1"},
		},
		{
			"a card without id",
			func(c *[]content.EncounterCard) { (*c)[0].ID = "" },
			[]string{"encounter cards", "id"},
		},
		{
			"an entry without text",
			func(c *[]content.EncounterCard) { (*c)[0].Entries[0].Text = "" },
			[]string{"university-1", "library", "text"},
		},
		{
			"an effect of an unknown type",
			func(c *[]content.EncounterCard) { (*c)[0].Entries[0].Effects[0].Type = "teleport" },
			[]string{"university-1", "library", "teleport"},
		},
		{
			"a gain of an unknown stat",
			func(c *[]content.EncounterCard) { (*c)[0].Entries[0].Effects[0].Stat = "luck" },
			[]string{"university-1", "library", "luck"},
		},
		{
			"a loss of zero",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects[0] = content.Effect{Type: content.EffectLose, Stat: content.StatStamina}
			},
			[]string{"university-1", "library", "amount"},
		},
		{
			"a pending effect without text",
			func(c *[]content.EncounterCard) { (*c)[1].Entries[0].Effects[0].Text = "" },
			[]string{"waterfront-1", "docks", "text"},
		},
		{
			"a check of an unknown skill",
			func(c *[]content.EncounterCard) { (*c)[0].Entries[0].Effects[0] = validCheck("charm", 1, nil) },
			[]string{"university-1", "library", "charm"},
		},
		{
			"a check that needs no successes",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects[0] = validCheck(content.SkillLore, 0, nil)
			},
			[]string{"university-1", "library", "required"},
		},
		{
			"a choice with a negative cost",
			func(c *[]content.EncounterCard) { (*c)[0].Entries[0].Effects[0] = validChoice(-1, nil) },
			[]string{"university-1", "library", "cost"},
		},
		{
			"a choice without text",
			func(c *[]content.EncounterCard) {
				choice := validChoice(4, nil)
				choice.Text = ""
				(*c)[0].Entries[0].Effects[0] = choice
			},
			[]string{"university-1", "library", "text"},
		},
		{
			"a choice that is not the last effect of its entry",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects = []content.Effect{
					validChoice(4, nil), {Type: content.EffectGain, Stat: content.StatClues, Amount: 1},
				}
			},
			[]string{"university-1", "library", "last"},
		},
		{
			"a choice inside the success branch of a check that another effect follows",
			func(c *[]content.EncounterCard) {
				check := content.Effect{
					Type: content.EffectCheck, Skill: content.SkillLore, Required: 1,
					OnSuccess: []content.Effect{validChoice(4, nil)},
				}
				(*c)[0].Entries[0].Effects = []content.Effect{check, {Type: content.EffectGain, Stat: content.StatClues, Amount: 1}}
			},
			[]string{"university-1", "library", "choice"},
		},
		{
			"a choice whose decline branch has an effect of an unknown type",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects[0] = validChoice(4, []content.Effect{{Type: "teleport"}})
			},
			[]string{"university-1", "library", "teleport"},
		},
		{
			"a check whose failure branch has an effect of an unknown type",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects[0] = validCheck(content.SkillLore, 1, []content.Effect{{Type: "teleport"}})
			},
			[]string{"university-1", "library", "teleport"},
		},
		{
			"a move without a target",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects[0] = content.Effect{Type: content.EffectMove}
			},
			[]string{"university-1", "library", "move"},
		},
		{
			"a move to an area that does not exist",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects[0] = content.Effect{Type: content.EffectMove, To: "nowhere"}
			},
			[]string{"university-1", "library", "nowhere"},
		},
		{
			"a move inside the success branch of a check to an area that does not exist",
			func(c *[]content.EncounterCard) {
				(*c)[0].Entries[0].Effects[0] = validCheck(content.SkillLore, 1, nil)
				(*c)[0].Entries[0].Effects[0].OnSuccess = []content.Effect{{Type: content.EffectMove, To: "nowhere"}}
			},
			[]string{"university-1", "library", "nowhere"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cards := validCards()
			test.break_(&cards)

			_, err := loadedWithLocations(t).WithEncounters(districtOf, cards)

			if err == nil {
				t.Fatal("WithEncounters returned no error, want one")
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to mention %q", err, want)
				}
			}
		})
	}
}

func TestPendingEffectsListsEveryPendingEffectInContentOrder(t *testing.T) {
	loaded, err := loadedWithLocations(t).WithEncounters(districtOf, validCards())
	if err != nil {
		t.Fatalf("WithEncounters returned error: %v", err)
	}

	want := []content.PendingEffect{{Card: "waterfront-1", Location: "docks", Text: "Draw 1 Spell."}}
	if got := loaded.PendingEffects(); !slices.Equal(got, want) {
		t.Errorf("pending effects = %v, want %v", got, want)
	}
}

func TestWithEncountersFailsOnADistrictOfSomethingThatIsNotALocation(t *testing.T) {
	_, err := loadedWithLocations(t).WithEncounters(map[string]string{"streets": "university"}, validCards())

	if err == nil || !strings.Contains(err.Error(), "streets") {
		t.Errorf("error = %v, want one naming %q", err, "streets")
	}
}

func TestDistrictOfTellsWhereALocationIs(t *testing.T) {
	loaded, err := loadedWithLocations(t).WithEncounters(districtOf, validCards())
	if err != nil {
		t.Fatalf("WithEncounters returned error: %v", err)
	}

	for location, want := range map[string]string{"library": "university", "docks": "waterfront", "streets": ""} {
		if got := loaded.DistrictOf(location); got != want {
			t.Errorf("district of %q = %q, want %q", location, got, want)
		}
	}
}

// validCheck is a check of the skill that needs the given successes and whose
// failure branch is onFailure; passing it gains 1 Clue.
func validCheck(skill content.Skill, required int, onFailure []content.Effect) content.Effect {
	return content.Effect{
		Type: content.EffectCheck, Skill: skill, Modifier: -1, Required: required,
		OnSuccess: []content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}},
		OnFailure: onFailure,
	}
}

func TestWithEncountersAcceptsACheckAndListsThePendingEffectInsideItsBranches(t *testing.T) {
	cards := validCards()
	cards[0].Entries[0].Effects = []content.Effect{
		validCheck(content.SkillWill, 1, []content.Effect{{Type: content.EffectPending, Text: "Lost in time and space."}}),
	}

	loaded, err := loadedWithLocations(t).WithEncounters(districtOf, cards)

	if err != nil {
		t.Fatalf("WithEncounters returned error: %v", err)
	}
	want := []content.PendingEffect{
		{Card: "university-1", Location: "library", Text: "Lost in time and space."},
		{Card: "waterfront-1", Location: "docks", Text: "Draw 1 Spell."},
	}
	if got := loaded.PendingEffects(); !slices.Equal(got, want) {
		t.Errorf("pending effects = %v, want %v", got, want)
	}
}

func TestWithEncountersFailsOnADistrictWithLocationsButNoEncounterDeck(t *testing.T) {
	loaded := loadedWithLocations(t)
	// Only the university has cards; the waterfront has the docks but no deck.
	cards := validCards()[:1]

	_, err := loaded.WithEncounters(districtOf, cards)

	if err == nil {
		t.Fatalf("WithEncounters returned no error, want one naming the district %q", "waterfront")
	}
	if !strings.Contains(err.Error(), "waterfront") {
		t.Errorf("error = %q, want it to mention %q", err, "waterfront")
	}
}

// validChoice is "you may pay $cost to gain 1 Clue"; declining does onDecline.
func validChoice(cost int, onDecline []content.Effect) content.Effect {
	return content.Effect{
		Type: content.EffectChoice, Text: "Pay the fee?", Cost: cost,
		OnAccept:  []content.Effect{{Type: content.EffectGain, Stat: content.StatClues, Amount: 1}},
		OnDecline: onDecline,
	}
}

func TestWithEncountersAcceptsAChoiceAndListsThePendingEffectsInsideItsBranches(t *testing.T) {
	cards := validCards()
	cards[0].Entries[0].Effects = []content.Effect{{
		Type: content.EffectChoice, Text: "Read it?", Cost: 0,
		OnAccept:  []content.Effect{{Type: content.EffectPending, Text: "Draw 1 Tome."}},
		OnDecline: []content.Effect{{Type: content.EffectPending, Text: "Walk away."}},
	}}

	loaded, err := loadedWithLocations(t).WithEncounters(districtOf, cards)

	if err != nil {
		t.Fatalf("WithEncounters returned error: %v", err)
	}
	want := []content.PendingEffect{
		{Card: "university-1", Location: "library", Text: "Draw 1 Tome."},
		{Card: "university-1", Location: "library", Text: "Walk away."},
		{Card: "waterfront-1", Location: "docks", Text: "Draw 1 Spell."},
	}
	if got := loaded.PendingEffects(); !slices.Equal(got, want) {
		t.Errorf("pending effects = %v, want %v", got, want)
	}
}

func TestWithEncountersAcceptsAMoveToAnAreaAndADelay(t *testing.T) {
	cards := validCards()
	cards[0].Entries[0].Effects = []content.Effect{
		{Type: content.EffectMove, To: "streets"},
		{Type: content.EffectDelay},
	}

	if _, err := loadedWithLocations(t).WithEncounters(districtOf, cards); err != nil {
		t.Fatalf("WithEncounters returned error: %v", err)
	}
}
