package engine

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// ErrUnknownInvestigator is returned when an investigator is not in the game.
var ErrUnknownInvestigator = errors.New("investigator is not in the game")

// ApplyEffects returns the game after the investigator resolves the effects in
// order. Gains and losses change their values (Stamina and Sanity never go above
// the sheet's maximum, nothing goes below 0); a pending effect changes nothing
// and adds an event saying it was not applied. The given game is not changed.
//
// Rulebook: "Arkham Encounters" - Stamina and Sanity cannot exceed the maximum
// printed on the investigator sheet.
func ApplyEffects(loaded content.Content, game Game, id string, effects []content.Effect) (Game, error) {
	return ApplyEffectsWithDice(loaded, nil, game, id, effects)
}

// ApplyEffectsWithDice is ApplyEffects with the dice a check effect rolls.
func ApplyEffectsWithDice(loaded content.Content, dice Dice, game Game, id string, effects []content.Effect) (Game, error) {
	index := indexOf(game, id)
	if index < 0 {
		return game, fmt.Errorf("applying effects: %q: %w", id, ErrUnknownInvestigator)
	}
	sheet, ok := loaded.Investigator(id)
	if !ok {
		return game, fmt.Errorf("applying effects: investigator %q does not exist in the content", id)
	}
	game.Investigators = slices.Clone(game.Investigators)
	game.Events = slices.Clone(game.Events)
	return applyQueue(loaded, dice, game, index, sheet, effects, false)
}

// applyQueue applies the effects in order. A check puts its branch in front of
// the effects still to apply; a failed check the investigator can spend clues
// on stops the queue and waits in Game.Pending. With abilities, a failed check
// that an ability can re-roll waits too.
func applyQueue(loaded content.Content, dice Dice, game Game, index int, sheet content.Investigator, queue []content.Effect, abilities bool) (Game, error) {
	for len(queue) > 0 {
		effect := queue[0]
		queue = queue[1:]
		state := &game.Investigators[index]
		switch effect.Type {
		case content.EffectGain:
			game.Events = appendGain(game.Events, sheet.Name, effect, change(state, sheet, effect.Stat, effect.Amount))
		case content.EffectLose:
			if applyLoss(&game, state, sheet, effect, len(queue) > 0) {
				return game, nil
			}
		case content.EffectPending:
			game.Events = append(game.Events, "effect not implemented yet: "+effect.Text)
		case content.EffectCheck:
			result, err := rollCheckEffect(dice, game, *state, sheet, effect)
			if err != nil {
				return game, err
			}
			game.LastCheck = recordOf(state.ID, effect.Skill, result)
			if holdCheck(loaded, &game, effect, queue, abilities) {
				return game, nil
			}
			queue = slices.Concat(branchOf(effect, result.Passed), queue)
		case content.EffectChoice, content.EffectMove, content.EffectDelay:
			if err := applyPlacement(loaded, &game, index, effect); err != nil {
				return game, err
			}
		default:
			return game, fmt.Errorf("applying effects: unknown effect type %q", effect.Type)
		}
	}
	return game, nil
}

// applyLoss applies a loss and says whether the investigator collapsed, which
// ends the encounter: the rest of the card entry is skipped, whatever is still
// queued or waiting as a choice.
//
// Rulebook: "Knocked Unconscious" and "Driven Insane" - the investigator is
// moved to the hospital or asylum, so the encounter is over.
func applyLoss(game *Game, state *InvestigatorState, sheet content.Investigator, effect content.Effect, effectsLeft bool) bool {
	loss := lossAfterAbility(sheet, effect)
	if prevented := effect.Amount - loss; prevented > 0 {
		game.Events = append(game.Events, fmt.Sprintf("%s: Tough prevents %d Stamina loss", sheet.Name, prevented))
	}
	game.Events = appendChange(game.Events, sheet.Name, effect.Stat, change(state, sheet, effect.Stat, -loss))
	event := collapse(state, sheet, effect.Stat)
	if event == "" {
		return false
	}
	game.Events = append(game.Events, event)
	if effectsLeft || game.Choice != nil {
		game.Events = append(game.Events, sheet.Name+": the rest of the encounter is skipped")
	}
	game.Choice = nil
	return true
}

// lossAfterAbility is the amount an investigator loses of a stat once their
// ability is applied: Tough reduces each Stamina loss, to a minimum of 0.
//
// Rulebook: Michael McGlen's sheet - he reduces all Stamina loss he suffers by 1.
func lossAfterAbility(sheet content.Investigator, effect content.Effect) int {
	if effect.Stat == content.StatStamina && hasRule(sheet, content.AbilityReduceStaminaLoss) {
		return max(effect.Amount-staminaLossReduction, 0)
	}
	return effect.Amount
}

