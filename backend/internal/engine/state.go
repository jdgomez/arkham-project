// Package engine holds the rules of the game. It knows nothing about HTTP,
// files or databases: it takes a game state and returns a new one.
package engine

import "github.com/jdgomez/arkham-project/backend/internal/content"

// Phase is one step of a turn.
type Phase string

// The phases of a turn, in play order.
//
// Rulebook: "Turn Sequence" - Upkeep, Movement, Arkham Encounters, Other World
// Encounters, Mythos.
const (
	PhaseUpkeep               Phase = "Upkeep"
	PhaseMovement             Phase = "Movement"
	PhaseArkhamEncounters     Phase = "Arkham Encounters"
	PhaseOtherWorldEncounters Phase = "Other World Encounters"
	PhaseMythos               Phase = "Mythos"
)

// Game is everything that changes during play. Content (the map, cards) is
// referenced by id and never copied here.
type Game struct {
	Seed          int64               `json:"seed"`
	Turn          int                 `json:"turn"`
	Phase         Phase               `json:"phase"`
	Investigators []InvestigatorState `json:"investigators"`
	AncientOne    string              `json:"ancientOne"`
	FirstPlayer   string              `json:"firstPlayer"`
	Active        string              `json:"active"`
	Events        []string            `json:"events"`
	// LastCheck is the last skill check rolled; it stays until the next check replaces it.
	LastCheck *CheckRecord `json:"lastCheck"`
	// Pending is the failed check the player may still spend clues on or use an ability on.
	Pending *PendingCheck `json:"pending"`
	// Rolls counts the dice rolled so far, so the seed gives each die its face.
	Rolls int `json:"rolls"`
	// Choice is the choice an encounter offers the player, until they decide.
	Choice *Choice `json:"choice"`
	// Decks holds the cards of each district's encounter deck, top card first.
	Decks map[string][]string `json:"decks"`
	// Encounters is every encounter resolved so far, in order.
	Encounters []EncounterRecord `json:"encounters"`
}

// Choice is a choice an encounter offers an investigator: they may pay Cost
// money for the OnAccept effects, or decline and get the OnDecline ones.
type Choice struct {
	Investigator string           `json:"investigator"`
	Text         string           `json:"text"`
	Cost         int              `json:"cost"`
	OnAccept     []content.Effect `json:"onAccept"`
	OnDecline    []content.Effect `json:"onDecline"`
}

// EncounterRecord says which card an investigator drew in an encounter.
type EncounterRecord struct {
	Turn         int    `json:"turn"`
	Investigator string `json:"investigator"`
	Location     string `json:"location"`
	Card         string `json:"card"`
}

// InvestigatorState is what changes about an investigator during play. The
// investigator's content is referenced by id.
type InvestigatorState struct {
	ID         string         `json:"id"`
	Location   string         `json:"location"`
	Sanity     int            `json:"sanity"`
	Stamina    int            `json:"stamina"`
	Money      int            `json:"money"`
	Clues      int            `json:"clues"`
	Sliders    SliderSettings `json:"sliders"`
	Focus      int            `json:"focus"`
	FocusSpent int            `json:"focusSpent"`
	MovesSpent int            `json:"movesSpent"`
	// Delayed investigators skip their next Movement.
	Delayed bool `json:"delayed"`
	// AbilityUsedTurn is the turn the investigator last used a once-per-turn
	// ability; 0 means never.
	AbilityUsedTurn int `json:"abilityUsedTurn"`
}

// SliderSettings is the position of each slider pair, counted from 0 (the first
// position on the sheet).
type SliderSettings struct {
	SpeedSneak int `json:"speedSneak"`
	FightWill  int `json:"fightWill"`
	LoreLuck   int `json:"loreLuck"`
}
