# Architecture and decision record

Living record of the technical decisions that hold for the whole project, each with its reason and date.
Product scope, phases and glossary live in [`SESSION0.md`](../SESSION0.md). Milestone-specific decisions live in the milestone plans under [`docs/plans/`](plans/).

When a decision changes, update its entry (keep the old reason in one line if it helps) and change the date.

## Way of working

### D1 - Brain / Executor / Reviewer with branches and PRs
_2026-11-08_

Work is planned by Brain with the owner, implemented by an executor agent and validated by a separate reviewer agent. Each agent has its own goal, tools and responsibility, so no single agent can bend the checks to reach its own goal. Every change goes through a branch and a GitHub PR. The owner reads every PR and merges it with squash, so each PR is one easy rollback point on `main`.

No OpenSpec and no no-mistakes: this is a personal project without team or deploy-pipeline requirements.

### D2 - Planning artifacts
_2026-11-08_

- **Milestone plan** (`docs/plans/<milestone>.md`): goal, milestone-specific decisions and task list with acceptance criteria. The executor ticks tasks off as they are done.
- **Decision record** (this file): decisions that hold over the whole project.

Both are written by Brain with the owner and committed directly to `main` once the owner approves them in conversation (they have already been reviewed there, and the executor's branch is created from `main`).

### D3 - PR size, branches and commit messages
_2026-11-08_

- Several small PRs per milestone, each covering one coherent group of plan tasks and readable in one sitting.
- Squash commit titles follow [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `test:`, `docs:`, `refactor:`, `chore:`), so the history of `main` reads as an index of features.
- Branch names match the type: `feat/<slug>`, `fix/<slug>`, `docs/<slug>`, ...

### D4 - Code readability
_2026-11-08_

The owner reads all code and is not yet an expert in Go. Code must be readable first.

- SOLID and Clean Code, applied the Go way: small interfaces defined where they are used, composition over hierarchies, single-responsibility packages, clear names, no speculative abstraction layers.
- Doc comments on every exported identifier (Go standard).
- Functions that implement a game rule cite the rule they apply, e.g. `// Rulebook: "Movement Phase" - ...`, so code can be checked against the rulebook.
- No line-by-line comments: names should make the code explain itself.

## Repository and tooling

### D5 - Single repository
_2026-11-08_

One repo with `backend/`, `frontend/` and `content/`. The Game State and Available Actions are a contract that changes on both sides at once: in one repo a feature is one PR and one squash commit, so a rollback reverts both sides together.

```
backend/    Go: engine, HTTP adapter, persistence
frontend/   Svelte 5 + TypeScript + Vite SPA
content/    YAML game content (cards, locations, monsters, ...)
docs/       architecture.md, plans/
Makefile    single entry point for humans, agents and CI
```

### D6 - Makefile as the single entry point
_2026-11-08_

The root `Makefile` holds every routine command, used the same way by the owner, the agents and CI. Expected targets: `make dev`, `make build`, `make test`, `make lint`, `make gen` (generate TS types). `make` was chosen over `just` because it needs no extra install.

### D7 - Lint and format
_2026-11-08_

- Back end: `gofmt` + `golangci-lint`, with linters that turn D4's mechanical rules into checks: doc comments on exported identifiers, magic numbers, cognitive complexity, function length and duplication (e.g. `revive`, `mnd`, `gocognit`, `funlen`, `dupl`).
- Front end: `eslint` + `prettier` + `svelte-check`, with the equivalent `eslint` rules (complexity, magic numbers).
- Configured in the golden slice. What no linter can express is checked by the reviewer through the project review skill (`.claude/skills/project-review/`), which changes in the same pull request as any decision that affects it.

### D8 - CI on GitHub Actions
_2026-11-08_

A simple workflow runs tests, lint and content validation on every PR. It is a check independent from the agents, and the owner sees the result on the PR before merging. There is no deploy pipeline.

### D9 - Versions and package manager
_2026-11-08_

Latest stable Go, Node LTS (24, pinned in `.nvmrc`), npm (ships with Node; pnpm only pays off in repos with many front-end packages).

## Back end

### D10 - Engine as a pure library
_2026-11-08_

The rules engine (`backend/internal/engine`) imports no I/O package (files, OS, network, HTTP, database, YAML), and neither do the project packages it depends on: it takes a Game State and an Action and returns the new Game State. What the standard library uses internally (`os` through `fmt`) does not count. The HTTP layer is a thin adapter on top. Rule tests stay simple and fast, rule code reads without noise, and changing the transport does not touch the rules. Content types live in `backend/internal/content` (pure data, which the engine imports); reading the YAML files is the job of `backend/internal/contentyaml`, which the engine never imports. Check the imports of the engine and of the project packages it depends on (`go list -deps ./internal/engine`).

### D11 - API: HTTP + JSON, action based
_2026-11-08_

- `GET /games/{id}`: Game State with its Available Actions.
- `POST /games/{id}/actions`: submit the chosen Action.

This is already RPC style (each Action is a command); rule complexity lives in the engine, not in the API shape. Revisit (gRPC / Connect) only when a concrete feature does not fit. WebSockets, if needed, come with remote multiplayer (Phase 4).

### D12 - Shared types generated from Go
_2026-11-08_

The Go structs are the source of truth for the contract. TypeScript types are generated from them (e.g. with `tygo`) via `make gen`, so the front end never uses a field the back end no longer sends.

### D13 - Content as YAML, loaded strictly
_2026-11-08_

Game content lives in `content/` as YAML, one file per content type, loaded by the back end at start-up. YAML reads better for long card texts in PR diffs. Strictness comes from the loader: unknown or misspelled fields are errors, and a validation test over all of `content/` (cross references exist, values in range) runs on every PR. A required key whose zero value is legitimate (e.g. `clues: 0`) is enforced by the loader (`contentyaml`), not by `content.New`: only the loader can tell a missing or null key from a zero, and the domain types stay plain values. _(2026-12-14)_

Content ids are human-readable slugs (e.g. `library`, `miskatonic-u-streets`), unique per content type and stable once used. Content is hand-written and reviewed in diffs, so references must read on their own; a misspelled slug fails validation while a wrong number would silently point at another item; expansion sets add ids without a global sequence; saves and the action log (D14) stay readable and do not depend on file order. Entities created at runtime (games, and users in Phase 4) get generated ids (UUIDs) when they arrive.

### D14 - Saved games as seed + action log
_2026-11-08_

A saved game is the seed plus the ordered list of Actions, together with the engine version. Loading replays the Actions. Files are small, any buggy game can be reproduced exactly (and turned into a scenario test), and it is the natural base for undo or replays. It also serves as the game log for debugging; add more logging only when a real need appears. Stored as files on disk, no database.

Risk: a rule change can make an old save incompatible; the stored engine version makes that detectable.

All randomness (dice, shuffles) comes from a deterministic generator seeded with the game's seed, and the Game State holds the position in that random sequence, so replaying the same Actions gives the same dice. Nothing in the engine draws from a global or time-based source. _(2026-12-13)_

Refinement _(2026-12-14)_: the generator is `math/rand/v2` PCG seeded from the game seed, with a separate stream per deck (first shuffle of the deck of the i-th district in sorted order: `PCG(seed, i)`) and a separate stream per reshuffle (`PCG(seed, number of encounters drawn so far + 1000)`), so a new deck or a new draw never shifts the dice of another. See `backend/internal/engine/encounter_draw.go`.

Dice _(2026-12-14)_: each die is the first value of its own stream, `PCG(seed, number of dice rolled so far + 2000)` (`Game.Rolls` is that count), and the streams of the decks use the numbers below 1000 and those of the reshuffles 1000 and above, so dice, decks and reshuffles never share a stream. This scheme is part of the save format: changing it, or the way a stream number is counted, changes the dice (and the shuffles) of every saved game.

### D18 - The engine takes content as an argument
_2026-12-14_

`engine.Apply` and `engine.AvailableActions` take `content.Content` as their first argument. The Game State keeps referencing content by id only.

### D19 - Investigator abilities have a rule in YAML, applied by the engine
_2026-12-14_, updated 2026-12-17 - decided by the owner

An investigator's ability has a name, a text and a `rule` in YAML. The `rule` names the mechanic the engine applies (`reroll-failed-dice` for Mandy Thompson, `reduce-stamina-loss` for Michael McGlen); the loader rejects an unknown rule. The text is display-only: the engine never reads it, so the sheet text and the rule are kept in step by hand, and every ability with a `rule` has its test and cites the investigator sheet in the function that applies it.

### D20 - Checks in encounter branches pause like in the board game
_2026-12-17_ - decided by the owner

A skill check nested in any encounter branch, including a choice branch, pauses like a top-level check, offering clue spending and abilities. The project replicates the board game and never adapts it.

### D21 - Unconscious and insane: MVP adaptation, and collapsing ends the encounter
_2026-12-17_ - decided by the owner

- **MVP adaptation:** an investigator who reaches 0 Stamina is knocked unconscious, and one who reaches 0 Sanity is driven insane. They lose half their clues, rounded down, the stat is set to 1, and they **stay where they are**, because St. Mary's Hospital and Arkham Asylum are not on the MVP map yet. Revert the "stay in place" part when those locations exist. Reaching 0 in both (devoured) is out of the MVP.
- **Collapsing ends the encounter:** in the board game the investigator is moved to the hospital or asylum, so the encounter is over. Once an investigator collapses, the rest of that card entry is not applied (later effects, effects in outer lists, branches and choices still waiting), so nobody collapses twice in one encounter. The MVP keeps this even though they stay in place.
- **Clue loss is half the clues, rounded down:** the investigator keeps `clues - floor(clues / 2)`, so 5 clues leave 3, 3 leave 2 and 1 leaves 1. A loss inside a check branch (pass or fail) can knock the investigator out or drive them insane too, with the same effect and the same end of the encounter.

### D22 - Pauses in the middle of an encounter
_2026-12-17_ - decided by the owner

An encounter stops and waits for the player in three cases. While it waits, `AvailableActions` lists only what answers the pause (the pause is checked first, in this order: check pause, then choice), and everything else is unavailable. The state of every pause is plain JSON in the Game State, so a saved game (D14) keeps it.

- **Clue pause:** a failed check with at least 1 clue to spend sets `Game.Pending` (the check effect, the effects queued behind it and whether abilities apply). "Spend clue" spends one clue and rolls one more die; the check resolves when it passes or no clues are left. "Stop spending clues" resolves it with the dice rolled so far. Resolving applies the branch the dice decide, then the queued effects.
- **Ability pause:** when the investigator's ability can re-roll the failed dice (Mandy's, once per turn), the same `Game.Pending` also offers "Use ability" and "Keep roll", even with no clues left.
- **Choice pause:** a choice effect sets `Game.Choice` (investigator, text, cost, accept and decline effects) until the player accepts (when they can pay the cost) or declines. It blocks every other action.

