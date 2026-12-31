---
status: completed
spec: [002-list-field-operations]
summary: Added list add/remove support for all link-list fields per page type, per-page-type allowed-field errors, task topics refusals, domain accessors, real-file and domain tests, and a CHANGELOG Unreleased entry.
execution_id: 15fc93f4-c1f0-5d63-a228-653762054ba5-exec-004-spec-002-list-field-table
dark-factory-version: dev
created: "2026-12-31T12:40:00Z"
queued: "2026-12-31T12:03:44Z"
started: "2026-12-31T12:03:46Z"
completed: "2026-12-31T12:23:52Z"
branch: dark-factory/list-field-operations
task: 15fc93f4-c1f0-5d63-a228-653762054ba5
---

# List field accessors, per-page-type table and allowed-field errors

<summary>
- Every link list in use can be added and removed through the vault library's list operations on the page type that owns it: task `themes`, `objectives` and (remove only) `topics`; goal `themes` and `objectives`; topic `themes`; objective `themes`.
- A refused list field names the fields allowed for that page type and operation instead of only saying the field is unknown.
- Adding a topic to a task is refused with a message saying a topic contains goals, not tasks and pointing to linking the goal to the topic instead.
- Setting a task's topic to a non-empty value is refused with the same message; an empty value still clears.
- A list field holding a plain single value is read as a one-entry list.
- Removing the last entry deletes the key so no empty list is left behind.
- Existing list behaviour for `tags`, `goals`, `blocked_by` and goal `topics` is unchanged, and scalar fields still report as not a list field.
- The new domain accessors read and write the new fields and delete the key when the list is emptied.
- The change is covered by real-file tests that assert the frontmatter and body after each operation.
</summary>

<objective>
Give the vault library list add/remove operations for every link list in use on the page type that uses it, with a per-page-type allowed-field table, a specific refusal for task `topics`, domain accessors for the new fields, and real-file tests.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.
Read `docs/goals-and-topics.md` and `docs/task-format.md` for the page frontmatter shapes.

