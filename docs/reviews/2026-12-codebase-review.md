# Codebase review - milestones A and B

Audit of the whole repository at the end of milestone B, on branch `docs/codebase-review` (base `main` at `71852b2`). It changes no code: every finding is a proposal for the owner. Proposals respect the decision record (`docs/architecture.md`, D1-D23); where a decision seems to cost more than it gives, the finding has the category `decision-review` instead of proposing to break it.

Each finding has an ID, a title, a category, its locations as `file:line` (all verified at the reviewed commit), the evidence, the proposed change, its benefit, risk and effort (S/M/L), and a priority: **P1** must, **P2** should, **P3** could. Style that a linter already enforces (D7) is not reported.

## Executive summary

The codebase is in good shape for its size: the engine is small, pure and well cited against the rulebook, the content is validated at load time, the contract is generated, and every layer has fast tests plus an e2e suite run by one `Makefile` in CI. The review found **81 findings in areas 1-8** (0 P1, 22 P2, 59 P3) and **8 cross-cutting patterns** (`XC-01`..`XC-08`). Nothing is a P1: no finding blocks play or loses data today. One finding is a latent bug in the randomness (ENG-01), one is rules behaviour that depends on the order of the player's clicks and needs the owner's decision under D22 (ENG-19), one is a wrong generated contract (CNT-01); the rest are duplication, inconsistency and test design that will make milestone C slower and riskier if left alone.

The recurring themes are: tests in every layer lean on what the demo seed happens to roll (XC-01); the game's vocabulary is spelled by hand in many places on both sides of the wire (XC-02); the generated contract exposes internal structs instead of a designed API shape (XC-03); errors are classified ad hoc per layer (XC-04); rule plumbing is copied instead of factored (XC-05); and concurrency safety is assumed rather than checked (XC-06). Ten findings are `decision-review` questions for the owner (ENG-01, ENG-02, ENG-19, CNT-01, E2E-02, FE-05, OPS-05, plus XC-01, XC-03 and XC-08), each with a concrete question in its text.

### Top 10

Ranked by benefit against effort and risk, cheapest correctness fixes first.

1. **ENG-01** - Reshuffle and dice streams collide after 1000 encounters; fix before D14 saves make it a format change (S).
2. **XC-06** (API-01, OPS-01) - Run the backend tests with `-race` and pin the store's sharing contract (S).
3. **CNT-01** - The generated TypeScript content types use YAML names the API never sends (S); the full fix is XC-03.
4. **XC-01** (ENGT-01, ENGT-02, API-07, E2E-02, E2E-03) - Give each layer a scenario seam so tests stop depending on the demo seed (M).
5. **ENG-04** - Phase transitions are made in two ways; `endPhase` skips the begin hooks of Movement and Arkham Encounters (latent, M).
6. **XC-05** (ENG-03, ENG-17, ENG-20, ENG-07, CNT-03) - One helper per rule idea instead of copies with diverging guards (M).
7. **ENG-16** - The effect queue's test-only "no abilities" mode is persisted in the game state (M).
8. **XC-04** (ENG-05, ENG-26, API-02, API-03, FE-02) - One error taxonomy, mapped once, with a tested front-end error path (M).
9. **XC-02** (ENG-12, ENG-13, ENG-21, FE-01, FE-04) - One source for action types, stats, skills and other closed vocabularies (M).
10. **E2E-05** - Playwright runs with defaults: add `forbidOnly`, a trace on failure and an artifact upload in CI, so a stray `.only` cannot hide the suite (S).

ENG-19 is not in the list because its fix waits for the owner's D22 decision, which has not been taken yet: the click order decides the outcome of a failed check, and D22 does not say which order is right.

## Area 1 - backend/internal/engine: game state, phases, turn flow

Scope: `state.go`, `setup.go`, `action.go`, `upkeep.go`, `movement.go`, `view.go`, `dice.go`, and the turn-flow half of `encounter_draw.go` (deck order, the draw, the dice plumbing and the automatic phase advance). The effects, checks, abilities and choices themselves are area 2, which continues the `ENG-` numbering.

Overall the turn flow is small, readable and well commented with rulebook citations. The findings cluster around three themes: the randomness scheme of D14 has one real stream collision and two seams, the copy-on-write and "advance unless paused" logic is repeated by hand in each step, and phase transitions are made in two different ways.

### ENG-01 - Reshuffle streams collide with dice streams after 1000 encounters

- **Category:** correctness, decision-review
- **Locations:** `backend/internal/engine/encounter_draw.go:36`, `backend/internal/engine/encounter_draw.go:89`, `backend/internal/engine/encounter_draw.go:193`, `backend/internal/engine/encounter_draw.go:212`
- **Evidence:** the card is shuffled back into its deck on every draw (`encounter_draw.go:89`) with stream `len(game.Encounters) + reshuffleStream` (1000) and dice use `rolled + rollStream` (2000). Once 1000 encounters have been drawn, the next reshuffle uses stream 2000, the same `PCG(seed, 2000)` as the first die of the game. D14 promises that "dice, decks and reshuffles never share a stream"; the ranges are only disjoint while a counter stays below the next range's base, and nothing checks it.
- **Proposed change:** give each kind of stream its own non-overlapping space, e.g. put the kind in the high bits of the stream number (`kind<<56 | counter`), with named constants for the three kinds next to each other, and a unit test that the three stream functions never return the same number for counters in a large range. Update the D14 text with the new scheme.
- **Benefit:** the D14 invariant holds for any game length, not only short ones; the scheme becomes self-evident instead of relying on magic offsets.
- **Risk:** it changes every die and shuffle, so scenario tests need their expected values re-derived. Saved games are not written to disk yet (`backend/internal/games/memory.go:26` is an in-memory store), so this is the cheapest moment to change the save format; it gets more expensive once D14 saves exist.
- **Effort:** S
- **Priority:** P2

### ENG-02 - Two dice seams: the `Dice` interface and a patched package variable

- **Category:** refactor, decision-review
- **Locations:** `backend/internal/engine/dice.go:7`, `backend/internal/engine/encounter_draw.go:211`, `backend/internal/engine/export_test.go:14-16`, `backend/internal/engine/ability.go:44`, `backend/internal/engine/ability.go:67`, `backend/internal/engine/check.go:71`, `backend/internal/engine/check.go:99`
- **Evidence:** D17 asks for "an injectable seam". The engine has two: the exported `Dice` interface taken by `BeginEffects`, `ResumeCheck`, `SpendClue` and `StopSpending`, and the package-level `var faceOf` that `export_test.go` overwrites to drive `Apply`. The engine itself calls them (`BeginEffects` at `encounter.go:296` and `encounter_draw.go:98`, `ResumeCheck` at `encounter_draw.go:113`, `SpendClue` and `StopSpending` passed as functions at `action.go:154` and `action.go:156`), and `action_test.go`, `ability_test.go` and `spend_clues_test.go` use them too; no caller lives outside the engine package, so the public API of the engine has two entry points to the same rules, one of which bypasses the availability check of `Apply`. The global `faceOf` also forbids `t.Parallel()` in every test that replaces it.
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
- **Locations:** `backend/internal/engine/movement.go:93-110`, `backend/internal/engine/movement.go:132-146`, `backend/internal/engine/encounter_draw.go:46-56`, `backend/internal/engine/upkeep.go:84-90` (the `nextInvestigator` helper)
- **Evidence:** `skipStreets` and `nextToEncounter` both do `id := game.FirstPlayer; for range game.Investigators { stateOf(game, id) ...; id = nextInvestigator(game, id) }`, and `passMovementTo` walks the same order with its own loop; `nextInvestigator` (`upkeep.go:84-90`) is the helper they share, not a fourth loop. Each step of each loop calls `indexOf` twice (through `stateOf` and `nextInvestigator`) to find a position it already had.
- **Proposed change:** a `playerOrder(game) []InvestigatorState` (or `[]int` of indexes) starting at the first player, used by the three loops (and replacing `nextInvestigator`).
- **Benefit:** the rule "in player order starting with the first player" (cited in three comments) is implemented once; the loops lose their error paths for ids that cannot be missing.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### ENG-07 - Copy-on-write is done by hand in every step

- **Category:** needless mutability risk, duplication
- **Locations:** `backend/internal/engine/action.go:120-136`, `backend/internal/engine/movement.go:57`, `backend/internal/engine/movement.go:76`, `backend/internal/engine/movement.go:92`, `backend/internal/engine/movement.go:106`, `backend/internal/engine/movement.go:131`, `backend/internal/engine/upkeep.go:43`, `backend/internal/engine/upkeep.go:74`, `backend/internal/engine/encounter_draw.go:82`, `backend/internal/engine/encounter_draw.go:90-96`
- **Evidence:** the production engine files call `slices.Clone`/`maps.Clone` 24 times (ability 5, check 5, movement 5, encounter_draw 4, encounter 3, upkeep 2) to keep `Apply`'s promise that "the given game is not changed". `passMovementTo` clones `Investigators` inside its loop on every skipped investigator (`movement.go:106`), and the `Events` clones are redundant on the `Apply` path because `Apply` already sets `game.Events = nil` (`action.go:130`). A forgotten clone silently mutates the caller's game; `apply_no_mutation_test.go` guards only the paths it exercises.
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

### ENG-19 - The order of clue and ability decides whether a failed check can still be re-rolled

