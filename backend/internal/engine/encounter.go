package engine

import (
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
