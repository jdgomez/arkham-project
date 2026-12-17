package contentyaml_test

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/contentyaml"
)

// loadAll loads the real content directory of the repository: the validation
// test of D13 runs over all of content/.
func loadAll(t *testing.T) content.Content {
	t.Helper()
	loaded, err := contentyaml.Load(os.DirFS("../../../content"))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	return loaded
}

func ids(areas []content.Area) []string {
	result := make([]string, len(areas))
	for i, area := range areas {
		result[i] = area.ID
	}
	return result
}

func connections(t *testing.T, areas []content.Area, id string) []string {
	t.Helper()
	for _, area := range areas {
		if area.ID == id {
			return area.Connections
		}
	}
	t.Fatalf("no area %q in %v", id, ids(areas))
	return nil
}

func TestTheMapHasSixLocationsAndTwoStreets(t *testing.T) {
	loaded := loadAll(t)

	wantLocations := []string{
		"unvisited-isle", "river-docks", "the-unnamable",
		"administration", "library", "science-building",
	}
	wantStreets := []string{"merchant-district-streets", "miskatonic-u-streets"}
	if got := ids(loaded.Locations); !slices.Equal(got, wantLocations) {
		t.Errorf("locations = %v, want %v", got, wantLocations)
	}
	if got := ids(loaded.Streets); !slices.Equal(got, wantStreets) {
		t.Errorf("streets = %v, want %v", got, wantStreets)
	}
}

func TestEachLocationConnectsToItsDistrictsStreet(t *testing.T) {
	loaded := loadAll(t)
	tests := []struct {
		location string
		street   string
	}{
		{"unvisited-isle", "merchant-district-streets"},
		{"river-docks", "merchant-district-streets"},
		{"the-unnamable", "merchant-district-streets"},
		{"administration", "miskatonic-u-streets"},
		{"library", "miskatonic-u-streets"},
		{"science-building", "miskatonic-u-streets"},
	}
	for _, test := range tests {
		t.Run(test.location, func(t *testing.T) {
			if got := connections(t, loaded.Locations, test.location); !slices.Equal(got, []string{test.street}) {
				t.Errorf("%s connects to %v, want only %s", test.location, got, test.street)
			}
			if got := connections(t, loaded.Streets, test.street); !slices.Contains(got, test.location) {
				t.Errorf("%s connects to %v, want it to include %s", test.street, got, test.location)
			}
		})
	}
}

func TestTheTwoStreetsConnectToEachOther(t *testing.T) {
	loaded := loadAll(t)

	if got := connections(t, loaded.Streets, "merchant-district-streets"); !slices.Contains(got, "miskatonic-u-streets") {
		t.Errorf("Merchant District Streets connects to %v, want Miskatonic U. Streets", got)
	}
	if got := connections(t, loaded.Streets, "miskatonic-u-streets"); !slices.Contains(got, "merchant-district-streets") {
		t.Errorf("Miskatonic U. Streets connects to %v, want Merchant District Streets", got)
	}
}

// validFiles is a small valid content directory that the error cases break in one place.
func validFiles() fstest.MapFS {
	return fstest.MapFS{
		"locations.yaml":     {Data: []byte("- id: library\n  name: Library\n  district: university\n  connections: [streets]\n")},
		"streets.yaml":       {Data: []byte("- id: streets\n  name: Streets\n  connections: [library]\n")},
		"investigators.yaml": {Data: []byte(validInvestigatorYAML("starting_location: library"))},
		"ancient-ones.yaml":  {Data: []byte("- id: azathoth\n  name: Azathoth\n")},
		"encounters.yaml":    {Data: []byte(validEncountersYAML)},
	}
}

// validEncountersYAML is one card for the only location of validFiles.
const validEncountersYAML = "- id: university-1\n  district: university\n  entries:\n" +
	"    - location: library\n      text: You find a clue.\n" +
	"      effects:\n        - {type: gain, stat: clues, amount: 1}\n"

