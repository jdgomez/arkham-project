---
name: project-review
description: arkham-project review rules - what tdd-reviewer checks on every pull request of this project, beyond what its linters catch. Built from the decision record (docs/architecture.md, D1-D23).
---

# arkham-project review rules

Check the change against each rule. Report only what you can point at (file and line, which rule, why); zero findings is a valid result. A broken rule is blocking. Each rule cites the decision it comes from in `docs/architecture.md`.

## Architecture

- **The engine is a pure library (D10).** The engine imports no I/O package (files, OS, network, HTTP, database, YAML), and neither do the project packages it depends on (check `go list -deps ./internal/engine`; what the standard library uses internally, like `os` through `fmt`, does not count). It does not read the clock or global randomness either: it takes a Game State and an Action and returns the new Game State. Randomness comes from the game's seed.
- **The HTTP layer is a thin adapter (D10, D11).** Handlers decode the request, call the engine and encode the result. No rule logic, no rule-dependent branching in the transport layer.
- **The API stays action based (D11).** Game state is read with `GET /games/{id}` (state plus Available Actions) and changed only with `POST /games/{id}/actions`. A new endpoint needs a plan decision.
- **Shared types are generated (D12).** TypeScript types for the Game State, Actions and Available Actions come from the Go structs via `make gen`: no hand-written duplicates in the front end, and generated files are up to date with the Go structs in the same pull request.
- **Content is data, loaded strictly (D13).** Game content lives in `content/` as YAML, one file per content type; the content types (`internal/content`, imported by the engine) are separate from the YAML loader (`internal/contentyaml`); the loader rejects unknown or misspelled fields, and new content types are covered by the content validation test (cross references exist, values in range). No game content hardcoded in Go or TypeScript.
- **Saves are seed plus action log (D14).** A saved game stores the seed, the ordered Actions and the engine version - nothing derived from them.
- **The front end is a Svelte 5 SPA without SvelteKit (D15).** No SvelteKit, no server-side rendering, no client-side router added without a plan decision.

## Code

- **Rule functions cite the rulebook (D4).** A function that implements a game rule has a comment citing the rule it applies, e.g. `// Rulebook: "Movement Phase" - ...`.
- **Go the readable way (D4).** Small interfaces defined in the package that uses them, not next to the implementation; composition, not type hierarchies; one responsibility per package; no abstraction layer without a second real use or a test that needs it.
- **Everything official is in English (SESSION0).** Code, comments, docs, commit messages and the pull request title and body. A pull request written in another language is a finding.
- **No line-by-line comments (D4).** Comments explain why or cite a rule; names explain what.

## Game rules

- **Collapsing ends the encounter (D21).** Code that applies encounter effects stops applying the rest of the entry (later effects, outer lists, waiting branches and choices) as soon as an investigator is knocked unconscious or driven insane; a path that lets effects continue after a collapse is a finding.
- **Abilities have a rule and a test (D19).** An ability applied by the engine has a `rule` in the YAML, a test that proves it, and a comment citing the investigator sheet where it is applied; the engine never reads the ability text. An ability that works without a `rule`, or a `rule` with no test, is a finding.
- **Pauses follow D22.** Waiting for the player (clue, ability, choice) is stored in `Game.Pending` or `Game.Choice` as plain JSON, `AvailableActions` offers only the answers while it waits, and nested checks pause too (D20). A new pause or a path that lets other actions through is a finding.
- **Encounter content follows D23.** `Delayed` is kept in `InvestigatorState`; the loader rejects a choice that is not the last effect of its list (branches included) and a move to a non-existent area, with a test for each new content rule.

## Tests

- **The red check counts only assertion failures (D17).** For each new test, on the base commit plus compiling stubs for the new symbols, the test fails on its own assertion (`Errorf`/`Fatalf`/expect), never on compilation. The pull request body lists that evidence per test; a test that was only seen failing to build is a finding.
- **Tests observe behavior at the seams (D17).** Tests only observe behavior at the seams listed in the milestone plan; a test reaching into internals (unexported helpers, private state, mocks of the project's own code) is a finding.
- **Engine rules (D17):** each rule has table-driven unit tests; behavior spanning several Actions is covered by a seed-based scenario test that plays a scripted sequence of Actions and checks the resulting Game State.
- **Front end (D17):** few component tests; a milestone's main player paths are covered by Playwright E2E tests before the milestone closes.
- **Randomness in tests (D14, D17):** rule tests inject fixed dice or shuffles through the engine's randomness source and state them in the test; a rule test that depends on a particular seed producing the right dice is a finding. Scenario tests use the real seeded source.
- **Guard tests (D17):** a test that an action must be rejected (or that something stays unchanged) is shown red against a permissive stub that does the forbidden thing; the pull request body lists that evidence. A guard test seen only passing against a do-nothing stub is a finding.
- **Content (D13):** the validation test runs over all of `content/`. Required sheet keys whose zero is legitimate (e.g. `clues: 0`) are rejected by the loader (`contentyaml`) when missing or null; `content.New` cannot tell them from a zero.

## Not rules here

- Formatting, import order, doc comments on exported identifiers, magic numbers, complexity and duplication: the linters enforce them (D7). Don't repeat them as findings.
- Naming taste, alternative designs or refactors no rule asks for: suggestions at most, never blocking.
