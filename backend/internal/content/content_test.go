package content_test

import (
	"strings"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// parts are the arguments of content.New, valid until a test case breaks them.
type parts struct {
	locations     []content.Area
	streets       []content.Area
	investigators []content.Investigator
	ancientOnes   []content.AncientOne
	districts     []content.District
}

func validParts() parts {
	return parts{
		locations: []content.Area{
			{ID: "library", Name: "Library", Connections: []string{"streets"}},
			{ID: "docks", Name: "Docks", Connections: []string{"streets"}},
		},
		streets: []content.Area{
			{ID: "streets", Name: "Streets", Connections: []string{"library", "docks", "other-streets"}},
			{ID: "other-streets", Name: "Other Streets", Connections: nil},
		},
		investigators: []content.Investigator{{
			ID: "mandy", Name: "Mandy", StartingLocation: "library",
			Sanity: 5, Stamina: 5, Focus: 2, Money: 6, Clues: 4,
			Sliders: content.Sliders{
				Speed: []int{1, 2, 3, 4}, Sneak: []int{4, 3, 2, 1},
				Fight: []int{1, 2, 3, 4}, Will: []int{4, 3, 2, 1},
				Lore: []int{1, 2, 3, 4}, Luck: []int{4, 3, 2, 1},
			},
		}},
		ancientOnes: []content.AncientOne{{ID: "azathoth", Name: "Azathoth"}},
		districts: []content.District{{
			ID: "campus", Name: "Campus", Locations: []string{"library", "docks"},
			Cards: []content.Card{{ID: "campus-1", Entries: []content.Entry{
				{Location: "library", Text: "Quiet.", Effects: []content.Effect{{Type: "gain", Stat: "clues", Amount: 1}}},
				{Location: "docks", Text: "Wet.", Effects: []content.Effect{{Type: "pending", Text: "Draw an item."}}},
			}}},
		}},
	}
}

func (p parts) build() (content.Content, error) {
	return content.New(p.locations, p.streets, p.investigators, p.ancientOnes, p.districts)
}

func TestNewAcceptsValidContent(t *testing.T) {
	if _, err := validParts().build(); err != nil {
		t.Fatalf("New returned error: %v", err)
	}
}

func TestNewDoesNotRequireStreetToStreetConnectionsToBeReciprocal(t *testing.T) {
	p := validParts()
	p.streets[0].Connections = append(p.streets[0].Connections, "other-streets")
	p.streets[1].Connections = nil

	if _, err := p.build(); err != nil {
		t.Fatalf("New returned error for a one-way street connection: %v", err)
	}
}

func TestNewFailsOnInvalidContent(t *testing.T) {
	tests := []struct {
		name   string
		break_ func(*parts)
		want   []string
	}{
		{"two locations with the same id", func(p *parts) { p.locations[1].ID = "library" }, []string{"duplicate", "library"}},
		{"two streets with the same id", func(p *parts) { p.streets[1].ID = "streets" }, []string{"duplicate", "streets"}},
		{"a location and a street with the same id", func(p *parts) { p.streets[0].ID = "docks" }, []string{"duplicate", "docks"}},
		{
			"two investigators with the same id",
			func(p *parts) { p.investigators = append(p.investigators, p.investigators[0]) },
			[]string{"duplicate", "mandy"},
		},
		{
			"two Ancient Ones with the same id",
			func(p *parts) { p.ancientOnes = append(p.ancientOnes, p.ancientOnes[0]) },
			[]string{"duplicate", "azathoth"},
		},
		{"a location without id", func(p *parts) { p.locations[0].ID = "" }, []string{"locations", "id"}},
		{"a location without name", func(p *parts) { p.locations[0].Name = "" }, []string{"library", "name"}},
		{"a street without id", func(p *parts) { p.streets[0].ID = "" }, []string{"streets", "id"}},
		{"a street without name", func(p *parts) { p.streets[0].Name = "" }, []string{"streets", "name"}},
		{"an investigator without id", func(p *parts) { p.investigators[0].ID = "" }, []string{"investigators", "id"}},
		{"an investigator without name", func(p *parts) { p.investigators[0].Name = "" }, []string{"mandy", "name"}},
		{"an Ancient One without id", func(p *parts) { p.ancientOnes[0].ID = "" }, []string{"ancient ones", "id"}},
		{"an Ancient One without name", func(p *parts) { p.ancientOnes[0].Name = "" }, []string{"azathoth", "name"}},
		{"a slider with 3 positions", func(p *parts) { p.investigators[0].Sliders.Fight = []int{1, 2, 3} }, []string{"mandy", "fight", "4"}},
		{"a slider with 5 positions", func(p *parts) { p.investigators[0].Sliders.Luck = []int{1, 2, 3, 4, 5} }, []string{"mandy", "luck", "4"}},
		{"a slider without positions", func(p *parts) { p.investigators[0].Sliders.Speed = nil }, []string{"mandy", "speed", "4"}},
		{"a negative slider value", func(p *parts) { p.investigators[0].Sliders.Lore[1] = -1 }, []string{"mandy", "lore", "negative"}},
		{"negative Sanity", func(p *parts) { p.investigators[0].Sanity = -1 }, []string{"mandy", "sanity", "negative"}},
		{"negative Stamina", func(p *parts) { p.investigators[0].Stamina = -1 }, []string{"mandy", "stamina", "negative"}},
		{"negative Focus", func(p *parts) { p.investigators[0].Focus = -1 }, []string{"mandy", "focus", "negative"}},
		{"negative money", func(p *parts) { p.investigators[0].Money = -1 }, []string{"mandy", "money", "negative"}},
		{"negative clues", func(p *parts) { p.investigators[0].Clues = -1 }, []string{"mandy", "clues", "negative"}},
		{"a card without an entry for a location", func(p *parts) { p.districts[0].Cards[0].Entries = p.districts[0].Cards[0].Entries[:1] }, []string{"campus-1", "docks"}},
		{"a card entry for a location of another district", func(p *parts) { p.districts[0].Cards[0].Entries[1].Location = "streets" }, []string{"campus-1", "streets"}},
		{"a card with two entries for a location", func(p *parts) { p.districts[0].Cards[0].Entries[1].Location = "library" }, []string{"campus-1", "library"}},
		{"a district location that does not exist", func(p *parts) { p.districts[0].Locations[1] = "nowhere" }, []string{"campus", "nowhere"}},
		{"a district without id", func(p *parts) { p.districts[0].ID = "" }, []string{"districts", "id"}},
		{"two cards with the same id", func(p *parts) { p.districts[0].Cards = append(p.districts[0].Cards, p.districts[0].Cards[0]) }, []string{"duplicate", "campus-1"}},
		{"an effect of an unknown type", func(p *parts) { p.districts[0].Cards[0].Entries[0].Effects[0].Type = "explode" }, []string{"campus-1", "explode"}},
		{"an effect on an unknown stat", func(p *parts) { p.districts[0].Cards[0].Entries[0].Effects[0].Stat = "luck" }, []string{"campus-1", "luck"}},
		{"a gain of zero", func(p *parts) { p.districts[0].Cards[0].Entries[0].Effects[0].Amount = 0 }, []string{"campus-1", "amount"}},
		{"a pending effect without text", func(p *parts) { p.districts[0].Cards[0].Entries[1].Effects[0].Text = "" }, []string{"campus-1", "pending", "text"}},
		{
			"a location that connects to its street while the street does not connect back",
			func(p *parts) { p.streets[0].Connections = []string{"docks", "other-streets"} },
			[]string{"library", "streets", "back"},
		},
		{
			"a street that connects to a location while the location does not connect back",
			func(p *parts) { p.locations[1].Connections = nil },
			[]string{"streets", "docks", "back"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := validParts()
			test.break_(&p)

			_, err := p.build()

			if err == nil {
				t.Fatal("New returned no error, want one")
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to mention %q", err, want)
				}
			}
		})
	}
}

func TestAreasReturnsACopy(t *testing.T) {
	loaded, err := validParts().build()
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	loaded.Areas()[0].ID = "tampered"

	if got := loaded.Areas()[0].ID; got != "library" {
		t.Errorf("first area = %q after the caller changed the returned slice, want %q", got, "library")
	}
}
