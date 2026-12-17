# Codebase review - milestones A and B

Audit of the whole repository at the end of milestone B, on branch `docs/codebase-review` (base `main` at `71852b2`). It changes no code: every finding is a proposal for the owner. Proposals respect the decision record (`docs/architecture.md`, D1-D23); where a decision seems to cost more than it gives, the finding has the category `decision-review` instead of proposing to break it.

Each finding has an ID, a title, a category, its locations as `file:line` (all verified at the reviewed commit), the evidence, the proposed change, its benefit, risk and effort (S/M/L), and a priority: **P1** must, **P2** should, **P3** could. Style that a linter already enforces (D7) is not reported.

## Executive summary

_Pending: written by the cross-cutting pass (area 9), together with the top 10._

## Area 1 - backend/internal/engine: game state, phases, turn flow

Scope: `state.go`, `setup.go`, `action.go`, `upkeep.go`, `movement.go`, `view.go`, `dice.go`, and the turn-flow half of `encounter_draw.go` (deck order, the draw, the dice plumbing and the automatic phase advance). The effects, checks, abilities and choices themselves are area 2, which continues the `ENG-` numbering.

Overall the turn flow is small, readable and well commented with rulebook citations. The findings cluster around three themes: the randomness scheme of D14 has one real stream collision and two seams, the copy-on-write and "advance unless paused" logic is repeated by hand in each step, and phase transitions are made in two different ways.

### ENG-01 - Reshuffle streams collide with dice streams after 1000 encounters

- **Category:** correctness, decision-review
- **Locations:** `backend/internal/engine/encounter_draw.go:36`, `backend/internal/engine/encounter_draw.go:89`, `backend/internal/engine/encounter_draw.go:193`, `backend/internal/engine/encounter_draw.go:212`
- **Evidence:** reshuffles use stream `len(game.Encounters) + reshuffleStream` (1000) and dice use `rolled + rollStream` (2000). Once 1000 encounters have been drawn, the next reshuffle uses stream 2000, the same `PCG(seed, 2000)` as the first die of the game. D14 promises that "dice, decks and reshuffles never share a stream"; the ranges are only disjoint while a counter stays below the next range's base, and nothing checks it.
- **Proposed change:** give each kind of stream its own non-overlapping space, e.g. put the kind in the high bits of the stream number (`kind<<56 | counter`), with named constants for the three kinds next to each other, and a unit test that the three stream functions never return the same number for counters in a large range. Update the D14 text with the new scheme.
- **Benefit:** the D14 invariant holds for any game length, not only short ones; the scheme becomes self-evident instead of relying on magic offsets.
- **Risk:** it changes every die and shuffle, so scenario tests need their expected values re-derived. Saved games are not written to disk yet (`backend/internal/games/memory.go:26` is an in-memory store), so this is the cheapest moment to change the save format; it gets more expensive once D14 saves exist.
- **Effort:** S
- **Priority:** P2

### ENG-02 - Two dice seams: the `Dice` interface and a patched package variable

- **Category:** refactor, decision-review
- **Locations:** `backend/internal/engine/dice.go:7`, `backend/internal/engine/encounter_draw.go:211`, `backend/internal/engine/export_test.go:14-16`, `backend/internal/engine/ability.go:44`, `backend/internal/engine/ability.go:67`, `backend/internal/engine/check.go:71`, `backend/internal/engine/check.go:99`
- **Evidence:** D17 asks for "an injectable seam". The engine has two: the exported `Dice` interface taken by `BeginEffects`, `ResumeCheck`, `SpendClue` and `StopSpending`, and the package-level `var faceOf` that `export_test.go` overwrites to drive `Apply`. The four exported functions have no caller outside the engine package (only `action_test.go` and `ability_test.go` use them), so the public API of the engine has two entry points to the same rules, one of which bypasses the availability check of `Apply`. The global `faceOf` also forbids `t.Parallel()` in every test that replaces it.
- **Proposed change:** keep one seam. Either let `Apply` take its dice from a value (e.g. an unexported `applyWith(loaded, game, action, dice)` that `Apply` calls with the seeded dice and tests call with fixed dice), and make the four dice-taking functions unexported; or keep `faceOf` and unexport the four functions. Question for the owner: which seam should D17 name?
- **Benefit:** one public entry point (`Apply`) guarded by `AvailableActions`; no mutable package state; tests can run in parallel.
- **Risk:** the tests that call the exported functions directly must go through the chosen seam; their setup changes but not their assertions.
- **Effort:** M
- **Priority:** P2

