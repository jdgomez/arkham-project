# Milestone B: investigators, movement and Arkham encounters

- **Status:** approved
- **Mode:** growth
- **Goal:** the player plays Mandy Thompson and Michael McGlen through full turns: adjusts their skills with Focus in Upkeep, moves them with Speed in Movement, and in Arkham Encounters each investigator at a location draws an encounter that the engine resolves (skill checks with seeded dice, clues spent on rolls, gains and losses of Stamina, Sanity, money and clues). Other World Encounters and Mythos still advance with "End phase".

## Decisions for this milestone

- **Smallest MVP first.** The owner wants the smallest milestone that lets him iterate fast. When in doubt, the simplest faithful version wins; thematic choices carry no weight in the MVP.
- **Content source: the owner's physical copy, photographed** (the wiki lacks most investigator and encounter mechanics). Photos live outside the repo, in `~/Desktop/Projects/arkham-sources/`:
  - `investigators/mandy-thompson-front.jpeg`, `mandy-thompson-back.jpeg`, `michael-mcglen-front.jpeg`, `michael-mcglen-back.jpeg`
  - `encounters/merchant-district/card-1.jpeg` ... `card-5.jpeg`, `encounters/miskatonic-u/card-1.jpeg` ... `card-5.jpeg` (the folders hold 7 cards each; only cards 1-5 are used)

  The copy is the **Spanish edition**: the executor transcribes and translates into English, using the official English AH2e terminology (Sanity, Stamina, Focus, Speed/Sneak, Fight/Will, Lore/Luck, ability and location names as in the English edition). Effects are structured data checked against the photo; the text is for display only. The executor transcribes them into `content/`; the owner checks the transcription in the PR diff (D13). Acceptance criteria that depend on card or sheet values take them from these photos.
