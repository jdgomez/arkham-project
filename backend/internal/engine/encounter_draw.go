package engine

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// newDecks puts the cards of every district's encounter deck in an order that
// depends only on the seed.
func newDecks(loaded content.Content, seed int64) map[string][]string {
	var districts []string
	for _, location := range loaded.Locations {
		if district := loaded.DistrictOf(location.ID); district != "" && !slices.Contains(districts, district) {
			districts = append(districts, district)
		}
	}
	slices.Sort(districts)
	decks := map[string][]string{}
	for i, district := range districts {
		var ids []string
		for _, card := range loaded.Deck(district) {
			ids = append(ids, card.ID)
		}
		shuffle(ids, rand.New(rand.NewPCG(uint64(seed), uint64(i))))
		decks[district] = ids
	}
	return decks
}

// reshuffleStream keeps the random streams of reshuffles apart from those of the
// first shuffles of each deck.
const reshuffleStream = 1000

func shuffle(ids []string, source *rand.Rand) {
	source.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
}

// nextToEncounter is the first investigator in player order who stands in a
// location and has not drawn an encounter this turn.
func nextToEncounter(loaded content.Content, game Game) (InvestigatorState, bool) {
	id := game.FirstPlayer
	for range game.Investigators {
		state, _ := stateOf(game, id)
		if loaded.DistrictOf(state.Location) != "" && !hasEncountered(game, id) {
			return state, true
		}
		id = nextInvestigator(game, id)
	}
	return InvestigatorState{}, false
}

func hasEncountered(game Game, id string) bool {
	return slices.ContainsFunc(game.Encounters, func(r EncounterRecord) bool {
		return r.Turn == game.Turn && r.Investigator == id
	})
}

// drawEncounterOf has the next investigator in a location draw the top card of
// their district's deck, apply its entry for their location and shuffle the
// card back into the deck. The Action must be available.
//
// Rulebook: "Arkham Encounters" - draw the top card of the deck of your
// location's district and resolve the entry for that location; then shuffle
// the card back into the deck.
func drawEncounterOf(loaded content.Content, game Game) (Game, error) {
	state, ok := nextToEncounter(loaded, game)
	if !ok {
		return game, ErrActionNotAvailable
	}
	district := loaded.DistrictOf(state.Location)
	deck := slices.Clone(game.Decks[district])
	if len(deck) == 0 {
		return game, fmt.Errorf("drawing encounter: the deck of %q is empty", district)
	}
	cardID := deck[0]
	entry := entryFor(loaded, district, cardID, state.Location)
	// The shuffle depends on the seed and on how many encounters came before.
	shuffle(deck, rand.New(rand.NewPCG(uint64(game.Seed), uint64(len(game.Encounters))+reshuffleStream)))
	game.Decks = maps.Clone(game.Decks)
	game.Decks[district] = deck
	game.Encounters = append(slices.Clone(game.Encounters), EncounterRecord{
		Turn: game.Turn, Investigator: state.ID, Location: state.Location, Card: cardID,
	})
	name := state.ID
	if sheet, ok := loaded.Investigator(state.ID); ok {
		name = sheet.Name
	}
	game.Events = append(slices.Clone(game.Events), name+" draws: "+entry.Text)
	game.Events = append(game.Events, plainEffectEvents(name, entry.Effects)...)
	dice := &seededDice{seed: game.Seed, rolled: game.Rolls}
	game, err := BeginEffects(loaded, dice, game, state.ID, entry.Effects)
	if err != nil {
		return game, err
	}
	game.Rolls = dice.rolled
	if game.Choice != nil {
		return game, nil
	}
	return advanceWhenNobodyEncounters(loaded, game), nil
}

// resumeCheckOf settles the check that waits with the game's seeded dice and
// goes on with the encounters.
func resumeCheckOf(loaded content.Content, game Game, useAbility bool) (Game, error) {
	dice := &seededDice{seed: game.Seed, rolled: game.Rolls}
	game, err := ResumeCheck(loaded, dice, game, useAbility)
	if err != nil {
		return game, err
	}
	game.Rolls = dice.rolled
	if game.Pending != nil {
		return game, nil
	}
	return advanceWhenNobodyEncounters(loaded, game), nil
}

// entryFor is what the card says for the location of its district.
func entryFor(loaded content.Content, district, cardID, location string) content.EncounterEntry {
	for _, card := range loaded.Deck(district) {
		if card.ID != cardID {
			continue
		}
		for _, candidate := range card.Entries {
			if candidate.Location == location {
				return candidate
			}
		}
	}
	return content.EncounterEntry{}
}

// plainEffectEvents names the gains and losses of an entry for the view.
func plainEffectEvents(name string, effects []content.Effect) []string {
	var events []string
	for _, effect := range effects {
		switch effect.Type {
		case content.EffectGain:
			events = append(events, fmt.Sprintf("%s: gain %d %s", name, effect.Amount, statName(effect.Stat)))
		case content.EffectLose:
			events = append(events, fmt.Sprintf("%s: lose %d %s", name, effect.Amount, statName(effect.Stat)))
		}
	}
	return events
}

// spendClueOf runs a clue Action on the pending check with the game's seeded
// dice; once the check is settled during Arkham Encounters, the phase goes on
// if nobody is left to draw.
func spendClueOf(loaded content.Content, game Game, step func(content.Content, Dice, Game) (Game, error)) (Game, error) {
	dice := &seededDice{seed: game.Seed, rolled: game.Rolls}
	game, err := step(loaded, dice, game)
	if err != nil {
		return game, err
	}
	game.Rolls = dice.rolled
	if game.Pending != nil || game.Choice != nil || game.Phase != PhaseArkhamEncounters {
		return game, nil
	}
	return advanceWhenNobodyEncounters(loaded, game), nil
}

// advanceWhenNobodyEncounters moves on to Other World Encounters once nobody is
// left to draw an encounter, with no End phase Action.
//
// Rulebook: "Turn Sequence" - each phase is resolved investigator by
// investigator; the next phase begins after the last one.
func advanceWhenNobodyEncounters(loaded content.Content, game Game) Game {
	if _, ok := nextToEncounter(loaded, game); ok || game.Pending != nil || game.Choice != nil {
		return game
	}
	game.Phase = PhaseOtherWorldEncounters
	return game
}

// statName is how an event names a value: "Sanity", "Stamina", "Clues", "$".
func statName(stat content.Stat) string {
	switch stat {
	case content.StatSanity:
		return "Sanity"
	case content.StatStamina:
		return "Stamina"
	case content.StatClues:
		return "Clues"
	case content.StatMoney:
		return "Money"
	}
	return string(stat)
}

// rollStream keeps the random streams of dice apart from those of the decks.
const rollStream = 2000

// seededDice rolls the same faces on every run of a game: each die depends only
// on the seed and on how many dice the game has rolled before.
type seededDice struct {
	seed   int64
	rolled int
}

// Roll returns the next die of the game, from 1 to 6.
func (d *seededDice) Roll() int {
	source := rand.New(rand.NewPCG(uint64(d.seed), uint64(d.rolled)+rollStream))
	d.rolled++
	return source.IntN(diceFaces) + 1
}

const diceFaces = 6