### ENG-03 - Seeded-dice plumbing and "advance unless paused" repeated with diverging guards

- **Category:** duplication, hidden coupling
- **Locations:** `backend/internal/engine/encounter_draw.go:97-106`, `backend/internal/engine/encounter_draw.go:111-121`, `backend/internal/engine/encounter_draw.go:142-153`, `backend/internal/engine/encounter_draw.go:168-175`
- **Evidence:** `drawEncounterOf`, `resumeCheckOf` and `spendClueOf` each build `&seededDice{seed: game.Seed, rolled: game.Rolls}`, call a step, copy `dice.rolled` back to `game.Rolls`, then decide whether to call `advanceWhenNobodyEncounters`. The guards differ: `drawEncounterOf` checks only `game.Choice`, `resumeCheckOf` only `game.Pending`, `spendClueOf` checks `Pending`, `Choice` and `game.Phase != PhaseArkhamEncounters`, while `advanceWhenNobodyEncounters` itself already returns early on `Pending` or `Choice`. Only `spendClueOf` guards the phase, so a check pause resumed with an ability outside Arkham Encounters (e.g. a future Other World check) would jump the game to `PhaseOtherWorldEncounters` from wherever it was.
- **Proposed change:** one helper that runs a step with the game's seeded dice and stores the roll count back (`withSeededDice(game, func(Dice, Game) (Game, error))`), and move the phase guard into `advanceWhenNobodyEncounters` so callers call it unconditionally.
- **Benefit:** three near-identical functions shrink to one line each; the rule "advance only from Arkham Encounters, and only when nothing waits" lives in one place.
- **Risk:** low; existing encounter and clue tests cover the paths.
- **Effort:** S
- **Priority:** P2

### ENG-04 - Phase transitions are made in two different ways

- **Category:** consistency, latent bug
- **Locations:** `backend/internal/engine/action.go:83-89`, `backend/internal/engine/action.go:168-184`, `backend/internal/engine/upkeep.go:59-67`, `backend/internal/engine/movement.go:111-117`, `backend/internal/engine/encounter_draw.go:173`
- **Evidence:** `endPhase` walks the `phaseOrder` table and runs a begin hook only for Upkeep (`beginUpkeep`). The other transitions set `game.Phase` directly and run their own setup: `finishUpkeepOf` sets Movement and calls `beginMovement`, `passMovementTo` sets Arkham Encounters and calls `skipStreets` and `advanceWhenNobodyEncounters`, `advanceWhenNobodyEncounters` sets Other World Encounters. If `endPhase` ever enters Movement or Arkham Encounters, it skips `beginMovement` (no `MovesSpent` reset, no Delayed skip) and `skipStreets`. Today that path is reachable only with no investigators (End phase is offered in Upkeep and Movement only when `Active == ""`, `action.go:101-106`), so the bug is latent.
- **Proposed change:** one `enterPhase(loaded, game, phase)` with a switch that runs each phase's begin hook (Upkeep: `beginUpkeep`; Movement: `beginMovement`; Arkham Encounters: `skipStreets` plus the automatic advance), used by `endPhase` and by every per-phase finisher.
- **Benefit:** no path can enter a phase without its setup; adding the Other World and Mythos phases of later milestones means adding one case.
- **Risk:** low; the turn-flow tests and the scenario test cover the order of phases.
- **Effort:** M
- **Priority:** P2

### ENG-05 - `step` sends any unknown action type to `endPhase`

- **Category:** error handling
- **Locations:** `backend/internal/engine/action.go:139-162`
- **Evidence:** `default: return endPhase(game)`. Only `ActionEndPhase` should reach it, and `Apply` checks availability first, but a new action type added to `AvailableActions` and forgotten in `step` would silently end the phase instead of failing.
- **Proposed change:** an explicit `case ActionEndPhase:` and a `default` that returns an error naming the unhandled type.
- **Benefit:** a forgotten case fails loudly in the first test that applies the new action.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENG-06 - Player-order traversal written three times

