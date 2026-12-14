// Package content holds the static game content (the map, the investigators,
// the Ancient Ones) as plain data. It imports no file, OS or YAML package, so
// the engine can depend on it; contentyaml reads the YAML files into it.
package content

import (
	"fmt"
	"slices"
)

// Area is a place on the board that other areas connect to.
type Area struct {
	ID          string   `json:"id" yaml:"id"`
	Name        string   `json:"name" yaml:"name"`
	Connections []string `json:"connections" yaml:"connections"`
}

// Investigator is a playable character.
type Investigator struct {
	ID               string  `yaml:"id"`
	Name             string  `yaml:"name"`
	StartingLocation string  `yaml:"starting_location"`
	Sanity           int     `yaml:"sanity"`
	Stamina          int     `yaml:"stamina"`
	Focus            int     `yaml:"focus"`
	Money            int     `yaml:"money"`
	Clues            int     `yaml:"clues"`
	Sliders          Sliders `yaml:"sliders"`
	Ability          Ability `yaml:"ability"`
}

// Sliders holds the four positions, from first to last, of each skill. The
// three pairs of the sheet move together: Speed/Sneak, Fight/Will, Lore/Luck.
type Sliders struct {
	Speed []int `yaml:"speed"`
	Sneak []int `yaml:"sneak"`
	Fight []int `yaml:"fight"`
	Will  []int `yaml:"will"`
	Lore  []int `yaml:"lore"`
	Luck  []int `yaml:"luck"`
}

// Ability is the special ability printed on the sheet. The text is for
// display only.
type Ability struct {
	Name string `yaml:"name"`
	Text string `yaml:"text"`
}

// AncientOne is the great old one the investigators face.
type AncientOne struct {
	ID   string `json:"id" yaml:"id"`
	Name string `json:"name" yaml:"name"`
}

// Effect is one thing a card entry does. The engine applies "gain" and "lose"
// of a stat; a "pending" effect is stored with its original text and not
// applied yet.
type Effect struct {
	Type   string `yaml:"type"`
	Stat   string `yaml:"stat"`
	Amount int    `yaml:"amount"`
	Text   string `yaml:"text"`
	// Skill, Modifier and Required describe a "check": the investigator rolls
	// Skill plus Modifier dice and needs Required successes; Pass or Fail
	// apply after the roll.
	Skill    string   `yaml:"skill"`
	Modifier int      `yaml:"modifier"`
	Required int      `yaml:"required"`
	Pass     []Effect `yaml:"pass"`
	Fail     []Effect `yaml:"fail"`
	// To is the area id a "move" effect sends the investigator to.
	To string `yaml:"to"`
	// A "choice" costs Amount money: Accept applies when the player pays,
	// Decline when they refuse.
	Accept  []Effect `yaml:"accept"`
	Decline []Effect `yaml:"decline"`
}

// Entry is what a card says for one location of its district. The text is for
// display only.
type Entry struct {
	Location string   `yaml:"location"`
	Text     string   `yaml:"text"`
	Effects  []Effect `yaml:"effects"`
}

// Card is one Arkham encounter card: one entry per location of its district.
type Card struct {
	ID      string  `yaml:"id"`
	Entries []Entry `yaml:"entries"`
}

// District is a district of Arkham with its locations and its encounter deck.
type District struct {
	ID        string   `yaml:"id"`
	Name      string   `yaml:"name"`
	Locations []string `yaml:"locations"`
	Cards     []Card   `yaml:"cards"`
}

// Content is everything the game loads once and never changes. Build it with
// New, which validates it and indexes it by id.
type Content struct {
	Locations     []Area
	Streets       []Area
	Investigators []Investigator
	AncientOnes   []AncientOne
	Districts     []District

	areas         []Area
	investigators map[string]Investigator
	ancientOnes   map[string]AncientOne
}

// New validates the content and indexes it by id.
func New(locations, streets []Area, investigators []Investigator, ancientOnes []AncientOne, districts []District) (Content, error) {
	areas := slices.Concat(locations, streets)
	content := Content{
		Locations:     locations,
		Streets:       streets,
		Investigators: investigators,
		AncientOnes:   ancientOnes,
		Districts:     districts,
		areas:         areas,
		investigators: map[string]Investigator{},
		ancientOnes:   map[string]AncientOne{},
	}
	if err := content.validate(); err != nil {
		return Content{}, err
	}
	return content, nil
}

// Areas lists the locations and then the streets: the whole board. The caller
// gets a copy, so it cannot change the content.
func (c Content) Areas() []Area {
	areas := slices.Clone(c.areas)
	for i := range areas {
		areas[i].Connections = slices.Clone(areas[i].Connections)
	}
	return areas
}

