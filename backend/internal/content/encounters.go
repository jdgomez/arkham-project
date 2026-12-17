package content

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Stat names a value of an investigator that an effect can change.
type Stat string

// The values an effect can change.
const (
	StatStamina Stat = "stamina"
	StatSanity  Stat = "sanity"
	StatMoney   Stat = "money"
	StatClues   Stat = "clues"
)

// EffectType says what an effect does.
type EffectType string

// The effects the engine knows. Pending stands for everything it cannot apply
// yet: it keeps the original text so a later slice can turn it into a real one.
const (
	EffectGain    EffectType = "gain"
	EffectLose    EffectType = "lose"
	EffectPending EffectType = "pending"
	EffectCheck   EffectType = "check"
	EffectChoice  EffectType = "choice"
	EffectMove    EffectType = "move"
	EffectDelay   EffectType = "delay"
)

// Skill names a skill an effect can check.
type Skill string

// The skills a check can use.
const (
	SkillSpeed Skill = "speed"
	SkillSneak Skill = "sneak"
	SkillFight Skill = "fight"
	SkillWill  Skill = "will"
	SkillLore  Skill = "lore"
	SkillLuck  Skill = "luck"
)

// Skills lists every skill, the one list that says which skills exist.
var Skills = []Skill{SkillSpeed, SkillSneak, SkillFight, SkillWill, SkillLore, SkillLuck}

// Effect is one thing an encounter entry does. Gain and lose change Stat by
// Amount; pending carries only Text. A check rolls Skill plus Modifier dice,
// needs Required successes and applies OnSuccess or OnFailure.
type Effect struct {
	Type   EffectType `json:"type" yaml:"type"`
	Stat   Stat       `json:"stat,omitempty" yaml:"stat"`
	Amount int        `json:"amount,omitempty" yaml:"amount"`
	Text   string     `json:"text,omitempty" yaml:"text"`

	Skill     Skill    `json:"skill,omitempty" yaml:"skill"`
	Modifier  int      `json:"modifier,omitempty" yaml:"modifier"`
	Required  int      `json:"required,omitempty" yaml:"required"`
	OnSuccess []Effect `json:"onSuccess,omitempty" yaml:"on_success"`
	OnFailure []Effect `json:"onFailure,omitempty" yaml:"on_failure"`

	To string `json:"to,omitempty" yaml:"to"`

	Cost      int      `json:"cost,omitempty" yaml:"cost"`
	OnAccept  []Effect `json:"onAccept,omitempty" yaml:"on_accept"`
	OnDecline []Effect `json:"onDecline,omitempty" yaml:"on_decline"`
}

// EncounterEntry is what a card says for one location of its district.
type EncounterEntry struct {
	Location string   `json:"location" yaml:"location"`
	Text     string   `json:"text" yaml:"text"`
	Effects  []Effect `json:"effects" yaml:"effects"`
}

// EncounterCard is one card of a district's Arkham Encounter deck.
//
// Rulebook: "Arkham Encounters" - each card has one entry per location of its
// district.
type EncounterCard struct {
	ID       string           `json:"id" yaml:"id"`
	District string           `json:"district" yaml:"district"`
	Entries  []EncounterEntry `json:"entries" yaml:"entries"`
}

// PendingEffect is an effect the engine does not apply yet, with where it is.
type PendingEffect struct {
	Card     string
	Location string
	Text     string
}

// WithEncounters validates the cards and returns the content with them.
// districtOf maps each location id to its district; locations missing from it
// have no encounters. Every card must belong to a district that has locations,
// and have exactly one entry for each location of that district.
func (c Content) WithEncounters(districtOf map[string]string, cards []EncounterCard) (Content, error) {
	districts, err := c.districtLocations(districtOf)
	if err != nil {
		return Content{}, err
	}
	seen := map[string]bool{}
	for i, card := range cards {
		switch {
		case card.ID == "":
			return Content{}, fmt.Errorf("encounter cards: entry %d has no id", i+1)
		case seen[card.ID]:
			return Content{}, fmt.Errorf("encounter cards: duplicate id %q", card.ID)
		}
		seen[card.ID] = true
		if err := c.validateCard(card, districts); err != nil {
			return Content{}, err
		}
	}
	for _, district := range slices.Sorted(maps.Keys(districts)) {
		if !slices.ContainsFunc(cards, func(card EncounterCard) bool { return card.District == district }) {
			return Content{}, fmt.Errorf("encounter cards: district %q has locations but no encounter deck", district)
		}
	}
	c.encounters = slices.Clone(cards)
	c.districtOf = maps.Clone(districtOf)
	return c, nil
}

// districtLocations maps each district to the ids of its locations, in board
// order. It fails when districtOf names something that is not a location.
func (c Content) districtLocations(districtOf map[string]string) (map[string][]string, error) {
	districts := map[string][]string{}
	for _, location := range c.Locations {
		if district, ok := districtOf[location.ID]; ok {
			districts[district] = append(districts[district], location.ID)
		}
	}
	for id := range districtOf {
		if !slices.ContainsFunc(c.Locations, func(l Area) bool { return l.ID == id }) {
			return nil, fmt.Errorf("district of %q: not a location", id)
		}
	}
	return districts, nil
}

// DistrictOf returns the district of a location, or "" if it has none (a
// street, or a location without encounters).
func (c Content) DistrictOf(location string) string { return c.districtOf[location] }

