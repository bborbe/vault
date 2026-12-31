---
status: completed
approved: "2026-12-31T10:42:01Z"
generating: "2026-12-31T11:30:10Z"
prompted: "2026-12-31T11:55:23Z"
verifying: "2026-12-31T12:41:46Z"
completed: "2026-12-31T12:41:54Z"
branch: dark-factory/list-field-operations
task: 15fc93f4-c1f0-5d63-a228-653762054ba5
---

## Summary

- Every link list in use in the private-personal vault can be added and removed through the vault library's list operations: task `themes`, `objectives` and `topics` (remove only), goal `themes` and `objectives`, topic `themes`, objective `themes` — alongside the existing `tags`, `goals`, `blocked_by` and goal `topics`.
- `task add … topics` stays refused, and `task set … topics` with a non-empty value is refused the same way: a topic contains goals, not tasks.
- A refused list field names the fields that are allowed for that page type and operation instead of `unknown field: "<name>"`.
- `set` on a list field with no list form (`themes`, `objectives`, `topics`) refuses a populated list and names `add` and `remove`; an absent or empty field can still be set, and `set <field> ""` still clears. `blocked_by` keeps its existing unconditional non-empty refusal; `tags` and `goals` keep their comma-split `set` form unchanged.
- A list field holding a plain single value (e.g. `themes: PlainTheme`) is read as one entry, never dropped or corrupted, and removing the last entry removes the key.

## Problem

Measured 2026-12-31 on the installed `vault-cli` v0.235.8 with library `github.com/bborbe/vault` v0.10.6:

- `vault-cli task get "X" topics` works, but `vault-cli task remove "X" topics "[[T]]"` and `vault-cli task add "X" topics "[[U]]"` fail with `Error: unknown field: "topics"` and leave the page unchanged. The same add/remove on a goal page works. `goal remove "Y" themes "[[A]]"` is refused the same way.
- Today `add`/`remove` accept: task — `goals`, `tags`, `blocked_by`; goal — `tags`, `blocked_by`, `topics`; topic, theme, objective, vision — `tags` only. Everything else answers `unknown field`.
- `set` has no list guard for list fields without a list form: on a goal with `themes: [A, B]`, `vault-cli goal set "Y" themes "[[C]]"` prints success and replaces the list with the single scalar value `'[[C]]'`; A and B are gone with no warning. Same for `vault-cli task set "X" topics "[[C]]"`. The obvious workaround when `add` is refused is `set`, so a refusal pushes the caller straight into silent data loss.
- Link lists in use in private-personal but refused (pages, archive included): task `themes` 8441, task `topics` 616, task `objectives` 120; goal `themes` 372, goal `objectives` 4; topic `themes` 21, objective `themes` 21. On 2026-12-31 a topic manager had to remove the `topics` tag from 35 task pages by editing the files directly.
- A list field that holds a plain scalar value (measured: `themes` is a plain value on 21 tasks) must be read and written without losing the value.

## Goal

- `add` and `remove` work for every link list in use on the page type that uses it, leave the other frontmatter keys' values and the body unchanged, and removing the last entry leaves a clean page with no empty list key.
- `task add … topics` stays refused and `task set … topics` (non-empty) becomes refused, both with the message that a goal links to the topic.
- A refused list field names the allowed fields for that page type and operation.
- `set` on a list field with no list form refuses a populated list and names `add`/`remove`; an absent or empty field can still be set; `set <field> ""` still clears.
- A plain single value in a `themes`, `objectives` or `topics` field is read as a one-entry list and is never dropped or corrupted by `add`, `remove` or `set`.

## Non-goals

- `vault-cli` command wiring and error printing: `bborbe/vault-cli` wraps these operations in a separate change.
- `metrics_*`, `vulns` and other lists tools write — not operator link lists.
- `aliases` — plain text, not a link list.
- An explicit replace option for `set` (planning decision 2026-12-31: refused by default, no replace flag).
- Changing the `blocked_by` contract: a scalar `blocked_by` stays malformed and `set blocked_by` with a non-empty value stays refused.
- Changing the `tags` / `goals` comma-split `set` form: those two keep their explicit list form.
- `set` on unknown fields keeps storing them as custom keys.
- `vault-cli task get` output formatting for the new fields.

## Assumptions

- A list field is read through `GetStringSlice`, which turns a plain scalar string into a one-element list (comma-split), so a plain value is a one-entry list to every list operation — except `blocked_by`, whose `blockedByList` deliberately reads a scalar as malformed (unchanged).
- The list setters already delete the key when the slice is empty (`SetGoals`, `SetTags`, `SetBlockedBy`, `SetTopics`); the new setters for `themes` and `objectives` do the same.
- Writes go through the existing storage serializer: the body and the other keys' values are preserved, while frontmatter keys are re-rendered in YAML library (alphabetical) order, which may differ from the original order — the accepted behaviour of `SerializeFrontmatter`.

## Acceptance Criteria