- **Investigator cards are out** (Common Items, Spells, Allies, Skills, starting possessions that are cards). An investigator in this milestone has: Sanity, Stamina (current and maximum), Focus, three skill slider pairs (Speed/Sneak, Fight/Will, Lore/Luck), money, clues and a special ability.
- **Demo fixture:** Mandy Thompson at the Library and Michael McGlen at River Docks; Mandy is first player. Sanity and Stamina start at their maximum; money and clues are the fixed values on each sheet; every slider starts at its first position (in the real game the player sets them during setup - "New game" is still deferred).
- **MVP adaptation - Michael's start:** his real home is outside the 2 MVP districts, so he starts at River Docks. Revert when the full map arrives (Phase 3).
- **Per-investigator flow** (Rulebook, "Turn Sequence"): each phase with decisions is resolved investigator by investigator, in player order starting with the first player. The Available Actions are those of the active investigator, and the view says who is active. Each investigator closes their part with an explicit Action ("Done" in Upkeep, "End movement" in Movement, ...); after the last one, the phase advances on its own. The first player marker passes to the next investigator at the end of Mythos. "End phase" remains only in Other World Encounters and Mythos.
- **Automatic skips are visible.** When an investigator has nothing to decide (in a street during Arkham Encounters, Delayed in Movement), the engine skips them without a click and emits an event naming the investigator, e.g. "Michael McGlen: skipped (no actions)", "Michael McGlen: skipped (delayed)".
- **Events in the player's view:** the view carries the events that happened since the player's last Action (skips, effects not implemented yet, knocked unconscious, driven insane). Generic texts are fine for now.
- **Upkeep - Focus:** moving one slider pair one step costs 1 point; an investigator spends at most their Focus per Upkeep.
- **Movement:** an investigator has as many movement points as their current Speed; moving to an adjacent area costs 1. "End movement" ends their movement; unused points are lost. Clue tokens on the board are out (milestone C).
- **Arkham encounters, faithful model:** one deck per district, 5 cards each; each card has one entry per location of its district. An investigator at a location draws the top card of their district's deck, resolves only their location's entry, and the card goes back into the deck, which is reshuffled with the game's randomness. Investigators in streets have no encounter.
- **Pending effects:** cards are transcribed whole. An effect the engine does not apply yet is stored as an explicit pending effect with its original text; the loader stays strict (pending is a known effect type). The engine does not apply it and emits "effect not implemented yet: <text>". The content validation test lists the pending effects; each later slice or milestone turns its own into real effects. When picking cards, prefer those with fewer pending effects.
- **Effects supported by the end of this milestone:** gain or lose Stamina, Sanity, money and clues; skill checks with a modifier and a required number of successes; success and failure branches; player choices ("you may ...", "pay $X to ..."); moving to another area; Delayed. Stamina and Sanity never exceed their maximum.
- **Skill checks** (Rulebook, "Skill Checks"): roll as many dice as the skill plus the modifier; each 5 or 6 is a success. The view shows the last roll (die faces and successes).
- **MVP adaptation - unconscious and insane:** at 0 Stamina (or Sanity) the investigator loses half their clues (rounded down), the stat is set to 1, and they **stay where they are** (St. Mary's Hospital and Arkham Asylum are not on the MVP map), with an event "knocked unconscious" / "driven insane". Revert when those locations exist. Reaching 0 in both (devoured) is out.
- **Randomness:** see D14 and D17. The state holds the seed and the position in the random sequence; rule tests inject fixed dice through the randomness source seam.

Settled after the review of S1-S4 (owner accepted):

- **Sliders:** pairs are stored as `[first, second]` per position; slider state in the game is an index per pair; skills are derived from content in the view.
- **First player:** the first investigator in content order, stored as `Game.FirstPlayer`, until a later die roll decides it. It passes to the next investigator in content order, wrapping around, at the end of Mythos.
- **Look and feel:** investigators are rendered under h3 headings; the look will change later.
- **Upkeep:** a "Shift slider" Action (`slider` + `direction`) and a separate "Done" Action. Focus is copied into `InvestigatorState` at `NewGame`; `FocusSpent` is reset each Upkeep. `Game.Active` is set at the start of Upkeep and cleared at Movement. Upkeep and Movement fall back to "End phase" only when there is no active investigator.
- **UI lines:** "Active investigator", "Focus left: N", "Movement points left: N".
- **Movement:** `MovesSpent` is stored; points left = Speed - `MovesSpent`, reset when Movement starts. The Move Action has a `to` field; `movesLeft` is 0 outside Movement.
- **Districts** are a field of `locations.yaml`.
- **Encounter effects:** `gain` / `lose` with a stat and an amount, or `pending` with text; a mixed entry is split into real and pending parts. Losses floor at 0; money and clues have no cap.
- **Drawing:** each investigator draws with an explicit "Draw encounter" Action, in player order.

## Seams

The seams of milestone A (see `milestone-a.md`) with their reference styles, plus:

| Seam | Tests here catch | Tests here miss |
|---|---|---|
| Engine randomness source: the source of dice and shuffles the engine takes, with fixed values in rule tests | Rule outcomes for given dice: successes, branches, clue spending, re-rolls | Whether the seeded source is used consistently (scenario tests on the demo seed catch that) |
| Engine: player's view now includes the active investigator, the last roll and the recent events | What the player is told: who acts, what was rolled, what was skipped or not applied | JSON, UI |

Rule tests state their dice explicitly ("rolls 5, 2, 6"), never rely on a seed that happens to produce them. Scenario tests use the demo seed. Every slice the player can see gets its E2E test.

## Slices

### S1: The investigators on the board

- **Story:** the player opens the app -> sees Mandy Thompson at the Library and Michael McGlen at River Docks, each with Sanity, Stamina, Focus, sliders, money and clues from their sheets, and Mandy as first player.
- **Class:** behavior (includes transcribing both investigator sheets into `content/`)
- **Blocked by:** none
- **Acceptance criteria:**
  - [x] Given `content/`, when loaded, then Mandy Thompson and Michael McGlen have the Sanity, Stamina, Focus, slider pairs, money, clues and ability text of their sheet photos (seam: content loading)
  - [x] Given an investigator whose slider pair does not have 4 positions, or a negative stat, then validation fails naming it (seam: content loading)
  - [x] Given the demo setup, then Mandy is at the Library and Michael at River Docks, Sanity and Stamina at maximum, every slider at its first position, Mandy first player (seam: engine)
  - [x] Given the demo game, then the player's view lists both investigators with location, Sanity, Stamina, Focus, current skill values, money and clues, and the first player (seam: engine)
  - [x] Given the app, when the player opens `/`, then they see both investigators with their stats and locations, and who is first player (seam: E2E)

### S2: Upkeep - the player adjusts skills with Focus

- **Story:** in Upkeep the player adjusts each investigator's sliders in turn, in player order -> after the last "Done" the game moves to Movement; at the end of Mythos the first player passes on.
- **Class:** behavior
- **Blocked by:** S1
- **Acceptance criteria:**
  - [x] Given Upkeep with Mandy active and Focus 2, when she moves one slider pair one step, then the pair shifts and she has 1 Focus point left this Upkeep; after a second step, no slider Action is available, only "Done" (seam: engine)
  - [x] Given a slider at its first position, then no Action moves it further left; at its last position, none moves it further right (seam: engine)
  - [x] Given Upkeep, when Mandy is "Done", then Michael is active; when Michael is "Done", then the phase is Movement (seam: engine)
  - [x] Given turn 1 with Mandy first player, when the game reaches Upkeep of turn 2, then Michael is first player and acts first; at turn 3, Mandy again (seam: engine, scenario)
  - [x] Given the app in Upkeep, when the player shifts a slider and clicks "Done" for each investigator, then they see the new skill values and "Turn 1 - Movement" (seam: E2E)

### S3: Movement - the player moves each investigator with Speed

- **Story:** in Movement the player moves each investigator step by step along connections, spending Speed -> they end in the new area.
- **Class:** behavior
- **Blocked by:** S2
- **Acceptance criteria:**
  - [x] Given Mandy active at the Library with Speed 2, then the move Actions are exactly the areas connected to the Library, plus "End movement" (seam: engine)
  - [x] Given Mandy at the Library with Speed 2, when she moves to Miskatonic U. Streets and then to Merchant District Streets, then she is there with 0 points and only "End movement" is available (seam: engine)
  - [x] Given a move to an area not connected to the current one, then the Action is rejected and the state is unchanged (seam: engine)
  - [x] Given Movement, when Mandy ends movement, then Michael is active with his own Speed; when he ends movement, then the phase is Arkham Encounters (seam: engine)
  - [x] Given the app in Movement, when the player moves Mandy one step and ends both movements, then they see Mandy in the new area and "Turn 1 - Arkham Encounters" (seam: E2E)

### S4: A basic Arkham encounter

- **Story:** in Arkham Encounters each investigator at a location draws from their district's deck -> the player sees the entry for that location, its gains and losses applied, and pending effects reported.
- **Class:** behavior (includes transcribing the 10 encounter cards into `content/`, effects not supported yet stored as pending)
- **Blocked by:** S2
- **Acceptance criteria:**
  - [x] Given `content/`, when loaded, then each of the 2 districts has a 5-card deck and every card has one entry per location of its district, with the texts of the photos (seam: content loading)
  - [x] Given a card entry for a location of another district, or a card missing an entry, then validation fails naming the card (seam: content loading)
  - [x] Given the content validation test, then it lists every pending effect (seam: content loading)
  - [x] Given an entry with "gain 1 clue" / "lose 1 Stamina" / "gain $2" / "lose 1 Sanity", when resolved, then the investigator's value changes accordingly, and Stamina and Sanity never go above their maximum (seam: engine, table)
  - [x] Given an entry with a pending effect, when resolved, then the state is unchanged by it and the view has the event "effect not implemented yet: <text>" (seam: engine)
  - [x] Given an investigator in a street during Arkham Encounters, then the engine skips them and the view has "<name>: skipped (no actions)" (seam: engine)
  - [x] Given the demo seed, when both investigators have their encounter on turns 1 and 2, then the drawn cards are the same on every run, and each card is back in its deck afterwards (seam: engine, scenario)
  - [x] Given the app in Arkham Encounters, then the player sees each investigator's encounter text, the applied changes and the recent events (seam: E2E)

### S5: Skill checks

- **Story:** an encounter asks for a skill check -> the player sees the dice and the successes, and the success or failure branch is applied.
- **Class:** behavior (creates the randomness source seam)
- **Blocked by:** S4
- **Acceptance criteria:**
  - [x] Given Lore 3 and a check "Lore (-1) [1]", when the dice are 5, 2, then 1 success, the check passes and the success branch applies (seam: randomness source, table)
  - [x] Given the same check, when the dice are 4, 2, then 0 successes and the failure branch applies (seam: randomness source, table)
  - [x] Given a skill plus modifier of 0 or less, then no dice are rolled and the check fails (seam: randomness source, table)
  - [x] Given a check, then the view shows the last roll: die faces, successes, pass or fail (seam: engine)
  - [x] Given the demo seed, when a scripted turn reaches a skill check, then the roll is the same on every run (seam: engine, scenario)
  - [x] Given the app, when an encounter asks for a check, then the player sees the dice, the successes and the outcome (seam: E2E)

### S6: Spending clues on a skill check

- **Story:** after a roll the player may spend clues -> each clue adds one die, until they stop or run out of clues.
- **Class:** behavior
- **Blocked by:** S5
- **Acceptance criteria:**
  - [x] Given a failed check needing 1 success with dice 3, 2 and 2 clues, when the player spends 1 clue and rolls 6, then 1 success, the check passes and 1 clue is left (seam: randomness source, table)
  - [x] Given 0 clues after a roll, then no "spend clue" Action is available (seam: engine)
  - [x] Given a roll, when the player declines to spend clues, then the check resolves with the dice rolled so far (seam: engine)
  - [x] Given the app after a failed roll, when the player spends a clue, then they see the extra die and the new outcome (seam: E2E)

### S7: The abilities of Mandy and Michael

- **Story:** the player uses Mandy's re-roll on failed dice, and Michael's Stamina losses are reduced -> as written on their sheets.
- **Class:** behavior
- **Blocked by:** S5
- **Acceptance criteria:**
  - [x] Given a roll with failed dice and Mandy's ability available, then the player can use it as her sheet says, the failed dice are re-rolled and the use is spent for its period (seam: randomness source, table)
  - [x] Given Mandy's ability already spent, then it is not offered again until her sheet allows (seam: engine)
  - [x] Given a Stamina loss for Michael, when applied, then it is reduced as his sheet says (seam: engine, table)
  - [x] Given the app, when the player uses Mandy's re-roll, then they see the new dice and outcome (seam: E2E)

### S8: Choices, moving and Delayed in encounters

- **Story:** an encounter offers a choice, moves the investigator or delays them -> the player decides, the investigator moves, and a Delayed investigator is skipped in the next Movement.
- **Class:** behavior
- **Blocked by:** S3, S4
- **Acceptance criteria:**
  - [x] Given an entry "you may pay $X to ...", then the player can accept or decline; accepting with less than $X is not offered (seam: engine)
  - [x] Given an entry that moves the investigator to another area, when resolved, then the investigator is in that area (seam: engine)
  - [x] Given an investigator made Delayed, when the next Movement reaches them, then they do not move, the view has "<name>: skipped (delayed)", and they are no longer Delayed afterwards (seam: engine)
  - [x] Given the app, when an encounter offers a choice, then the player sees the options and the result of their pick (seam: E2E)

### S9: Knocked unconscious and driven insane

- **Story:** an encounter takes an investigator to 0 Stamina or Sanity -> they lose half their clues, the stat is set to 1, they stay where they are, and the player sees what happened.
- **Class:** behavior
- **Blocked by:** S4
- **Acceptance criteria:**
  - [x] Given 5 clues and Stamina 2, when losing 3 Stamina, then Stamina 1, 3 clues, same area, and the event "<name>: knocked unconscious" (seam: engine, table)
  - [x] Given 3 clues and Sanity 1, when losing 1 Sanity, then Sanity 1, 2 clues, same area, and the event "<name>: driven insane" (seam: engine, table)
  - [x] Given the app, when an investigator is knocked unconscious, then the player sees the event and the new values (seam: E2E)

### S10: Milestone B tech debt

- **Story:** the leftovers of the S1-S4 reviews are cleaned up, so later slices build on simpler code -> nothing visible changes for the player.
- **Class:** refactor and hardening (behavior preserved except the content validation and event fixes below)
- **Blocked by:** S9
- **Acceptance criteria:**
  - [x] Given `upkeep.go`, then the id lookups are not duplicated; all tests stay green (seam: engine, refactor)
  - [x] Given a district with locations but no encounter deck, then content validation fails naming the district (seam: content loading)
  - [x] Given an effect that changes nothing because the stat is at its maximum, then no "gain" event is reported; effect events report the real change (seam: engine, table)
  - [x] Given the seed-dependent events test, then it fixes its card instead of relying on what the seed draws (seam: engine)
  - [x] Given `stateOf` fails, then the error is returned, not ignored (seam: engine)
  - [x] Given `drawEncounterOf`, then it is split into smaller functions; all tests stay green (seam: engine, refactor)

### S11: Milestone B follow-ups

- **Story:** the leftovers of the S6-S10 reviews are closed, so the player always sees why a stat did not change and the check path stays covered end to end -> the event log explains every effect, also when nothing changes.
- **Class:** hardening (visible change: new events for effects that change nothing; everything else preserved)
- **Blocked by:** S10
- **Acceptance criteria:**
  - [ ] Given a test that drives the game through `Apply`, then it can fix the dice of a skill check, and `TestADrawnEncounterReportsItsTextAndItsChangesAsEvents` covers a check again for Michael (seam: engine, test seam)
  - [ ] Given Michael loses Stamina and Tough reduces the loss (fully or partly), then the event "<name>: Tough prevents <n> Stamina loss" is reported, besides the real loss if any (seam: engine, table)
  - [ ] Given a gain on a stat already at its maximum, then the event "<name>: <stat> already at maximum" is reported; this supersedes S10's "no gain event is reported" (seam: engine, table)
  - [ ] Given the test helper `withTopCard`, then it clones the decks map with `maps.Clone` instead of sharing it with the given content (seam: engine tests, refactor)

## Out of this milestone

- Investigator cards and starting possessions that are cards.
- Clue tokens on the board, unstable locations, gates (milestone C).
- Monsters, combat, and encounter effects that summon them (milestone D; they stay pending).
- Devoured, victory and defeat, saved games (milestone E).
- St. Mary's Hospital and Arkham Asylum, Michael's real home (Phase 3).
- "New game" and setting sliders during setup.

## Open questions

- None about card choice: S4 uses cards 1-5 of each district as photographed; any effect the engine cannot apply (drawing an Ally, a choice not supported yet, ...) is a pending effect with its "not implemented" event.
- Whether clues can still be spent when a skill plus modifier is 0 or less (S5 says the check fails with no dice; S6 settles clue spending in that case against the rulebook, with the owner).
