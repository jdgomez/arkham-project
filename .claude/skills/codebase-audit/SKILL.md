---
name: codebase-audit
description: arkham-project codebase audit - how an agent audits the whole repository read-only and writes a verified report (areas, finding format, categories, severity, effort, executive summary, Top 10, self-check) to docs/reviews/<yyyy-mm>-codebase-review.md. Use when the owner asks for a codebase review or audit.
---

# arkham-project codebase audit

An audit reads the whole repository and proposes improvements. It changes nothing: no code, no tests, no plan, no decision record. The only file it writes is the report.

## Where the report goes

`docs/reviews/<yyyy-mm>-codebase-review.md`, e.g. `docs/reviews/2026-12-codebase-review.md`. `docs/reviews/` is in `.gitignore`: reports are local reference only and are never committed. The flow is:

1. The auditing agent writes the report locally.
2. A reviewer validates it locally (see the self-check below: fix rounds are expected to be few).
3. The owner uses it as input for planning. Decisions go to `docs/architecture.md`, chosen work becomes slices in `docs/plans/`, and new review rules go to `.claude/skills/project-review/SKILL.md`. The report itself is never the source of truth.

## Before you start

Read `CLAUDE.md`, `SESSION0.md`, `docs/architecture.md` (every D-record), `.claude/skills/project-review/SKILL.md`, `content/README.md`, and skim the latest `docs/plans/*.md` for context. Note the commit you audit (`git rev-parse --short HEAD`): every location in the report is true at that commit, and the report's intro names it.

## Rules for proposals

- Every proposal is checked against `docs/architecture.md`. If it would break a D-record, do not propose breaking it: write a finding of category `decision-review` that states the question for the owner (does the decision still cost less than it gives?).
- Every proposal is checked against `SESSION0.md`: the project replicates the board game, it never adapts it. A proposal that changes, simplifies or "improves" a game rule is not allowed; where the code and the rulebook seem to disagree, or a rule is undecided, write an owner question, not a fix.
- Where something is ambiguous, write it as a finding with the question for the owner in its text. Nobody answers during the audit.
- Do not report what a linter already enforces (D7).

## Areas and ID prefixes

Derive the areas from the repo layout at audit time, so new directories get covered; do not reuse a frozen list.

1. List the top-level directories and the packages or folders under each source root (`git ls-files | cut -d/ -f1-3 | sort -u` is a start). Every tracked directory with code, content, tests, build or CI files belongs to exactly one area.
2. Group by layer, one area per cohesive unit. A big package (the engine) is split by theme, and its tests are their own area. Small related directories share an area.
   Documentation (`docs/`, `SESSION0.md`, `CLAUDE.md`, `.claude/skills/`) is read as context and does not form an area of its own: check it only for coherence with the D-records and the code, and report stale or contradicting docs as findings in the cross-cutting area (`XC`).
3. Give each area a short upper-case prefix (2-4 letters) and number findings `PREFIX-01`, `PREFIX-02`, ... in order, never reused. The areas of the 2026-12 audit are the reference; keep their prefixes when the area still exists and pick new ones for new areas:
   - `ENG` engine (`ENGT` engine tests), `CNT` content and content loading, `API` HTTP layer, games store and entry points, `FE` front-end source, `E2E` end-to-end tests, `OPS` Makefile, CI, tools and agent flow config.
   - `XC` cross-cutting patterns that span areas (always last).
4. List the areas and prefixes at the top of the report, then give each area a section: scope (files covered), a short overall assessment, then its findings.

Work area by area. After the last area, write the cross-cutting section (`XC`): patterns found in more than one area, merged and deduplicated, each pointing at the area findings it groups. Then write the executive summary.

## What to look for

- Duplication and unification: repeated logic, parallel switch/if chains, near-identical helpers or types (only when one abstraction really simplifies).
- Refactor patterns: long functions, primitive obsession, data clumps, feature envy, leaky boundaries between engine, content, API and front end.
- Smells: dead code, magic values, unclear names, error handling gaps, needless mutability, hidden coupling, stale comments or comments that restate code.
- Test smells, held to the `tdd` skill: duplicated setup, assertions on implementation details, expected values computed by the code under test, missing guard cases, slow or flaky patterns, tables that should or should not be tables.
- Consistency: the same thing done in two ways.
- Correctness bugs and rules behaviour found on the way.

