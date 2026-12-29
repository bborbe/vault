---
status: completed
spec: [001-page-log-files]
summary: Added the shared page log path, dated entry parser/formatter, log link helper and atomic append operation with tests and changelog entry, with make precommit passing.
execution_id: aaf5f7cc-0558-5eda-affd-84df5361f92f-exec-001-spec-001-log-path-append
dark-factory-version: dev
created: "2026-12-28T23:10:58Z"
queued: "2026-12-29T00:04:08Z"
started: "2026-12-29T00:04:11Z"
completed: "2026-12-29T01:00:12Z"
branch: dark-factory/page-log-files
task: aaf5f7cc-0558-5eda-affd-84df5361f92f
---

# Log path, entry format and append for topic, goal and task pages

<summary>
- A topic, goal or task page gets one fixed log file location: under the vault's `logs` folder, in a folder named after the page type, as `<page name> Log.md`.
- A page name that could escape the log folder is refused with an error and nothing is written.
- The library recognises a dated entry in both shapes the vault uses: a top-level dated bullet and a dated level-2 heading.
- A new entry is rendered as a dated bullet, and a multi-line text becomes one bullet with its continuation lines indented by two spaces.
- Appending one entry creates the log folder and the log file (with a `page_type: log` frontmatter) when they are missing and leaves every earlier byte of the log file untouched.
- Two appends started at the same time both land in the log file and never interleave.
- The page carries a link to its log; an append adds the link line directly below the page's `Tags:` line when it is missing and never adds a second one.
- A page with no `Tags:` line gets the link line directly after its frontmatter.
</summary>

<objective>
Give the vault library the one shared definition of where a page's log lives, what a dated entry looks like, and how one entry is appended to a log file with the page's log link, so that every caller (vault-cli, the tail operation and the move operation) agrees on the path and the entry format instead of inventing its own.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.
Read `docs/task-format.md`, `docs/goals-and-topics.md` and `docs/example-task.md` for the page format: the `Tags:` line directly after the frontmatter and the `# Progress` section.

Existing code to read and follow:
- `pkg/ops/session_lock.go` — `syscall.Flock` locking pattern and the Interface → Constructor → Struct → Method layout.
- `pkg/ops/archive_cleanup.go` — operation interface, `//counterfeiter:generate` annotation, result struct style.
- `pkg/ops/closure_gate.go` — `headingLevel`, `headingText`, `normaliseDocument`, `frontmatterBody` helpers for heading and frontmatter handling.
- `pkg/storage/base.go` — `ParseFrontmatterMap` and `splitFrontmatter` (byte-scan frontmatter split).
- `pkg/config/config.go` — `Vault`, `GetTopicsDir`, `GetGoalsDir`, `GetTasksDir`.
- `pkg/ops/ops_suite_test.go` — the Ginkgo suite; note `time.Local = time.UTC` and `skipIfRoot`.
- `pkg/ops/topic_workon_test.go` — Ginkgo/Gomega test style with `libtime.NewCurrentDateTime()` and `SetNow`.

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-time-injection.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-licensing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-linting-guide.md`

Errors use `github.com/bborbe/errors` (`errors.Wrap`, `errors.Wrapf`, `errors.Errorf` with `ctx`). Do not add a third-party dependency: `syscall.Flock` from the standard library is the lock. New `.go` files carry the BSD license header (`make addlicense` adds it).
</context>

<requirements>
1. **Page type and log path** — create `pkg/ops/log_path.go`:
   - `type PageType string` with the three constants `PageTypeTopic PageType = "topic"`, `PageTypeGoal PageType = "goal"`, `PageTypeTask PageType = "task"`.
   - `func LogPath(ctx context.Context, vaultPath string, pageType PageType, pageName string) (string, error)`:
     - The log folder name is fixed per page type: topic → `topics`, goal → `goals`, task → `tasks`. These names are NOT taken from `topics_dir` / `goals_dir` / `tasks_dir` (those name the page folders).
     - Returns `filepath.Join(vaultPath, "logs", folder, pageName+" Log.md")`.
     - Refuses (returns `("", error)`) when `pageName` is empty, `.`, `..`, or contains `/`, `\`, or `..`, and when `pageType` is not one of the three constants. On refusal it creates no file and no directory (the test asserts `os.Stat` of the would-be path returns a not-exist error).

2. **Entry format** — same file (or `pkg/ops/log_entry.go`), one shared implementation for every later caller:
   - `type datedEntryRange struct { Start int; End int }` — the half-open line range `[Start, End)` of one dated entry inside a `strings.Split(content, "\n")` slice.
   - `func datedEntryKindOf(line string) datedEntryKind` with `datedEntryNone`, `datedEntryBullet`, `datedEntryHeading`.
     - A **dated bullet entry** starts at a line that begins with `- ` at column 0 and whose remainder begins with an ISO date `YYYY-MM-DD` (4 digits, `-`, 2 digits, `-`, 2 digits), optionally followed by a time in one of these exact forms, and then a separator `:` or ` — ` (space, U+2014 EM DASH, space), then the text:
       - ` HH:MM` (space, 2 digits, `:`, 2 digits)
       - ` HH:MM–HH:MM` (space, 2 digits, `:`, 2 digits, `–` U+2013 EN DASH, 2 digits, `:`, 2 digits)
       - `THH:MM:SSZ` (`T`, 2 digits, `:`, 2 digits, `:`, 2 digits, `Z`)
       - `THH:MM+01:00` (`T`, 2 digits, `:`, 2 digits, then a numeric offset `[+-]HH:MM`, e.g. `+01:00`)
     - A **dated heading entry** starts at a line that begins with `## ` at column 0 and whose remainder begins with the same date + optional time + separator.
     - A bullet entry runs from its start line to (not including) the next top-level list item (a line beginning with `- ` at column 0), the next heading (a line matching `^#{1,6} `), or the end of the content.
     - A heading entry runs from its start line to (not including) the next level-2 heading (`^## `), the next level-1 heading (`^# `), or the end of the content. A `### ` heading does not end it.
     - A non-dated list item and a non-dated heading are not entries; they end a preceding bullet entry.
     - Strip a trailing `\r` from a line before matching.
   - `func findDatedEntries(lines []string) []datedEntryRange` — the single source of truth for entry extents; returns every dated entry's range in file order.
   - `func ParseLogEntries(content string) []string` — splits `content` on `\n`, calls `findDatedEntries`, returns each entry's lines joined with `\n` (unchanged, no trailing newline), in file order. A content with no dated entry returns an empty (non-nil) slice.
   - `func FormatLogEntry(date string, text string) string` — renders `- <date> — <text>` (space, U+2014 EM DASH, space). For a multi-line `text`, every line after the first is prefixed with two spaces; an empty continuation line stays empty (no trailing spaces).