// IsStreet says whether the id is one of the streets.
func (c Content) IsStreet(id string) bool {
	return slices.ContainsFunc(c.Streets, func(a Area) bool { return a.ID == id })
}

// DistrictOf returns the district that holds the location.
func (c Content) DistrictOf(location string) (District, bool) {
	for _, district := range c.Districts {
		if slices.Contains(district.Locations, location) {
			return district, true
		}
	}
	return District{}, false
}

// Investigator returns the investigator with the id, and whether it exists.
func (c Content) Investigator(id string) (Investigator, bool) {
	investigator, ok := c.investigators[id]
	return investigator, ok
}

// AncientOne returns the Ancient One with the id, and whether it exists.
func (c Content) AncientOne(id string) (AncientOne, bool) {
	ancientOne, ok := c.ancientOnes[id]
	return ancientOne, ok
}

// identity is the id and name that every kind of content must have.
type identity struct{ id, name string }

func identities[T any](items []T, of func(T) identity) []identity {
	result := make([]identity, len(items))
	for i, item := range items {
		result[i] = of(item)
	}
	return result
}

// checkIdentities fails on a missing id or name, or on an id already in seen.
func checkIdentities(kind string, entries []identity, seen map[string]bool) error {
	for i, entry := range entries {
		switch {
		case entry.id == "":
			return fmt.Errorf("%s: entry %d has no id", kind, i+1)
		case entry.name == "":
			return fmt.Errorf("%s: %q has no name", kind, entry.id)
		case seen[entry.id]:
			return fmt.Errorf("%s: duplicate id %q", kind, entry.id)
		}
		seen[entry.id] = true
	}
	return nil
}

func areaIdentity(area Area) identity { return identity{area.ID, area.Name} }

// validate checks ids and names, and that every reference points to content
// that exists. It also builds the indexes.
func (c *Content) validate() error {
	areaIDs := map[string]bool{}
	if err := checkIdentities("locations", identities(c.Locations, areaIdentity), areaIDs); err != nil {
		return err
	}
	if err := checkIdentities("streets", identities(c.Streets, areaIdentity), areaIDs); err != nil {
		return err
	}
	investigatorIdentity := func(i Investigator) identity { return identity{i.ID, i.Name} }
	if err := checkIdentities("investigators", identities(c.Investigators, investigatorIdentity), map[string]bool{}); err != nil {
		return err
	}
	ancientOneIdentity := func(a AncientOne) identity { return identity{a.ID, a.Name} }
	if err := checkIdentities("ancient ones", identities(c.AncientOnes, ancientOneIdentity), map[string]bool{}); err != nil {
		return err
	}
	if err := c.validateConnections(areaIDs); err != nil {
		return err
	}
	for _, investigator := range c.Investigators {
		if !areaIDs[investigator.StartingLocation] {
			return fmt.Errorf("%s: starting location %q does not exist", investigator.ID, investigator.StartingLocation)
		}
		if err := validateInvestigator(investigator); err != nil {
			return err
		}
		c.investigators[investigator.ID] = investigator
	}
	if err := c.validateDistricts(areaIDs); err != nil {
		return err
	}
	for _, ancientOne := range c.AncientOnes {
		c.ancientOnes[ancientOne.ID] = ancientOne
	}
	return nil
}

// validateConnections checks that every connection leads to an existing area,
// and that a location and its street connect to each other. Other kinds of
// connection may be one-way, so nothing else is required to be reciprocal.
func (c *Content) validateConnections(areaIDs map[string]bool) error {
	for _, area := range c.areas {
		for _, connection := range area.Connections {
			if !areaIDs[connection] {
				return fmt.Errorf("%s: connection to %q, which does not exist", area.ID, connection)
			}
		}
	}
	if err := connectBack("location", c.Locations, "street", c.Streets); err != nil {
		return err
	}
	return connectBack("street", c.Streets, "location", c.Locations)
}

// connectBack checks that every area of the given kind that connects to an
// area of the other kind is connected back by it.
func connectBack(kind string, areas []Area, otherKind string, others []Area) error {
	otherByID := indexAreas(others)
	for _, area := range areas {
		for _, connection := range area.Connections {
			other, ok := otherByID[connection]
			if ok && !slices.Contains(other.Connections, area.ID) {
				return fmt.Errorf("%s %q connects to %s %q, which does not connect back", kind, area.ID, otherKind, other.ID)
			}
		}
	}
	return nil
}

func indexAreas(areas []Area) map[string]Area {
	index := map[string]Area{}
	for _, area := range areas {
		index[area.ID] = area
	}
	return index
}

// sliderPositions is how many positions each skill slider of a sheet has.
const sliderPositions = 4