- [ ] **AC1 — list fields accepted per page type.** `add` and `remove` accept: task `themes`, `objectives`, `topics` (remove only); goal `themes`, `objectives`; topic `themes`; objective `themes` — plus the existing task `goals`, `tags`, `blocked_by`, goal `tags`, `blocked_by`, `topics` and `tags` on topic, theme, objective and vision. — evidence: `go test ./pkg/ops -run TestSuite -ginkgo.focus="List field" -ginkgo.v` exits 0 and lists one named case per page type and field; each case asserts the frontmatter after add and after remove (task `topics` has no add case — see AC2).
- [ ] **AC2 — `task … topics` refused on add and set.** `task add <task> topics "[[T]]"` and `task set <task> topics "[[T]]"` return an error whose text says a topic contains goals, not tasks, and to link the goal to the topic instead (`goal add <goal> topics`), and the task file is byte-identical before and after. — evidence: the same `go test` invocation exits 0 and lists the named cases; each asserts the error text contains both `a topic contains goals, not tasks` and `link the goal to the topic` and the file bytes are unchanged.
- [ ] **AC3 — refused field names the allowed fields.** `task add <task> something_bogus "[[U]]"` returns an error naming the allowed list fields for task add (`goals`, `tags`, `blocked_by`, `themes`, `objectives`), and `task remove <task> something_bogus "[[U]]"` names the allowed fields for task remove (including `topics`); the same holds for goal, topic, objective, theme and vision. — evidence: the same `go test` invocation exits 0 and lists the named cases; each asserts the error text contains every allowed field name and the refused name. `set` on an unknown field keeps storing it as a custom key (unchanged).
- [ ] **AC4 — `set` refuses a populated list.** On a goal with `themes: [A, B]`, `set` on `themes` with a non-empty value returns an error naming `add` and `remove` and leaves the file byte-identical; the same for task `themes`, task `objectives`, goal `objectives`, goal `topics`, topic `themes`, objective `themes`. On a page with no `themes` value (absent or empty), `set` with a non-empty value succeeds; `set <field> ""` clears. `blocked_by` keeps its unconditional non-empty refusal. `tags` and `goals` keep the comma-split `set` form. — evidence: the same `go test` invocation exits 0 and lists the named cases; each refusal case asserts the error names `add` and `remove` and the page bytes are unchanged, and each allowed case asserts the written value.
- [ ] **AC5 — plain single value handled without loss.** On a page whose list field is a plain scalar (task `themes: PlainTheme`, goal `objectives: PlainObjective`, goal `topics: PlainTopic`): `add` keeps the value and appends the new entry as a list of two; `remove` of the plain value removes the key cleanly; `remove` of another value returns `not found` and leaves the file byte-identical; `set` with a non-empty value refuses (the field has one entry) and leaves the file byte-identical; `set ""` clears. `blocked_by` keeps its scalar-is-malformed refusal unchanged. — evidence: the same `go test` invocation exits 0 and lists the named cases; the test asserts the frontmatter after each operation.
- [ ] **AC6 — removing the last entry leaves a clean page.** Removing the last entry of a list field deletes the key (no `themes: []`), the other frontmatter keys keep their values, and the body is byte-identical. — evidence: the same `go test` invocation exits 0 and lists the named case; the test asserts the key is absent from the frontmatter and the body is unchanged.
- [ ] **AC7 — docs, precommit and changelog.** `make precommit` exits 0, `CHANGELOG.md` carries an `## Unreleased` bullet describing the list field operations, and the docs' frontmatter samples and tables name the new fields: `docs/task-writing.md` task frontmatter sample gains `themes` and `objectives`; `docs/goal-writing.md` goal frontmatter sample gains `objectives`; `docs/goals-and-topics.md` goal table gains `objectives` and topic table gains `themes`. — evidence: exit code 0; `awk '/^## /{sec=$0} /list field/{print sec}' CHANGELOG.md | sort -u` prints `## Unreleased`; `git diff origin/master -- docs/ | grep -E '^\+.*(themes|objectives)'` returns ≥1 added line per named file; `grep -n 'objectives' docs/task-writing.md docs/goal-writing.md docs/goals-and-topics.md` returns ≥1 line per file.

## Verification

### Container-executable (runs inside the YOLO container at prompt time)

- `make precommit` — lint, format, tests, checks
- `go test ./pkg/ops -run TestSuite -ginkgo.focus="List field" -ginkgo.v` — lists the named cases; every new case description contains the literal `List field` so the focus matches
- `go test ./pkg/domain -run TestSuite -ginkgo.v` — the new accessors' cases
- `awk '/^## /{sec=$0} /list field/{print sec}' CHANGELOG.md` — prints `## Unreleased`

### Operator-executable (runs on the host after PR merge / release)

- `git -C ~/code/vault fetch origin && git -C ~/code/vault show origin/master:CHANGELOG.md | sed -n '/## Unreleased/,/## v/p'` — the unreleased section names the list field operations

## Desired Behavior

