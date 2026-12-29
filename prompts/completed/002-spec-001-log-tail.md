---
status: completed
spec: [001-page-log-files]
summary: Added LogTailOperation that returns the newest dated log entries by reading at most 256 KiB from the end of the file, with Ginkgo tests and a changelog entry.
execution_id: aaf5f7cc-0558-5eda-affd-84df5361f92f-exec-002-spec-001-log-tail
dark-factory-version: dev
created: "2026-12-28T23:10:58Z"
queued: "2026-12-29T00:34:11Z"
started: "2026-12-29T01:00:15Z"
completed: "2026-12-29T01:15:15Z"
branch: dark-factory/page-log-files
task: aaf5f7cc-0558-5eda-affd-84df5361f92f
---

# Log tail: the newest entries read from the end of the file

<summary>
- The library can return the newest N entries of a page's log file.
- It reads only the end of the file — at most 256 KiB — so a 50 MB log costs the same as a small one.
- Entries come back oldest to newest, in the same text they have in the file.
- A read window that starts in the middle of an entry drops that partial entry instead of returning half of it.
- A log file that does not exist yet returns an empty list and no error.
- A log holding fewer entries than asked returns what the window holds.
- Both entry shapes are recognised: dated bullets and dated headings.
</summary>

<objective>
Add a tail operation that returns the newest dated entries of a page's log file by reading only the end of the file, so callers can show recent progress on a page without reading a multi-megabyte log.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.
Read the prompt-1 files first: `pkg/ops/log_path.go` and `pkg/ops/log_append.go` — `PageType`, `LogPath`, `ParseLogEntries`, `findDatedEntries`, `datedEntryKindOf`, `appendLogFile`, `addLogLink`. The tail operation reuses `LogPath` and `ParseLogEntries`; do not re-implement entry recognition.

Existing code to read and follow:
- `pkg/ops/archive_cleanup.go` — operation interface, `//counterfeiter:generate` annotation and result style.
- `pkg/ops/session_lock.go` — Interface → Constructor → Struct → Method layout and the `New...With...` test-seam constructor variant (`NewSessionLockerWithDir`).
- `pkg/ops/topic_workon_test.go` — Ginkgo/Gomega test style.
- `pkg/ops/ops_suite_test.go` — the Ginkgo suite (`time.Local = time.UTC`).

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-licensing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-linting-guide.md`

Errors use `github.com/bborbe/errors` (`errors.Wrap`, `errors.Wrapf`, `errors.Errorf` with `ctx`). Do not add a third-party dependency. New `.go` files carry the BSD license header (`make addlicense` adds it).
</context>

<requirements>
1. **Tail operation** — create `pkg/ops/log_tail.go`:
   - Interface and constructors:
     ```go
     //counterfeiter:generate -o ../../mocks/log-tail-operation.go --fake-name LogTailOperation . LogTailOperation
     // LogTailOperation returns the newest dated entries of a page's log file.
     type LogTailOperation interface {
         Tail(ctx context.Context, vault *config.Vault, pageType PageType, pageName string, n int) ([]string, error)
     }

     // LogFile is the read handle the tail uses. *os.File satisfies it.
     type LogFile interface {
         io.ReaderAt
         Stat() (os.FileInfo, error)
         Close() error
     }

     // LogFileOpenFunc opens a log file read-only. Tests inject a counting
     // wrapper to assert the tail reads only the end of the file.
     type LogFileOpenFunc func(path string) (LogFile, error)

     // NewLogTailOperation returns a tail operation reading log files with os.Open.
     func NewLogTailOperation() LogTailOperation

     // NewLogTailOperationWithOpen returns a tail operation opening log files with open.
     func NewLogTailOperationWithOpen(open LogFileOpenFunc) LogTailOperation
     ```
   - `Tail` behaviour:
     1. Compute the log path with `LogPath(ctx, vault.Path, pageType, pageName)`; return its error on refusal.
     2. Open the log file with `open(logPath)`. When the error is a not-exist error (`errors.Is(err, os.ErrNotExist)`), return an empty (non-nil) slice and a nil error. Any other open error is wrapped naming the log path.
     3. `n < 1` returns an empty slice and a nil error.
     4. Read at most 262144 bytes (256 KiB) in total from the end of the file, in fixed-size chunks (for example 64 KiB), using `ReadAt` on the open file. Start from the last chunk and move backwards, stopping as soon as `n` complete entries are found or the 262144-byte budget is exhausted. The total bytes read through the file's `Read` / `ReadAt` must never exceed 262144, whatever the file size — never read the whole file.
     5. Parse the window with `ParseLogEntries`.
     6. Drop a partial entry at the start of the window: when the window does not begin at offset 0 and the byte immediately before the window is not `\n`, drop everything up to and including the first `\n` in the window before parsing.
     7. Return the newest `n` entries in oldest-to-newest order (the last `n` of the parsed window, which is already in file order). When the window holds fewer than `n`, return what it holds. Never return a partial entry.
     8. Close the file on every path.
2. **Tests** — `pkg/ops/log_tail_test.go`, package `ops_test`. Every top-level `Describe` name begins with `Log ` so `-ginkgo.focus="Log "` selects them. Use a counting file type `countingLogFile struct { *os.File; read int64 }` that overrides `ReadAt` (and `Read` if the implementation uses it) and adds the bytes actually returned (`n`) to `read`; the counting opener returns it as the `LogFile` interface:
   - `Describe("Log tail", ...)`:
     - `It("reads only the end of a 50 MB log and returns the newest 20 entries")` — generate a log file of at least 50 MB (50 × 1024 × 1024 bytes) of dated bullet entries (write in chunks; each entry a `- 2026-01-01 — <text>` line), record the last 20 entries written; call `NewLogTailOperationWithOpen` with the counting opener and `Tail(..., 20)`; assert the returned 20 entries equal the recorded ones in order and that `counting.read <= 262144`. A whole-file read fails this assertion.
     - `It("drops a partial entry cut at the window start")` — build a log whose entry straddles the byte 262144 from the end (so the window begins in the middle of an entry); ask for a large `n` (for example 1000); assert every returned entry is one of the generated entries and starts with a date (no partial entry).
     - `It("returns an empty list for a missing log file")` — assert empty slice and nil error.
     - `It("returns the entries found when the window holds fewer than n")` — a small log with 3 entries, ask for 10, assert the 3 in order.
     - `It("returns entries oldest to newest")` — a small log with known entries, ask for 2, assert the two newest in chronological (file) order.
     - `It("recognises dated heading entries as well as dated bullets")` — a log holding a dated heading entry and a dated bullet entry; assert both returned.
3. Before finishing, re-run `<verification>` and confirm it passes; walk each acceptance criterion of this prompt against the change.
</requirements>

<constraints>
- The tail reads only the end of the file: at most 256 KiB in total for any request.
- A partial entry at the start of the read window is dropped, never returned.
- A missing log file returns an empty list, not an error.
- Entries are returned oldest to newest.
- Both entry shapes are recognised: a dated bullet entry and a dated heading entry.
- No new third-party dependency; stdlib only.
- The existing `pkg/ops` test suite stays green and `go test ./...` exits 0.
- Do NOT commit — dark-factory handles git.
- Do NOT add the `log` config block or the move operation — those are later prompts.
</constraints>

<verification>
Run `make precommit` — must exit 0.

Run `go test ./pkg/ops -run TestSuite -ginkgo.focus="Log " -ginkgo.v` — must exit 0 and list the named `Log tail` cases.
</verification>