- **Category:** decision-review (rules behaviour that depends on click order), missing guard test
- **Locations:** `backend/internal/engine/check.go:89-92`, `backend/internal/engine/ability.go:89-92`, `backend/internal/engine/action.go:197-202`, `backend/internal/engine/ability_test.go:351-373`
- **Evidence:** when a failed check offers both clues and the ability (`TestAFailedCheckOffersCluesAndTheAbilityTogether`), using the ability first keeps the check waiting for clues (`ResumeCheck`: `if !record.Passed && cluesLeft(game) { return game, nil }`). The other order does not: `SpendClue` resolves as soon as `!record.Passed && Clues > 0` is false, so spending the last clue on a still-failed check applies the failure branch at once, although `canReroll` would still be true and Mandy's once-per-turn use is unspent. This is reachable in normal play (a failed check, one clue, Mandy): the player loses the re-roll only because of the order they clicked in. No test covers this order. D22 does not settle it: the clue pause resolves the check "when it passes or no clues are left", but the ability pause is offered "even with no clues left", so the two sentences disagree for this order.
- **Proposed change:** after a clue, keep the check waiting while `waitsForPlayer` is true (the same predicate `holdCheck` uses), so clues and re-roll can be used in any order, and add the guard test "spending the last clue on a failed check still offers the re-roll". Question for the owner under D22: is the order intentional (the rulebook lets clues be spent after the roll; Mandy's text allows the re-roll "after a skill check")?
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

## Area 3 - backend/internal/engine tests

Scope: the 19 `_test.go` files of `backend/internal/engine` (98 top-level tests, about 3200 lines), held to the `tdd` skill and to the test rules of D17 and `.claude/skills/project-review/SKILL.md`. Findings use the prefix `ENGT-`.

The suite is in good shape: tests are named as behaviors in the glossary's words, most cite the rulebook section they pin, rule tests are table-driven as D17 asks, guard tests check both the error and that the game is unchanged, and the whole package runs in about 0.8 s with `-count=1`. The findings are about how the suite grew slice by slice: rule tests that silently lean on the demo seed (against D17), helpers duplicated across files, four ways to check "unchanged", and several assertions whose expected value comes from the code under test.

### ENGT-01 - Rule tests depend on what the demo seed draws and rolls

- **Category:** test smell, decision compliance (D17)
- **Locations:** `backend/internal/engine/encounter_draw_test.go:107`, `backend/internal/engine/check_effect_test.go:171`, `backend/internal/engine/movement_test.go:38-48`, `backend/internal/engine/upkeep_test.go:188`, `backend/internal/engine/scenario_test.go:32`, `backend/internal/engine/movement_test.go:203`, `backend/internal/engine/move_delay_test.go:141`, `backend/internal/engine/encounter_draw_test.go:265`
- **Evidence:** D17 and the project review rule say "a rule test that depends on a particular seed producing the right dice is a finding". `TestTheDrawnEntryIsAppliedToItsInvestigatorOnly` relies on the seed drawing "A book in a dark corner" for Mandy and on Michael's Will check passing "with the seeded dice (5, 5, 2, 6, 2)"; `TestTheLastRollSurvivesLaterActionsUntilTheNextCheckReplacesIt` expects that same seeded roll. Turn-flow tests (first player passing on, ending phases turn after turn, Movement points restored, a Delayed investigator, Arkham Encounters advancing by itself) play whole turns with `drawEncounter` and work only because the seed's cards do not pause; `restOfTurnNumber` hardcodes that on turn 2 "Michael draws first and his check fails ... Mandy draws the library card, a choice she declines". `withTopCard` and `FixRolls` exist precisely to avoid this (`encounter_draw_test.go:175-189`), but only one test uses them.
- **Proposed change:** keep the seed only in the named scenario tests (`TestTheDemoSeed*`, `TestOnTheDemoSeed*`, `TestDemoSeedDrivesMichaelInsaneOnTurn11`, `TestSpendingTwoCluesOnTheSeededDiceThenStopping`). Rewrite the others to state their inputs: put a known card on top with `withTopCard` (or move both investigators to streets when the test is about turn flow, not encounters) and fix any dice with `FixRolls`. `restOfTurnNumber` and `restOfTurnTwo` then disappear from rule tests.
- **Benefit:** complies with D17; a change to the randomness scheme (ENG-01) or to the encounter decks breaks only the scenario tests, which is what they are for, instead of a dozen unrelated turn-flow tests.
- **Risk:** low; the rewritten tests should be shown red against a permissive stub like any guard.
- **Effort:** M
- **Priority:** P2

### ENGT-02 - The same seed facts are restated in several tests and comments

- **Category:** duplication
- **Locations:** `backend/internal/engine/encounter_draw_test.go:104-106`, `backend/internal/engine/encounter_draw_test.go:297-307`, `backend/internal/engine/check_effect_test.go:173-175`, `backend/internal/engine/movement_test.go:35-40`, `backend/internal/engine/ability_test.go:293-297`, `backend/internal/engine/scenario_test.go:60-79`
- **Evidence:** Michael's turn-1 Will check `{5, 5, 2, 6, 2}` is written in two expectations and one comment; "turn 2, Michael's Speed check fails" is in the comment of `restOfTurnTwo`, in `TestOnTheDemoSeedMandyRerollsMichaelsFailedCheck` (which spells out the turn-1 and turn-2 script inline again instead of using `restOfTurn`) and in `TestDemoSeedDrivesMichaelInsaneOnTurn11`. The turn-11 scenario also carries its own per-turn `switch` of which turns draw one card and which pause.
- **Proposed change:** after ENGT-01, gather the seed's recorded script in `scenario_test.go`: one documented `demoSeedTurn(n)` (or a table of turns) that every seed scenario uses, and one constant for the recorded first roll, which the E2E test of plan S5 also replays.
- **Benefit:** when the seed's outcome changes on purpose, one place is updated; the scenarios read as stories instead of action lists.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### ENGT-03 - Tests steer and assert the dice counter `Rolls`

- **Category:** test coupled to implementation detail
- **Locations:** `backend/internal/engine/spend_clues_test.go:225`, `backend/internal/engine/spend_clues_test.go:206`, `backend/internal/engine/spend_clues_test.go:242`, `backend/internal/engine/state.go:37-38`
- **Evidence:** `TestSpendingTwoCluesOnTheSeededDiceThenStopping` sets `game.Rolls = 4` to land on "the seed's fifth roll", then asserts `game.Rolls == 6`; `TestSpendingAClueAddsTheRolledDieToThePendingCheck` asserts `got.Rolls - game.Rolls == 0` (fixed dice do not advance the counter). `Rolls` is the D14 stream counter, not something a player sees; both tests break if the counter's scheme changes (ENG-01) while the behavior stays the same.
- **Proposed change:** let the scenario reach its state by playing Actions from the demo game (as the other seed scenarios do), and drop the `Rolls` assertions; if "a fixed die does not consume the seed" matters, state it as a scenario: the next seeded check after a clue spent with fixed dice rolls the face it would have rolled anyway.
- **Benefit:** the tests observe behavior at the seam, as the project review rule asks.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### ENGT-04 - Two fake dice with different failure modes

- **Category:** consistency, test seam
- **Locations:** `backend/internal/engine/check_test.go:11-21`, `backend/internal/engine/export_test.go:9-22`, `backend/internal/engine/encounter_test.go:375`, `backend/internal/engine/encounter_draw_test.go:225`
- **Evidence:** `fixedDice` (for `ApplyEffectsWithDice`, `BeginEffects`, `ResumeCheck`, `SpendClue`) indexes `f.faces[f.rolled]` and panics with "index out of range" when a test rolls more dice than it stated, so `TestCollapsingEndsTheEncounter` pads with ten 1s just in case. `FixRolls` (for `Apply`) fails cleanly with `t.Fatalf`, but patches a package variable, so no engine test can run in parallel (there is no `t.Parallel` in the package), and it silently does nothing when given no faces, which `TestADrawnEncounterReportsItsTextAndItsChangesAsEvents` uses as a per-row "use the seed" switch.
- **Proposed change:** the test-side half of ENG-02: once there is one dice seam, keep one fake in `helpers_test.go` that fails the test with the die number on overflow and reports unrolled faces at cleanup (a test that states dice it never rolls is wrong too). Rows that roll no dice do not call it.
- **Benefit:** one way to state dice; a clear failure instead of a panic; parallel tests become possible.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### ENGT-05 - Two identical lookup helpers and eight ways to change an investigator

- **Category:** duplication, test setup
- **Locations:** `backend/internal/engine/upkeep_test.go:16-25`, `backend/internal/engine/encounter_test.go:13-22`, `backend/internal/engine/encounter_test.go:262-273`, `backend/internal/engine/check_effect_test.go:64-78`, `backend/internal/engine/move_delay_test.go:13-20`, `backend/internal/engine/choice_test.go:26-39`, `backend/internal/engine/encounter_test.go:73-77`, `backend/internal/engine/upkeep_test.go:122`, `backend/internal/engine/apply_no_mutation_test.go:36-38`
- **Evidence:** `investigator` and `stateOfInvestigator` are the same function with different names and messages. Setting up an investigator is done by `withInvestigator` (clones the slice, fails on an unknown id), `setClues` and `setLoreLuck` (mutate in place, silently ignore an unknown id), `delayed`, the loop inside `offered`, an inline loop in `TestApplyingEffectsChangesTheInvestigatorsValues`, an index (`game.Investigators[0].Sliders = ...`) and another inline loop in `TestApplyDoesNotChangeTheGivenGame`. A typo in an id passed to `setClues` makes the test exercise the wrong setup without failing.
- **Proposed change:** one `investigatorOf(t, game, id)` and one `withInvestigator(t, game, id, change)` in `helpers_test.go`; `mandyWithClues`, `offered`, `delayed` and `failedCheckOf` are built on them; indexes by position go.
- **Benefit:** one setup idiom; unknown ids always fail; no in-place mutation of a slice another game may share (ENG-07).
- **Risk:** none; mechanical.
- **Effort:** S
- **Priority:** P2

### ENGT-06 - Shared helpers live where they were first needed, and Actions are spelled two ways

- **Category:** test organization, consistency
- **Locations:** `backend/internal/engine/helpers_test.go:13-38`, `backend/internal/engine/scenario_test.go:11-30`, `backend/internal/engine/encounter_draw_test.go:125-135`, `backend/internal/engine/ability_test.go:82-89`, `backend/internal/engine/upkeep_test.go:14`, `backend/internal/engine/encounter_draw_test.go:14-27`, `backend/internal/engine/action_test.go:21-47`, `backend/internal/engine/action_test.go:104-110`, `backend/internal/engine/scenario_test.go:39-46`, `backend/internal/engine/choice_test.go:190`
- **Evidence:** `helpers_test.go` holds three helpers, while `play` sits in `scenario_test.go`, `playOn` in `encounter_draw_test.go`, `actionsOf` in `ability_test.go`, `done` in `upkeep_test.go`, `drawEncounter`/`keepRoll`/`endPhase` in `encounter_draw_test.go` and `decline` in `choice_test.go`, all used across files. `play` and `playOn` repeat the same loop. `endPhases` builds `engine.Action{Type: "End phase"}` although `endPhase` exists; `action_test.go` and `scenario_test.go` use the literals `"End phase"`, `"Done"`, `"Shift slider"`, `"Upkeep"`, `"Movement"` where the rest of the suite uses the constants, and `choice_test.go:190` writes `{Type: engine.ActionUseAbility}` next to the `useAbility` variable. This mirrors ENG-11 on the production side.
- **Proposed change:** move the cross-file helpers and Action variables to `helpers_test.go`; `play(t, actions...)` becomes `playOn(t, demoGame(t), actions...)`; use the constants everywhere. **Question for the owner:** are the literal strings in `action_test.go` meant to pin the wire values of the Action types and phases? If so, keep that in one explicit test of the wire contract (see ENG-12) and use constants elsewhere.
- **Benefit:** a new test file finds its helpers in one place; a rename of an Action type is one edit.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENGT-07 - "The given game is unchanged" is checked four different ways

- **Category:** consistency, weak assertion
- **Locations:** `backend/internal/engine/apply_no_mutation_test.go:12-19`, `backend/internal/engine/encounter_test.go:117-160`, `backend/internal/engine/ability_test.go:185-196`, `backend/internal/engine/choice_test.go:197`
- **Evidence:** `TestApplyDoesNotChangeTheGivenGame` compares a JSON snapshot of the whole game, which catches changes through shared slices and maps. `TestApplyingEffectsDoesNotChangeTheGivenGame` clones only `Investigators` and `Events`; `TestKeepingTheRollDoesNotChangeTheGameItWasGiven` clones only `Investigators`; `TestAFailedCheckInAChoiceBranchWaitsForTheCluesOfThePlayer` checks two fields. A mutation of `Decks`, `Encounters`, `LastCheck` or `Pending` in place would pass the three partial checks.
- **Proposed change:** move `snapshot` to `helpers_test.go` as `assertUnchanged(t, game, func())` (snapshot, run, compare) and use it in all four places; it is the strongest of the four and no longer.
- **Benefit:** every copy-on-write path (ENG-07) is guarded the same, strong way.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENGT-08 - Expected values read from the view under test

- **Category:** test smell (tautological expectation)
- **Locations:** `backend/internal/engine/upkeep_test.go:174-184`, `backend/internal/engine/upkeep_test.go:229-234`, `backend/internal/engine/movement_test.go:191-201`, `backend/internal/engine/movement_test.go:215-219`
- **Evidence:** `mandy.FocusLeft != mandy.Focus-1`, `state.FocusLeft != state.Focus` and `state.MovesLeft != state.Skills.Speed` take the expectation from the same `PlayerView` whose values are being tested: if `ViewOf` computed Speed or Focus wrongly, both sides would agree. `TestTheActiveInvestigatorStartsMovementWithTheirSpeedInPoints` also asserts nothing if no row matches `game.Active`. The `tdd` skill asks for expected values from an independent source of truth.
- **Proposed change:** state the numbers from the investigator sheets, as `TestFocusRules` and `TestMovementActions` already do ("Mandy Speed 2, Focus 2; Michael Speed 2, Focus 1"), and look up the active investigator by id with a failure if absent.
- **Benefit:** the tests can fail when the view is wrong.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENGT-09 - Tests pin `End phase` in states a real game never reaches

- **Category:** test of unreachable behavior, question for the owner
- **Locations:** `backend/internal/engine/action_test.go:13-57`, `backend/internal/engine/action_test.go:109`, `backend/internal/engine/action.go:13-15`, `backend/internal/engine/action.go:115`
- **Evidence:** `TestEndPhaseMovesToTheNextPhase` applies `End phase` to `engine.Game{Turn: 1, Phase: "Upkeep"}` and `"Movement"` with no investigators, and `TestAvailableActions` expects `End phase` in "Movement without investigators". In a real game Upkeep and Movement always have an active investigator and offer `Done` / `End movement`; `End phase` there comes only from the fallback at the end of `AvailableActions`, which `action.go:13` calls provisional. These rows freeze that fallback and the second phase-transition mechanism of ENG-04.
- **Proposed change:** decide whether a game without investigators is valid. If not, make `Apply` reject it and replace the rows with phase transitions played through the demo game (Upkeep -> Movement by `Done`, Movement -> Arkham Encounters by `End movement`); keep the table only for Other World Encounters and Mythos, where `End phase` is real.
- **Benefit:** tests describe what players can do; ENG-04 can be fixed without rewriting tests of impossible states.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### ENGT-10 - Table rows with fields that only some rows read

- **Category:** test smell (conditional table logic)
- **Locations:** `backend/internal/engine/encounter_draw_test.go:196-242`, `backend/internal/engine/move_delay_test.go:24-56`, `backend/internal/engine/check_effect_test.go:15-62`
- **Evidence:** in `TestADrawnEncounterReportsItsTextAndItsChangesAsEvents`, "`checkPassed` is only read when dice are fixed", `draws` and `after` vary per row, and `FixRolls` is a no-op for rows without dice. `TestAMoveEffect` has a `wantErr` row that returns early, so its `wantAreas` is unused. `TestACheckEffectAppliesTheBranchTheDiceDecide` has a `noClues` flag whose only purpose is to dodge the clue pause (S6), so the failure rows test a different setup from the success rows (and the test runs the abilities-off mode of ENG-16).
- **Proposed change:** split each table by behavior: "an entry's text and its changes are events" without dice, "a check entry reports its roll" with dice; the move to a non-existent area becomes its own guard test; the check-branch rows all use an investigator with no clues (or stop spending explicitly).
- **Benefit:** each row reads as one case with no hidden branches; failures point at one behavior.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENGT-11 - Assertions pack unrelated values into arrays

- **Category:** test readability
- **Locations:** `backend/internal/engine/spend_clues_test.go:76-79`, `backend/internal/engine/spend_clues_test.go:206-208`, `backend/internal/engine/spend_clues_test.go:242-245`, `backend/internal/engine/spend_clues_test.go:254-259`, `backend/internal/engine/move_delay_test.go:29`, `backend/internal/engine/move_delay_test.go:63-64`
- **Evidence:** `[5]int{mandy.Clues, mandy.Money - before.Money, mandy.Sanity - before.Sanity, got.Rolls - game.Rolls, btoi(got.Pending != nil)}` against `[5]int{3, 3, 0, 0, 0}` mixes absolute values, differences, a counter and a boolean turned into an int by the `btoi` helper; a failure prints five bare numbers. `[2]bool // Mandy, Michael` relies on position.
- **Proposed change:** compare a small named struct (`struct{ Clues, Money, Sanity int; Pending bool }`) or assert per field, with absolute expected values from the sheet; delete `btoi`.
- **Benefit:** failure messages name what differs; no arithmetic in assertions.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENGT-12 - Stale comments, a misnamed test and magic slider positions

- **Category:** stale comments, unclear names, magic values
- **Locations:** `backend/internal/engine/movement_test.go:50-53`, `backend/internal/engine/ability_test.go:54-56`, `backend/internal/engine/spend_clues_test.go:159`, `backend/internal/engine/upkeep_test.go:189`, `backend/internal/engine/ability_test.go:64-73`, `backend/internal/engine/check_effect_test.go:12-14`
- **Evidence:** the comment "intoMovement plays Upkeep with Mandy shifting Speed once ..." sits on `intoMovementWithoutShifting`, which shifts nothing. `loreCheck`'s comment says "one success needed" but it takes `required`. `TestWhileAChoiceIsPendingOnlyTheClueActionsAreAvailable` is about a pending check, not a Choice (a glossary term with its own tests in `choice_test.go`). The comment "then End phase for Arkham, Other World and Mythos" predates Arkham Encounters advancing by itself after the draws. `failedCheckOf` maps ids to slider positions (`position := 2`, `3` for Michael) so both reach Lore 3, a fact of the sheets repeated in table columns of `check_effect_test.go`.
- **Proposed change:** fix the four comments and the name (`TestAPendingCheckOffersOnlyTheClueActions`); replace the position numbers with a named helper such as `withLore(t, game, id, 3)` that finds the slider position from the sheet, or with named constants explaining the sheet value they produce.
- **Benefit:** comments that can be trusted; glossary terms used precisely.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### ENGT-13 - Rule tests are coupled to the real content, and reload it on every Action

- **Category:** test design, efficiency, question for the owner
- **Locations:** `backend/internal/engine/helpers_test.go:13-20`, `backend/internal/engine/scenario_test.go:11-22`, `backend/internal/engine/encounter_draw_test.go:197-215`, `backend/internal/engine/encounter_test.go:28`, `backend/internal/engine/setup_test.go:33-49`, `backend/internal/engine/setup_content_test.go:20-33`
- **Evidence:** every test except `setup_content_test.go` loads `../../../content` through `contentyaml`, and the expectations restate the content: full card texts of three encounter cards (one 300-character `speedCheckText`), the sheets' Sanity/Stamina/money/clues, the district of each location. A copy edit or a balance change in `content/` breaks engine rule tests that are not about that card. `loadContent` re-reads and re-parses the YAML on every call, and `play`, `playOn`, `actionsOf` and `viewOf` call it once per Action, so the 11-turn scenario parses the content dozens of times; the package still runs in about 0.8 s, but the cost grows with every content file and every scenario. `smallContent` shows that content built in Go is already possible.
- **Proposed change:** load the real content once per test binary (`sync.OnceValues` in `helpers_test.go`). **Question for the owner:** should rule tests use a small Go-built fixture (two investigators, a few locations, a few cards written for the test) and keep the real `content/` for the demo, the scenario tests and the content validation test of D13? Card texts in event expectations would then be the fixture's short texts.
- **Benefit:** rule tests fail only for rule changes; content authors can edit `content/` without touching engine tests; the suite stays fast as content grows.
- **Risk:** a fixture can drift from the real content; the scenario tests and D13's validation test still cover the real files.
- **Effort:** M
- **Priority:** P3

### ENGT-14 - Guard tests of uneven strength, and one missing guard

- **Category:** missing guard cases, consistency
- **Locations:** `backend/internal/engine/upkeep_test.go:138-146`, `backend/internal/engine/choice_test.go:154-171`, `backend/internal/engine/street_skip_test.go:64-75`, `backend/internal/engine/setup_content_test.go:52-62`, `backend/internal/engine/ability_test.go:351-374`
- **Evidence:** most rejection tests assert `errors.Is(err, engine.ErrActionNotAvailable)` and that the game is unchanged, but `TestShiftingPastTheEndIsRejected` accepts any error and does not check the game; `TestADecisionThatFailsKeepsTheChoicePending` says "the game is returned as it was" yet checks only `Choice`; `TestEndingMovementWithAnUnknownFirstPlayerFails` does not check the returned game; `TestNewGameFailsOnAnAncientOneThatDoesNotExist` accepts any error. The ENG-19 case (spending the last clue on a failed check while the re-roll is still offered) has no test: `TestAFailedCheckOffersCluesAndTheAbilityTogether` covers only the ability-first order.
- **Proposed change:** use one guard shape everywhere: the specific sentinel (add one for an unknown Ancient One if the API maps it) plus `assertUnchanged` from ENGT-07. Add the clue-first test of ENG-19 once the owner has decided the behaviour.
- **Benefit:** a guard fails for the right reason, as D17's red rule assumes; the ENG-19 path gets its test once its behaviour is decided.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

## Area 4 - content/, backend/internal/content, backend/internal/contentyaml

Scope: the YAML files of `content/` and its `README.md`, the content types and their validation (`content.go`, `encounters.go`), the YAML loader (`contentyaml.go`) and the tests of both packages. Findings use the `CNT-` prefix.

The split of D13 holds: `content` imports no YAML or file package, the loader is strict (known fields, one document, no empty file, required sheet keys), and the validation errors name the file, the entry and the field, which is what a content author needs. The findings cluster around three themes: the content types double as the wire and save format without a clear owner of their JSON shape (and the generated TypeScript gets it wrong), the encounter effect tree is walked by four hand-written recursions, and the same "list of known values" is written three different ways.

### CNT-01 - Generated TypeScript for content types uses the YAML names, not the JSON the API sends

- **Category:** correctness, leaky boundary, decision-review
- **Locations:** `backend/tygo.yaml:1-14`, `frontend/src/generated/content.ts:65-76`, `frontend/src/generated/content.ts:88-93`, `frontend/src/generated/content.ts:166-180`, `frontend/src/generated/engine.ts:127-128`, `frontend/src/generated/engine.ts:215-216`, `backend/internal/content/encounters.go:55-72`, `backend/internal/content/content.go:58-69`, `backend/internal/content/content.go:79-90`
- **Evidence:** `make gen` is up to date (it regenerates with no diff), yet the generated `Effect` interface has `on_success`, `on_failure`, `on_accept`, `on_decline` (the YAML tags), while `json.Marshal` of `content.Effect` writes `onSuccess`, `onFailure`, `onAccept`, `onDecline` (its JSON tags) and omits empty fields that the TypeScript type declares as required (`stat: Stat`, `amount: number`, ...). `Investigator` has only YAML tags, so the TypeScript says `starting_location` while Go's JSON encoder would write `StartingLocation`; `Content` is generated with `Locations`, `Streets`, ... although it is never sent. On the engine side the same `content.Effect` that does travel on the wire (`Choice.OnAccept`/`OnDecline` in `PlayerView`, `PendingCheck.Check`/`Rest` in the Game State) has no type mapping, so it is generated as `any`. Only `Area`, `AncientOne` and `Skill` are actually imported by the front end today, so nothing is broken yet, but D12's promise ("the front end never uses a field the back end no longer sends") does not hold for the rest of `content.ts`: the first component that reads a choice's effects through these types gets wrong names and no compiler error.
- **Proposed change:** decide which content types are part of the wire contract (today `Area`, `AncientOne`, `Skill`, `Effect`) and generate only those, with JSON names: give every wire type matching JSON tags, add `content.Effect` to the engine package's `type_mappings` so `Choice` and `PendingCheck` are typed, and stop generating `Content`, `Investigator`, `Sliders`, `EncounterCard`, `PendingEffect` (exclude them, or move the YAML-only types so tygo does not see them). Add a check (a unit test that marshals one `Effect` and compares its keys with the generated interface, or a tygo option if it has one) so the mismatch cannot come back. **Question for the owner:** should D12 say explicitly that generated types must use the JSON names and that YAML-only types are not generated?
- **Benefit:** the generated types describe what the API really sends; `Effect` stops being `any` on the front end.
- **Risk:** low; only types the front end does not import yet change.
- **Effort:** S
- **Priority:** P2

### CNT-02 - Content types are also the save format and the view format, with no owner of that shape

- **Category:** leaky boundary, hidden coupling, question for the owner
- **Locations:** `backend/internal/content/encounters.go:55-72`, `backend/internal/engine/check.go:60-61`, `backend/internal/engine/state.go:53-54`, `backend/internal/engine/view.go:42-44`
- **Evidence:** the JSON tags of `content.Effect` decide the shape of the Game State (`PendingCheck.Check`, `PendingCheck.Rest`, `Choice.OnAccept`, `Choice.OnDecline` embed whole effect trees) and of `PlayerView`, and `content.Area`/`content.AncientOne` are embedded in the view. A content refactor (renaming a field, splitting the fat `Effect` of CNT-04) therefore changes the D14 save format and the API without touching the engine or API packages. The game also stores copies of content in its state, where everything else in the Game State references content by id (D18).
- **Proposed change:** **question for the owner:** should a pause store a reference (card id, location, path of the effect in its tree, e.g. `[0, "onFailure", 1]`) instead of a copy of the effects, as D18 does for every other piece of content? If the copy stays, record in D14 that `content.Effect`'s JSON tags are part of the save format, so a reviewer treats a change to them as a save-format change.
- **Benefit:** content stays data that can change independently of saves; the save format is explicit.
- **Risk:** a reference needs the content to resolve the pause on load, which D18 already requires for everything else; changing it after saves exist on disk needs a migration, so the cheapest moment is before D14 saves are written (see ENG-01).
- **Effort:** M
- **Priority:** P3

### CNT-03 - The effect tree is walked by four hand-written recursions, each listing the branches

- **Category:** duplication
- **Locations:** `backend/internal/content/encounters.go:200-210`, `backend/internal/content/encounters.go:212-225`, `backend/internal/content/encounters.go:257-269`, `backend/internal/content/encounters.go:297-309`, `backend/internal/content/encounters.go:311-324`
- **Evidence:** `containsChoice` and `validateMoves` iterate `[][]Effect{effect.OnSuccess, effect.OnFailure, effect.OnAccept, effect.OnDecline}`; `pendingTexts` appends the four branches one by one; `validateCheck` and `validateChoice` each recurse into their own two branches. `validateMoves` is a second full walk only because `validateEffects` is a free function without access to the areas. Adding a branch field (an effect with `on_pass_each`, or the table outcome of `miskatonic-u-4`/library) means editing five places, and forgetting one silently skips validation or the pending list inside that branch.
- **Proposed change:** one `func (e Effect) Branches() [][]Effect` (or an `iter.Seq` walker `func Walk(effects []Effect) iter.Seq[Effect]`) used by all of them, and make the validation a method of `Content` (or take the area set) so moves are checked in the same pass as the rest.
- **Benefit:** one place knows the shape of the tree; adding an effect type with branches is one edit.
- **Risk:** low; the table tests of `encounters_test.go` cover every branch case.
- **Effort:** S
- **Priority:** P2

### CNT-04 - `Effect` is a fat union: fields that do not belong to the type are silently accepted

- **Category:** primitive obsession, error handling gap
- **Locations:** `backend/internal/content/encounters.go:52-72`, `backend/internal/content/encounters.go:227-253`
- **Evidence:** one struct carries the fields of seven effect types (`Stat`, `Amount`, `Text`, `Skill`, `Modifier`, `Required`, four branch lists, `To`, `Cost`). `KnownFields(true)` rejects a misspelled key, but not a key on the wrong type: `{type: lose, stat: sanity, amount: 1, to: library}`, `{type: move, to: library, amount: 2}` or `{type: check, ..., on_accept: [...]}` load without error and the extra field is ignored. `delay` accepts anything (`case EffectDelay:` is empty). The doc comment of `Effect` describes gain, lose, pending and check, but not move, delay or choice (stale since D22/D23).
- **Proposed change:** in `validateEffect`, reject fields that the effect type does not use (a small table per type of the fields it allows, checked against the non-zero fields), and update the doc comment to list every type. A typed union (an interface with one struct per type, decoded by a custom `UnmarshalYAML`) is the bigger alternative; it is not proposed now because of CNT-02's coupling to the save format.
- **Benefit:** a transcription mistake fails at load (the promise of D13) instead of silently doing less than the card says.
- **Risk:** low; one table test row per type.
- **Effort:** S
- **Priority:** P2

### CNT-05 - Three ways to say "the known values of this enum"

- **Category:** consistency, duplication
- **Locations:** `backend/internal/content/encounters.go:49-50`, `backend/internal/content/encounters.go:230`, `backend/internal/content/encounters.go:228-251`, `backend/internal/content/content.go:255-259`
- **Evidence:** skills have an exported list (`var Skills = []Skill{...}`, "the one list that says which skills exist") checked with `slices.Contains(Skills, ...)`; stats have an inline literal `[]Stat{StatStamina, StatSanity, StatMoney, StatClues}` inside `validateEffect`; ability rules and effect types are checked by a `switch` with an empty case. Adding a stat, a rule or an effect type means finding the right one of three patterns; ENG-24 shows the engine already handles unknown stats and skills differently partly because of this.
- **Proposed change:** one pattern: an exported list per enum (`Stats`, `AbilityRules`, `EffectTypes`) next to its constants, used by validation (and by the engine where it needs to enumerate).
- **Benefit:** the set of known values lives next to the constants; validation reads the same way for every enum.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### CNT-06 - The sheet stats are named in three places, and the investigators file is parsed twice

- **Category:** duplication, hidden coupling
- **Locations:** `backend/internal/content/content.go:62-66`, `backend/internal/content/content.go:240-249`, `backend/internal/contentyaml/contentyaml.go:36-42`, `backend/internal/contentyaml/contentyaml.go:89-117`
- **Evidence:** the five sheet values are named by their YAML tags on `Investigator`, again as strings in `validateSheet`'s table (`{"sanity", investigator.Sanity}`, ...) and a third time in `requiredSheetKeys = []string{"sanity", "stamina", "focus", "money", "clues"}`. Renaming a tag or adding a sheet value (e.g. a starting Blessing) needs all three in step, and nothing checks it. To find missing keys, `requireKeys` reads and unmarshals `investigators.yaml` a second time into `[]map[string]any`, after `decodeFile` already decoded it. The loader already has the right pattern for a YAML-only shape: `location` wraps `content.Area` with the YAML-only `District`.
- **Proposed change:** decode the sheet into a loader-local `sheet` struct whose five values are `*int` (missing or null both decode to `nil`), fail on `nil` naming the entry and the key, then convert to `content.Investigator`. This keeps D13's split (the domain type stays plain values) and drops `requireKeys`, `requiredSheetKeys` and the second parse.
- **Benefit:** one parse, one list of required keys (the struct itself), and the same wrapper pattern as `location`.
- **Risk:** low; `TestLoadFailsOnAnInvestigatorWithoutARequiredKey` and `...WithANullRequiredKey` pin the behavior.
- **Effort:** S
- **Priority:** P3

### CNT-07 - `Content` exposes its slices for anyone to change, but copies `Areas()` defensively

- **Category:** consistency, needless mutability
- **Locations:** `backend/internal/content/content.go:77-90`, `backend/internal/content/content.go:110-118`, `backend/internal/content/encounters.go:271-280`, `backend/internal/engine/setup.go:29`, `backend/internal/engine/movement.go:128`, `backend/internal/engine/encounter_draw.go:16`
- **Evidence:** the package comment says content "never changes", and `Areas()` deep-copies the board "so it cannot change the content" (with a test, `TestAreasReturnsACopy`). Yet `Locations`, `Streets`, `Investigators` and `AncientOnes` are exported fields that the engine reads directly (`loaded.Investigators`, `loaded.Streets`, `loaded.Locations`) and could modify, and `Deck` returns cards whose `Entries` and effect slices are shared with the content. The same data is held twice (`Locations`/`Streets` and the concatenated `areas`; `Investigators` and the `investigators` map).
- **Proposed change:** pick one rule. Either content is immutable by convention (drop the copy in `Areas()` and its test, keep exported fields), or it is enforced (unexport the four fields, add `Locations()`, `Streets()`, `Investigators()` accessors in content order, and document that returned values must not be modified). The second matches the package comment; deep copies are only needed if a caller is expected to mutate.
- **Benefit:** one consistent contract for every content accessor.
- **Risk:** low; the change is mechanical in the engine.
- **Effort:** S
- **Priority:** P3

### CNT-08 - No lookup of an area by id: four linear scans, one of them cloning the whole board

- **Category:** missing abstraction, efficiency
- **Locations:** `backend/internal/content/encounters.go:139-143`, `backend/internal/content/encounters.go:259`, `backend/internal/content/content.go:216-235`, `backend/internal/engine/encounter.go:309`
- **Evidence:** investigators and Ancient Ones have `map`-backed lookups (`Investigator(id)`, `AncientOne(id)`), areas do not. `districtLocations` scans `c.Locations` for each key of `districtOf`, `validateMoves` scans `c.areas` for each move, `connectBack` builds a fresh index on each call, and the engine's `moveTo` calls `loaded.Areas()` (a deep copy of every area and its connections) just to test whether one id exists.
- **Proposed change:** index areas in `New` like the other kinds and expose `Area(id) (Area, bool)`; use it in all four places.
- **Benefit:** the same lookup shape for every content kind; no board copy per move.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### CNT-09 - Two-step construction with positional slices: `New` then `WithEncounters`

- **Category:** data clump, API design
- **Locations:** `backend/internal/content/content.go:92-108`, `backend/internal/content/encounters.go:98-128`, `backend/internal/contentyaml/contentyaml.go:51-55`
- **Evidence:** `New(locations, streets []Area, investigators []Investigator, ancientOnes []AncientOne)` takes four positional slices (two of the same type, easy to swap) and returns a `Content` that is valid but has no encounters and a nil `districtOf`; `WithEncounters(districtOf, cards)` must be called next, and the only production caller (`contentyaml.Load`) always calls both. A test or a future caller that forgets the second step gets a game in which nobody ever has an Arkham encounter (`DistrictOf` returns "" for every location, `backend/internal/engine/encounter_draw.go:52`), with no error. Encounter cards are also the only content kind without an exported field.
- **Proposed change:** one constructor taking a struct of named parts, `New(Parts{Locations, Streets, Investigators, AncientOnes, Districts, Encounters})`, validating everything at once; tests build `Parts` from a valid value and break one field (which they already do with their `parts` type in `content_test.go:11-16`).
- **Benefit:** no half-built content; named fields instead of positional slices; the test helper becomes the production type.
- **Risk:** low; the constructor has one production caller.
- **Effort:** S
- **Priority:** P3

### CNT-10 - Stale and dead bits in the content package and files

- **Category:** stale comments, dead code
- **Locations:** `backend/internal/content/encounters.go:295-296`, `backend/internal/content/encounters.go:52-54`, `content/encounters.yaml:46`, `backend/internal/content/encounters.go:107-115`, `backend/internal/content/content.go:143-157`
- **Evidence:** `pendingTexts`' comment says "including those inside the branches of a check", but it also walks choice branches. `Effect`'s comment covers four of seven types (CNT-04). The anchor `&md2-docks` is never referenced: the entry became a real check in S5 and the header says anchors exist only to repeat text into pending effects. The duplicate-id and missing-id check of encounter cards repeats `checkIdentities` by hand because cards have no name.
- **Proposed change:** fix the two comments; drop the unused anchor; let `checkIdentities` take entries whose name is optional (or split the name check out) so cards use it too.
- **Benefit:** comments that match the code; one id check for every content kind.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### CNT-11 - Content questions for the owner: a duplicated card text and pending effects that are now expressible

- **Category:** content correctness, question for the owner
- **Locations:** `content/encounters.yaml:199-202`, `content/encounters.yaml:230-233`, `content/encounters.yaml:68-74`, `content/encounters.yaml:153-162`, `content/encounters.yaml:205-214`
- **Evidence:** the Administration entries of `miskatonic-u-2` and `miskatonic-u-3` have the same text word for word ("You discuss with the President of the University the possibility of selling a monograph. Pass a Lore (-1) check to close the sale and gain $5."). That can be true of the printed cards or a copy-paste slip in the transcription; nothing records which. Since S5 (checks) and S8 (choices and moves) the engine can express checks, losses and moves, yet `merchant-district-2`/unvisited-isle ("Pass a Will (-2) check or lose 3 Sanity") is still entirely pending although every part of it is expressible; `merchant-district-5`/unvisited-isle keeps a hand-written partial text (`Pass a Will (-1) check to avoid losing 1 Sanity as well.`) that is also expressible now; `miskatonic-u-2`/library's failure branch (go to the street) is expressible with only the Tome draw pending. The plan says "each later slice turns its own into real effects", which leaves cards no slice owns pending forever.
- **Proposed change:** **questions for the owner:** (1) are the two Administration texts really identical in the photos? (2) should a content-only slice convert every pending effect that the current effect types can express, and should the plan say that each slice that adds an effect type sweeps the cards for it? `TestThePendingEffectsOfTheContent` is the checklist to shrink.
- **Benefit:** the demo plays more of what the cards say with no engine change; a transcription error, if any, is caught.
- **Risk:** converting cards changes the demo seed's scenario expectations (ENGT-01, ENGT-02).
- **Effort:** S
- **Priority:** P3

### CNT-12 - Error-assertion loops repeated instead of the existing helper; two near-identical key tests

- **Category:** test smell, duplication
- **Locations:** `backend/internal/contentyaml/contentyaml_test.go:140-144`, `backend/internal/contentyaml/contentyaml_test.go:180-187`, `backend/internal/contentyaml/contentyaml_test.go:192-253`, `backend/internal/contentyaml/contentyaml_test.go:293-303`, `backend/internal/content/content_test.go:141-148`, `backend/internal/content/encounters_test.go:211-218`, `backend/internal/content/encounters_test.go:293-298`
- **Evidence:** `contentyaml_test.go` has `assertErrorMentions` but uses it in only three tests; five other places write the same "nil error, then `strings.Contains` for each want" loop inline, with slightly different messages ("want it to name" / "want it to mention"). `TestLoadFailsOnAnInvestigatorWithoutARequiredKey` and `TestLoadFailsOnAnInvestigatorWithANullRequiredKey` are the same 30-line body with a different replacement for the line (`""` vs. a null form). `TestWithEncountersFailsOnADistrictOfSomethingThatIsNotALocation` asserts `err == nil || !strings.Contains(...)` in one condition, so a nil error prints `error = <nil>` with no clear cause.
- **Proposed change:** one `assertErrorMentions` per package (the content package gets the same helper) used by every error test; merge the two key tests into one table with a `replacement` column (`""` for a missing key).
- **Benefit:** shorter tests with uniform failure messages; one place to change the assertion style.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### CNT-13 - Transcription tests restate the content files, and some restate them twice

- **Category:** test design, question for the owner
- **Locations:** `backend/internal/contentyaml/contentyaml_test.go:45-95`, `backend/internal/contentyaml/contentyaml_test.go:322-363`, `backend/internal/contentyaml/contentyaml_test.go:365-393`, `backend/internal/contentyaml/contentyaml_test.go:395-446`, `backend/internal/contentyaml/contentyaml_test.go:448-461`, `backend/internal/contentyaml/contentyaml_test.go:494-506`
- **Evidence:** D13 asks for a validation test over all of `content/` (cross references exist, values in range); that is done by `Load` itself. On top of it, the tests copy the content: the map's ids and connections (three tests, plus the `districts` table that restates `district:` of `locations.yaml`), both full sheets including the full ability texts, the deck size `5`, and full card texts (`docksText`). Each content edit therefore needs the same edit in the test, and the test can only confirm that the two copies agree, not that either matches the photos. `findEntry` searches only the districts of the hardcoded `districts` table, so a card of a new district is "not found" even though it loaded. `TestLoadFailsOnACardEntryForALocationOfAnotherDistrict` repeats a case already in `TestWithEncountersFailsOnInvalidCards` (`encounters_test.go:58-60`).
- **Proposed change:** **question for the owner:** are these transcription pins wanted (a second reading of each photo, written independently), or should the real-content tests keep only properties (every district with locations has a deck, every card covers its district, the pending checklist) plus the few values that engine rules depend on? If they stay, derive `districts` from the loaded content, and let `findEntry` search all cards. Drop the duplicate loader case or reduce it to what only the loader does (mapping `district:` into `districtOf`).
- **Benefit:** content edits touch one file; tests check properties that can actually fail for a reason.
- **Risk:** fewer pins on transcribed values; the photos remain the only reference.
- **Effort:** S
- **Priority:** P3

## Area 5 - backend/internal/api, backend/internal/games, backend/internal/web, backend/cmd

Scope: the HTTP adapter (`api.go` and its tests), the in-memory store (`memory.go`, `demo.go`), the embedded front end (`web.go`) and the server's `main.go`. Findings use the `API-` prefix. Where the demo game is set up (`DemoGameID`, the seed and the Ancient One in the engine) is already ENG-10 and is not repeated here.

This layer is the thinnest part of the code base and keeps D10 and D11: the handlers decode, call `engine.Apply`/`engine.ViewOf` and encode, with no rule-dependent branching; the `Games` interface is declared by its consumer (D4); a response is encoded fully before anything is sent, and an Action whose view cannot be composed is rolled back inside the store's atomic `Update`, with a test for each. The findings are about what is not checked: the store's thread safety rests on the engine's hand-written copy-on-write and nothing runs with the race detector; the request decoding is lenient where the content loader is strict; error responses are outside the generated contract; and a few rough edges in the server's wiring and in the tests.

### API-01 - The store's thread safety rests on the engine's copy-on-write, and no test runs with the race detector

- **Category:** hidden coupling, test gap
- **Locations:** `backend/internal/games/memory.go:32-38`, `backend/internal/games/memory.go:40-56`, `backend/internal/api/api.go:30-37`, `backend/internal/api/api_test.go:129-170`, `Makefile:12`
- **Evidence:** `Get` returns a value copy of `engine.Game` under a read lock and the GET handler composes the view after the lock is released, while `Update` runs `engine.Apply` on the same stored game under the write lock. `engine.Game` holds slices, maps and pointers (`Investigators`, `Decks`, `Pending`, ...), so the copies share their backing arrays: the store is only race-free because every engine step clones before it writes (ENG-07, 24 hand-written clones). A forgotten clone in a future step becomes a data race between a GET and a POST, not a test failure. `TestSimultaneousActionsAreAllApplied` sends only concurrent POSTs (all serialized by the write lock), never a GET in parallel with a POST, and `make test-backend` runs `go test -count=1 ./...` without `-race`, as do the CI workflow and `.claude/flow.json`. (`go test -race ./...` passes today, in about 8 s for the engine.)
- **Proposed change:** run the backend tests with `-race` in `make test-backend` (and so in CI and the done gate), and add GETs to the concurrent burst of the API test so the read path races against the write path. With ENG-07's single `Game.clone()` at the top of `Apply`, the guarantee the store relies on lives in one place.
- **Benefit:** a missed clone is caught by the test suite instead of corrupting a game at run time; the store's contract with the engine becomes checked rather than assumed.
- **Risk:** `-race` makes the engine tests about ten times slower (0.8 s to 8 s); still well inside the done gate.
- **Effort:** S
- **Priority:** P2

### API-02 - Request decoding is lenient: trailing data and unknown fields are accepted

- **Category:** error handling gap, consistency
- **Locations:** `backend/internal/api/api.go:39-48`, `backend/internal/engine/action.go:69-74`
- **Evidence:** the body is read with one `json.NewDecoder(...).Decode(&action)`, which ignores unknown fields and anything after the first JSON value. Verified against the running binary: `POST /api/games/demo/actions` with the body `{"type":"Done"} trailing junk` answers `200 OK` and applies `Done`. A misspelled field (`{"type":"Move","too":"library"}`) decodes to an Action with an empty `To` and comes back as `422 action not available`, which points the client at the wrong problem. The content loader is strict on purpose (D13: unknown or misspelled fields are errors); the API, the other input of the system, is not.
- **Proposed change:** call `DisallowUnknownFields()` on the decoder and reject a body that has more than one JSON value (a second `Decode` must return `io.EOF`), both answering `400 invalid action`; add a test for each case.
- **Benefit:** a client bug surfaces as a 400 that names the cause; the two inputs of the system follow the same strictness rule.
- **Risk:** low: the front end sends `JSON.stringify(action)` of the generated `Action` type, which has only known fields.
- **Effort:** S
- **Priority:** P3

### API-03 - Error responses are untyped plain text, outside the generated contract, and the front end discards them

- **Category:** consistency, leaky boundary, question for the owner
- **Locations:** `backend/internal/api/api.go:43`, `backend/internal/api/api.go:46`, `backend/internal/api/api.go:58-68`, `backend/internal/api/api.go:77-78`, `frontend/src/api.ts:26-30`
- **Evidence:** a successful response is JSON of a generated type (`PlayerView`); every error is `http.Error` with `text/plain` and a free-form body (`request body too large`, `invalid action`, `err.Error()` for 422, `internal server error`). For 422 the body is whatever the wrapped error says, so its wording depends on how the engine wraps `ErrActionNotAvailable`. The front end never reads these bodies: `requestView` throws `Could not ... (HTTP 422)` from the status alone, so the server's messages reach no one but `curl`.
- **Proposed change:** **question for the owner:** should errors be part of the D12 contract? Either (a) a small Go type such as `api.Error{Code string; Message string}` sent as JSON for every 4xx/5xx and generated with tygo, so the front end can show why an Action was refused, or (b) keep plain text but send fixed messages per status (not `err.Error()`), and record that the status code is the whole contract. Either way, one helper writes every error response.
- **Benefit:** one shape for every response; error wording no longer depends on engine error wrapping; the front end can explain a refusal when Phase 4 brings concurrent players.
- **Risk:** low; (a) touches the front end's error path (area 6).
- **Effort:** S
- **Priority:** P3

### API-04 - The consumer's `Games` interface still depends on the `games` package, and reports "not found" two ways

- **Category:** hidden coupling, consistency, simplification
- **Locations:** `backend/internal/api/api.go:13`, `backend/internal/api/api.go:19-24`, `backend/internal/api/api.go:50-59`, `backend/internal/games/memory.go:11-12`, `backend/internal/games/memory.go:32-38`, `backend/internal/games/memory.go:43-49`
- **Evidence:** `Games` is declared in `api` (D4: interfaces belong to their consumer), but its doc comment requires implementations to "return games.ErrNotFound for an unknown id", so `api` imports `games` only for that sentinel and any other implementation must import `games` too. Absence is reported as a `bool` by `Get` and as an error by `Update`. `Update` also returns the new `engine.Game`, which its only caller discards (`_, err := store.Update(...)`): the POST handler already captures the view inside the closure.
- **Proposed change:** declare the sentinel where the interface is (`api.ErrGameNotFound`, or let `Update` return `(found bool, err error)`), use one convention for absence in both methods, and drop the unused `engine.Game` result from `Update`. Keep the interface in `api`.
- **Benefit:** the interface is self-contained and as small as its one caller needs; a second store (D14 files on disk) implements it without importing the in-memory one.
- **Risk:** none beyond the edit.
- **Effort:** S
- **Priority:** P3

### API-05 - Without a built front end, the server answers `/` with a directory listing

- **Category:** error handling gap, developer experience
- **Locations:** `backend/internal/web/web.go:10-20`, `backend/internal/web/dist/.gitkeep`, `Makefile:28-33`, `Makefile:35-40`
- **Evidence:** `dist` holds only `.gitkeep` on a clean clone (the `build` target keeps it so the embed compiles). `go build ./cmd/arkham` (or `make dev`, which builds the binary without building the front end) embeds that empty directory, and `http.FileServerFS` then lists it. Verified against the running binary: `GET /` returns `200` with an HTML page linking to `.gitkeep`. Directory listing stays on after `make build` too, for any directory of the built front end without an `index.html`. `Handler` also panics on an error that `fs.Sub` cannot return for a constant, valid path.
- **Proposed change:** if `dist` has no `index.html`, serve a short `503` page saying "front end not built: run make build, or use make dev and open the Vite server"; serve files without directory listings (wrap the file system so directories without `index.html` are `404`). Replace the panic with the `fs.Sub` result checked once at start-up in `main`, or keep it with a comment saying why it cannot fail.
- **Benefit:** a developer who runs the Go server directly sees what to do instead of a stray file listing; no accidental listing of build output.
- **Risk:** low.
- **Effort:** S
- **Priority:** P3

### API-06 - Server wiring: the content default depends on the working directory, no timeouts, untested `/api` mount

- **Category:** robustness, question for the owner
- **Locations:** `backend/cmd/arkham/main.go:18-20`, `backend/cmd/arkham/main.go:32-34`, `backend/cmd/arkham/main.go:36-42`
- **Evidence:** `-content` defaults to `"content"`, relative to the working directory, so `bin/arkham` works from the repository root (as `make dev` runs it) and fails at start-up from anywhere else, although the front end is embedded in the binary. `http.Serve(listener, mux)` uses a zero-value server: no `ReadHeaderTimeout`, `ReadTimeout` or `IdleTimeout`, and no graceful shutdown on `SIGINT`/`SIGTERM` (the store is in memory, so nothing is lost today). The `/api` prefix stripping, the one routing decision of the binary, is covered only by the E2E tests, and `cmd/arkham` has no test.
- **Proposed change:** set timeouts on an explicit `http.Server` (a `ReadHeaderTimeout` at least) now, since the cost is one struct literal. **Question for the owner:** should the binary be runnable from any directory (embed `content/` as well, keeping `-content` as an override for the E2E content copies), or is "run from the repository root" the intended contract? If the latter, say so in the flag's usage text. Graceful shutdown can wait until D14 saves exist, when an in-flight write matters.
- **Benefit:** the play-mode binary (D16) behaves the same from any directory; the server is ready for the remote multiplayer of Phase 4 without a slow-client hole.
- **Risk:** low; embedding the content would mean a rebuild to change content in play mode, which is why it is a question.
- **Effort:** S
- **Priority:** P3

### API-07 - The store's contract is tested only through HTTP, by a concurrency test scripted on the demo seed

- **Category:** test design, test smell
- **Locations:** `backend/internal/games/memory.go:40-56`, `backend/internal/api/api_test.go:129-170`, `backend/internal/api/api_test.go:198-218`
- **Evidence:** `games` has no test file. Its contract (`Update` is atomic, a failing `change` leaves the game as it was, an unknown id is `ErrNotFound`) is checked only by API tests. `TestSimultaneousActionsAreAllApplied` needs a game in a phase where `End phase` is available, so it plays the demo game by hand each turn and sends `Keep roll` and `Decline` blind, ignoring their responses, because whether a check failed or a choice was offered depends on what the demo seed draws and rolls (the same seed coupling as ENGT-01). A content or seed change can make the script go out of step; the test then fails on the final turn count, far from the cause. The burst itself relies on `End phase` being rejected after two successes, an engine rule, to count atomic updates.
- **Proposed change:** test `games.Memory` directly in its own package: N goroutines each `Update` a counter field (e.g. `Turn++`) and the result is exactly N; a failing `change` leaves the stored game unchanged; an unknown id gives `ErrNotFound`. Reduce the API concurrency test to what only HTTP adds (concurrent GETs and POSTs on one game, see API-01), starting from a game built in the test in the state it needs instead of the demo script.
- **Benefit:** the store's guarantees are pinned where they are implemented, independent of content and seed; the API test stops being a hidden scenario test.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### API-08 - API test helpers: content loaded three ways, two view decoders, and a GET helper that cannot reuse a server

- **Category:** test smell, duplication
- **Locations:** `backend/internal/api/api_test.go:21-32`, `backend/internal/api/api_test.go:34-39`, `backend/internal/api/api_test.go:50-56`, `backend/internal/api/api_test.go:62-77`, `backend/internal/api/api_test.go:113-127`, `backend/internal/api/api_test.go:121-123`, `backend/internal/api/api_test.go:161-163`, `backend/internal/api/api_test.go:201-204`, `backend/internal/api/api_test.go:224-227`, `backend/internal/api/api_test.go:239-242`
- **Evidence:** `contentyaml.Load(os.DirFS("../../../content"))` with its error check is written three times. The first test decodes into an anonymous struct identical to the named `view` declared right after it, instead of `decodeView`. `get(t, path)` builds a new server on each call, while `post(handler, ...)` takes one, so every "GET after a POST" is written inline with `httptest.NewRecorder` (three times). `TestPostAnActionThatIsNotAvailableIsRejectedAndTheGameIsUnchanged` accepts any 4xx (`response.Code < 400 || response.Code >= 500`) where the handler has exactly one answer, `422`, and checks only turn and phase, not the whole game as the two other "unchanged" tests do with `reflect.DeepEqual` on the store. The `400 invalid action` branch (`api.go:46`) has no test.
- **Proposed change:** one `loadContent(t)` helper; `get(handler, path)` with the same shape as `post`; use `decodeView` in the first test; assert `422` exactly and compare the stored game before and after (as `corruptServer`'s tests do); add a test for a malformed body (and for API-02's cases).
- **Benefit:** shorter tests with one way to do each thing; the guard test pins the actual contract.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

## Area 6 - frontend/src

Scope: the Svelte 5 SPA (`main.ts`, `api.ts`, `App.svelte` and its five components), its component tests (`*.test.ts`, 11 tests that run in about 1 s) and the generated contract (`generated/engine.ts`, `generated/content.ts`). Findings use the `FE-` prefix. The generated content types using YAML names (CNT-01) and the action type doubling as the button label (ENG-12) are not repeated here; the Playwright suites are area 7.

The front end keeps D15 and D17: a single screen with no router, components that only render the Player View and emit Actions, no rule logic, few component tests, and one request at a time so a late answer never overwrites a newer one. Its types come from the generated files, as D12 asks. The findings are about the edges of that contract: the components still spell some wire ids by hand next to the generated constants, the same "name of this id" lookup and the same display-label job are written several times, the error and in-flight paths are tested nowhere, and the component tests mix fixture and assertion styles.

### FE-01 - Wire ids are spelled by hand next to the generated constants

- **Category:** consistency, magic values
- **Locations:** `frontend/src/ActionList.svelte:16-20`, `frontend/src/ActionList.svelte:23`, `frontend/src/ActionList.svelte:26`, `frontend/src/App.svelte:43`, `frontend/src/App.svelte:8`, `frontend/src/generated/engine.ts:32`, `frontend/src/generated/engine.ts:40`, `frontend/src/generated/engine.ts:71-77`, `frontend/src/generated/engine.ts:159`
- **Evidence:** `labelOf` compares `action.type === 'Shift slider'` and `action.type === 'Move'`, `App.svelte` tests `view.phase === 'Movement'`, and `sliderNames` is a `Record<string, string>` keyed by the literals `'speed-sneak'`, `'fight-will'`, `'lore-luck'`. The generated module already exports `ActionShiftSlider`, `ActionMove`, `PhaseMovement`, `SliderSpeedSneak`... and the `Slider` union, and `App.svelte` does import `DemoGameID` from it, so the same file mixes both styles. The project review rules (SKILL.md line 15, D12) ask for "no hand-written duplicates in the front end": if the back end renames a slider or an action, `svelte-check` stays green and the button silently loses its label or the movement points line disappears. The `Phase` comparison is caught by the type checker today only because `Phase` is a union; `ActionType` is a plain `string` (`engine.ts:22`), so a misspelled action literal is never caught.
- **Proposed change:** import and compare the generated constants (`ActionShiftSlider`, `ActionMove`, `PhaseMovement`), and type the slider map as `Record<Slider, string>` keyed by `SliderSpeedSneak` etc., so a new or renamed slider fails `svelte-check`.
- **Benefit:** the contract D12 promises holds in the components too; renames on the Go side surface as type errors in the same pull request.
- **Risk:** none.
- **Effort:** S
- **Priority:** P2

### FE-02 - The error path and the "one request at a time" guarantee are tested nowhere

- **Category:** test gap, error handling gap
- **Locations:** `frontend/src/api.ts:21-31`, `frontend/src/App.svelte:11-13`, `frontend/src/App.svelte:22-31`, `frontend/src/App.svelte:34-36`
- **Evidence:** `requestView` turns a non-200 answer into `Could not <what> (HTTP <status>)`, and `App.svelte` shows it in a `role="alert"` paragraph and re-enables the Actions in `finally`. There is no `api.test.ts`, no component test of `App.svelte`, and no e2e spec that makes the server fail: `grep` for `Could not` and `alert` finds nothing in `src/*.test.ts` or `e2e/`. The `pending` flag, which the comment on line 12 presents as the reason a late response can never overwrite a newer one, is only exercised indirectly (`ActionList.test.ts:26-35` checks the `disabled` prop, not that `App` sets it while a request is in flight). `fail(cause: Error)` also assumes every rejection is an `Error`; a rejection with any other value would render an empty alert. The error body the server sends is discarded (API-03).
- **Proposed change:** add `api.test.ts` with a stubbed `fetch` (`vi.stubGlobal`) for the 200 path, a non-200 path (the message) and an id that needs `encodeURIComponent`; add one e2e spec that answers an Action with a 500 through `page.route` and checks the alert is shown, the last view stays on screen and the Actions are enabled again. Type the rejection as `unknown` and wrap non-`Error` values. Whether the server's message should reach the alert is the question of API-03.
- **Benefit:** the only failure the player can see today is pinned; the concurrency guarantee of the screen gets a test of its own.
- **Risk:** none; `page.route` keeps the e2e spec independent of the demo seed.
- **Effort:** S
- **Priority:** P2

### FE-03 - "The name of this id" is looked up seven times, with the same fallback

- **Category:** duplication
- **Locations:** `frontend/src/App.svelte:41`, `frontend/src/App.svelte:65-66`, `frontend/src/App.svelte:73-74`, `frontend/src/App.svelte:79`, `frontend/src/Investigators.svelte:11`, `frontend/src/Investigators.svelte:18-19`, `frontend/src/Board.svelte:7`
- **Evidence:** investigator names are found with `view.investigators.find((i) => i.id === ...)?.name ?? id` three times in `App.svelte` and once more in `Investigators.svelte`; area names with an identical `nameOf` in `Board.svelte` and `Investigators.svelte`, and with a third shape (an `areaNames` record built by `Object.fromEntries`) in `App.svelte` for `ActionList`. So components receive names in two ways: some get the whole `board` and look up themselves, others get a ready-made name or map.
- **Proposed change:** derive two maps once in `App.svelte` (`$derived` `areaNames` and `investigatorNames`, or a small `names.ts` with `nameOf(list, id)`), and pass names, not lists to search, to the components that only need names (`ActionList`, `LastCheck`, `ChoicePrompt`, the location line of `Investigators`).
- **Benefit:** one rule for "unknown id falls back to the id"; components take the narrowest props they need, which also shortens their test fixtures.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### FE-04 - Display labels for game terms are made four different ways

- **Category:** consistency, hidden coupling
- **Locations:** `frontend/src/LastCheck.svelte:6`, `frontend/src/Investigators.svelte:13-14`, `frontend/src/ActionList.svelte:16-20`, `frontend/src/ActionList.svelte:29`, `frontend/src/ChoicePrompt.svelte:11`, `frontend/src/Investigators.svelte:35`
- **Evidence:** a skill's label is computed by capitalising its id in `LastCheck` (`will` -> `Will`) but written by hand in `Investigators` (`Speed ${s.speed}, Sneak ...`); slider labels come from a hand-written map; action labels are the wire `type` itself (ENG-12); money is formatted with a literal `$` in two components. A skill or slider whose label is not its capitalised id (e.g. a two-word one) would need changes in different places with different mechanisms.
- **Proposed change:** one `labels.ts` with `skillLabel(Skill)`, `sliderLabel(Slider)`, `actionLabel(Action)` and `money(n)`, each backed by a record typed with the generated unions so a missing entry fails `svelte-check`. Question for the owner: should display names of skills and sliders live in the content files instead (D13), as area and investigator names already do?
- **Benefit:** one place for UI copy, ready for the ENG-12 split between wire ids and labels.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### FE-05 - `Action` is one struct with optional fields, so the components guard against shapes that cannot happen

- **Category:** primitive obsession, decision-review
- **Locations:** `frontend/src/generated/engine.ts:22`, `frontend/src/generated/engine.ts:91-96`, `frontend/src/ActionList.svelte:24`, `frontend/src/ActionList.svelte:27`, `frontend/src/api.ts:17`
- **Evidence:** the generated `Action` has `type: string` and optional `slider`, `direction` and `to`, because the Go `Action` is one struct for every kind (ENG-12). `labelOf` therefore writes `sliderNames[action.slider ?? ''] ?? action.slider` and `areaNames[action.to ?? ''] ?? action.to`, and a `Shift slider` without a direction would render `Shift Speed/Sneak undefined`. TypeScript cannot narrow on `type`, so every new action kind adds another `if` with fallbacks instead of an exhaustive `switch`.
- **Proposed change:** keep D12 (types generated from Go). On the front-end side, a hand-written discriminated union would break the "no hand-written duplicates" rule, so the change belongs to the Go side: if ENG-12 gathers the action types in one constant block, as `Phase` and `Slider` are, tygo (`enum_style: union`) should emit `ActionType` as a union the way it already does for those two, which lets `labelOf` switch exhaustively on `action.type`. The optional fields stay; the fallbacks go.
- **Benefit:** the compiler lists the action kinds the UI does not label yet.
- **Risk:** changing `ActionType` from `string` to a union touches every Go and TypeScript use of the literals.
- **Effort:** M
- **Priority:** P3

### FE-06 - The generated contract also exports the engine's internal state, seed included

- **Category:** leaky boundary
- **Locations:** `frontend/src/generated/engine.ts:105-109`, `frontend/src/generated/engine.ts:126-130`, `frontend/src/generated/engine.ts:173-206`, `frontend/src/generated/engine.ts:221-260`, `backend/tygo.yaml:5-14`
- **Evidence:** tygo generates every exported type of the engine package, so `engine.ts` exports `Game` (with `seed` and `rolls`), `InvestigatorState`, `SliderSettings`, `PendingCheck`, `EncounterRecord` and `CheckResult`. No front-end file imports them (the imports are `Action`, `PlayerView`, `InvestigatorView`, `CheckRecord`, `Choice`, `DemoGameID`), and `PlayerView`'s own doc comment says it "leaves out what they must not see, such as the seed". Nothing stops a component from typing a prop as `Game`, which would compile and then receive `undefined` fields at run time. `exclude_files` cannot help today because `state.go` mixes wire types (`Phase`, `Choice`) with internal ones.
- **Proposed change:** add an ESLint `no-restricted-imports` rule that forbids the internal names from `./generated/engine` in `src/` (cheap, no Go change); alternatively, when ENG-11 regroups the engine files, keep the wire types (view, action, check record, choice) in files that tygo includes and exclude the rest. The tygo configuration itself is area 8.
- **Benefit:** the front end can only depend on what the API actually sends.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### FE-07 - Test fixtures are cast where they could be typed

- **Category:** test smell, consistency
- **Locations:** `frontend/src/Investigators.test.ts:9-12`, `frontend/src/Investigators.test.ts:14`, `frontend/src/ChoicePrompt.test.ts:8-14`, `frontend/src/LastCheck.test.ts:8-14`, `frontend/src/LastCheck.test.ts:11`
- **Evidence:** `board` is `[...] as Area[]`, `choice` is `{...} as Choice`, `passed` is `{...} as CheckRecord`, while `mandy` is annotated `: InvestigatorView`. Each cast object already has every field of its type (`Area` is `id`, `name`, `connections`), so the casts are not needed; they only switch off the check that a fixture still matches the generated contract after a Go change, which is the point of D12. `dice: '5 5 2 6 2'.split(' ').map(Number)` builds the dice from the same string the test then expects (`'Dice: 5 5 2 6 2'`) instead of writing the array `[5, 5, 2, 6, 2]`.
- **Proposed change:** annotate the fixtures (`const choice: Choice = ...`, or `satisfies`) as `Investigators.test.ts` does for `mandy`, and write the dice as a literal array.
- **Benefit:** a field renamed or added on the Go side breaks the fixtures at `svelte-check` time instead of leaving them silently stale.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### FE-08 - Three assertion idioms for "is on screen", and the same cleanup in every file

- **Category:** test smell, consistency
- **Locations:** `frontend/src/ChoicePrompt.test.ts:19-22`, `frontend/src/Investigators.test.ts:49-59`, `frontend/src/LastCheck.test.ts:19-22`, `frontend/src/ActionList.test.ts:33`, `frontend/src/ActionList.test.ts:47-48`, `frontend/src/ActionList.test.ts:63`, `frontend/src/ActionList.test.ts:6`, `frontend/src/ChoicePrompt.test.ts:6`, `frontend/src/Investigators.test.ts:7`, `frontend/src/LastCheck.test.ts:6`, `frontend/vite.config.ts:9`
- **Evidence:** presence is asserted as `expect(screen.getByText(...)).toBeTruthy()` in three files and `.toBeDefined()` in `ActionList.test.ts`; both can never fail, since `getBy*` throws when nothing matches, so the `expect` only adds noise and suggests a check that is not there. Disabled state is read with `button.hasAttribute('disabled')`. Every file repeats `afterEach(cleanup)` because the vitest config has no setup file. `Investigators.test.ts` also leaves `Focus left` unasserted (only the e2e `upkeep.spec.ts` covers it).
- **Proposed change:** add a `setupFiles` entry to the vitest config that registers `cleanup` and `@testing-library/jest-dom`'s matchers, then assert with `toBeInTheDocument()` and `toBeDisabled()` everywhere (or, without the extra dependency, call `screen.getBy...` bare and drop the `expect`). Add the `Focus left` line to the investigator card test.
- **Benefit:** one idiom whose failure message says what was missing; less boilerplate per test file, which matters as later milestones add components.
- **Risk:** one new dev dependency if jest-dom is chosen.
- **Effort:** S
- **Priority:** P3

### FE-09 - Screen copy questions: "First player" twice, two Focus lines, and an h3 under the wrong h2

- **Category:** unclear names, question for the owner
- **Locations:** `frontend/src/Investigators.svelte:17-20`, `frontend/src/Investigators.svelte:25-28`, `frontend/src/Investigators.svelte:32-33`, `frontend/src/Board.svelte:14`, `frontend/src/App.svelte:38`
- **Evidence:** the first player is named in a paragraph above the list and again inside their card; each card shows both `Focus: 2` and `Focus left: 2`, with nothing on screen saying which is the sheet value and which is what is left this Upkeep (the two sources of truth of ENG-08 reach the UI); the investigator cards use `h3` (as `milestone-b.md:34` decided) but there is no `h2 Investigators` above them, so in the document outline every card sits under the last area's `h2` from `Board.svelte`. The plan says the look will change later, so this is copy and structure, not styling.
- **Proposed change:** question for the owner: keep one first-player marker, label the two focus lines (`Focus (sheet)` / `Focus left this Upkeep`) or show only one outside Upkeep, and add an `h2` heading for the investigators so the outline matches the screen. Each change would update the e2e texts that pin these strings.
- **Benefit:** a screen reader and a new player read the same structure the sighted player sees; fewer duplicate strings to keep in step with the e2e specs.
- **Risk:** e2e specs that match these texts must change in the same pull request.
- **Effort:** S
- **Priority:** P3

## Area 7 - frontend/e2e

Scope: the Playwright config (`frontend/playwright.config.ts`), the server fixture (`frontend/e2e/fixtures.ts`) and the ten specs (14 tests). Findings use the `E2E-` prefix. The error path that no spec covers is FE-02 and is not repeated here.

The suites follow D17: they run against the binary of `make build` (`Makefile:18-19`), each test gets its own server on a port the server picks itself, and locators go through roles and accessible names. The findings are about how the specs reach the state they test: every spec clicks its way there by hand from turn 1, in three different styles, on dice outcomes of the demo seed, and one spec's assertions cannot tell its event apart from nothing happening.

### E2E-01 - Every spec scripts the turn by hand, in three styles

- **Category:** duplication, test smell
- **Locations:** `frontend/e2e/choice.spec.ts:6-25`, `frontend/e2e/encounter.spec.ts:7-10`, `frontend/e2e/encounter.spec.ts:33-36`, `frontend/e2e/encounter.spec.ts:57-73`, `frontend/e2e/end-phase.spec.ts:4-15`, `frontend/e2e/movement.spec.ts:7-9`, `frontend/e2e/spend-clues.spec.ts:46-50`, `frontend/e2e/unconscious.spec.ts:8-35`
- **Evidence:** the sequence "Done, Done, End movement, End movement" opens every spec that leaves Upkeep, six files in all, some of them more than once. It is written as consecutive `page.getByRole('button', { name: 'Done' }).click()` lines (`encounter.spec.ts:7-10`, `spend-clues.spec.ts:46-49`), as a loop over an array of 13 button names (`encounter.spec.ts:57-73`), as a local `playTurnUntilMandyChoice` with a turn loop (`choice.spec.ts:6-25`), and as a local `click` closure plus a `turnHeading` helper (`unconscious.spec.ts:8-10`). Only the last style passes `exact: true` and checks the heading between phases, so the others can click a button of the wrong phase without noticing. `page.getByRole('region', { name: 'Mandy Thompson', exact: true })` is likewise spelled seven times across six specs.
- **Proposed change:** add one helper module next to `fixtures.ts` (e.g. `e2e/play.ts`) with `click(page, name)` (exact names), `investigator(page, name)` and `playUntil(page, turn, phase)` that clicks through the phases and waits for each `Turn N - Phase` heading; rewrite the specs on it. Keep the step that a spec is about inline, so each test still reads as the player's path.
- **Benefit:** one place to change when a button label or the phase order changes (ENG-12, FE-01); every spec gets the heading check the insanity spec already has.
- **Risk:** low; the helper must stay a plain click sequence, not a second rule engine.
- **Effort:** S
- **Priority:** P2

### E2E-02 - The specs are pinned to the dice of the demo seed, and one plays 11 turns to reach its state

- **Category:** test smell, decision-review
- **Locations:** `frontend/e2e/choice.spec.ts:4-5`, `frontend/e2e/encounter.spec.ts:43`, `frontend/e2e/encounter.spec.ts:56`, `frontend/e2e/encounter.spec.ts:76`, `frontend/e2e/unconscious.spec.ts:3-6`, `frontend/e2e/unconscious.spec.ts:12-30`, `frontend/e2e/spend-clues.spec.ts:6-8`
- **Evidence:** expected values such as `'Dice: 5 5 2 6 2'`, "Mandy draws miskatonic-u-5 in turn 1 and miskatonic-u-3 (late fees) in turn 2" and "fails on turns 2, 9 and 11" are consequences of the demo seed and of how many dice were rolled before (D14: each die is `PCG(seed, dice rolled so far + 2000)`). Adding one check to any card drawn earlier shifts every later die, so several specs break at once for a change they are not about. The insanity spec plays ten full turns with branches per turn (`if (turn === 2) ...`, `if (turn === 9) ...`) and needs `test.setTimeout(120_000)`. `spend-clues.spec.ts` already shows the other way: it edits a copy of the content so the state it needs is reached in one turn.
- **Proposed change:** prefer content overrides (as `spend-clues.spec.ts` does) for specs that need a given outcome, and, once D14 saved games exist, let a spec start the server from a saved game (seed + Action log) instead of clicking through turns. Question for the owner: is the demo seed meant to be a stable public fixture (then document it as such next to the seed), or free to change (then the specs should stop depending on its dice)?
- **Benefit:** specs break only for the behavior they test; the slowest spec drops from minutes of clicks to one turn.
- **Risk:** a saved-game start path is a new server option, which must not become a back door around the Action API.
- **Effort:** M
- **Priority:** P2

### E2E-03 - The insanity spec cannot tell being driven insane from nothing happening

- **Category:** test smell, missing guard case
- **Locations:** `frontend/e2e/unconscious.spec.ts:5`, `frontend/e2e/unconscious.spec.ts:37-44`, `frontend/e2e/investigators.spec.ts:23`, `backend/internal/engine/encounter.go:226-239`
- **Evidence:** the test is named "sees Michael driven insane, with his new values", but it asserts `Sanity: 1/3` before the roll is kept (line 38) and again after (line 43), and `Clues: 0`, which Michael has from the start (`investigators.spec.ts:23`); halving 0 clues is 0. Only the event text proves anything. `collapse` sets the stat to 1, halves the clues and keeps the investigator where they are, so none of the three effects is visible here. The file is named `unconscious.spec.ts`, but no spec covers "knocked unconscious".
- **Proposed change:** rename the file to `insane.spec.ts`; reach the collapse with an investigator who has clues (a content override, see E2E-02) so the halving is visible, and assert the location did not change. Add an unconscious case if the milestone's player paths include it (D17).
- **Benefit:** the spec fails if the collapse stops applying its values; the file name says what it tests.
- **Risk:** none.
- **Effort:** S
- **Priority:** P2

### E2E-04 - The content copy of `spend-clues.spec.ts` is made at import time and can leak

- **Category:** test smell
- **Locations:** `frontend/e2e/spend-clues.spec.ts:9-40`
- **Evidence:** `const contentCopy = contentWithALoreCheckAtTheLibrary()` runs when the module is loaded, in every worker that loads the file, including runs where its test is filtered out; `test.afterAll` (lines 38-40) only runs in a worker that ran a test of the file, so a filtered run leaves a temporary directory behind. The override is a text replace pinned to the exact YAML indentation (lines 14-28); the guard on line 29 makes it fail loudly, which is good, but the next spec that needs an override will copy the whole pattern.
- **Proposed change:** turn the override into a worker-scoped fixture in `fixtures.ts` (create in setup, remove in teardown) that takes the edit as a function, so specs declare `test.use({ contentEdit: ... })` and the lifecycle lives in one place.
- **Benefit:** no leaked directories; the second content override (E2E-02, E2E-03) costs a few lines.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### E2E-05 - Playwright runs with defaults: no `forbidOnly`, no trace on failure

- **Category:** robustness
- **Locations:** `frontend/playwright.config.ts:4-6`, `.github/workflows/ci.yml:23`, `.github/workflows/ci.yml:26-27`
- **Evidence:** the config sets only `testDir`. A committed `test.only` makes CI run that one test and pass; a failure on CI leaves no trace or screenshot to look at, only the log, and the workflow uploads no artifact.
- **Proposed change:** add `forbidOnly: !!process.env.CI` and `use: { trace: 'retain-on-failure' }`, and upload `frontend/test-results` on failure in `ci.yml`. Keep `retries` at 0 so a flaky spec stays visible.
- **Benefit:** a stray `.only` cannot hide the rest of the suite; CI failures can be diagnosed without re-running locally.
- **Risk:** none.
- **Effort:** S
- **Priority:** P2

### E2E-06 - Leftovers: a stale fixture comment, a one-element phase list and a spec subsumed by another

- **Category:** stale comment, dead code
- **Locations:** `frontend/e2e/fixtures.ts:14`, `frontend/e2e/end-phase.spec.ts:19-20`, `frontend/e2e/golden-trace.spec.ts:3-7`, `frontend/e2e/upkeep.spec.ts:19`
- **Evidence:** the comment "Playwright requires the fixtures argument to be an object pattern, even when empty" sits on a fixture whose argument is not empty (`{ contentOverride }`). `end-phase.spec.ts` builds `const phases = ['Mythos']` and maps it into a list of headings, a structure left from when more phases ended by hand. `golden-trace.spec.ts` asserts only the `Turn 1 - Upkeep` heading, which `upkeep.spec.ts:19` also asserts.
- **Proposed change:** delete the stale comment; write the two expected headings literally in `end-phase.spec.ts`. Question for the owner: keep `golden-trace.spec.ts` as the marker of the golden slice, or fold it into `upkeep.spec.ts`?
- **Benefit:** less to read; comments match the code.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

## Area 8 - Makefile, .github/workflows, tools/, .claude/flow.json

Scope: `Makefile`, `.github/workflows/ci.yml`, `tools/go.mod`, `.claude/flow.json`, plus the linter configs they run (`backend/.golangci.yml`, `frontend/eslint.config.js`). Findings use the `OPS-` prefix. Playwright's own config is E2E-05 and is not repeated here.

The build follows D6-D8: one `Makefile` used the same way by the owner, the agents and CI; dev tools pinned in their own module so `backend/go.mod` holds only `yaml.v3`; `make e2e` always rebuilds first; `.claude/flow.json` matches the `Makefile`. The findings are small gaps in what CI checks and how it reports.

### OPS-01 - The backend tests run without the race detector, though one test exists to hammer the store concurrently

- **Category:** test gap
- **Locations:** `Makefile:11-12`, `backend/internal/api/api_test.go:129-158`, `backend/internal/games/memory.go:15-18`
- **Evidence:** `test-backend` runs `go test -count=1 ./...`. `TestSimultaneousActionsAreAllApplied` sends bursts of 100 concurrent `End phase` posts per turn against the `sync.RWMutex`-guarded `Memory` store, but without `-race` it can only catch a lost update that happens to change the final turn count, not a data race.
- **Proposed change:** run `go test -race -count=1 ./...` in `test-backend` (ubuntu-latest has the C toolchain `-race` needs).
- **Benefit:** the concurrency test proves what its name claims; future shared state (D14 saved games, D20 multiplayer) is checked for free.
- **Risk:** backend tests get slower (typically 2-5x); still seconds for this suite.
- **Effort:** S
- **Priority:** P2

### OPS-02 - CI's Go cache key ignores backend/go.sum, and the Go version is written in two modules

- **Category:** consistency, build
- **Locations:** `.github/workflows/ci.yml:13-16`, `tools/go.mod:3`, `backend/go.mod:3`
- **Evidence:** `setup-go` reads the version from `backend/go.mod` but keys its module cache on `cache-dependency-path: tools/go.sum` only, so a dependency change in `backend/go.sum` restores a stale cache. Both modules say `go 1.27.3`; nothing checks they stay equal, and a mismatch makes `go tool -modfile=../tools/go.mod` fetch a second toolchain.
- **Proposed change:** list both files in `cache-dependency-path` (`backend/go.sum` and `tools/go.sum`, one per line). Either add a one-line CI check that the two `go` directives match, or extend the comment at `Makefile:3` to say both `go` directives are bumped together.
- **Benefit:** correct cache invalidation; one obvious place to bump Go.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### OPS-03 - The generated-types drift check fails without saying what drifted, and trips on any stray file

- **Category:** error reporting
- **Locations:** `.github/workflows/ci.yml:28-31`
- **Evidence:** `test -z "$(git status --porcelain)"` exits 1 with no output, so a failing run shows only "Process completed with exit code 1". It also fails on any untracked file a previous step leaves outside `.gitignore`, which would be misread as a `make gen` drift.
- **Proposed change:** `make gen && git status --porcelain && git diff --exit-code` (prints the status and the diff before failing), or scope it to `git diff --exit-code -- frontend/src/generated` plus `git status --porcelain frontend/src/generated`.
- **Benefit:** a red CI run says which file drifted and how.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### OPS-04 - CI keeps nothing from a failed run and reinstalls Playwright's browser every time

- **Category:** CI diagnostics, performance
- **Locations:** `.github/workflows/ci.yml:22-27`
- **Evidence:** there is no `actions/upload-artifact` step for `frontend/playwright-report` or `frontend/test-results`, so an e2e failure in CI can only be studied by re-running locally on the same seed (E2E-05 adds the traces; this is where they would be kept). `npx playwright install --with-deps chromium` downloads the browser on every run with no cache.
- **Proposed change:** add an `upload-artifact` step with `if: failure()` for both folders; cache `~/.cache/ms-playwright` keyed on the `@playwright/test` version in `frontend/package-lock.json`.
- **Benefit:** CI failures are diagnosable from the run page; shorter runs.
- **Risk:** none; the cache must be keyed on the Playwright version or a stale browser is restored.
- **Effort:** S
- **Priority:** P3

### OPS-05 - CI installs the front-end dependencies outside the Makefile

- **Category:** consistency, decision-review (D6)
- **Locations:** `.github/workflows/ci.yml:22-23`, `Makefile:42-44`
- **Evidence:** D6 makes the `Makefile` the single entry point "used the same way by the owner, the agents and CI", and `frontend/node_modules` is already a `Makefile` target (`npm ci` + `touch`). CI still runs `cd frontend && npm ci` itself, because the next step (`npx playwright install`) needs `node_modules` before any `make` target runs. Installing the browser is likewise a step a new clone needs but no target documents.
- **Proposed change:** add a `setup` target (`setup: frontend/node_modules` then `cd frontend && npx playwright install --with-deps chromium`) and call `make setup` from CI instead of the two raw steps.
- **Benefit:** a fresh clone and CI prepare the same way; one less path to keep in step.
- **Risk:** none; `--with-deps` may need `sudo` locally, so the local recipe may install without it (question for the owner).
- **Effort:** S
- **Priority:** P3

## Area 9 - Cross-cutting

Scope: patterns that show up in more than one area, built from the sections above. Each `XC-` finding groups findings that share a root cause and proposes one change that resolves them together; the grouped findings keep their own detail and locations. Locations below are a representative subset, all taken from the grouped findings.

### XC-01 - Tests in every layer use the demo seed as their oracle

- **Category:** test smell, decision-review (D14, D17)
- **Locations:** `backend/internal/engine/encounter_draw_test.go:107`, `backend/internal/engine/movement_test.go:38-48`, `backend/internal/api/api_test.go:129-170`, `backend/internal/games/demo.go:17`, `frontend/e2e/choice.spec.ts:4-5`, `frontend/e2e/unconscious.spec.ts:12-30`
- **Evidence:** ENGT-01, ENGT-02, API-07, E2E-02 and E2E-03 all assert values that only hold because of what `PCG(seed, n)` draws and rolls for the demo game. The server can only serve that one game (`games/demo.go:17` stores it under `DemoGameID`; the API has no way to start any other), so the API and e2e layers have no seam to set up a scenario, and the engine tests reuse the demo setup out of habit. One extra die anywhere upstream breaks tests in three layers for a change none of them is about.
- **Proposed change:** one scenario seam per layer, decided once: engine tests build their state with a fixture builder and fixed dice (the `Dice` seam of ENG-02); API and e2e tests start a server from a given content override plus a seed or, once D14 saves exist, a saved game. Keep the demo seed for one golden trace per layer only, and document it as a fixture. Question for the owner: should D17 name this seam explicitly?
- **Benefit:** tests break only for the behavior they test; slow click-through e2e setups disappear; the seed is free to change.
- **Risk:** a server start option must not become a back door around the Action API (only reachable from tests).
- **Effort:** M
- **Priority:** P2

### XC-02 - The domain vocabulary has no single source: ids and names are spelled by hand on both sides of the wire

- **Category:** duplication, magic values, consistency
- **Locations:** `backend/internal/engine/action.go:13-46`, `backend/internal/engine/encounter_draw.go:177-190`, `backend/internal/engine/encounter.go:89`, `backend/internal/content/content.go:62-66`, `frontend/src/ActionList.svelte:16-20`, `frontend/src/LastCheck.svelte:6`
- **Evidence:** action types double as labels and wire ids (ENG-12), the slider pairs are listed in five places (ENG-13), stat ids and their display words live in the engine, the content and the loader (ENG-23, CNT-06), "Tough" is a hardcoded ability name (ENG-21), "name or id" lookups are written twice in Go and seven times in Svelte (ENG-22, FE-03), and the front end spells wire ids by hand next to the generated constants and builds labels four ways (FE-01, FE-04). Enumerations are declared three ways (CNT-05).
- **Proposed change:** declare each closed vocabulary (action types, stats, skills, slider pairs, ability rules) once in Go as typed constants with a single "known values" idiom, let tygo emit them, and have the front end import them; send display names in the view (or one `nameOf` helper per side) instead of re-deriving them.
- **Benefit:** renaming a term is one edit that the compiler and the generated contract propagate; the frontend stops guessing.
- **Risk:** low; mostly mechanical, but touches many files at once, so it is best done as a series of small pull requests, one vocabulary each.
- **Effort:** M
- **Priority:** P2

### XC-03 - The generated contract is the engine's internal structs, not a designed API shape

- **Category:** leaky boundary, decision-review (D12)
- **Locations:** `backend/tygo.yaml:1-14`, `frontend/src/generated/content.ts:65-76`, `frontend/src/generated/engine.ts:105-109`, `backend/internal/api/api.go:58-68`, `frontend/src/api.ts:26-30`
- **Evidence:** tygo converts whole packages, so the TypeScript contract carries YAML field names the API never sends (CNT-01), the engine's internal state and seed (FE-06), and content types that double as save and view formats (CNT-02); `Action` is one struct with optional fields (FE-05). Errors are plain text outside the contract (API-03).
- **Proposed change:** give the HTTP boundary its own small package of view and request types (including a typed error body) and generate only that package; the engine and content keep their internal shapes free to change.
- **Benefit:** the front end sees exactly what the wire carries; CNT-01 is fixed by construction; internal refactors stop rippling into the contract.
- **Risk:** a mapping layer to keep in step; tests on the view keep it honest.
- **Effort:** M
- **Priority:** P2

### XC-04 - Errors are classified ad hoc in each layer

- **Category:** error handling, consistency
- **Locations:** `backend/internal/engine/action.go:139-162`, `backend/internal/engine/check.go:108-119`, `backend/internal/api/api.go:43-66`, `frontend/src/App.svelte:22-31`
- **Evidence:** the engine sends unknown action types to `endPhase` (ENG-05), handles a missing sheet two ways (ENG-09), fails silently on a missing card (ENG-14) and fails unknown stats and skills differently (ENG-24), with one sentinel for two meanings (ENG-26); the API decodes leniently (API-02), maps errors per handler into plain text (API-03) and reports "not found" two ways (API-04); the front end discards the error body and its error path is untested (FE-02).
- **Proposed change:** a short error taxonomy in the engine (invalid action, not available, corrupt state), mapped once at the API to status codes and a typed error body (see XC-03), rendered by one front-end path that has a component test.
- **Benefit:** every failure is either a player error with a message or a bug that surfaces loudly; no silent fallbacks.
- **Risk:** low.
- **Effort:** M
- **Priority:** P2

### XC-05 - Repeated rules plumbing instead of one helper per idea

- **Category:** duplication
- **Locations:** `backend/internal/engine/encounter_draw.go:97-106`, `backend/internal/engine/encounter.go:287-305`, `backend/internal/engine/check.go:35-42`, `backend/internal/engine/action.go:120-136`, `backend/internal/content/encounters.go:200-210`
- **Evidence:** the seeded-dice plumbing and "advance unless paused" exist in four copies with diverging guards (ENG-03, ENG-20), the success rule in three (ENG-17), copy-on-write is written by hand in every step (ENG-07), player-order traversal three times (ENG-06), and the effect tree is walked by four hand-written recursions (CNT-03).
- **Proposed change:** one helper per idea (roll, advance, clone, each player in order, walk effects), introduced test-first by the refactor step of the TDD loop; then the per-step functions read as rule statements only.
- **Benefit:** the divergent guards found in ENG-03 cannot recur; new effects and phases touch one place.
- **Risk:** low; the existing scenario tests cover the behavior.
- **Effort:** M
- **Priority:** P2

### XC-06 - Concurrency safety is assumed, never checked

- **Category:** hidden coupling, test gap
- **Locations:** `backend/internal/games/memory.go:32-56`, `backend/internal/api/api_test.go:129-158`, `Makefile:11-12`
- **Evidence:** the store hands out games that are safe to share only because every engine step copies on write by hand (API-01, ENG-07), and the only concurrent test runs without `-race` (OPS-01).
- **Proposed change:** add `-race` to `test-backend` now; then either make the store deep-copy on `Get`/`Put` or keep relying on copy-on-write and add an engine test that `Apply` never mutates its input (ENGT-07 already checks it four ways; unify them).
- **Benefit:** a missed copy in a future step fails CI instead of corrupting a live game.
- **Risk:** `-race` slows the backend suite somewhat.
- **Effort:** S
- **Priority:** P2

### XC-07 - Each test suite grew its own helpers, in its own style

- **Category:** test smell, consistency
- **Locations:** `backend/internal/engine/upkeep_test.go:16-25`, `backend/internal/api/api_test.go:21-39`, `backend/internal/contentyaml/contentyaml_test.go:140-144`, `frontend/e2e/encounter.spec.ts:57-73`
- **Evidence:** ENGT-04/05/06/07, CNT-12, API-08, FE-07/08 and E2E-01 all describe the same thing: helpers created where first needed, duplicated, and used side by side with inline variants.
- **Proposed change:** one home per layer for test helpers (`engine/helpers_test.go`, an e2e `turn.ts` page helper, a typed fixture factory in `frontend/src`) and a review rule in `.claude/skills/project-review/SKILL.md`: "a second copy of a test helper is a finding".
- **Benefit:** shorter tests and one idiom per question.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3

### XC-08 - Stale comments accumulate and no review rule catches them

- **Category:** stale comments, decision-review (review rules)
- **Locations:** `backend/internal/engine/encounter_draw.go:177-190`, `backend/internal/content/encounters.go:295-296`, `frontend/e2e/fixtures.ts:14`, `.claude/skills/project-review/SKILL.md:25`
- **Evidence:** ENG-12, ENG-23, ENGT-12, CNT-10 and E2E-06 each report comments that describe an earlier version of the code. The review rules ask for rulebook citations and forbid line-by-line comments, but say nothing about a comment the change made untrue.
- **Proposed change:** add to the project-review skill: "a comment, test name or fixture note that the diff makes untrue is a finding"; fix the listed ones in one sweep.
- **Benefit:** comments stay trustworthy, which the rulebook-citation rule (D4) depends on.
- **Risk:** none.
- **Effort:** S
- **Priority:** P3