func (c Content) validateCard(card EncounterCard, districts map[string][]string) error {
	locations, ok := districts[card.District]
	if !ok {
		return fmt.Errorf("encounter card %q: district %q has no locations", card.ID, card.District)
	}
	covered := map[string]bool{}
	for _, entry := range card.Entries {
		switch {
		case covered[entry.Location]:
			return fmt.Errorf("encounter card %q: %q appears twice", card.ID, entry.Location)
		case !slices.Contains(locations, entry.Location):
			return fmt.Errorf("encounter card %q: entry for %q, which is not a location of district %q", card.ID, entry.Location, card.District)
		case entry.Text == "":
			return fmt.Errorf("encounter card %q: entry for %q has no text", card.ID, entry.Location)
		}
		covered[entry.Location] = true
		if err := validateEffects(entry.Effects); err != nil {
			return fmt.Errorf("encounter card %q, entry for %q: %w", card.ID, entry.Location, err)
		}
		if err := c.validateMoves(entry.Effects); err != nil {
			return fmt.Errorf("encounter card %q, entry for %q: %w", card.ID, entry.Location, err)
		}
	}
	for _, location := range locations {
		if !covered[location] {
			return fmt.Errorf("encounter card %q: no entry for %q of district %q", card.ID, location, card.District)
		}
	}
	return nil
}

// validateEffects checks a list of effects. A choice must be the last of its
// list: the player decides it before anything after it could happen. The same
// holds for a choice nested in the branches of an effect: nothing may follow an
// effect that contains one.
func validateEffects(effects []Effect) error {
	for i, effect := range effects {
		if i != len(effects)-1 && containsChoice(effect) {
			return errors.New("a choice must be the last effect of its list, and no effect with a choice in its branches may be followed by another")
		}
		if err := validateEffect(effect); err != nil {
			return err
		}
	}
	return nil
}

// containsChoice says whether the effect is a choice or has one in any of its
// branches, at any depth.
func containsChoice(effect Effect) bool {
	if effect.Type == EffectChoice {
		return true
	}
	for _, branch := range [][]Effect{effect.OnSuccess, effect.OnFailure, effect.OnAccept, effect.OnDecline} {
		if slices.ContainsFunc(branch, containsChoice) {
			return true
		}
	}
	return false
}

func validateChoice(effect Effect) error {
	if effect.Text == "" {
		return errors.New("choice has no text")
	}
	if effect.Cost < 0 {
		return fmt.Errorf("choice has a negative cost, %d", effect.Cost)
	}
	for _, branch := range [][]Effect{effect.OnAccept, effect.OnDecline} {
		if err := validateEffects(branch); err != nil {
			return err
		}
	}
	return nil
}

func validateEffect(effect Effect) error {
	switch effect.Type {
	case EffectGain, EffectLose:
		if !slices.Contains([]Stat{StatStamina, StatSanity, StatMoney, StatClues}, effect.Stat) {
			return fmt.Errorf("unknown stat %q", effect.Stat)
		}
		if effect.Amount <= 0 {
			return fmt.Errorf("%s %s needs an amount above 0, has %d", effect.Type, effect.Stat, effect.Amount)
		}
	case EffectPending:
		if effect.Text == "" {
			return errors.New("pending effect has no text")
		}
	case EffectCheck:
		return validateCheck(effect)
	case EffectChoice:
		return validateChoice(effect)
	case EffectMove:
		if effect.To == "" {
			return errors.New("move has no target area")
		}
	case EffectDelay:
	default:
		return fmt.Errorf("unknown effect type %q", effect.Type)
	}
	return nil
}

// validateMoves checks that every move, including those inside branches, goes
// to an area of the board.
func (c Content) validateMoves(effects []Effect) error {
	for _, effect := range effects {
		if effect.Type == EffectMove && !slices.ContainsFunc(c.areas, func(a Area) bool { return a.ID == effect.To }) {
			return fmt.Errorf("move to %q, which is not an area", effect.To)
		}
		for _, branch := range [][]Effect{effect.OnSuccess, effect.OnFailure, effect.OnAccept, effect.OnDecline} {
			if err := c.validateMoves(branch); err != nil {
				return err
			}
		}
	}
	return nil
}

// Deck returns the cards of the district's encounter deck in content order.
func (c Content) Deck(district string) []EncounterCard {
	var deck []EncounterCard
	for _, card := range c.encounters {
		if card.District == district {
			deck = append(deck, card)
		}
	}
	return deck
}

// PendingEffects lists every pending effect of every card, in content order.
func (c Content) PendingEffects() []PendingEffect {
	var pending []PendingEffect
	for _, card := range c.encounters {
		for _, entry := range card.Entries {
			for _, text := range pendingTexts(entry.Effects) {
				pending = append(pending, PendingEffect{Card: card.ID, Location: entry.Location, Text: text})
			}
		}
	}
	return pending
}

// pendingTexts is the text of every pending effect, including those inside the
// branches of a check.
func pendingTexts(effects []Effect) []string {
	var texts []string
	for _, effect := range effects {
		if effect.Type == EffectPending {
			texts = append(texts, effect.Text)
		}
		texts = append(texts, pendingTexts(effect.OnSuccess)...)
		texts = append(texts, pendingTexts(effect.OnFailure)...)
		texts = append(texts, pendingTexts(effect.OnAccept)...)
		texts = append(texts, pendingTexts(effect.OnDecline)...)
	}
	return texts
}

func validateCheck(effect Effect) error {
	if !slices.Contains(Skills, effect.Skill) {
		return fmt.Errorf("check of unknown skill %q", effect.Skill)
	}
	if effect.Required < 1 {
		return fmt.Errorf("check of %s needs required successes of at least 1, has %d", effect.Skill, effect.Required)
	}
	for _, branch := range [][]Effect{effect.OnSuccess, effect.OnFailure} {
		if err := validateEffects(branch); err != nil {
			return err
		}
	}
	return nil
}