A check nested in any branch pauses the same way (D20), with the effects waiting behind it kept in `Pending.Rest`.

### D23 - Encounter content rules
_2026-12-17_ - decided by the owner

- **Delayed lives in the investigator's state** (`InvestigatorState.Delayed`): a delayed investigator skips their next Movement.
- **A choice is the last effect of its list**, also inside the branches of a check; the loader rejects an entry where an effect follows a choice, or follows an effect with a choice in its branches. This is a current constraint of the engine, not a game rule: when a printed card has effects after a choice, the loader fails loudly at transcription time and the rule is revisited then (the queue of effects would have to stop at the choice and keep the rest queued).
- **Move targets are validated at load:** every move effect, including those in branches, must go to an existing area (location or street).
- **Gain and lose events:** applying a stat effect adds an event "<name>: gain N <stat>" or "lose N <stat>" for the change that really happened, inside check branches too; a change of 0 reports nothing.

## Front end

### D15 - Svelte 5 SPA without SvelteKit
_2026-11-08_

Svelte 5 + TypeScript + Vite, no SvelteKit: there is already a Go back end and the game is a single stateful screen, so routing and server-side rendering are not needed. Fewer moving parts to understand in each PR.

### D16 - Dev and play modes
_2026-11-08_

- `make dev`: Go server + Vite dev server proxying `/api` to the back end.
- `make build`: a single Go binary that embeds the built front end and serves everything.