// validInvestigatorYAML is a valid investigator file with the given line
// replacing the start of the sheet's first block, so a case can break it.
func validInvestigatorYAML(startingLocation string) string {
	return "- id: mandy\n  name: Mandy\n  " + startingLocation + "\n" +
		"  sanity: 5\n  stamina: 5\n  focus: 2\n  money: 6\n  clues: 4\n" +
		"  sliders:\n" +
		"    speed_sneak: [[1, 5], [2, 4], [3, 3], [4, 2]]\n" +
		"    fight_will: [[0, 5], [1, 4], [2, 3], [3, 2]]\n" +
		"    lore_luck: [[1, 3], [2, 2], [3, 1], [4, 0]]\n" +
		"  ability:\n    name: Investigation\n    text: Some text.\n"
}

func TestLoadAcceptsValidContent(t *testing.T) {
	if _, err := contentyaml.Load(validFiles()); err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
}

func TestLoadFailsOnAnUnknownFieldNamingTheFileAndTheField(t *testing.T) {
	files := validFiles()
	files["locations.yaml"] = &fstest.MapFile{Data: []byte("- id: library\n  name: Library\n  conections: [streets]\n")}

	_, err := contentyaml.Load(files)

	if err == nil {
		t.Fatal("Load returned no error, want one about the unknown field")
	}
	for _, want := range []string{"locations.yaml", "conections"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to name %q", err, want)
		}
	}
}

func TestLoadFailsOnBrokenCrossReferences(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		content string
		want    []string
	}{
		{
			"a location connected to an area that does not exist",
			"locations.yaml",
			"- id: library\n  name: Library\n  connections: [nowhere]\n",
			[]string{"library", "nowhere"},
		},
		{
			"a street connected to an area that does not exist",
			"streets.yaml",
			"- id: streets\n  name: Streets\n  connections: [nowhere]\n",
			[]string{"streets", "nowhere"},
		},
		{
			"an investigator starting at a location that does not exist",
			"investigators.yaml",
			validInvestigatorYAML("starting_location: nowhere"),
			[]string{"mandy", "nowhere"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files := validFiles()
			files[test.file] = &fstest.MapFile{Data: []byte(test.content)}

			_, err := contentyaml.Load(files)

			if err == nil {
				t.Fatal("Load returned no error, want one about the broken reference")
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to name %q", err, want)
				}
			}
		})
	}
}

func TestLoadFailsOnAnInvestigatorWithoutARequiredKey(t *testing.T) {
	tests := []struct{ key, line string }{
		{"focus", "  focus: 2\n"},
		{"clues", "  clues: 4\n"},
		{"money", "  money: 6\n"},
		{"sanity", "  sanity: 5\n"},
		{"stamina", "  stamina: 5\n"},
	}
	for _, test := range tests {
		t.Run("an investigator without "+test.key+" fails naming it", func(t *testing.T) {
			sheet := validInvestigatorYAML("starting_location: library")
			if !strings.Contains(sheet, test.line) {
				t.Fatalf("fixture has no line %q", test.line)
			}
			files := validFiles()
			files["investigators.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(sheet, test.line, "", 1))}

			_, err := contentyaml.Load(files)

			if err == nil {
				t.Fatalf("Load returned no error, want one about the missing %s", test.key)
			}
			for _, want := range []string{"mandy", test.key} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to name %q", err, want)
				}
			}
		})
	}
}