- **Category:** duplication
- **Locations:** `backend/internal/engine/movement.go:93-110`, `backend/internal/engine/movement.go:132-146`, `backend/internal/engine/encounter_draw.go:46-56`, `backend/internal/engine/upkeep.go:84-90`
- **Evidence:** `skipStreets` and `nextToEncounter` both do `id := game.FirstPlayer; for range game.Investigators { stateOf(game, id) ...; id = nextInvestigator(game, id) }`, and `passMovementTo` walks the same order with its own loop. Each step of each loop calls `indexOf` twice (through `stateOf` and `nextInvestigator`) to find a position it already had.
- **Proposed change:** a `playerOrder(game) []InvestigatorState` (or `[]int` of indexes) starting at the first player, used by the three loops.
- **Benefit:** the rule "in player order starting with the first player" (cited in three comments) is implemented once; the loops lose their error paths for ids that cannot be missing.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### ENG-07 - Copy-on-write is done by hand in every step

- **Category:** needless mutability risk, duplication
- **Locations:** `backend/internal/engine/action.go:120-136`, `backend/internal/engine/movement.go:57`, `backend/internal/engine/movement.go:76`, `backend/internal/engine/movement.go:92`, `backend/internal/engine/movement.go:106`, `backend/internal/engine/movement.go:131`, `backend/internal/engine/upkeep.go:43`, `backend/internal/engine/upkeep.go:74`, `backend/internal/engine/encounter_draw.go:82`, `backend/internal/engine/encounter_draw.go:90-96`
- **Evidence:** the production engine files call `slices.Clone`/`maps.Clone` 24 times (ability 5, check 5, movement 5, encounter_draw 4, encounter 3, upkeep 2) to keep `Apply`'s promise that "the given game is not changed". `passMovementTo` clones `Investigators` inside its loop on every skipped investigator (`movement.go:106`), and the `Events` clones are redundant on the `Apply` path because `Apply` already sets `game.Events = nil` (`action.go:131`). A forgotten clone silently mutates the caller's game; `apply_no_mutation_test.go` guards only the paths it exercises.
- **Proposed change:** a `func (g Game) clone() Game` in `state.go` that deep-copies the slices, maps and pointer fields (`Investigators`, `Events`, `Decks`, `Encounters`, `LastCheck`, `Pending`, `Choice`), called once at the top of `Apply`; the step functions then mutate their copy freely. This pairs with ENG-02 (no exported function bypasses `Apply`).
- **Benefit:** the immutability guarantee is one function instead of a convention every new step must remember; the step code loses its noise.
- **Risk:** a shallow copy of `Pending`/`Choice` would reintroduce aliasing; the clone needs its own test (mutating the clone leaves the original equal).
- **Effort:** M
- **Priority:** P2

### ENG-08 - Focus has two sources of truth

- **Category:** data duplication, question for the owner
- **Locations:** `backend/internal/engine/state.go:75`, `backend/internal/engine/setup.go:34`, `backend/internal/engine/upkeep.go:24`, `backend/internal/engine/view.go:103`, `backend/internal/engine/view.go:106`
- **Evidence:** `NewGame` copies the sheet's Focus into `InvestigatorState.Focus`, which nothing ever changes. `upkeepActions` reads the state copy, while the view shows `Focus: investigator.Focus` from the sheet and computes `FocusLeft: state.Focus - state.FocusSpent` from the state copy. Movement has a helper for its points left (`movesLeft`); Focus does not.
- **Proposed change:** if Focus never changes during play, drop `InvestigatorState.Focus` and read the sheet through a `focusLeft(loaded, state)` helper used by both upkeep and the view. If later milestones will change it (items, effects), say so in the field's comment and make the view read the state. Question for the owner: is Focus expected to change during play?
- **Benefit:** one source of truth, and the state stops carrying values derived from content.
- **Risk:** low; touches the generated TypeScript types only if the field is dropped from `Game` (it is not in the view).
- **Effort:** S
- **Priority:** P3

### ENG-09 - A missing investigator sheet is handled two ways