1. **List field table per page type.** The list operations accept these fields per page type:
   - task: `goals`, `tags`, `blocked_by`, `themes`, `objectives`, `topics` (remove only)
   - goal: `tags`, `blocked_by`, `topics`, `themes`, `objectives`
   - topic: `tags`, `themes`
   - objective: `tags`, `themes`
   - theme: `tags`
   - vision: `tags`
   The domain types gain accessors for the new fields: task `themes`, `objectives`, `topics`; goal `themes`, `objectives`; topic `themes`; objective `themes` — each read via `GetStringSlice` and each setter deleting the key when the list is empty.
2. **`task … topics` refused.** `task add` and `task set` with a non-empty value on `topics` return the same error: a topic contains goals, not tasks; link the goal to the topic instead (`vault-cli goal add <goal> topics "[[<Topic>]]"`).
3. **Allowed-field error.** On `add`/`remove`, a field that is not in the page type's list table (and not a known scalar field) returns an error naming the allowed list fields for that page type and operation, e.g. `unknown field: "something_bogus" (allowed list fields for task add: goals, tags, blocked_by, themes, objectives)`.
4. **`set` refuses a populated list.** For `themes`, `objectives` and `topics`, when the current value has at least one entry, a non-empty `set` value is refused with an error naming `add` and `remove`; the file is byte-identical. An empty value still clears. A field with no value (absent or empty) can be set, storing the value as given. `--force` does not bypass the refusal. `blocked_by` keeps its unconditional non-empty refusal; `tags` and `goals` keep the comma-split list form.
5. **Plain single value.** For `themes`, `objectives` and `topics`, a scalar value is read as a one-entry list; `add` writes a list holding the value and the new entry; `remove` of that value deletes the key; `remove` of any other value is refused as not found; `set` refuses as a populated list. `blocked_by` keeps its scalar-is-malformed refusal.
6. **Empty list cleanup.** Every list setter deletes the key when the list becomes empty, so a removal of the last entry leaves no `[]` behind.

## Constraints

- The existing `pkg/ops` and `pkg/domain` test suites stay green and `go test ./...` exits 0, including the contract tests for `blocked_by` (scalar-is-malformed, unconditional non-empty `set` refusal), the `tags`/`goals` comma-split `set` coercion, and `set` storing unknown fields as custom keys.
- Other frontmatter keys keep their values and the body is byte-identical; frontmatter key order may be re-rendered by the existing serializer (`SerializeFrontmatter`, alphabetical).
- The `set` refusal has no `--force` bypass and no config or environment downgrade.
- No new third-party dependency; errors use `github.com/bborbe/errors`; follow `docs/dod.md` (Ginkgo v2 / Gomega, Counterfeiter mocks, ≥ 80 % coverage on changed code).
- Repo docs that list the allowed list fields are updated: `docs/task-writing.md`, `docs/goal-writing.md`, `docs/goals-and-topics.md`.

## Failure Modes

| Trigger | Expected behavior | Detection | Recovery |
|---|---|---|---|
| `add` on a value already in the list | error `value "X" already exists in list`, file unchanged | non-zero exit | run `vault-cli task remove <name> themes "[[X]]"` then `vault-cli task get <name> themes` and confirm the entry is absent, then `add` the other value |
| `remove` of a value not in the list | error `value "X" not found in list`, file unchanged | non-zero exit | run `vault-cli task get <name> themes` and confirm the entry's text |
| `set` on a populated list | refusal naming `add`/`remove`, file byte-identical | non-zero exit | run `vault-cli task add <name> themes "[[X]]"` or `remove`; `vault-cli task get <name> themes` shows the result |
| `set` with empty value on a list field | clears the field | exit 0 | `vault-cli task get <name> themes` prints empty |
| unknown field name | error names the allowed fields for the page type | non-zero exit | rerun with one of the named fields |
| removing the last entry | key deleted, no empty list | `vault-cli task get <name> themes` prints empty; frontmatter has no key | — |
| write fails (permissions, disk full) | error returned, file unchanged | non-zero exit naming the file path | fix permissions or free space, rerun |
| `task add` / `task set` with non-empty `topics` | refusal saying a topic contains goals, not tasks; file byte-identical | non-zero exit | run `vault-cli goal add <goal> topics "[[<Topic>]]"` and confirm the goal page gains the topic |

## Security / Abuse Cases

- The operations write only inside the vault path of the named page; no path from user input is used beyond the existing entity resolution.
- The refusal paths write nothing, so a refused command leaves the page byte-identical.

## Suggested Decomposition

| # | Prompt focus | Covers DBs | Covers ACs | Depends on |
|---|---|---|---|---|
| 1 | Domain accessors + list field table (new fields, `task … topics` refusal, allowed-field error) with tests | 1, 2, 3 | AC1, AC2, AC3 | — |
| 2 | `set` refusal for populated lists + plain-value handling + empty-list cleanup, with tests | 4, 5, 6 | AC4, AC5, AC6 | prompt 1 |
| 3 | Docs update + changelog + full precommit gate | — | AC7 | prompts 1, 2 |

## Do-Nothing Option

Callers keep hand-editing frontmatter: every `task remove … topics` and `goal remove … themes` fails with `unknown field`, and the obvious workaround `set` silently destroys the list. The topic manager keeps editing 35 task pages by hand each time the tag must change.
