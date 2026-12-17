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