3. **Log link helper** — in `pkg/ops/log_append.go`:
   - `func addLogLink(ctx context.Context, content []byte, pageName string) ([]byte, error)`:
     - The link line is `Log: [[<pageName> Log]]`.
     - If any line of the page equals the link line (after trimming trailing spaces and a trailing `\r`), return `content` unchanged.
     - Otherwise insert the link line directly below the first line that starts with `Tags:` at column 0.
     - If the page has no `Tags:` line, insert the link line directly after the frontmatter's closing `---` line (the first line equal to `---` after the opening `---` line).
     - Every other byte of the page is unchanged.

4. **Append operation** — `pkg/ops/log_append.go`:
   - Interface and constructor:
     ```go
     //counterfeiter:generate -o ../../mocks/log-appender.go --fake-name LogAppender . LogAppender
     // LogAppender appends one dated entry to a page's log file and adds the
     // page's log link when missing.
     type LogAppender interface {
         Append(ctx context.Context, vault *config.Vault, pageType PageType, pageName string, text string) error
     }

     // NewLogAppender returns the production appender. currentDateTimeGetter
     // supplies the entry's local date.
     func NewLogAppender(currentDateTimeGetter libtime.CurrentDateTimeGetter) LogAppender
     ```
   - Shared log-file writer `func appendLogFile(ctx context.Context, logPath string, data []byte) error` (the move operation in a later prompt calls this same helper):
     1. `os.MkdirAll(filepath.Dir(logPath), 0750)` — a missing log directory is created.
     2. Open the log file with `os.OpenFile(logPath, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0600)`.
     3. Take an exclusive **blocking** lock with `syscall.Flock(int(f.Fd()), syscall.LOCK_EX)` (never `LOCK_NB`) so concurrent appends serialize; release it with `syscall.Flock(int(f.Fd()), syscall.LOCK_UN)` and close the file on every return path.
     4. After the lock is held, stat the file. When the size is 0 the payload starts with the log frontmatter `---\npage_type: log\n---\n\n`. When the size is greater than 0 and the last byte is not `\n`, the payload starts with `\n` so the new content begins on its own line. Then append `data`.
     5. Write the whole payload in one `f.Write` call while the lock is held.
     6. A write error is returned wrapped with the log path named in the message; earlier bytes are never truncated or rewritten.
   - `Append` behaviour:
     1. Compute the log path with `LogPath(ctx, vault.Path, pageType, pageName)`; return the error on refusal (nothing is created).
     2. Build the entry with `FormatLogEntry(currentDateTimeGetter.Now().Format("2006-01-02"), text)` plus a trailing `\n` and call `appendLogFile`.
     3. Then add the page link: read `<vault.Path>/<pagesDir>/<pageName>.md` where `pagesDir` is `vault.GetTopicsDir()` / `vault.GetGoalsDir()` / `vault.GetTasksDir()` for the page type, apply `addLogLink`, and write the page back with `os.WriteFile(path, content, 0600)`.
     4. When the page cannot be read or written, return an error naming the page. The log entry already written stays in the log file.
   - Do NOT add the `log` config block — a later prompt adds it. This prompt only uses the existing `Get*Dir` getters and `vault.Path`.

