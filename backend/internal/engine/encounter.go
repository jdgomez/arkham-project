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
	return ResolveEntryWith(loaded, game, investigator, entry, nil)
}

// Dice is the randomness source of the engine: it returns count die faces,
// each from 1 to 6. Rule tests give fixed faces; nil means the game's seeded
// generator.
type Dice func(count int) []int

// ResolveEntryWith is ResolveEntry rolling the dice of its checks with the
// given source.
func ResolveEntryWith(loaded content.Content, game Game, investigator string, entry content.Entry, dice Dice) Game {
	index := slices.IndexFunc(game.Investigators, func(i InvestigatorState) bool { return i.ID == investigator })
	sheet, known := loaded.Investigator(investigator)
	if index < 0 || !known {
		return game
	}
	game.Investigators = slices.Clone(game.Investigators)
	game.Events = slices.Clone(game.Events)
	applyEffects(&game, sheet, index, entry.Effects, dice)
	return game
}

// dieFaces is the number of faces of a die; a 5 or a 6 is a success.
const (
	dieFaces         = 6
	successThreshold = 5
)

// rollDice rolls count dice with the source, or with the game's seeded
// generator when the source is nil.
func rollDice(game *Game, dice Dice, count int) []int {
	if dice != nil {
		return dice(count)
	}
	faces := make([]int, count)
	for i := range faces {
		faces[i] = game.randomBelow(dieFaces) + 1
	}
	return faces
}

// applyEffects applies the effects in order. A failed check the investigator
// can still rescue with clues stops the run: the check and the effects after
// it wait in game.PendingCheck.
func applyEffects(game *Game, sheet content.Investigator, index int, effects []content.Effect, dice Dice) {
	queue := slices.Clone(effects)
	for len(queue) > 0 {
		effect := queue[0]
		queue = queue[1:]
		switch effect.Type {
		case "pending":
			game.Events = append(game.Events, "effect not implemented yet: "+effect.Text)
		case "check":
			rollCheck(game, sheet, index, effect, dice)
			if !game.LastRoll.Passed && (game.Investigators[index].Clues > 0 || canReroll(*game)) {
				game.PendingCheck = &PendingCheck{Check: effect, Then: queue}
				return
			}
			queue = slices.Concat(checkBranch(effect, game.LastRoll.Passed), queue)
		case "choice":
			game.PendingChoice = &PendingChoice{Choice: effect, Then: queue}
			return
		case "move":
			game.Investigators[index].Location = effect.To
		default:
			applyChange(&game.Investigators[index], sheet, effect.Stat, signedAmount(sheet, effect))
			collapse(game, sheet, index)
		}
	}
}

// collapse handles an investigator who reached 0 Stamina or 0 Sanity: they
// lose half their clues (rounded down), the stat goes back to 1 and they stay
// where they are.
//
// Rulebook: "Knocked Unconscious" and "Driven Insane" - the investigator loses
// half their clue tokens, and their Stamina or Sanity is set to 1.
func collapse(game *Game, sheet content.Investigator, index int) {
	state := &game.Investigators[index]
	var cause string
	switch {
	case state.Stamina <= 0:
		state.Stamina, cause = 1, "knocked unconscious"
	case state.Sanity <= 0:
		state.Sanity, cause = 1, "driven insane"
	default:
		return
	}
	state.Clues -= state.Clues / collapseClueDivisor
	game.Events = append(game.Events, sheet.Name+": "+cause)
}

// continueChoice resolves a pending choice: accepting pays its cost and
// applies the accept branch, declining applies the decline branch.
//
// Rulebook: "Arkham Encounters" - the investigator may pay what the card asks;
// otherwise they suffer what it says instead.
func continueChoice(loaded content.Content, game Game, action Action, dice Dice) (Game, error) {
	index := slices.IndexFunc(game.Investigators, func(i InvestigatorState) bool { return i.ID == game.Active })
	sheet, known := loaded.Investigator(game.Active)
	if index < 0 || !known {
		return game, fmt.Errorf("continuing choice: investigator %q does not exist", game.Active)
	}
	game.Investigators = slices.Clone(game.Investigators)
	game.Events = slices.Clone(game.Events)
	pending := *game.PendingChoice
	game.PendingChoice = nil
	branch := pending.Choice.Decline
	if action.Type == ActionAccept {
		game.Investigators[index].Money -= pending.Choice.Amount
		branch = pending.Choice.Accept
	}
	applyEffects(&game, sheet, index, slices.Concat(branch, pending.Then), dice)
	if game.waiting() {
		return game, nil
	}
	return done(game)
}

// waiting says whether the game waits for the player to settle a check or a
// choice before the encounter can end.
func (g Game) waiting() bool { return g.PendingCheck != nil || g.PendingChoice != nil }

// signedAmount is the change a gain or lose effect makes; Michael's Tough
// reduces each Stamina loss by 1, to a minimum of 0.
//
// Rulebook: Michael McGlen - reduces all Stamina losses he suffers by 1.
func signedAmount(sheet content.Investigator, effect content.Effect) int {
	if effect.Type != "lose" {
		return effect.Amount
	}
	if effect.Stat == "stamina" && sheet.ID == michaelID {
		return -max(effect.Amount-toughReduction, 0)
	}
	return -effect.Amount
}