- **Category:** consistency, error handling
- **Locations:** `backend/internal/engine/encounter_draw.go:95`, `backend/internal/engine/encounter_draw.go:156-161`, `backend/internal/engine/movement.go:16-19`, `backend/internal/engine/movement.go:102-105`, `backend/internal/engine/movement.go:139-142`, `backend/internal/engine/view.go:87-90`
- **Evidence:** `nameOf` falls back to the id when the content lacks the sheet, so `drawEncounterOf` carries on; `movesLeft`, `passMovementTo`, `skipStreets` and `investigatorsOf` fail instead, each with its own hand-written `"investigator %q does not exist"` message and no sentinel error (unlike `ErrUnknownInvestigator` for the game state).
- **Proposed change:** pick one policy. Preferred: check once that every investigator of the game has a sheet (in `NewGame`, and in `Apply`/`ViewOf` for a loaded game), then use a `sheetOf` helper that cannot fail in the rules; otherwise a single `sheetOf(loaded, id) (content.Investigator, error)` wrapping a sentinel `ErrUnknownSheet`.
- **Benefit:** fewer error branches in rule code, one message, and callers can tell a content mismatch from a state mismatch with `errors.Is`.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### ENG-10 - The demo game hardcodes a content id and lives in the rules package

- **Category:** leaky boundary
- **Locations:** `backend/internal/engine/setup.go:9-16`, `backend/internal/engine/setup.go:44-46`, `backend/internal/games/demo.go:12-17`
- **Evidence:** `const demoAncientOne = "azathoth"`, `demoSeed` and `DemoGameID` are server start-up configuration, not rules, yet they sit in the engine. The project review rules say "No game content hardcoded in Go or TypeScript" (D13); a content id in Go breaks silently (only at run time) if the YAML id changes.
- **Proposed change:** move `DemoGameID`, the demo seed and the Ancient One choice to `internal/games` (which already owns `demo.go`), or pick the Ancient One from the loaded content (e.g. the first one); keep `NewGame` as the engine's only setup entry point.
- **Benefit:** the engine holds only rules; the demo setup is next to the code that uses it.
- **Risk:** tests that call `engine.DemoGame` need the new location; mechanical.
- **Effort:** S
- **Priority:** P3

### ENG-11 - Shared helpers live in phase files

- **Category:** cohesion
- **Locations:** `backend/internal/engine/upkeep.go:82-119`, `backend/internal/engine/encounter_draw.go:34-40`, `backend/internal/engine/encounter_draw.go:155-216`, `backend/internal/engine/dice.go:1-8`
- **Evidence:** `nextInvestigator`, `indexOf`, `stateOf` and `sliderPosition`, used by every phase, live in `upkeep.go`. The randomness scheme of D14 is split: the `Dice` interface is in `dice.go`, while `seededDice`, `faceOf`, `diceFaces`, `rollStream`, `reshuffleStream` and `shuffle` are in `encounter_draw.go`, together with `nameOf` and `statName` (the latter used for effect events). D14 points readers to `encounter_draw.go` for the scheme.
- **Proposed change:** move the game-state helpers to `state.go`, everything random (dice, streams, shuffle) to `dice.go` (or `random.go`), `statName` next to the effects it names, and update D14's pointer.
- **Benefit:** each file reads as one thing; the save-format-critical randomness scheme is in one short file.
- **Risk:** none (moves only).
- **Effort:** S
- **Priority:** P3

### ENG-12 - Action types: scattered declarations, stale comments, labels used as wire ids

- **Category:** consistency, stale comments, question for the owner
- **Locations:** `backend/internal/engine/action.go:13-46`, `backend/internal/engine/action.go:67-68`, `backend/internal/engine/ability.go:13-16`, `frontend/src/ActionList.svelte:29`
- **Evidence:** each `ActionType` is its own `const` declaration, ten in `action.go` and two more in `ability.go`, while `Phase`, `Slider` and `Direction` use one const block each. The comment on `ActionEndPhase` says it "is provisional: each phase gets its own Actions from milestone (b) on"; milestone B is done and End phase still drives Other World Encounters and Mythos. The `Action` comment says "Slider and Direction are only used by ActionShiftSlider" and does not mention `To` (used by `ActionMove`). The action type values are display text ("Draw encounter", "Stop spending clues") and the front end renders them as button labels (`return action.type;`), so rewording a button changes the wire contract and, once D14 saves exist, breaks every saved action log.
- **Proposed change:** one const block for all action types; fix the two comments; and decide whether action types become stable slugs (`draw-encounter`) with the label chosen by the front end. Question for the owner: should the D14 action log depend on button wording?
- **Benefit:** the full action vocabulary is visible in one place; save files stop depending on UI copy.
- **Risk:** changing the values touches the generated types, front-end tests and E2E selectors that click by label; doing it before saves exist avoids a migration.
- **Effort:** S (comments and block) / M (slugs)
- **Priority:** P3