5. **Tests** — `pkg/ops/log_append_test.go`, package `ops_test`. Every top-level `Describe` name begins with `Log ` so `-ginkgo.focus="Log "` selects them:
   - `Describe("Log path", ...)`:
     - `It("returns the log path for a topic, a goal and a task")` — asserts the three path strings under a temp vault path.
     - `It("refuses a page name containing a slash or dot-dot")` — asserts an error and that `os.Stat` of the would-be escaped path returns a not-exist error.
   - `Describe("Log entry format", ...)`:
     - A `DescribeTable` over the seven dated forms (fixture strings use the exact characters: U+2014 in the ` — ` separator, U+2013 in the `HH:MM–HH:MM` range) asserting `ParseLogEntries` returns the entry text unchanged.
     - `FormatLogEntry` cases: single line, multi-line (continuation lines indented by two spaces), empty continuation line.
     - `ParseLogEntries` extents: a dated bullet with indented continuation lines comes back as one entry including the continuation lines; a dated heading entry runs to the next heading; a non-dated list item or heading is not returned and ends a preceding bullet entry.
   - `Describe("Log append", ...)` — use `libtime.NewCurrentDateTime()` with `SetNow(libtimetest.ParseDateTime("2026-12-29T10:00:00Z"))` (`libtimetest "github.com/bborbe/time/test"`):
     - `It("writes the entry and the page link")` — a task page whose `Tags:` line is directly after the frontmatter; `text` is `"first line\nsecond line"`:
       - exact log file bytes: `---\npage_type: log\n---\n\n- 2026-12-29 — first line\n  second line\n`
       - exact page bytes before and after: the only change is the `Log: [[<page name> Log]]` line inserted directly below the `Tags:` line.
       - a second append leaves the earlier bytes a prefix of the new content and adds no second link line.
     - `It("adds the link line after the frontmatter when the page has no Tags line")`.
     - `It("does not add a second link line when the page already has one")`.
     - `It("creates the log directory when missing")`.
     - `It("two simultaneous appends both land")` — start two `Append` calls in two goroutines against the same log file (a `sync.WaitGroup`); assert both return nil, the log file holds exactly two entry lines, and it contains both texts.
     - `It("returns an error naming the page when the page cannot be written")` — append for a page name whose page file does not exist; assert the error names the page and the log file holds the entry.
6. Before finishing, re-run `<verification>` and confirm it passes; walk each acceptance criterion of this prompt against the change.
</requirements>

<constraints>
- The log file lives outside the planning folders; vault-cli, vault-api and semantic search list no log file as a task, goal or topic.
- Append is atomic with respect to concurrent appends; no new third-party dependency (stdlib lock only).
- A dated entry cannot contain a heading line inside it: a heading line ends a bullet entry.
- The log file is appended, never truncated.
- The command writes inside the vault path only; the log path is derived from the vault path, the page type and the page name, and a page name with `/` or `..` is refused.
- The existing `pkg/ops` and `pkg/config` test suites stay green and `go test ./...` exits 0.
- Do NOT commit — dark-factory handles git.
- Do NOT add the `log` config block or the move operation — those are later prompts.
</constraints>

<verification>
Run `make precommit` — must exit 0.

Run `go test ./pkg/ops -run TestSuite -ginkgo.focus="Log " -ginkgo.v` — must exit 0 and list the named `Log path`, `Log entry format` and `Log append` cases.
</verification>