func checkBranch(check content.Effect, passed bool) []content.Effect {
	if passed {
		return check.Pass
	}
	return check.Fail
}

// rollCheck rolls the skill plus the modifier in dice and records the roll.
//
// Rulebook: "Skill Checks" - each 5 or 6 is a success; with 0 or fewer dice
// the check fails.
func rollCheck(game *Game, sheet content.Investigator, index int, effect content.Effect, dice Dice) {
	count := skillValue(skillsOf(sheet.Sliders, game.Investigators[index].Sliders), effect.Skill) + effect.Modifier
	faces := []int{}
	if count > 0 {
		faces = rollDice(game, dice, count)
	}
	game.LastRoll = scoreRoll(effect, effect.Skill, faces)
}

func scoreRoll(check content.Effect, skill string, faces []int) *LastRoll {
	successes := 0
	for _, face := range faces {
		if face >= successThreshold {
			successes++
		}
	}
	return &LastRoll{Skill: skill, Dice: faces, Successes: successes, Passed: len(faces) > 0 && successes >= check.Required}
}

// continueCheck resolves a pending check: spending a clue rolls one more die;
// the check ends when it passes, the clues run out or the player keeps the
// roll. The investigator is then done with their encounter.
//
// Rulebook: "Skill Checks" - after rolling, an investigator may spend clue
// tokens to roll one extra die each.
func continueCheck(loaded content.Content, game Game, action Action, dice Dice) (Game, error) {
	index := slices.IndexFunc(game.Investigators, func(i InvestigatorState) bool { return i.ID == game.Active })
	sheet, known := loaded.Investigator(game.Active)
	if index < 0 || !known {
		return game, fmt.Errorf("continuing check: investigator %q does not exist", game.Active)
	}
	game.Investigators = slices.Clone(game.Investigators)
	game.Events = slices.Clone(game.Events)
	pending := *game.PendingCheck
	switch action.Type {
	case ActionSpendClue:
		game.Investigators[index].Clues--
		faces := append(slices.Clone(game.LastRoll.Dice), rollDice(&game, dice, 1)...)
		game.LastRoll = scoreRoll(pending.Check, pending.Check.Skill, faces)
	case ActionReroll:
		game.AbilityUsed = append(slices.Clone(game.AbilityUsed), mandyID)
		faces := slices.DeleteFunc(slices.Clone(game.LastRoll.Dice), func(face int) bool { return face < successThreshold })
		failed := len(game.LastRoll.Dice) - len(faces)
		game.LastRoll = scoreRoll(pending.Check, pending.Check.Skill, append(faces, rollDice(&game, dice, failed)...))
	}
	if action.Type != ActionKeepRoll && !game.LastRoll.Passed && (game.Investigators[index].Clues > 0 || canReroll(game)) {
		return game, nil
	}
	game.PendingCheck = nil
	applyEffects(&game, sheet, index, slices.Concat(checkBranch(pending.Check, game.LastRoll.Passed), pending.Then), dice)
	if game.waiting() {
		return game, nil
	}
	return done(game)
}

// The investigators whose sheet abilities the engine applies.
const (
	mandyID   = "mandy-thompson"
	michaelID = "michael-mcglen"
	// toughReduction is how much Michael's Tough cuts each Stamina loss.
	toughReduction = 1
	// collapseClueDivisor: a collapsed investigator loses 1/2 of their clues.
	collapseClueDivisor = 2
)

// canReroll says whether Mandy's Investigation can be used on the last roll:
// she is in the game, has not used it this turn, and some die did not succeed.
//
// Rulebook: Mandy Thompson - once per turn, after a skill check, re-roll all
// dice that did not succeed.
func canReroll(game Game) bool {
	if _, ok := game.investigator(mandyID); !ok || slices.Contains(game.AbilityUsed, mandyID) || game.LastRoll == nil {
		return false
	}
	return slices.ContainsFunc(game.LastRoll.Dice, func(face int) bool { return face < successThreshold })
}

func skillValue(skills SkillsView, skill string) int {
	switch skill {
	case "speed":
		return skills.Speed
	case "sneak":
		return skills.Sneak
	case "fight":
		return skills.Fight
	case "will":
		return skills.Will
	case "lore":
		return skills.Lore
	}
	return skills.Luck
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

// skipDelayed hands Movement over, with an event each, past the Delayed
// investigators, who recover.
//
// Rulebook: "Delayed" - a Delayed investigator skips their next Movement and
// then stands up again.
func skipDelayed(loaded content.Content, game Game) (Game, error) {
	for game.Phase == PhaseMovement {
		active, ok := game.investigator(game.Active)
		if !ok || !active.Delayed {
			return game, nil
		}
		game.Investigators = slices.Clone(game.Investigators)
		for i := range game.Investigators {
			if game.Investigators[i].ID == game.Active {
				game.Investigators[i].Delayed = false
			}
		}
		game.Events = append(slices.Clone(game.Events), investigatorName(loaded, game.Active)+": skipped (delayed)")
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
func encounter(loaded content.Content, game Game, dice Dice) (Game, error) {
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
				game = ResolveEntryWith(loaded, game, game.Active, entry, dice)
			}
		}
	}
	if game.waiting() {
		return game, nil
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