func TestLoadFailsOnAnInvestigatorWithANullRequiredKey(t *testing.T) {
	tests := []struct{ key, line, null string }{
		{"focus", "  focus: 2\n", "  focus: ~\n"},
		{"focus", "  focus: 2\n", "  focus:\n"},
		{"clues", "  clues: 4\n", "  clues: null\n"},
		{"money", "  money: 6\n", "  money:\n"},
		{"sanity", "  sanity: 5\n", "  sanity: ~\n"},
		{"stamina", "  stamina: 5\n", "  stamina:\n"},
	}
	for _, test := range tests {
		t.Run("an investigator with a null "+test.key+" fails naming it ("+strings.TrimSpace(test.null)+")", func(t *testing.T) {
			sheet := validInvestigatorYAML("starting_location: library")
			if !strings.Contains(sheet, test.line) {
				t.Fatalf("fixture has no line %q", test.line)
			}
			files := validFiles()
			files["investigators.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(sheet, test.line, test.null, 1))}

			_, err := contentyaml.Load(files)

			if err == nil {
				t.Fatalf("Load returned no error, want one about the null %s", test.key)
			}
			for _, want := range []string{"mandy", test.key} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to name %q", err, want)
				}
			}
		})
	}
}

var contentFiles = []string{"locations.yaml", "streets.yaml", "investigators.yaml", "ancient-ones.yaml", "encounters.yaml"}

func TestLoadFailsOnAFileWithNoEntries(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"an empty file", ""},
		{"only a comment", "# nothing here yet\n"},
		{"an empty list", "[]\n"},
	}
	for _, file := range contentFiles {
		for _, test := range tests {
			t.Run(file+" with "+test.name, func(t *testing.T) {
				files := validFiles()
				files[file] = &fstest.MapFile{Data: []byte(test.data)}

				_, err := contentyaml.Load(files)

				assertErrorMentions(t, err, file, "no entries")
			})
		}
	}
}

func TestLoadFailsOnMoreThanOneDocument(t *testing.T) {
	for _, file := range contentFiles {
		t.Run(file, func(t *testing.T) {
			files := validFiles()
			files[file] = &fstest.MapFile{Data: slices.Concat(files[file].Data, []byte("---\n"), files[file].Data)}

			_, err := contentyaml.Load(files)

			assertErrorMentions(t, err, file, "more than one document")
		})
	}
}

func assertErrorMentions(t *testing.T, err error, wants ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Load returned no error, want one mentioning %q", wants)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to mention %q", err, want)
		}
	}
}

func TestLoadReportsTheSyntaxErrorOfAnExtraDocument(t *testing.T) {
	files := validFiles()
	files["locations.yaml"] = &fstest.MapFile{Data: slices.Concat(files["locations.yaml"].Data, []byte("---\n- id: [broken\n"))}

	_, err := contentyaml.Load(files)

	if err == nil {
		t.Fatal("Load returned no error, want the syntax error of the second document")
	}
	if !strings.Contains(err.Error(), "locations.yaml") {
		t.Errorf("error = %q, want it to name locations.yaml", err)
	}
	if strings.Contains(err.Error(), "more than one document") {
		t.Errorf("error = %q, want the real syntax error, not %q", err, "more than one document")
	}
}

func TestTheInvestigatorsHaveTheStatsOfTheirSheets(t *testing.T) {
	loaded := loadAll(t)
	tests := []struct {
		id   string
		want content.Investigator
	}{
		{"mandy-thompson", content.Investigator{
			ID: "mandy-thompson", Name: "Mandy Thompson", StartingLocation: "library",
			Sanity: 5, Stamina: 5, Focus: 2, Money: 6, Clues: 4,
			Sliders: content.Sliders{
				SpeedSneak: content.SliderPair{{1, 5}, {2, 4}, {3, 3}, {4, 2}},
				FightWill:  content.SliderPair{{0, 5}, {1, 4}, {2, 3}, {3, 2}},
				LoreLuck:   content.SliderPair{{1, 3}, {2, 2}, {3, 1}, {4, 0}},
			},
			Ability: content.Ability{Name: "Investigation", Text: "Any Phase: once per turn, Mandy may use this ability after an investigator " +
				"(including herself) makes a skill check. The chosen investigator may reroll all dice of that check that did not succeed.",
				Rule: content.AbilityRerollFailedDice},
		}},
		{"michael-mcglen", content.Investigator{
			ID: "michael-mcglen", Name: "Michael McGlen", StartingLocation: "river-docks",
			Sanity: 3, Stamina: 7, Focus: 1, Money: 8, Clues: 0,
			Sliders: content.Sliders{
				SpeedSneak: content.SliderPair{{2, 4}, {3, 3}, {4, 2}, {5, 1}},
				FightWill:  content.SliderPair{{3, 4}, {4, 3}, {5, 2}, {6, 1}},
				LoreLuck:   content.SliderPair{{0, 3}, {1, 2}, {2, 1}, {3, 0}},
			},
			Ability: content.Ability{Name: "Tough", Text: "Any Phase: Michael reduces all Stamina loss he suffers by 1 (to a minimum of 0).",
				Rule: content.AbilityReduceStaminaLoss},
		}},
	}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			got, ok := loaded.Investigator(test.id)
			if !ok {
				t.Fatalf("no investigator %q", test.id)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("investigator = %+v, want %+v", got, test.want)
			}
		})
	}
}