## Testing

### D17 - TDD and test levels
_2026-11-08_

- **TDD:** the executor works one acceptance criterion at a time: a test that fails for the right reason, the least code that makes it pass, then refactor while green - never all the tests of a slice first and the code after (`tdd` skill). The reviewer checks that the new tests fail without the change (red check) and that no test was weakened, skipped or deleted without justification. The red check counts only assertion failures: a test that introduces new symbols starts from compiling stubs, so a build failure is never accepted as red.
- **Engine:** table-driven unit tests per rule, plus seed-based scenario tests that play a scripted sequence of Actions and check the resulting Game State. Scenario tests double as readable rule stories.
- **Randomness in tests** _(2026-12-13)_: the engine takes its source of dice and shuffles as an injectable seam. Rule tests inject fixed values and state them explicitly ("rolls 5, 2, 6"), never a seed that happens to produce them; scenario tests use the real seeded source, so they catch any change in how randomness is consumed.
- **Guard tests** _(2026-12-14)_: a test that an action must be rejected (or that something stays unchanged) passes against a do-nothing stub, so it is proven red against a permissive stub that does the forbidden thing. No exception to the red rule is needed.
- **Content:** the validation test of D13.
- **Front end:** few component tests; Playwright E2E tests per milestone for the main player paths.
- **Manual testing:** anything not covered by functional or Playwright tests is tested by hand by the owner, who flags what is worth automating.