### ENG-13 - The three slider pairs are listed in parallel in five places

- **Category:** primitive obsession, duplication
- **Locations:** `backend/internal/engine/upkeep.go:11`, `backend/internal/engine/upkeep.go:106-119`, `backend/internal/engine/view.go:114-129`, `backend/internal/engine/state.go:87-91`, `backend/internal/engine/action.go:50-55`
- **Evidence:** the pairs appear as the `Slider` constants, the `sliderPairs` list, the `sliderPosition` switch, the `SliderSettings` struct and the anonymous `pairs` list in `skillsAt`. `skillsAt` builds `pairs` to range-check the positions, then indexes them again with the struct fields (`pairs[0].pair[at.SpeedSneak]`, `view.go:124`) instead of using the loop values.
- **Proposed change:** let `skillsAt` loop over `sliderPairs`, using `sliderPosition` for the state and an equivalent accessor on `content.Sliders` for the sheet, and build `Skills` from the checked values.
- **Benefit:** adding or reordering a pair is one edit; `skillsAt` reads top to bottom.
- **Risk:** low; covered by the view and upkeep tests.
- **Effort:** S
- **Priority:** P3

### ENG-14 - Drawing a card with no matching entry fails silently

- **Category:** error handling
- **Locations:** `backend/internal/engine/encounter_draw.go:87`, `backend/internal/engine/encounter_draw.go:125-137`
- **Evidence:** `entryFor` returns `content.EncounterEntry{}` when the card id or its location entry is missing; the draw then emits `"<name> draws: "` with no text and applies no effects. Content validation (`backend/internal/content/encounters.go:151-179`) guarantees an entry per location for loaded content, but `Game.Decks` holds card ids from the state, so a game started on older content (a D14 save after a content change) would draw a blank card instead of failing.
- **Proposed change:** return `(content.EncounterEntry, bool)` and fail the draw with a clear error naming the card and location.
- **Benefit:** a content/state mismatch is reported where it happens.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENG-15 - Small turn-flow inefficiencies on the hot path

- **Category:** performance (minor)
- **Locations:** `backend/internal/engine/encounter_draw.go:14-21`, `backend/internal/engine/encounter_draw.go:60-64`, `backend/internal/engine/action.go:107-108`
- **Evidence:** `hasEncountered` scans the whole `Encounters` history, which grows for the entire game, once per investigator each time `nextToEncounter` runs, and `nextToEncounter` runs in `AvailableActions` (so on every `GET`, every `Apply` check and after every encounter step). `newDecks` rebuilds the district list from the locations because `content.Content` exposes only `DistrictOf`.
- **Proposed change:** scan `Encounters` backwards and stop at the first record of an earlier turn (records are appended in turn order); expose a sorted `Districts()` from `content.Content` and use it in `newDecks`.
- **Benefit:** cost of a lookup stays bounded by the investigators of the current turn; `newDecks` loses its de-duplication loop.
- **Risk:** none at today's sizes; only worth doing together with nearby changes.
- **Effort:** S
- **Priority:** P3

## Area 2 - backend/internal/engine: checks, abilities, encounters, effects

Scope: `encounter.go` (the effect queue, gains and losses, collapse, choices, moves and delays), `check.go` (rolling, clue spending, the pending check), `ability.go` (re-rolls and Tough), and the effect-event half of `encounter_draw.go` (`nameOf`, `statName`). The tests of these files are area 3; the `content.Effect` type and its validation are area 4.

The effect queue (`applyQueue`) is a good core: one loop, a queue that branches are pushed onto, and pauses expressed as state (`Pending`, `Choice`). The findings are about what grew around it during milestone B: a second, test-only mode of the queue, three copies of the success-counting rule, two near-identical check types, and an asymmetry between clues and the re-roll ability.

### ENG-16 - The queue has a test-only mode without abilities, persisted in the game state

