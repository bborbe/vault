---
status: completed
spec: [001-page-log-files]
summary: Added the per-vault log config block and getters, the log move operation with safety rules, tests, changelog entry, and docs/log-files.md linked from README.
execution_id: aaf5f7cc-0558-5eda-affd-84df5361f92f-exec-003-spec-001-log-config-move
dark-factory-version: dev
created: "2026-12-28T23:10:58Z"
queued: "2026-12-29T00:48:12Z"
started: "2026-12-29T01:15:16Z"
completed: "2026-12-29T01:28:46Z"
branch: dark-factory/page-log-files
task: aaf5f7cc-0558-5eda-affd-84df5361f92f
---

# Log config block, the move operation, changelog and docs

<summary>
- A vault config can switch the move on per page type: topics, goals and tasks each have their own boolean.
- A config without a `log` block moves nothing and behaves exactly as before.
- The move takes dated entries written in a page's progress section and moves them, unchanged, into the page's log file.
- The move recognises every dated form found on disk: dated bullets with or without a time, a time range, ISO timestamps, and dated headings.
- The log file is written before the page, so a failed page write leaves the entry in the log file.
- A page that changed since it was read, or that cannot be parsed, is skipped and reported with its name and the reason.
- A dry run writes nothing and reports every entry it would move.
- A page with no dated entry in its progress section is left byte-identical and gets no log file.
- The page gets its log link when missing, and every byte outside the moved entries is unchanged.
- The changelog names the log operations under Unreleased and the docs describe the log file and the config block.
</summary>

<objective>
Add the per-vault `log` config block and the move operation that empties dated entries from a page's `# Progress` section into the page's log file, with the safety rules (log written first, skip a changed page, skip an unparseable page, report every skip, dry run), so the operator can switch the move on per page type and roll it out one page type at a time.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.
Read the prompt-1 and prompt-2 files first: `pkg/ops/log_path.go`, `pkg/ops/log_append.go` (`PageType`, `LogPath`, `ParseLogEntries`, `findDatedEntries`, `datedEntryKindOf`, `appendLogFile`, `addLogLink`) and `pkg/ops/log_tail.go`. The move reuses `LogPath`, `findDatedEntries`, `appendLogFile` and `addLogLink`; do not re-implement entry recognition, the log write or the link insertion.
Read `pkg/config/config.go` — `Vault`, `ArchiveConfig` (the optional pointer block pattern) and the `Get*Dir` getters.
Read `pkg/config/archive_config_test.go` — config test pattern with a temp config file.
Read `pkg/ops/archive_cleanup.go` — operation interface, result struct with a skip list, and the counterfeiter annotation.
Read `pkg/ops/closure_gate.go` — `findSection`, `headingLevel`, `headingText`, `normaliseDocument`, `frontmatterBody`.
Read `pkg/storage/base.go` — `ParseFrontmatterMap`.
Read `pkg/ops/ops_suite_test.go` — `skipIfRoot`: the container runs as root, so a chmod-based write failure cannot be used in tests; inject the page store instead.
Read `docs/task-format.md`, `docs/goals-and-topics.md`, `docs/example-task.md` — the `# Progress` section and the `Tags:` line.
Read `docs/a2a-default-cluster.md` and `docs/baseline-file.md` — the per-config-key doc page shape.

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-mocking-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-licensing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-linting-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/changelog-guide.md` — note the spec's AC10 requires a `## Unreleased` section, which overrides the guide's "no Unreleased section" rule for this repo.

Errors use `github.com/bborbe/errors` (`errors.Wrap`, `errors.Wrapf`, `errors.Errorf` with `ctx`). Do not add a third-party dependency. New `.go` files carry the BSD license header (`make addlicense` adds it).
</context>

