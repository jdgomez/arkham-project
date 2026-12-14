package engine

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// ResolveEntry applies the effects of a card entry to an investigator. A
// pending effect changes nothing and adds the event "effect not implemented
// yet: <text>". The given game is not changed.
//
// Rulebook: "Arkham Encounters" - the investigator does what the card says;
// Stamina and Sanity never go above the sheet's maximum.
func ResolveEntry(loaded content.Content, game Game, investigator string, entry content.Entry) Game {
	index := slices.IndexFunc(game.Investigators, func(i InvestigatorState) bool { return i.ID == investigator })
	sheet, known := loaded.Investigator(investigator)
	if index < 0 || !known {
		return game
	}
	game.Investigators = slices.Clone(game.Investigators)
	game.Events = slices.Clone(game.Events)
	for _, effect := range entry.Effects {
		if effect.Type == "pending" {
			game.Events = append(game.Events, "effect not implemented yet: "+effect.Text)
			continue
		}
		amount := effect.Amount
		if effect.Type == "lose" {
			amount = -amount
		}
		applyChange(&game.Investigators[index], sheet, effect.Stat, amount)
	}
	return game
}

// applyChange adds the amount to the stat, keeping Stamina and Sanity within
// their maximum.
func applyChange(state *InvestigatorState, sheet content.Investigator, stat string, amount int) {
	switch stat {
	case "clues":
		state.Clues += amount
	case "money":
		state.Money += amount
	case "stamina":
		state.Stamina = min(state.Stamina+amount, sheet.Stamina)
	case "sanity":
		state.Sanity = min(state.Sanity+amount, sheet.Sanity)
	}
}

// skipStreets hands Arkham Encounters over, with an event each, past the
// investigators standing in a street; when none is left, the phase ends.
//
// Rulebook: "Arkham Encounters" - only investigators in a location have an
// encounter.
func skipStreets(loaded content.Content, game Game) (Game, error) {
	for game.Phase == PhaseArkhamEncounters {
		active, ok := game.investigator(game.Active)
		if !ok || !loaded.IsStreet(active.Location) {
			return game, nil
		}
		game.Events = append(slices.Clone(game.Events), investigatorName(loaded, game.Active)+": skipped (no actions)")
		var err error
		if game, err = done(game); err != nil {
			return game, err
		}
	}
	return game, nil
}

func investigatorName(loaded content.Content, id string) string {
	if sheet, ok := loaded.Investigator(id); ok {
		return sheet.Name
	}
	return id
}

// encounter shuffles the active investigator's district deck, draws the top
// card, resolves its entry for the investigator's location, and returns the
// card to the deck. The investigator is then done.
//
// Rulebook: "Arkham Encounters" - the investigator draws an encounter card of
// their district and does what the entry of their location says; the card
// goes back into the deck, which is shuffled.
func encounter(loaded content.Content, game Game) (Game, error) {
	active, _ := game.investigator(game.Active)
	district, ok := loaded.DistrictOf(active.Location)
	if !ok {
		return game, fmt.Errorf("encounter: %q is in no district", active.Location)
	}
	deck := slices.Clone(game.Decks[district.ID])
	game.Decks = maps.Clone(game.Decks)
	for i := len(deck) - 1; i > 0; i-- {
		j := game.randomBelow(i + 1)
		deck[i], deck[j] = deck[j], deck[i]
	}
	game.Decks[district.ID] = deck
	for _, card := range district.Cards {
		if card.ID != deck[0] {
			continue
		}
		for _, entry := range card.Entries {
			if entry.Location == active.Location {
				game.Events = append(slices.Clone(game.Events),
					fmt.Sprintf("%s draws %s: %s", investigatorName(loaded, game.Active), card.ID, entry.Text))
				game = ResolveEntry(loaded, game, game.Active, entry)
			}
		}
	}
	return done(game)
}

// randomBelow returns the next number of the game's seeded generator, from 0
// up to but not including n. The generator is rebuilt from the seed and the
// count of numbers drawn so far, so the Game State alone holds it.
func (g *Game) randomBelow(n int) int {
	source := rand.New(rand.NewPCG(uint64(g.Seed), g.Draws)) //nolint:gosec // deterministic by design (D14)
	g.Draws++
	return source.IntN(n)
}