- **Category:** dead code, test seam leaking into production
- **Locations:** `backend/internal/engine/encounter.go:22-39`, `backend/internal/engine/ability.go:44-56`, `backend/internal/engine/encounter.go:45`, `backend/internal/engine/encounter.go:121-126`, `backend/internal/engine/encounter.go:334-343`, `backend/internal/engine/check.go:59-63`, `backend/internal/engine/action.go:200`
- **Evidence:** `applyQueue` takes an `abilities bool` that is threaded through `holdCheck` and `waitsForPlayer` and stored in `PendingCheck.Abilities` (part of the saved and served game). The only production entry is `BeginEffects` (`abilities = true`), called by `drawEncounterOf` and `resolveChoice`. `ApplyEffects` and `ApplyEffectsWithDice` (`abilities = false`) are called only by tests (`encounter_test.go`, `check_effect_test.go`, `choice_test.go`, `move_delay_test.go`, `spend_clues_test.go`, `encounter_draw_test.go`, `ability_test.go`). The body of `ApplyEffectsWithDice` (`encounter.go:28-38`) and of `BeginEffects` (`ability.go:45-55`) is the same ten lines apart from that flag. So the rules have a mode no player can reach, a state field that is always `true` in real games, and the tests of gains, losses, checks and clues exercise the mode the game never uses.
- **Proposed change:** remove the flag: one unexported `applyEffects(loaded, dice, game, id, effects)` that always allows abilities, `PendingCheck` without `Abilities`, `pendingActions` checking only `canReroll`. Tests that need a check without a re-roll offer use an investigator without the ability (or one who has already used it this turn), which is what a player would see. This also removes `ApplyEffects` passing `nil` dice (`encounter.go:23`) and the "a check needs dice" error path (`encounter.go:156-158`). Pairs with ENG-02 (one public entry point).
- **Benefit:** one rule path instead of two; the tests cover what the game runs; one fewer field in the save format.
- **Risk:** several tests change entry point and some expectations (a failed Lore check of Mandy would now also offer the re-roll); the test churn is the cost.
- **Effort:** M
- **Priority:** P2

### ENG-17 - "Each 5 or 6 is a success, pass with at least Required" is written three times

- **Category:** duplication
- **Locations:** `backend/internal/engine/check.go:35-42`, `backend/internal/engine/check.go:82-87`, `backend/internal/engine/ability.go:29-37`
- **Evidence:** `RollCheck`, `SpendClue` and `RerollFailed` each count `face >= successFace` into `Successes` and set `Passed = Successes >= required`. `SpendClue` increments the record it was given; the other two recount from the faces.
- **Proposed change:** one `judge(dice []int, required int) CheckResult` (or a method on the result) that counts successes and sets `Passed` from the faces; the three functions only decide which faces to roll and call it.
- **Benefit:** the success rule of "Skill Checks" lives in one place; a future modifier to it (e.g. blessed/cursed dice, which change the success faces) is one edit.
- **Risk:** none; the check, clue and re-roll tests cover the three callers.
- **Effort:** S
- **Priority:** P2

### ENG-18 - `CheckResult` and `CheckRecord` are the same data converted back and forth