<requirements>
1. **Config block** — `pkg/config/config.go`:
   - Add:
     ```go
     // LogConfig is the optional per-vault log setting. An absent Log field
     // (nil) means every log move is off.
     type LogConfig struct {
         Move *LogMoveConfig `yaml:"move,omitempty" json:"move,omitempty"`
     }

     // LogMoveConfig switches the log move operation on per page type.
     type LogMoveConfig struct {
         Topics bool `yaml:"topics,omitempty" json:"topics,omitempty"`
         Goals  bool `yaml:"goals,omitempty"  json:"goals,omitempty"`
         Tasks  bool `yaml:"tasks,omitempty"  json:"tasks,omitempty"`
     }
     ```
   - Add to `Vault`:
     ```go
     // Log is the optional log setting. Absent (nil) means every log move is off.
     Log *LogConfig `yaml:"log,omitempty" json:"log,omitempty"`
     ```
   - Add nil-safe getters:
     ```go
     // GetLogMoveTopics reports whether the move is switched on for topic pages.
     func (v *Vault) GetLogMoveTopics() bool
     // GetLogMoveGoals reports whether the move is switched on for goal pages.
     func (v *Vault) GetLogMoveGoals() bool
     // GetLogMoveTasks reports whether the move is switched on for task pages.
     func (v *Vault) GetLogMoveTasks() bool
     ```
     each returns false when `v.Log == nil` or `v.Log.Move == nil`.
   - The loader is unchanged: no validation at load time, an absent `log` block loads as nil, and a config without the block behaves exactly as before.

2. **Config tests** — `pkg/config/log_config_test.go` under `Describe("Log config", ...)` (the `Describe` name must begin with `Log ` so `-ginkgo.focus="Log "` selects it):
   - absent `log` block → `Vault.Log` is nil and all three getters are false.
   - `log.move.topics: true` → topics true, goals false, tasks false.
   - `log.move.goals: true` → goals true only.
   - `log.move.tasks: true` → tasks true only.
   - an empty `log:` block → all three getters false.