var districts = []struct {
	id        string
	locations []string
}{
	{"merchant-district", []string{"unvisited-isle", "river-docks", "the-unnamable"}},
	{"miskatonic-u", []string{"administration", "library", "science-building"}},
}

func TestEachDistrictHasAFiveCardDeckWithAnEntryPerLocation(t *testing.T) {
	loaded := loadAll(t)

	for _, district := range districts {
		deck := loaded.Deck(district.id)
		if len(deck) != 5 {
			t.Errorf("deck of %s has %d cards, want 5", district.id, len(deck))
		}
		for _, card := range deck {
			var got []string
			for _, entry := range card.Entries {
				got = append(got, entry.Location)
			}
			slices.Sort(got)
			want := slices.Sorted(slices.Values(district.locations))
			if !slices.Equal(got, want) {
				t.Errorf("card %s has entries for %v, want %v", card.ID, got, want)
			}
		}
	}
}

func TestEncounterEntriesCarryTheTextsAndEffectsOfThePhotos(t *testing.T) {
	gain := func(stat content.Stat, amount int) content.Effect {
		return content.Effect{Type: content.EffectGain, Stat: stat, Amount: amount}
	}
	lose := func(stat content.Stat, amount int) content.Effect {
		return content.Effect{Type: content.EffectLose, Stat: stat, Amount: amount}
	}
	const docksText = "As you gaze at the waves, you feel a strange urge to throw yourself into the watery embrace of the ocean. Make a Will (+1) check to avoid being lost in time and space."
	// The photo asks for a Will (+1) check; what happens on a failure is not transcribed yet.
	docksCheck := content.Effect{
		Type: content.EffectCheck, Skill: content.SkillWill, Modifier: 1, Required: 1,
		OnFailure: []content.Effect{{Type: content.EffectPending, Text: docksText}},
	}
	// Pay $4 or go to the street.
	libraryLateFees := content.Effect{
		Type: content.EffectChoice, Cost: 4, OnAccept: []content.Effect{},
		Text:      "You owe $4 in late fees for overdue borrowed books. Pay them or go to the street!",
		OnDecline: []content.Effect{{Type: content.EffectMove, To: "miskatonic-u-streets"}},
	}
	tests := []struct {
		card, location string
		textHas        string
		real           []content.Effect
	}{
		{"merchant-district-3", "river-docks", docksText, []content.Effect{docksCheck}},
		{"merchant-district-3", "unvisited-isle", "constellations you have never seen", []content.Effect{lose(content.StatSanity, 1), gain(content.StatClues, 1)}},
		{"merchant-district-5", "unvisited-isle", "silent man brushes against you", []content.Effect{lose(content.StatStamina, 1)}},
		{"miskatonic-u-4", "administration", "Anthropology professor", []content.Effect{gain(content.StatClues, 1)}},
		{"miskatonic-u-5", "library", "whispers terrible things", []content.Effect{lose(content.StatSanity, 1)}},
		{"merchant-district-1", "river-docks", "arrested and taken to the Police Station", nil},
		{"miskatonic-u-2", "library", "Abigail Foreman", nil},
		{"miskatonic-u-3", "library", "late fees", []content.Effect{libraryLateFees}},
	}
	loaded := loadAll(t)
	for _, test := range tests {
		t.Run(test.card+"/"+test.location, func(t *testing.T) {
			entry := findEntry(t, loaded, test.card, test.location)
			if !strings.Contains(entry.Text, test.textHas) {
				t.Errorf("text = %q, want it to contain %q", entry.Text, test.textHas)
			}
			var real []content.Effect
			for _, effect := range entry.Effects {
				if effect.Type != content.EffectPending {
					real = append(real, effect)
				}
			}
			if !slices.EqualFunc(real, test.real, func(a, b content.Effect) bool { return reflect.DeepEqual(a, b) }) {
				t.Errorf("real effects = %v, want %v", real, test.real)
			}
		})
	}
}