// waitsForPlayer says whether the check just rolled failed and the player can
// still do something about it: spend clues, or with abilities re-roll the
// failed dice.
//
// Rulebook: "Skill Checks" - after rolling, the investigator may spend clue
// tokens; Mandy Thompson's sheet - the failed dice can be rerolled.
func waitsForPlayer(loaded content.Content, game Game, abilities bool) bool {
	if game.LastCheck.Passed {
		return false
	}
	return cluesLeft(game) || (abilities && canReroll(loaded, game))
}

// cluesLeft says whether the investigator of the last check has a clue to spend.
func cluesLeft(game Game) bool {
	index := indexOf(game, game.LastCheck.Investigator)
	return index >= 0 && game.Investigators[index].Clues > 0
}

// canReroll says whether the last check has a die that did not succeed and an
// ability that nobody has spent yet can re-roll it.
func canReroll(loaded content.Content, game Game) bool {
	if !slices.ContainsFunc(game.LastCheck.Dice, func(face int) bool { return face < successFace }) {
		return false
	}
	_, ok := rerollerIndex(loaded, game)
	return ok
}

func branchOf(check content.Effect, passed bool) []content.Effect {
	if passed {
		return check.OnSuccess
	}
	return check.OnFailure
}

func recordOf(id string, skill content.Skill, result CheckResult) *CheckRecord {
	return &CheckRecord{Investigator: id, Skill: skill, Dice: result.Dice, Successes: result.Successes, Passed: result.Passed}
}

func rollCheckEffect(dice Dice, game Game, state InvestigatorState, sheet content.Investigator, effect content.Effect) (CheckResult, error) {
	if dice == nil {
		return CheckResult{}, errors.New("applying effects: a check needs dice")
	}
	skill, err := skillValue(sheet, state, effect.Skill)
	if err != nil {
		return CheckResult{}, fmt.Errorf("applying effects: %w", err)
	}
	return RollCheck(dice, skill, effect.Modifier, effect.Required), nil
}

// change adds delta to a value of the investigator, keeping it between 0 and
// its maximum when it has one. It returns the change that really happened,
// which is 0 when the value was already at its limit.
func change(state *InvestigatorState, sheet content.Investigator, stat content.Stat, delta int) int {
	var value *int
	limit := math.MaxInt
	switch stat {
	case content.StatStamina:
		value, limit = &state.Stamina, sheet.Stamina
	case content.StatSanity:
		value, limit = &state.Sanity, sheet.Sanity
	case content.StatMoney:
		value = &state.Money
	case content.StatClues:
		value = &state.Clues
	default:
		return 0
	}
	before := *value
	*value = min(max(before+delta, 0), limit)
	return *value - before
}

// appendChange adds the event of a change that really happened; a change of 0
// reports nothing.
func appendChange(events []string, name string, stat content.Stat, real int) []string {
	switch {
	case real > 0:
		return append(events, fmt.Sprintf("%s: gain %d %s", name, real, statName(stat)))
	case real < 0:
		return append(events, fmt.Sprintf("%s: lose %d %s", name, -real, statName(stat)))
	}
	return events
}

// appendGain adds the event of a gain: the change that really happened, or that
// the stat is already at its maximum when a gain of Stamina or Sanity changes
// nothing, so the player sees why.
//
// Rulebook: "Stamina and Sanity" - an investigator cannot gain Stamina or
// Sanity above the maximum on their sheet.
func appendGain(events []string, name string, effect content.Effect, real int) []string {
	atMaximum := real == 0 && effect.Amount > 0 && (effect.Stat == content.StatStamina || effect.Stat == content.StatSanity)
	if atMaximum {
		return append(events, fmt.Sprintf("%s: %s already at maximum", name, statName(effect.Stat)))
	}
	return appendChange(events, name, effect.Stat, real)
}

// halves is the divisor of "half their clues".
const halves = 2

// collapse applies the MVP adaptation of being knocked unconscious (Stamina at
// 0) or driven insane (Sanity at 0): the investigator loses half their clues,
// rounded down, the stat is set to 1 and they stay where they are. It returns
// the event, or "" when the stat is not 0.
//
// Rulebook: "Knocked Unconscious" and "Driven Insane". St. Mary's Hospital and
// Arkham Asylum are not on the MVP map, so the move is left out; the caller
// still ends the encounter, as the move to the hospital or asylum would.
func collapse(state *InvestigatorState, sheet content.Investigator, stat content.Stat) string {
	var event string
	switch {
	case stat == content.StatStamina && state.Stamina == 0:
		state.Stamina = 1
		event = sheet.Name + ": knocked unconscious"
	case stat == content.StatSanity && state.Sanity == 0:
		state.Sanity = 1
		event = sheet.Name + ": driven insane"
	default:
		return ""
	}
	state.Clues -= state.Clues / halves
	return event
}

