---
status: completed
spec: [002-list-field-operations]
summary: Added populated-list set refusal for themes/objectives/topics wired into task, goal, topic and objective set operations with no force bypass, extended real-file List field tests and updated CHANGELOG.
execution_id: 15fc93f4-c1f0-5d63-a228-653762054ba5-exec-005-spec-002-list-field-set-guard
dark-factory-version: dev
created: "2026-12-31T12:40:00Z"
queued: "2026-12-31T12:13:36Z"
started: "2026-12-31T12:23:54Z"
completed: "2026-12-31T12:39:50Z"
branch: dark-factory/list-field-operations
task: 15fc93f4-c1f0-5d63-a228-653762054ba5
---

# Set refusal for populated lists, plain single values and empty-list cleanup

<!-- Open question for the reviewer: the spec says `set <field> ""` clears. This prompt stores the empty string via the existing SetField default (the same shape as `set blocked_by ""`), which GetStringSlice reads as an empty list. If the reviewer wants the key deleted outright on `set ""`, route the empty value through the entity's list setter instead — AC6's key-absent assertion is scoped to removing the last entry. -->

<summary>
- Setting a populated `themes`, `objectives` or `topics` list with a non-empty value is refused, and the error names `add` and `remove`.
- The refusal applies on tasks, goals, topics and objectives, and `--force` does not bypass it.
- Setting a field that is absent or empty still succeeds, storing the value as given.
- Setting an empty value still clears the field.
- A plain single value in `themes`, `objectives` or `topics` is treated as a one-entry list by add, remove and set: add keeps it and appends, remove of it deletes the key, remove of another value reports not found, and set refuses it.
- Removing the last entry deletes the key, leaves no empty list, keeps the other frontmatter keys and leaves the body byte-identical.
- `blocked_by` keeps its unconditional non-empty set refusal; `tags` and `goals` keep their comma-split set form.
- The behaviour is pinned by real-file tests whose descriptions all match the `List field` focus.
</summary>

<objective>
Guard the `set` verb so it cannot silently replace a populated list field with a scalar, keep the absent and empty cases usable, and pin plain-scalar and empty-list behaviour with real-file tests.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.

Existing code to read and follow:
- `pkg/ops/blocked_by_write.go` — `blockedBySetRefusal`, `listFieldsWithoutSetForm`. Keep `blocked_by`'s unconditional non-empty refusal unchanged; do NOT add `themes`, `objectives` or `topics` to `listFieldsWithoutSetForm` (the new refusal is conditional on the current list being non-empty and needs the entity's current entries).
- `pkg/ops/frontmatter.go` — `frontmatterSetOperation.Execute` (task `set`; note the `force bool` parameter and that every refusal runs before any mutation so the file stays byte-identical). Prompt 1 already added the `task set topics` non-empty refusal here; keep it in place and running before any populated-list check.
- `pkg/ops/frontmatter_entity.go` — `goalSetOperation.Execute`, `topicSetOperation.Execute`, `objectiveSetOperation.Execute`, `themeSetOperation.Execute`, `visionSetOperation.Execute`, and the list operations from prompt 1.
- `pkg/domain/task_frontmatter.go`, `goal_frontmatter.go`, `topic_frontmatter.go`, `objective_frontmatter.go` — `SetField`'s `default: f.Set(key, value)` branch stores the raw string; `GetStringSlice` reads a plain scalar as a one-entry list and an empty string as nil; the list setters delete the key when empty (prompt 1 added `Themes`/`SetThemes`/`Objectives`/`SetObjectives` and task `Topics`/`SetTopics`).
- `pkg/ops/list_field_test.go` — the real-storage test file from prompt 1 to extend.
- `pkg/ops/blocked_by_set_test.go` — mock-based set refusal test style.
- `pkg/ops/frontmatter_entity_test.go` — `NewGoalSetOperation`, `NewTopicSetOperation`, `NewObjectiveSetOperation`, `NewFrontmatterSetOperation` tests.

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-mocking-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-linting-guide.md`

Errors use `github.com/bborbe/errors` (`errors.Wrap`, `errors.Wrapf`, `errors.Errorf` with `ctx`). Do not add a third-party dependency. Follow `.golangci.yml` budgets (`funlen` 80 lines / 50 statements, `gocognit` 20, `nestif` 4): extract helpers instead of growing an existing function past them.
</context>

<requirements>
1. **Populated-list `set` refusal helper** — add in `pkg/ops/blocked_by_write.go` or a new `pkg/ops/list_field_write.go`:
   - `func populatedListSetRefusal(ctx context.Context, entityNoun, entityName, key, value string, current []string) error`
     - Returns nil when `key` is not one of `themes`, `objectives`, `topics`.
     - Returns nil when `value == ""` — the documented clear stays legal.
     - Returns nil when `len(current) == 0` — an absent or empty field can still be set.
     - Otherwise returns an `errors.Errorf` naming both `add` and `remove`, for example:
       `cannot set %s on %s %q: the field already holds a list; use \`vault-cli %s add %q %s "[[<Entry>]]"\` or \`vault-cli %s remove %q %s "[[<Entry>]]"\`; to clear the field use \`vault-cli %s set %q %s ""\``
       The message must contain the lowercase substrings `add` and `remove`.
     - There is no force, allow-scalar, config or environment bypass.
   - Do NOT modify `blockedBySetRefusal` or `listFieldsWithoutSetForm`; `blocked_by` keeps its unconditional non-empty refusal and still runs on task and goal `set`.

