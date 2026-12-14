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
	// FirstPlayer is the id of the investigator who acts first in each phase.
	FirstPlayer string `json:"firstPlayer"`
	// Active is the id of the investigator who decides now, in the phases
	// resolved investigator by investigator.
	Active string `json:"active"`
	// FocusSpent is the Focus the active investigator has spent this Upkeep.
	FocusSpent int `json:"focusSpent"`
	// MovementSpent is the movement points the active investigator has spent
	// this Movement.
	MovementSpent int `json:"movementSpent"`
	// Events are the recent happenings the player is told about.
	Events []string `json:"events,omitempty"`
	// Draws counts the random numbers taken so far from the generator seeded
	// by Seed, which all randomness comes from.
	Draws uint64 `json:"draws"`
	// LastRoll is the latest skill check rolled, nil before any.
	LastRoll *LastRoll `json:"lastRoll,omitempty"`
	// PendingCheck is a failed check waiting for the player to spend clues or
	// keep the roll, nil when none.
	PendingCheck *PendingCheck `json:"pendingCheck,omitempty"`
	// PendingChoice is a choice waiting for the player to accept or decline,
	// nil when none.
	PendingChoice *PendingChoice `json:"pendingChoice,omitempty"`
	// AbilityUsed lists the investigators whose once-per-turn ability is spent
	// this turn.
	AbilityUsed []string `json:"abilityUsed,omitempty"`
	// Decks holds, per district id, the order of its encounter cards.
	Decks map[string][]string `json:"decks,omitempty"`
}

// InvestigatorState is what changes about an investigator during play. The
// investigator's content is referenced by id.
type InvestigatorState struct {
	ID       string `json:"id"`
	Location string `json:"location"`
	Sanity   int    `json:"sanity"`
	Stamina  int    `json:"stamina"`
	Money    int    `json:"money"`
	Clues    int    `json:"clues"`
	// Delayed investigators skip their next Movement, then recover.
	Delayed bool `json:"delayed,omitempty"`
	// Focus is the sheet's Focus: how many slider steps fit in one Upkeep.
	Focus int `json:"focus"`
	// Sliders are the current positions of the sheet's slider pairs.
	Sliders SliderPositions `json:"sliders"`
}

// SliderPositions holds the position, from 0 (first) to 3 (last), of each
// slider pair of the sheet. Each pair moves together, so one position drives
// both skills of the pair.
type SliderPositions struct {
	SpeedSneak int `json:"speedSneak"`
	FightWill  int `json:"fightWill"`
	LoreLuck   int `json:"loreLuck"`
}

// lastSliderPosition is the last of the 4 positions of a slider pair.
const lastSliderPosition = 3

func (g Game) investigator(id string) (InvestigatorState, bool) {
	for _, state := range g.Investigators {
		if state.ID == id {
			return state, true
		}
	}
	return InvestigatorState{}, false
}

func (s *SliderPositions) position(slider Slider) *int {
	switch slider {
	case SliderFightWill:
		return &s.FightWill
	case SliderLoreLuck:
		return &s.LoreLuck
	}
	return &s.SpeedSneak
}

// LastRoll is the latest skill check: the faces rolled and how it ended.
type LastRoll struct {
	Skill     string `json:"skill"`
	Dice      []int  `json:"dice"`
	Successes int    `json:"successes"`
	Passed    bool   `json:"passed"`
}

// PendingCheck is a failed check that the active investigator may still
// rescue with clues. Then holds the effects to apply after the check.
type PendingCheck struct {
	Check content.Effect
	Then  []content.Effect
}

// PendingChoice is a choice the active investigator must accept or decline.
// Then holds the effects to apply after it.
type PendingChoice struct {
	Choice content.Effect
	Then   []content.Effect
}
