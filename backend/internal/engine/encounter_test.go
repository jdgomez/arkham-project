package engine_test

import (
	"slices"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

func effect(kind, stat string) content.Entry {
	return content.Entry{Effects: []content.Effect{{Type: kind, Stat: stat, Amount: 1}}}
}

// Rulebook: "Encounters" - gains and losses change the investigator's tokens;
// Stamina and Sanity never go above the sheet's maximum.
func TestResolveEntryChangesTheInvestigator(t *testing.T) {
	tests := []struct {
		name  string
		entry content.Entry
		check func(engine.InvestigatorState, engine.InvestigatorState) bool
	}{
		{"gain 1 clue", effect("gain", "clues"), func(b, a engine.InvestigatorState) bool { return a.Clues == b.Clues+1 }},
		{"lose 1 Stamina", effect("lose", "stamina"), func(b, a engine.InvestigatorState) bool { return a.Stamina == b.Stamina-1 }},
		{"gain $1", effect("gain", "money"), func(b, a engine.InvestigatorState) bool { return a.Money == b.Money+1 }},
		{"lose 1 Sanity", effect("lose", "sanity"), func(b, a engine.InvestigatorState) bool { return a.Sanity == b.Sanity-1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := demoGame(t)
			id := start.Investigators[0].ID

			got := engine.ResolveEntry(loadContent(t), start, id, test.entry)

			if !test.check(start.Investigators[0], got.Investigators[0]) {
				t.Errorf("investigator = %+v, from %+v", got.Investigators[0], start.Investigators[0])
			}
		})
	}
}

func TestResolveEntryNeverRaisesAboveTheMaximum(t *testing.T) {
	loaded := loadContent(t)
	start := demoGame(t)
	id := start.Investigators[0].ID

	for _, stat := range []string{"stamina", "sanity"} {
		got := engine.ResolveEntry(loaded, start, id, effect("gain", stat))

		if got.Investigators[0] != start.Investigators[0] {
			t.Errorf("gain 1 %s at the maximum: %+v, want %+v", stat, got.Investigators[0], start.Investigators[0])
		}
	}
}

func TestResolveEntryReportsAPendingEffect(t *testing.T) {
	start := demoGame(t)
	entry := content.Entry{Effects: []content.Effect{{Type: "pending", Text: "Draw an Ally."}}}

	got := engine.ResolveEntry(loadContent(t), start, start.Investigators[0].ID, entry)

	if !slices.Equal(got.Investigators, start.Investigators) {
		t.Errorf("investigators = %+v, want them unchanged", got.Investigators)
	}
	if want := "effect not implemented yet: Draw an Ally."; !slices.Contains(viewOf(t, got).Events, want) {
		t.Errorf("events = %v, want %q", viewOf(t, got).Events, want)
	}
}

// Rulebook: "Arkham Encounters" - an investigator in the streets has no
// encounter; the engine skips them and tells the player.
func TestArkhamEncountersSkipsAnInvestigatorInTheStreets(t *testing.T) {
	loaded := loadContent(t)
	game := movementGame(t, 0)
	game.Investigators[0].Location = "miskatonic-u-streets"

	game, err := engine.Apply(loaded, game, engine.Action{Type: "End movement"})
	if err != nil {
		t.Fatalf("Mandy ends movement: %v", err)
	}
	game, err = engine.Apply(loaded, game, engine.Action{Type: "End movement"})
	if err != nil {
		t.Fatalf("Michael ends movement: %v", err)
	}

	if game.Phase != "Arkham Encounters" || game.Active != "michael-mcglen" {
		t.Errorf("phase %q, active %q; want Arkham Encounters, Michael", game.Phase, game.Active)
	}
	if view := viewOf(t, game); !slices.Contains(view.Events, "Mandy Thompson: skipped (no actions)") {
		t.Errorf("events = %q, want Mandy's skip", view.Events)
	}
}