- **Category:** data clump, duplication
- **Locations:** `backend/internal/engine/check.go:16-20`, `backend/internal/engine/check.go:48-54`, `backend/internal/engine/encounter.go:151-153`, `backend/internal/engine/ability.go:82-85`, `backend/internal/engine/check.go:81-88`
- **Evidence:** `CheckRecord` is `CheckResult` (`Dice`, `Successes`, `Passed`) plus `Investigator` and `Skill`. `recordOf` copies the three fields one way; `ResumeCheck` copies them back into a `CheckResult` to call `RerollFailed` and then copies the result's three fields into the record again (`record.Dice, record.Successes, record.Passed = result.Dice, ...`). `SpendClue` updates the record's fields by hand.
- **Proposed change:** embed `CheckResult` in `CheckRecord` (`type CheckRecord struct { Investigator; Skill; CheckResult }`; with Go's JSON embedding the wire shape is unchanged), so `ResumeCheck` becomes `record.CheckResult = RerollFailed(dice, record.CheckResult, required)` and `SpendClue` reuses ENG-17's `judge`.
- **Benefit:** the three field-by-field copies disappear; a new result field (e.g. which dice were re-rolled, for the UI) is added once.
- **Risk:** check that the TypeScript generator (`make gen`) flattens embedded structs the same way JSON does; otherwise the generated `CheckRecord` type changes shape. Verify before choosing.
- **Effort:** S
- **Priority:** P3

### ENG-19 - Spending the last clue resolves the check even when the re-roll is still offered

- **Category:** correctness (rules), missing guard test, question for the owner
- **Locations:** `backend/internal/engine/check.go:89-92`, `backend/internal/engine/ability.go:89-92`, `backend/internal/engine/action.go:197-202`, `backend/internal/engine/ability_test.go:351-373`
- **Evidence:** when a failed check offers both clues and the ability (`TestAFailedCheckOffersCluesAndTheAbilityTogether`), using the ability first keeps the check waiting for clues (`ResumeCheck`: `if !record.Passed && cluesLeft(game) { return game, nil }`). The other order does not: `SpendClue` resolves as soon as `!record.Passed && Clues > 0` is false, so spending the last clue on a still-failed check applies the failure branch at once, although `canReroll` would still be true and Mandy's once-per-turn use is unspent. The player loses the re-roll only because of the order they clicked in. No test covers this order.
- **Proposed change:** after a clue, keep the check waiting while `waitsForPlayer` is true (the same predicate `holdCheck` uses), so clues and re-roll can be used in any order, and add the guard test "spending the last clue on a failed check still offers the re-roll". Question for the owner: is the order intentional (the rulebook lets clues be spent after the roll; Mandy's text allows the re-roll "after a skill check")?
- **Benefit:** the two pauses follow one rule; the player is not penalised for the order of their actions.
- **Risk:** low; changes which actions follow a clue only when the ability is still available.
- **Effort:** S
- **Priority:** P2

### ENG-20 - `resolveChoice` is a fourth copy of the seeded-dice plumbing, with its own error return

- **Category:** duplication, consistency
- **Locations:** `backend/internal/engine/encounter.go:287-305`, `backend/internal/engine/encounter_draw.go:142-153`
- **Evidence:** `resolveChoice` builds `&seededDice{seed: game.Seed, rolled: game.Rolls}`, calls `BeginEffects`, copies `dice.rolled` back and runs the same `Phase == PhaseArkhamEncounters && Pending == nil && Choice == nil` guard as `spendClueOf` (ENG-03 lists the other three copies). Unlike them it keeps `original := game` and returns it on error, while `drawEncounterOf`, `resumeCheckOf` and `spendClueOf` return the partly changed `game`. `Apply` discards the game on error anyway (`action.go:120-136`), so the two conventions only differ for a caller that ignores the error.
- **Proposed change:** fold `resolveChoice` into ENG-03's helper and pick one convention for errors (return the zero `Game{}` or the given game, never a partly changed one), stated once in the `Apply` doc comment.
- **Benefit:** the choice path cannot drift from the other three; one error convention.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENG-21 - The ability name "Tough" is hardcoded in an event

- **Category:** magic value, leaky boundary (D13)
- **Locations:** `backend/internal/engine/encounter.go:89`, `content/investigators.yaml:43`, `backend/internal/content/content.go:50-54`
- **Evidence:** `fmt.Sprintf("%s: Tough prevents %d Stamina loss", sheet.Name, prevented)`. The name is content (`name: Tough` in `investigators.yaml`, field `Ability.Name`), and the event is built from `sheet` which has it. D13 and the project review rules ask for no game content in Go. Renaming the ability in YAML (or a second investigator with the same rule and another name) would print the wrong name.
- **Proposed change:** use `sheet.Ability.Name` in the event.
- **Benefit:** content stays the single source of card text.
- **Risk:** none.
- **Effort:** S
- **Priority:** P2

### ENG-22 - Two identical "name or id" helpers, and two ways to test an ability rule

- **Category:** duplication, consistency
- **Locations:** `backend/internal/engine/encounter_draw.go:155-161`, `backend/internal/engine/ability.go:110-115`, `backend/internal/engine/ability.go:100`, `backend/internal/engine/ability.go:105-108`, `backend/internal/engine/encounter.go:109`
- **Evidence:** `nameOf` and `investigatorName` have the same body. `hasRule(sheet, rule)` exists, but `rerollerIndex` compares `sheet.Ability.Rule == content.AbilityRerollFailedDice` directly; `hasRule` has a single caller.
- **Proposed change:** keep one name helper (next to the state helpers, see ENG-11) and use `hasRule` in `rerollerIndex` (or drop `hasRule`).
- **Benefit:** less code, one way to read a sheet.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENG-23 - `statName`'s comment is stale and its words duplicate the content's stat ids

- **Category:** stale comment
- **Locations:** `backend/internal/engine/encounter_draw.go:177-190`, `backend/internal/content/encounters.go:14-19`
- **Evidence:** the comment says it returns `"Sanity", "Stamina", "Clues", "$"`; the code returns `"Money"`, not `"$"`. The function also lives in the draw file although only the effect events (`appendChange`, `appendGain`) use it.
- **Proposed change:** fix the comment and move the function next to `appendChange` in `encounter.go`. Question for the owner: should events say "$3" as the cards do ("gain $3") rather than "gain 3 Money"?
- **Benefit:** the comment stops lying; the event vocabulary sits with the events.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENG-24 - Unknown stats and skills fail in different ways

- **Category:** error handling, consistency
- **Locations:** `backend/internal/engine/encounter.go:169-187`, `backend/internal/engine/encounter.go:243-265`, `backend/internal/content/encounters.go:229-231`
- **Evidence:** `change` returns 0 for an unknown stat (`default: return 0`), so a gain or loss of an unknown stat silently does nothing and emits no event. `skillValue` checks the skill against `content.Skills` and fails, then switches over the six skills with `default: return skills.Luck`, a branch that the check above makes unreachable but that would silently mean Luck if the two lists ever diverged. The list of valid stats is written inline in the content validation (`[]Stat{StatStamina, StatSanity, StatMoney, StatClues}`) instead of as a `content.Stats` list like `content.Skills`.
- **Proposed change:** `change` returns an error for an unknown stat (propagated by `applyQueue`); `skillValue` ends with `default: return 0, fmt.Errorf(...)` and drops the separate `slices.Contains` pre-check; add `content.Stats` mirroring `content.Skills` and use it in the validation (area 4).
- **Benefit:** a state/content mismatch fails loudly in both cases; the two enumerations follow one pattern.
- **Risk:** none; content validation already rejects unknown stats and skills for loaded content.
- **Effort:** S
- **Priority:** P3

### ENG-25 - `applyPlacement` re-switches on the effect type, and "placement" covers a choice

- **Category:** unclear name, parallel switch
- **Locations:** `backend/internal/engine/encounter.go:69-72`, `backend/internal/engine/encounter.go:316-329`
- **Evidence:** `applyQueue` groups `EffectChoice, EffectMove, EffectDelay` into one case that calls `applyPlacement`, which switches on the same three types again. A choice does not change where the investigator is, despite the doc comment ("changes where the investigator is, when they move, or what the encounter asks of them").
- **Proposed change:** three cases in `applyQueue`: the choice case sets `game.Choice` inline (one line), the move case calls `moveTo`, the delay case sets `Delayed`; delete `applyPlacement`.
- **Benefit:** one switch over effect types; each effect is visible where the queue dispatches it.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENG-26 - Pending-check errors: one sentinel for two meanings, and mapped differently per caller

- **Category:** error handling, consistency
- **Locations:** `backend/internal/engine/check.go:108-119`, `backend/internal/engine/check.go:132-133`, `backend/internal/engine/ability.go:68-74`, `backend/internal/engine/action.go:189-192`, `backend/internal/engine/check.go:76-78`
- **Evidence:** `ErrNoPendingCheck` ("no check is waiting for clues") is returned by `SpendClue`/`StopSpending` when nothing waits, and by `pendingActions` when `Pending` is set but `LastCheck` is nil, which is a corrupt state, not "no check". `ResumeCheck` maps the same condition to `ErrActionNotAvailable` while `SpendClue` and `StopSpending` do not, so the API layer (`backend/internal/api/api.go:61`) would answer a stale "spend clue" differently from a stale "keep roll" if the functions were reached without `Apply`'s availability check. `SpendClue` checks `dice == nil`; `StopSpending` and `ResumeCheck` do not, although both can roll (a check in `Rest`, or the re-roll). The message mentions clues although the pending check also waits for abilities.
- **Proposed change:** with ENG-02 and ENG-16 done (no exported step functions, no nil dice), `Apply`'s availability check is the only guard: keep `ErrNoPendingCheck` unexported or drop it, and report the corrupt `Pending` without `LastCheck` as its own error (or make it unrepresentable by putting the record inside `PendingCheck`).
- **Benefit:** each error means one thing; the guards are in one place.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3