Existing code to read and follow:
- `pkg/domain/frontmatter_map.go` — `GetStringSlice` (list, plain scalar comma-split, empty string nil) and `blockedByList` (scalar-is-malformed for `blocked_by` only — do not change it).
- `pkg/domain/task_frontmatter.go` — `Goals`, `SetGoals`, `Tags`, `SetTags`, `SetBlockedBy`, `stringSliceToAny`.
- `pkg/domain/goal_frontmatter.go` — `Topics`, `SetTopics`, `SetTags`, `SetBlockedBy`.
- `pkg/domain/topic_frontmatter.go`, `pkg/domain/objective_frontmatter.go` — `Tags`, `SetTags`.
- `pkg/ops/frontmatter_entity.go` — `goalTagsListOperation`, `themeTagsListOperation`, `objectiveTagsListOperation`, `visionTagsListOperation`, `topicTagsListOperation`, `taskListOperation`, `applyListMutation`, `blockedByAppendRefusal`, `known*ScalarFields`, `knownTaskListFields`, and the `New*ListAddOperation` / `New*ListRemoveOperation` constructors.
- `pkg/ops/frontmatter.go` — `frontmatterSetOperation.Execute` (the task `set` operation, with `force bool`).
- `pkg/ops/blocked_by_write.go` — `blockedByAppendRefusal`, `blockedBySetRefusal`, `listFieldsWithoutSetForm` (keep `blocked_by` behaviour unchanged).
- `pkg/ops/frontmatter_entity_test.go` — existing mock-based list tests and the `"not a list field"` / `"unknown field"` assertions that must keep passing.
- `pkg/ops/wikilink_roundtrip_test.go` — the real-storage temp-vault test pattern (`storage.Config`, `os.MkdirTemp`, fixture pages, re-read assertions).
- `pkg/ops/ops_suite_test.go` — the Ginkgo suite (`time.Local = time.UTC`).
- `pkg/storage/storage.go` — `storage.Config`, `NewTaskStorage`, `NewGoalStorage`, `NewTopicStorage`, `NewObjectiveStorage`, `NewThemeStorage`, `NewVisionStorage`.
- `pkg/storage/base.go` — `SerializeFrontmatter` preserves the body and re-renders keys alphabetically.

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-mocking-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-licensing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-linting-guide.md`

Errors use `github.com/bborbe/errors` (`errors.Wrap`, `errors.Wrapf`, `errors.Errorf` with `ctx`). Do not add a third-party dependency. New `.go` files carry the BSD license header (`make addlicense` adds it). Follow `.golangci.yml` budgets (`funlen` 80 lines / 50 statements, `gocognit` 20, `nestif` 4, `dupl`): extract helpers instead of growing an existing function past them.
</context>

<requirements>
1. **Domain accessors** — add the new list accessors without changing `GetField` or `BlockedBy`:
   - `pkg/domain/task_frontmatter.go` on `TaskFrontmatter`:
     - `func (f TaskFrontmatter) Themes() []string { return f.GetStringSlice("themes") }`
     - `func (f TaskFrontmatter) Objectives() []string { return f.GetStringSlice("objectives") }`
     - `func (f TaskFrontmatter) Topics() []string { return f.GetStringSlice("topics") }`
     - `func (f *TaskFrontmatter) SetThemes(v []string)` — delete `"themes"` when `len(v) == 0`, else `f.Set("themes", stringSliceToAny(v))`.
     - `func (f *TaskFrontmatter) SetObjectives(v []string)` — same for `"objectives"`.
     - `func (f *TaskFrontmatter) SetTopics(v []string)` — same for `"topics"`.
   - `pkg/domain/goal_frontmatter.go` on `GoalFrontmatter` (mirroring the existing `Topics` / `SetTopics`):
     - `func (f GoalFrontmatter) Themes() []string { return f.GetStringSlice("themes") }`
     - `func (f GoalFrontmatter) Objectives() []string { return f.GetStringSlice("objectives") }`
     - `func (f *GoalFrontmatter) SetThemes(v []string)` — delete key on empty, else `f.Set("themes", stringSliceToAny(v))`.
     - `func (f *GoalFrontmatter) SetObjectives(v []string)` — delete key on empty, else `f.Set("objectives", stringSliceToAny(v))`.
   - `pkg/domain/topic_frontmatter.go` on `TopicFrontmatter`:
     - `func (f TopicFrontmatter) Themes() []string { return f.GetStringSlice("themes") }`
     - `func (f *TopicFrontmatter) SetThemes(v []string)` — delete key on empty, else `f.Set("themes", stringSliceToAny(v))`.
   - `pkg/domain/objective_frontmatter.go` on `ObjectiveFrontmatter`:
     - `func (f ObjectiveFrontmatter) Themes() []string { return f.GetStringSlice("themes") }`
     - `func (f *ObjectiveFrontmatter) SetThemes(v []string)` — delete key on empty, else `f.Set("themes", stringSliceToAny(v))`.
   - Each getter reads through `GetStringSlice`, so a plain scalar value is read as a one-entry list and an absent/empty value reads as nil.
   - Each setter deletes the key when `len(v) == 0`, so removing the last entry leaves no empty list key.
   - Do NOT touch `blockedByList` / `BlockedBy()`: a scalar `blocked_by` stays malformed and reads as an empty list.

2. **Allowed list fields table and allowed-field error** — update the list operations in `pkg/ops/frontmatter_entity.go` (a new helper file `pkg/ops/list_field.go` is fine):
   - Allowed list fields per page type and mode, in this order:
     - task add: `goals`, `tags`, `blocked_by`, `themes`, `objectives`
     - task remove: `goals`, `tags`, `blocked_by`, `themes`, `objectives`, `topics`
     - goal add and goal remove: `tags`, `blocked_by`, `topics`, `themes`, `objectives`
     - topic add and topic remove: `tags`, `themes`
     - objective add and objective remove: `tags`, `themes`
     - theme add and theme remove: `tags`
     - vision add and vision remove: `tags`
   - When a key is not a known scalar field and not in the allowed list for the page type and mode, return exactly this shape:
     `errors.Errorf(ctx, "unknown field: %q (allowed list fields for %s %s: %s)", key, entityNoun, mode, strings.Join(allowed, ", "))`
     where `entityNoun` is `task`/`goal`/`topic`/`objective`/`theme`/`vision` and `mode` is `add`/`remove`. Example for `task add something_bogus`:
     `unknown field: "something_bogus" (allowed list fields for task add: goals, tags, blocked_by, themes, objectives)`
   - The known scalar field check stays first and keeps the exact message `not a list field: %q` (existing tests assert it).
   - The allowed-field error applies to every entity's list operation, including theme and vision whose only allowed field is `tags`.

3. **New list fields accepted by add/remove** — each new field reads through the accessor, goes through `applyListMutation(ctx, current, value, mode)`, and writes through the setter:
   - Task (`taskListOperation`): add/remove `themes` (`task.Themes()` / `task.SetThemes(updated)`); add/remove `objectives` (`task.Objectives()` / `task.SetObjectives(updated)`); remove-only `topics` (`task.Topics()` / `task.SetTopics(updated)`).
   - Goal (`goalTagsListOperation`): add/remove `themes` (`goal.Themes()` / `goal.SetThemes(updated)`); add/remove `objectives` (`goal.Objectives()` / `goal.SetObjectives(updated)`). Existing `tags`, `blocked_by`, `topics` unchanged.
   - Topic (`topicTagsListOperation`): add/remove `themes` (`topic.Themes()` / `topic.SetThemes(updated)`). Existing `tags` unchanged.
   - Objective (`objectiveTagsListOperation`): add/remove `themes` (`objective.Themes()` / `objective.SetThemes(updated)`). Existing `tags` unchanged.
   - Theme and vision: only `tags`, unchanged except for the new allowed-field error text.
   - `add` of a value already in the list returns `value %q already exists in list`; `remove` of a value not in the list returns `value %q not found in list`; both write nothing (this comes from `applyListMutation` — every new field must go through it).
   - `blocked_by` keeps `blockedByAppendRefusal` on add/remove (scalar-is-malformed refusal) unchanged.
   - A write failure from `WriteTask`/`WriteGoal`/`WriteTopic`/`WriteObjective`/`WriteTheme`/`WriteVision` is returned wrapped as today (`write task`, `write goal`, etc.); the storage error names the file path and the file is left unchanged.

4. **`task … topics` refused on add and set**:
   - In `taskListOperation.Execute` (`pkg/ops/frontmatter_entity.go`), when `mode == "add"` and `key == "topics"`, return before any write:
     `errors.Errorf(ctx, "cannot add topics on task %q: a topic contains goals, not tasks; link the goal to the topic instead with \`vault-cli goal add <goal> topics \"[[<Topic>]]\"\`", taskName)`
     The message must contain both `a topic contains goals, not tasks` and `link the goal to the topic`.
   - Run this check before the unknown-field check so the task add error is the topic refusal, not `unknown field`.
   - In `frontmatterSetOperation.Execute` (`pkg/ops/frontmatter.go`), when `key == "topics"` and `value != ""`, return before any mutation (place it immediately after `blockedBySetRefusal`, before `metricsSessionsWriteRefusal` and the rest of the refusals):
     `errors.Errorf(ctx, "cannot set topics on task %q: a topic contains goals, not tasks; link the goal to the topic instead with \`vault-cli goal add <goal> topics \"[[<Topic>]]\"\`", taskName)`
     The message must contain both required phrases. `--force` does not bypass it (do not pass `force` to this check).
   - When `key == "topics"` and `value == ""`, allow it: the existing `SetField` default path stores the empty string, which reads as an empty list (clears). Do not add a comma-split case for `topics`.
   - `task remove topics` is allowed and removes through `task.Topics()` / `task.SetTopics(updated)`.

5. **Tests** — new file `pkg/ops/list_field_test.go`, package `ops_test`; use real storage (`storage.NewTaskStorage(cfg)` etc.) against a temp vault (`os.MkdirTemp`) so assertions are on the written file. Every top-level `Describe`/`DescribeTable` description contains the literal `List field` so `-ginkgo.focus="List field"` selects them. Fixture pages include `page_type`, `status` and a markdown body. Use:
   ```go
   cfg := &storage.Config{
       TasksDir: "24 Tasks", GoalsDir: "23 Goals", TopicsDir: "25 Topics",
       ThemesDir: "21 Themes", ObjectivesDir: "22 Objectives", VisionDir: "20 Vision",
   }
   ```
   create those directories under the temp vault, and write fixture files with `os.WriteFile(path, []byte(content), 0600)`.
   - **List field add and remove** table: one named `Entry` per page type and field in the requirement 2 table:
     - task: `goals`, `tags`, `blocked_by`, `themes`, `objectives` (add then remove); `topics` (remove only — seed the fixture with `topics:\n  - "[[T]]"`)
     - goal: `tags`, `blocked_by`, `topics`, `themes`, `objectives`
     - topic: `tags`, `themes`
     - objective: `tags`, `themes`
     - theme: `tags`
     - vision: `tags`
     Each entry: writes a fresh fixture, runs add (except task `topics`), re-reads through storage and asserts the field contains the new value (and the pre-existing value where seeded), then runs remove of the added value and asserts the key is absent from `RawMap()` and the body is unchanged. Name each entry so the page type and field are readable, e.g. `Entry("List field task themes add and remove", ...)`.
   - **List field task topics add refused**: record the task file bytes before; `NewTaskListAddOperation(storage.NewTaskStorage(cfg)).Execute(ctx, vaultPath, "Alpha", "topics", "[[T]]")` returns an error containing both `a topic contains goals, not tasks` and `link the goal to the topic`; file bytes equal before/after.
   - **List field task topics set refused**: build `ops.NewFrontmatterSetOperation(storage.NewTaskStorage(cfg), libtime.NewCurrentDateTime(), &mocks.EscalationPublisher{}, "personal", cfg.TasksDir, &mocks.OpenPullRequestLister{})` and call `Execute(ctx, vaultPath, "Alpha", "topics", "[[T]]", "", "", "", false)`; assert the error contains both required phrases and the file bytes are equal before/after. Also assert the same with `force=true`; and assert `value=""` succeeds and the field reads back as an empty list.
   - **List field allowed fields error** table: for every page type and mode (add and remove), call with `something_bogus`; assert the error contains `unknown field`, `something_bogus`, and every allowed field name from the requirement 2 table for that page type and mode; assert the file bytes are unchanged. For task add assert the error does not list `topics` as allowed (e.g. `NotTo(ContainSubstring("objectives, topics"))` and `ContainSubstring("(allowed list fields for task add: goals, tags, blocked_by, themes, objectives)")`); for task remove assert the allowed list ends with `objectives, topics`.
   - **List field add duplicate and remove missing**: for a new field (e.g. task `themes` seeded with `[[A]]`): add `[[A]]` returns error containing `already exists` and file bytes unchanged; remove `[[B]]` returns error containing `not found` and file bytes unchanged.
   - Existing tests in `pkg/ops/frontmatter_entity_test.go`, `pkg/ops/blocked_by_write_test.go`, `pkg/ops/blocked_by_set_test.go` and the rest of the suite must keep passing unchanged.
   - Domain tests: add `pkg/domain/list_field_accessors_test.go` (package `domain_test`) covering, for every new accessor in requirement 1: reading a `[]any` list; reading a plain scalar as a one-entry list; reading absent and empty as empty; setter writes `[]any`; setter with nil/empty slice deletes the key. `go test ./pkg/domain -run TestSuite -ginkgo.v` must pass.

6. Before finishing, re-run `<verification>` and confirm it passes; walk each acceptance criterion of this prompt against the change.
</requirements>

<constraints>
- The existing `pkg/ops` and `pkg/domain` test suites stay green and `go test ./...` exits 0, including the contract tests for `blocked_by` (scalar-is-malformed, unconditional non-empty `set` refusal), the `tags`/`goals` comma-split `set` coercion, and `set` storing unknown fields as custom keys.
- Other frontmatter keys keep their values and the body is byte-identical; frontmatter key order may be re-rendered by the existing serializer (`SerializeFrontmatter`, alphabetical).
- No new third-party dependency; errors use `github.com/bborbe/errors`; follow `docs/dod.md` (Ginkgo v2 / Gomega, Counterfeiter mocks, ≥ 80 % coverage on changed code).
- Do NOT change `vault-cli` command wiring or error printing — this repository is the vault library; `bborbe/vault-cli` wraps these operations in a separate change.
- Do NOT change `metrics_*`, `vulns`, `aliases`, or the `blocked_by` contract.
- Do NOT add a replace option, a `--force` bypass, or a config/environment downgrade for `set`.
- The refusal paths write nothing, so a refused command leaves the page byte-identical.
- Do NOT commit — dark-factory handles git.
- Do NOT implement the populated-list `set` refusal, the plain-value and empty-cleanup tests, or the docs/changelog in this prompt — prompts 2 and 3 handle those.
</constraints>

<verification>
Run `make precommit` — must exit 0.

Run `go test ./pkg/ops -run TestSuite -ginkgo.focus="List field" -ginkgo.v` — must exit 0 and list the named `List field` cases.

Run `go test ./pkg/domain -run TestSuite -ginkgo.v` — must exit 0.
</verification>