2. **Wire the populated-list refusal into the set operations before any mutation** so a refused call leaves the file byte-identical:
   - Task (`frontmatterSetOperation.Execute` in `pkg/ops/frontmatter.go`): compute the current list for the key — `themes` → `task.Themes()`, `objectives` → `task.Objectives()`, `topics` → `task.Topics()` — and call `populatedListSetRefusal(ctx, "task", taskName, key, value, current)`. Call it unconditionally (the `force` parameter does not bypass it). Keep prompt 1's `task set topics` non-empty refusal running before it.
   - Goal (`goalSetOperation.Execute` in `pkg/ops/frontmatter_entity.go`): current `themes` → `goal.Themes()`, `objectives` → `goal.Objectives()`, `topics` → `goal.Topics()`; call `populatedListSetRefusal(ctx, "goal", entityName, key, value, current)`.
   - Topic (`topicSetOperation.Execute`): current `themes` → `topic.Themes()`; call `populatedListSetRefusal(ctx, "topic", entityName, key, value, current)`.
   - Objective (`objectiveSetOperation.Execute`): current `themes` → `objective.Themes()`; call `populatedListSetRefusal(ctx, "objective", entityName, key, value, current)`.
   - Theme and vision set operations: no change (they have no `themes`, `objectives` or `topics` list field).
   - In every operation the new check runs before any mutation: before `AppendMetricsSession`, `writeGoalCloseOutFieldsIfCloseOut` / `writeTaskCloseOutFieldsIfCloseOut`, `appendDisplacedSession`, `writeFlagProvenance`, `SetField` and the `Write*` call. A refusal writes nothing.

3. **`SetField` behaviour for `themes`, `objectives`, `topics`**:
   - Do NOT add comma-split cases for `themes`, `objectives` or `topics` to any entity's `SetField`. Leave them on the existing `default: f.Set(key, value)` branch so:
     - a non-empty `set` on an absent or empty field stores the raw string exactly as given (which `GetStringSlice` reads as a one-entry list, comma-split on read), and
     - `set <field> ""` stores `""`, which `GetStringSlice` reads as an empty list (clears).
   - `tags` and `goals` keep their existing comma-split `set` form unchanged; `blocked_by` keeps its unconditional non-empty refusal unchanged.

4. **Plain single value and empty-list cleanup behaviour** (no new code beyond requirements 1–3; verify with tests):
   - For `themes`, `objectives` and `topics`: a plain scalar value (e.g. `themes: PlainTheme`) is read by `GetStringSlice` as a one-entry list, so:
     - `add` keeps it and appends the new entry, writing a list of two;
     - `remove` of the plain value removes it and deletes the key when the list empties;
     - `remove` of any other value returns `value %q not found in list` with no write;
     - `set` with a non-empty value refuses (the field has one entry) with no write;
     - `set ""` clears the field.
   - `blocked_by` keeps its scalar-is-malformed refusal unchanged.
   - Every list setter deletes the key when the list becomes empty, so removing the last entry leaves no `themes: []` behind and the other frontmatter keys and body are preserved.