// validateInvestigator checks that no stat is negative and that every slider
// has exactly sliderPositions non-negative positions.
func validateInvestigator(i Investigator) error {
	stats := []struct {
		name  string
		value int
	}{{"sanity", i.Sanity}, {"stamina", i.Stamina}, {"focus", i.Focus}, {"money", i.Money}, {"clues", i.Clues}}
	for _, stat := range stats {
		if stat.value < 0 {
			return fmt.Errorf("%s: %s is negative (%d)", i.ID, stat.name, stat.value)
		}
	}
	sliders := []struct {
		name      string
		positions []int
	}{
		{"speed", i.Sliders.Speed}, {"sneak", i.Sliders.Sneak},
		{"fight", i.Sliders.Fight}, {"will", i.Sliders.Will},
		{"lore", i.Sliders.Lore}, {"luck", i.Sliders.Luck},
	}
	for _, slider := range sliders {
		if len(slider.positions) != sliderPositions {
			return fmt.Errorf("%s: %s slider has %d positions, want %d", i.ID, slider.name, len(slider.positions), sliderPositions)
		}
		if slices.Min(slider.positions) < 0 {
			return fmt.Errorf("%s: %s slider has a negative value", i.ID, slider.name)
		}
	}
	return nil
}

// validateDistricts checks that every district location exists, and that every
// card of a district has exactly one entry per location of the district, with
// valid effects.
func (c *Content) validateDistricts(areaIDs map[string]bool) error {
	districtIdentity := func(d District) identity { return identity{d.ID, d.Name} }
	if err := checkIdentities("districts", identities(c.Districts, districtIdentity), map[string]bool{}); err != nil {
		return err
	}
	for _, district := range c.Districts {
		for _, location := range district.Locations {
			if !areaIDs[location] {
				return fmt.Errorf("%s: location %q does not exist", district.ID, location)
			}
		}
		cardIDs := map[string]bool{}
		for _, card := range district.Cards {
			if cardIDs[card.ID] {
				return fmt.Errorf("%s: duplicate card id %q", district.ID, card.ID)
			}
			cardIDs[card.ID] = true
			if err := validateCard(district, card); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCard(district District, card Card) error {
	seen := map[string]bool{}
	for _, entry := range card.Entries {
		switch {
		case !slices.Contains(district.Locations, entry.Location):
			return fmt.Errorf("%s: entry for %q, which is not a location of %s", card.ID, entry.Location, district.ID)
		case seen[entry.Location]:
			return fmt.Errorf("%s: two entries for %q", card.ID, entry.Location)
		}
		seen[entry.Location] = true
		for _, effect := range entry.Effects {
			if err := validateEffect(effect); err != nil {
				return fmt.Errorf("%s, %s: %w", card.ID, entry.Location, err)
			}
		}
	}
	for _, location := range district.Locations {
		if !seen[location] {
			return fmt.Errorf("%s: no entry for %q", card.ID, location)
		}
	}
	return nil
}

var effectStats = []string{"sanity", "stamina", "money", "clues"}

func validateEffect(effect Effect) error {
	switch effect.Type {
	case "gain", "lose":
		if !slices.Contains(effectStats, effect.Stat) {
			return fmt.Errorf("%s effect on unknown stat %q", effect.Type, effect.Stat)
		}
		if effect.Amount <= 0 {
			return fmt.Errorf("%s effect on %s has amount %d, want a positive one", effect.Type, effect.Stat, effect.Amount)
		}
	case "pending":
		if effect.Text == "" {
			return fmt.Errorf("pending effect has no text")
		}
	case "check":
		return validateCheck(effect)
	case "move":
		if effect.To == "" {
			return fmt.Errorf("move effect has no destination")
		}
	case "choice":
		if effect.Amount <= 0 {
			return fmt.Errorf("choice has cost %d, want a positive one", effect.Amount)
		}
		return validateBranches(effect.Accept, effect.Decline)
	default:
		return fmt.Errorf("unknown effect type %q", effect.Type)
	}
	return nil
}

var checkSkills = []string{"speed", "sneak", "fight", "will", "lore", "luck"}

func validateCheck(effect Effect) error {
	if !slices.Contains(checkSkills, effect.Skill) {
		return fmt.Errorf("check on unknown skill %q", effect.Skill)
	}
	if effect.Required <= 0 {
		return fmt.Errorf("check on %s requires %d successes, want a positive number", effect.Skill, effect.Required)
	}
	return validateBranches(effect.Pass, effect.Fail)
}

func validateBranches(branches ...[]Effect) error {
	for _, branch := range branches {
		for _, inner := range branch {
			if err := validateEffect(inner); err != nil {
				return err
			}
		}
	}
	return nil
}