func findEntry(t *testing.T, loaded content.Content, cardID, location string) content.EncounterEntry {
	t.Helper()
	for _, district := range districts {
		for _, card := range loaded.Deck(district.id) {
			for _, entry := range card.Entries {
				if card.ID == cardID && entry.Location == location {
					return entry
				}
			}
		}
	}
	t.Fatalf("no entry of card %q for %q", cardID, location)
	return content.EncounterEntry{}
}

// TestThePendingEffectsOfTheContent lists every effect the engine cannot apply
// yet. A later slice that implements one removes it from this list.
func TestThePendingEffectsOfTheContent(t *testing.T) {
	want := []string{
		"merchant-district-1/river-docks", "merchant-district-1/the-unnamable", "merchant-district-1/unvisited-isle",
		"merchant-district-2/the-unnamable", "merchant-district-2/unvisited-isle",
		"merchant-district-3/river-docks", "merchant-district-3/the-unnamable",
		"merchant-district-4/river-docks", "merchant-district-4/the-unnamable", "merchant-district-4/unvisited-isle",
		"merchant-district-5/river-docks", "merchant-district-5/the-unnamable", "merchant-district-5/unvisited-isle",
		"miskatonic-u-1/administration", "miskatonic-u-1/library", "miskatonic-u-1/science-building",
		"miskatonic-u-2/administration", "miskatonic-u-2/library", "miskatonic-u-2/science-building",
		"miskatonic-u-3/administration", "miskatonic-u-3/science-building",
		"miskatonic-u-4/library", "miskatonic-u-4/science-building",
		"miskatonic-u-5/administration", "miskatonic-u-5/science-building",
	}

	var got []string
	for _, pending := range loadAll(t).PendingEffects() {
		if pending.Text == "" {
			t.Errorf("pending effect of %s/%s has no text", pending.Card, pending.Location)
		}
		got = append(got, pending.Card+"/"+pending.Location)
	}

	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("pending effects = %v, want %v", got, want)
	}
}

func TestLoadFailsOnACardEntryForALocationOfAnotherDistrict(t *testing.T) {
	files := validFiles()
	files["locations.yaml"] = &fstest.MapFile{Data: []byte(
		"- id: library\n  name: Library\n  district: university\n  connections: [streets]\n" +
			"- id: docks\n  name: Docks\n  district: waterfront\n  connections: [streets]\n")}
	files["streets.yaml"] = &fstest.MapFile{Data: []byte("- id: streets\n  name: Streets\n  connections: [library, docks]\n")}
	files["encounters.yaml"] = &fstest.MapFile{Data: []byte(validEncountersYAML +
		"    - location: docks\n      text: Wrong district.\n      effects: []\n")}

	_, err := contentyaml.Load(files)

	assertErrorMentions(t, err, "university-1", "docks", "district")
}