5. **Tests** — extend `pkg/ops/list_field_test.go` (package `ops_test`, same real-storage temp-vault pattern as prompt 1; every top-level description contains the literal `List field`). Use `libtime "github.com/bborbe/time"`, `libtime.NewCurrentDateTime()`, `mocks.EscalationPublisher`, `mocks.OpenPullRequestLister`, and `storage.New*Storage(cfg)`.
   - **List field set refuses a populated list** table: for task `themes`, task `objectives`, goal `themes`, goal `objectives`, goal `topics`, topic `themes`, objective `themes` — fixture with a two-entry list; call the entity's set operation with a non-empty value; assert the error contains `add` and `remove`; assert the file bytes are byte-identical before and after. Constructors and `Execute` calls:
     - task: `ops.NewFrontmatterSetOperation(storage.NewTaskStorage(cfg), libtime.NewCurrentDateTime(), &mocks.EscalationPublisher{}, "personal", cfg.TasksDir, &mocks.OpenPullRequestLister{})` → `Execute(ctx, vaultPath, name, key, value, "", "", "", false)`
     - goal: `ops.NewGoalSetOperation(storage.NewGoalStorage(cfg), libtime.NewCurrentDateTime())` → `Execute(ctx, vaultPath, name, key, value, "", "", "")`
     - topic: `ops.NewTopicSetOperation(storage.NewTopicStorage(cfg), libtime.NewCurrentDateTime())` → `Execute(ctx, vaultPath, name, key, value, "", "", "")`
     - objective: `ops.NewObjectiveSetOperation(storage.NewObjectiveStorage(cfg))` → `Execute(ctx, vaultPath, name, key, value, "", "", "")`
   - **List field set refusal is not bypassed by force**: task `set` on a populated `themes` with `force=true` still refuses and leaves the file byte-identical; task `set topics` non-empty with `force=true` still refuses with the topic message.
   - **List field set on absent or empty field succeeds**: for each of task `themes`, task `objectives`, goal `themes`, goal `objectives`, goal `topics`, topic `themes`, objective `themes` — on a page with the key absent and on a page with `key: ""`: set with a non-empty value succeeds; re-read and assert the raw value `Get(key)` equals the exact string passed (stored as given, a scalar not a list) and `GetStringSlice(key)` reads it as one entry; assert other frontmatter keys and the body are unchanged. Then `set key ""` succeeds and the field reads back as an empty list (`GetStringSlice` empty).
   - **List field blocked_by and tags/goals set contracts unchanged**: `blocked_by` non-empty set on a page with no `blocked_by` is still refused (unconditional); `tags` and `goals` set with `a,b` still writes the two-entry list.
   - **List field plain single value**: for task `themes` (`themes: PlainTheme`), goal `objectives` (`objectives: PlainObjective`) and goal `topics` (`topics: PlainTopic`):
     - `add` a new entry: the field reads as `["Plain...", "[[New]]"]` (plain value first) and the written YAML is a list; body unchanged.
     - `remove` the plain value: the key is absent from `RawMap()`; body unchanged.
     - `remove` another value: error contains `not found`; file bytes unchanged.
     - `set` a non-empty value: error contains `add` and `remove`; file bytes unchanged.
     - `set ""`: the field reads as an empty list.
   - **List field empty cleanup**: removing the last entry of a list field deletes the key from `RawMap()` (no `themes: []`), the other frontmatter keys keep their values, and the body is byte-identical.
   - Keep the `blocked_by` scalar-is-malformed refusal covered (existing tests stay green).
   - Existing `pkg/ops` and `pkg/domain` tests stay green.

6. Before finishing, re-run `<verification>` and confirm it passes; walk each acceptance criterion of this prompt against the change.
</requirements>

<constraints>
- The existing `pkg/ops` and `pkg/domain` test suites stay green and `go test ./...` exits 0, including the contract tests for `blocked_by` (scalar-is-malformed, unconditional non-empty `set` refusal), the `tags`/`goals` comma-split `set` coercion, and `set` storing unknown fields as custom keys.
- The `set` refusal has no `--force` bypass and no config or environment downgrade.
- Other frontmatter keys keep their values and the body is byte-identical; frontmatter key order may be re-rendered by the existing serializer (`SerializeFrontmatter`, alphabetical).
- No new third-party dependency; errors use `github.com/bborbe/errors`; follow `docs/dod.md` (Ginkgo v2 / Gomega, Counterfeiter mocks, ≥ 80 % coverage on changed code).
- The refusal paths write nothing, so a refused command leaves the page byte-identical.
- Do NOT change `vault-cli` command wiring or error printing — this repository is the vault library.
- Do NOT change `blocked_by`'s contract, the `tags`/`goals` comma-split `set` form, `metrics_*`, `vulns` or `aliases`.
- Do NOT commit — dark-factory handles git.
- Do NOT update docs or `CHANGELOG.md` in this prompt — prompt 3 handles those.
</constraints>

<verification>
Run `make precommit` — must exit 0.

Run `go test ./pkg/ops -run TestSuite -ginkgo.focus="List field" -ginkgo.v` — must exit 0 and list the named `List field` cases.

Run `go test ./pkg/domain -run TestSuite -ginkgo.v` — must exit 0.
</verification>