## Finding format

```
### ENG-01 - Short title
- **Category:** correctness, decision-review
- **Locations:** `path/file.go:36`, `path/file.go:89`
- **Evidence:** what the code does, with a short quote or description.
- **Proposed change:** the concrete change (or the owner question).
- **Benefit:** what improves.
- **Risk:** what could go wrong, and what covers it.
- **Effort:** S
- **Priority:** P2
```

- **Category:** one or more labels, comma separated: `correctness`, `latent bug`, `duplication`, `consistency`, `refactor`, `hidden coupling`, `error handling`, `dead code`, `test design`, `decision-review`, `question for the owner`. The list is closed: use only these labels, no others (all of them are kept, since each has been needed by a past audit; a finding with no fitting label is a sign to split it or to ask the owner). The summary counts come from these lines.
- **Locations:** `file:line` or `file:line-line`, repo-relative, all verified at the audited commit.
- **Effort:** S (a small change, about one pull request of a few files), M (several files or a design choice), L (cross-cutting or a migration).
- **Priority (severity):** P1 must (blocks play, loses data or breaks a recorded decision today), P2 should (will slow or endanger the next milestone), P3 could (small improvement).

Severity is not overstated: a behaviour that depends on a rule the owner has not decided is an owner decision (category `question for the owner`, or `decision-review`), not a bug and not a P1. A latent bug (not reachable today) is not a P1.

## Report structure

1. Title, the audited commit and branch, and a short intro: it changes no code, how proposals respect the decision record, the finding format, and the priority legend.
2. **Executive summary**: a short paragraph on the overall state, then the number of findings per priority and the number of cross-cutting patterns, then the recurring themes (each with the XC IDs), then the list of `decision-review` and owner questions with their IDs, then the Top 10.
3. **Top 10**: the ten changes most worth doing, ranked by benefit against effort and risk, cheapest correctness fixes first. Each entry: the ID (an XC finding lists the area IDs it groups in parentheses), a one-line description, the effort. After the list, one short note for each high-value finding that is left out and why (for example, it waits for an owner decision). The reasons for inclusion and exclusion must agree with the findings.
4. One section per area, then the cross-cutting section.

## Self-check before finishing

A reviewer validates the report afterwards. The first audit needed two fix rounds for the defects below, so check each of them yourself, with commands, before you report done.

1. **Every `file:line` points at what the text says.** Open each location and read that exact line, not a neighbouring one. For ranges, check both ends. Re-check after any edit of the report.
2. **Usage and caller claims are verified by grep over production code and tests**, separately. Claims such as "only called from tests", "no caller outside the package", "unused" or "N callers" need the grep and its result in front of you; state the scope of the claim (production, tests, or both).
3. **Every number is recomputed.** Count the findings per priority from the `Priority` lines and the labels from the `Category` lines (`grep -c`), and compare with the executive summary. Every finding ID listed in the summary, the Top 10 or an XC section exists as a heading; every heading is accounted for in the counts. Counts of occurrences in a finding (calls, clones, files) are recounted with grep. The summary's list of owner questions is exactly the set of findings categorised `decision-review` or `question for the owner`: no more, no fewer.
4. **Severity is not overstated** (see above): re-read each P1 and P2 and ask whether it depends on an undecided rule or only on a future change.
5. **Top 10 reasons agree with the list.** Each excluded high-value finding has a reason that is true (for example, "waits for the owner's decision" only if a decision is really pending), and nothing in the list contradicts the findings' own priority and effort. A `decision-review` finding is in the Top 10 only if its fix does not depend on the owner's answer; otherwise it is excluded, with that reason.
6. **Verbs are precise.** Shuffle is not reshuffle, copy is not clone, pause is not stop, a reference is not a copy. Use the code's or the rulebook's term.
7. **Titles' numbers match the evidence.** A title that says "after 1000 encounters", "three times" or "twice" must agree with the evidence and the locations of that finding.
8. **No code or file other than the report changed**: `git status` shows nothing tracked modified. The report is ignored by git, so it never appears there; do not force-add it.
9. English only, no em dash, no tool marks or co-author lines.

When any check fails, fix the report and run the checks again from the start.