3. **Move operation** — create `pkg/ops/log_move.go`:
   - Types and constructors:
     ```go
     // LogMoveSkipped reports one page the move skipped and why.
     type LogMoveSkipped struct {
         Name   string `json:"name"`
         Reason string `json:"reason"`
     }

     // LogMoveItem reports one entry the move moved, or would move on a dry run.
     type LogMoveItem struct {
         Page  string `json:"page"`
         Entry string `json:"entry"`
     }

     // LogMoveResult is the structured outcome of one move run.
     type LogMoveResult struct {
         DryRun  bool             `json:"dry_run"`
         Moved   []LogMoveItem    `json:"moved,omitempty"`
         Skipped []LogMoveSkipped `json:"skipped,omitempty"`
     }

     //counterfeiter:generate -o ../../mocks/log-move-operation.go --fake-name LogMoveOperation . LogMoveOperation
     // LogMoveOperation moves dated entries out of a page's # Progress section
     // into the page's log file.
     type LogMoveOperation interface {
         Execute(ctx context.Context, vault *config.Vault, dryRun bool) (LogMoveResult, error)
     }

     // LogPageStore reads and writes raw page files. Production uses os.ReadFile
     // and os.WriteFile; tests inject a fake to force a concurrent page change
     // and a page-write failure.
     type LogPageStore interface {
         ReadPageBytes(ctx context.Context, path string) ([]byte, error)
         WritePageBytes(ctx context.Context, path string, content []byte) error
     }

     // NewLogMoveOperation returns the production move operation.
     func NewLogMoveOperation() LogMoveOperation

     // NewLogMoveOperationWithPageStore returns a move operation using store for
     // page reads and writes.
     func NewLogMoveOperationWithPageStore(store LogPageStore) LogMoveOperation
     ```
   - `Execute` behaviour:
     1. Process the page types in the order topics, goals, tasks. A page type is processed only when its getter is true (`vault.GetLogMoveTopics()`, `vault.GetLogMoveGoals()`, `vault.GetLogMoveTasks()`); when all three are false, return an empty `LogMoveResult{DryRun: dryRun}` and nil, touching nothing.
     2. The page folder per page type is `vault.GetTopicsDir()` / `vault.GetGoalsDir()` / `vault.GetTasksDir()` under `vault.Path`. List the regular `*.md` files directly in that folder (skip directories — including `archive/` — and non-`.md` files; a missing folder yields no pages and no error), in filename order.
     3. For each page file (page name is the filename without `.md`):
        a. Read the page bytes with `store.ReadPageBytes`. A read error skips the page with reason `read: <cause>` and continues.
        b. Parse the frontmatter with `storage.ParseFrontmatterMap(ctx, content)`. A parse error skips the page with reason `parse: <cause>` and continues.
        c. Find the `# Progress` section: a level-1 heading whose text is exactly `Progress`, running to the next level-1 heading or the end of the file. Search the body after the frontmatter (`frontmatterBody`).
        d. Extract the dated entries in the section with `findDatedEntries` (same entry rules as `ParseLogEntries`: dated bullets and dated headings, in page order, text unchanged). When there are none, leave the page byte-identical and create no log file.
        e. Compute the new page bytes: remove the entry lines from the page (each entry's bytes including its line endings) and add the link line with `addLogLink` when missing. Every other byte of the page is unchanged (frontmatter, `Tags:` line, `# Status Summary`, other sections).
        f. Dry run: append one `LogMoveItem{Page: pageName, Entry: entry}` per entry to `result.Moved`; write no file; continue with the next page.
        g. Changed check: re-read the page bytes with `store.ReadPageBytes` and compare with the bytes read in step a. When they differ, skip the page with reason `changed` — write no log entry and do not write the page — and continue with the next page. This is also how a second concurrent move skips a page the first already rewrote.
        h. Write the log: append the entries unchanged, in page order, to `LogPath(ctx, vault.Path, pageType, pageName)` with `appendLogFile` (the prompt-1 helper: creates the log directory and the file with `---\npage_type: log\n---\n\n`, takes the exclusive lock, one write). Each entry is written as its text followed by `\n`. The entries are not reformatted — a `## ` heading entry stays a heading line. A log write error returns an error naming the log path; the page is not rewritten.
        i. Write the page with `store.WritePageBytes(pagePath, newContent)`. On error return an error naming the page (the log file already holds the entries and the page keeps them too). On success append one `LogMoveItem{Page: pageName, Entry: entry}` per entry to `result.Moved`.
        j. A page whose log path is refused by `LogPath` is skipped with reason `path: <cause>` and continues.
     4. Every skipped page is appended to `result.Skipped` with its page name and the reason.
     5. Return `result` and nil.

4. **Move tests** — `pkg/ops/log_move_test.go`, package `ops_test`. Every top-level `Describe` name begins with `Log ` so `-ginkgo.focus="Log "` selects them. Build fixture pages with frontmatter, a `Tags:` line directly after the frontmatter and the relevant sections. Use `NewLogMoveOperationWithPageStore` with a fake `LogPageStore` where a forced failure or change is needed:
   - `Describe("Log move", ...)`:
     - `It("moves a stray dated entry and leaves a status edit alone")` — AC5. Page 1: `# Progress` holds one dated entry; assert the page loses exactly that entry and the log file gains it unchanged (assert page bytes before and after and the exact log file bytes). Page 2: `# Status Summary` edited, `# Progress` holds no dated entry; assert page 2 is byte-identical and `os.Stat` of its log file returns a not-exist error.
     - `It("moves every dated form unchanged and adds the link")` — AC6. A `# Progress` section holding one `- YYYY-MM-DD: text` bullet, one `- YYYY-MM-DD — text` bullet, one `- YYYY-MM-DD HH:MM — text` bullet, one `- YYYY-MM-DD HH:MM–HH:MM — text` bullet (U+2013 EN DASH between the times), one `- YYYY-MM-DDTHH:MM:SSZ — text` bullet, one `- YYYY-MM-DDTHH:MM+01:00 — text` bullet and one `## YYYY-MM-DD HH:MM — text` heading entry (listed last). Assert the seven entry texts appear in the log file in page order, the page holds no line starting with a date, and the `Log: [[<page name> Log]]` line is on the page.
     - `It("writes the log file before the page so a page write failure leaves the entry in the log")` — AC7(a). Inject a store whose `WritePageBytes` returns an error for the page path; assert `Execute` returns an error naming the page, the log file holds the entry, and the page is unchanged.
     - `It("skips a page whose bytes changed between the read and the write")` — AC7(b). Inject a store whose `ReadPageBytes` returns the original bytes on the first call for the page and modified bytes on the second; assert the page is unchanged, no log file was created, and `result.Skipped` has one item naming the page with reason `changed`.
     - `It("skips a page that cannot be parsed and reports the reason")` — AC7(c). A page whose frontmatter is invalid YAML; assert `result.Skipped` names the page with a reason starting `parse:`.
     - `It("reports one skip item per skipped page")` — AC7(d). Two skipped pages (one changed, one unparseable) in one run; assert `len(result.Skipped) == 2`, one item per page, each with name and reason.
     - `It("moves only the page types whose flag is on")` — AC8. One vault with a topic page, a goal page and a task page each holding a dated entry in `# Progress`; run four times: with no `log` block, with `log.move.topics: true`, with `log.move.goals: true`, with `log.move.tasks: true`; assert which log files exist and which do not after each combination.
     - `It("writes nothing on a dry run and reports every entry")` — AC9. Run with `dryRun` true; assert every file is byte-identical and `result.Moved` has one item per entry, each naming the page and the entry text.
     - `It("creates the log file with the log frontmatter when missing")` — assert the exact bytes of a newly created log file.
     - `It("adds the link line after the frontmatter when the page has no Tags line")`.
     - `It("leaves the page byte-identical when # Progress holds no dated entry")` — covered by the AC5 case; assert no log file is created for a page with no `# Progress` section at all.

5. **Changelog** — in `CHANGELOG.md`, add a `## Unreleased` section directly above `## v0.7.2` with a bullet that describes the log operations and contains the word `log` (for example `- feat: add the log operations — log path, append, tail and the move of dated entries from a page's # Progress section into its log file, switched on per page type with log.move.topics/goals/tasks.`). Keep the header and preamble above `# Changelog` unchanged.

6. **Docs** — add `docs/log-files.md` describing: the log file location per page type, the entry format (both shapes, with the exact em dash U+2014 separator and en dash U+2013 time range), the `log.move.topics` / `log.move.goals` / `log.move.tasks` config block, and the move's safety rules. Link it from the `Documentation` list in `README.md`.

7. Before finishing, re-run `<verification>` and confirm it passes; walk each acceptance criterion of this prompt against the change.
</requirements>

<constraints>
- The log file lives outside the planning folders; vault-cli, vault-api and semantic search list no log file as a task, goal or topic.
- Bytes outside the moved entries are not rewritten: the page keeps its frontmatter, its `Tags:` line, its `# Status Summary` and its other sections byte-identical.
- The move never deletes text: an entry is in the log file before it is removed from the page; if the page write fails after the log write, the entry exists in both.
- A dated entry cannot contain a heading line inside it: a heading line ends a bullet entry.
- The log file is appended, never truncated; an entry is removed from a page only after the same text is in the log file.
- The command writes inside the vault path only; the log path is derived from the vault path, the page type and the page name, and a page name with `/` or `..` is refused.
- The config `log` block is optional; a config without it behaves exactly as before.
- Append is atomic with respect to concurrent appends; no new third-party dependency (stdlib lock only).
- The existing `pkg/ops` and `pkg/config` test suites stay green and `go test ./...` exits 0.
- Do NOT add a daemon, schedule or watcher — the move is an explicit command.
- Do NOT change what managers, workers or the stuck-session check do.
- Do NOT move the existing round entries of the two oversized topic pages.
- Do NOT commit — dark-factory handles git.
</constraints>

<verification>
Run `make precommit` — must exit 0.

Run `go test ./pkg/config ./pkg/ops -run TestSuite -ginkgo.focus="Log " -ginkgo.v` — must exit 0 and list the named `Log config` and `Log move` cases.

Run `awk '/^## /{sec=$0} /log/{print sec}' CHANGELOG.md | sort -u | grep -x '## Unreleased'` — must print `## Unreleased` and exit 0.
</verification>