// skillValue is the investigator's value of a skill at their slider positions.
func skillValue(sheet content.Investigator, state InvestigatorState, skill content.Skill) (int, error) {
	if !slices.Contains(content.Skills, skill) {
		return 0, fmt.Errorf("unknown skill %q", skill)
	}
	skills, err := skillsAt(sheet.Sliders, state.Sliders)
	if err != nil {
		return 0, err
	}
	switch skill {
	case content.SkillSpeed:
		return skills.Speed, nil
	case content.SkillSneak:
		return skills.Sneak, nil
	case content.SkillFight:
		return skills.Fight, nil
	case content.SkillWill:
		return skills.Will, nil
	case content.SkillLore:
		return skills.Lore, nil
	default:
		return skills.Luck, nil
	}
}

// choiceActions lists what the player can do about the pending choice: decline
// it, or accept it when the investigator can pay its cost.
func choiceActions(game Game) ([]Action, error) {
	state, err := stateOf(game, game.Choice.Investigator)
	if err != nil {
		return nil, fmt.Errorf("listing choice actions: %w", err)
	}
	actions := []Action{}
	if state.Money >= game.Choice.Cost {
		actions = append(actions, Action{Type: ActionAccept})
	}
	return append(actions, Action{Type: ActionDecline}), nil
}

// resolveChoice settles the pending choice: accepting pays its cost and applies
// the OnAccept effects, declining applies the OnDecline ones. The Action must be
// available.
//
// Rulebook: "Arkham Encounters" - when a card lets you pay for an outcome, you
// may decline; you cannot pay more money than you have.
func resolveChoice(loaded content.Content, game Game, action Action) (Game, error) {
	original := game
	choice := *game.Choice
	game.Choice = nil
	effects := choice.OnDecline
	if action.Type == ActionAccept {
		effects = append([]content.Effect{{Type: content.EffectLose, Stat: content.StatMoney, Amount: choice.Cost}}, choice.OnAccept...)
	}
	dice := &seededDice{seed: game.Seed, rolled: game.Rolls}
	game, err := BeginEffects(loaded, dice, game, choice.Investigator, effects)
	if err != nil {
		return original, err
	}
	game.Rolls = dice.rolled
	if game.Phase == PhaseArkhamEncounters && game.Pending == nil && game.Choice == nil {
		return advanceWhenNobodyEncounters(loaded, game)
	}
	return game, nil
}

// moveTo puts the investigator in the area, which must exist in the content.
func moveTo(loaded content.Content, state *InvestigatorState, area string) error {
	if !slices.ContainsFunc(loaded.Areas(), func(a content.Area) bool { return a.ID == area }) {
		return fmt.Errorf("applying effects: move to %q, which is not an area", area)
	}
	state.Location = area
	return nil
}

// applyPlacement applies an effect that changes where the investigator is, when
// they move, or what the encounter asks of them: a choice, a move or a delay.
func applyPlacement(loaded content.Content, game *Game, index int, effect content.Effect) error {
	state := &game.Investigators[index]
	switch effect.Type {
	case content.EffectChoice:
		game.Choice = &Choice{Investigator: state.ID, Text: effect.Text, Cost: effect.Cost, OnAccept: effect.OnAccept, OnDecline: effect.OnDecline}
	case content.EffectMove:
		return moveTo(loaded, state, effect.To)
	case content.EffectDelay:
		state.Delayed = true
	}
	return nil
}

// holdCheck makes the check just rolled wait in Game.Pending, with the effects
// behind it, when the player can still do something about it. It says whether
// the check waits.
func holdCheck(loaded content.Content, game *Game, check content.Effect, rest []content.Effect, abilities bool) bool {
	if !waitsForPlayer(loaded, *game, abilities) {
		return false
	}
	game.Pending = &PendingCheck{Check: check, Rest: slices.Clone(rest), Abilities: abilities}
	if abilities && canReroll(loaded, *game) {
		game.Events = append(game.Events, investigatorName(loaded, game.LastCheck.Investigator)+": check failed, the failed dice can be re-rolled")
	}
	return true
}
