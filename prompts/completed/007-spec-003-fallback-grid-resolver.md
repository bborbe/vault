---
status: completed
spec: [003-archive-fast-finish-lookup]
summary: Added the first-parent grid finish-date resolver with bounded git log calls, interval tree diffs, range logs, cache reuse, budget deferral, and tests on real git repositories.
execution_id: 59413c81-652b-56a5-9417-656e11317dee-exec-007-spec-003-fallback-grid-resolver
dark-factory-version: dev
created: "2027-01-01T22:05:00Z"
queued: "2027-01-01T22:09:09Z"
started: "2027-01-01T22:09:12Z"
completed: "2027-01-01T22:29:14Z"
branch: dark-factory/archive-fast-finish-lookup
task: 59413c81-652b-56a5-9417-656e11317dee
---

# First-parent grid finish-date resolver

<!-- Open questions for the reviewer:
- The spec does not fix the grid interval size. This prompt defines a named constant `archiveGridIntervalSize = 128` first-parent commits per interval and derives the tests' expected call counts from it, so the value can be tuned without breaking the tests' invariants. Confirm 128 is a sensible default.
- The spec says the lookup "holds the first-parent commit grid and per-interval tree diffs, never the whole page set". This prompt keeps only the batch's entries/statuses in memory (never all 43k pages) and reads blobs in `archiveBlobBatchSize` chunks. Confirm that matches the memory intent.
-->

<summary>
- A new finish-date lookup dates a whole batch of undated finished pages from the first-parent history in a bounded number of git calls instead of one history walk per chunk of pages.
- The first-parent history is split into fixed commit intervals; each interval gets one tree diff and only intervals that changed a page in the batch run a history range log.
- The date a page gets is still the commit where its status became terminal; a later edit while it stays terminal does not move the date.
- A page whose date cannot be resolved from the history stays undated and waits for a later run.
- Pages already resolved earlier in the same run are reused while the page content is unchanged.
- The lookup stops starting new intervals once its time budget is spent and reports the remaining pages as deferred.
- The number of git history calls depends on the length of the history, not on how many pages are in the batch.
- Page paths reach git only as literal pathspecs, and a failing git command fails the run.
- The lookup is covered by tests on a real git repository, including a call-count bound.
</summary>

<objective>
Add the core first-parent grid resolver that dates a batch of fallback pages quickly and with a bounded number of git calls, keeping the existing finish-date semantics (status-setting commit) and budget deferral, so the next prompt can wire it into the archive cleanup's fallback lookup.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.

Existing code to read and follow:
- `pkg/ops/archive_cleanup_eligibility.go` — `resolveFallbackFinishTimes` (the current chunk walk), `resolveFallbackChunk`, `readArchiveHistory`, `parseArchiveHistory`, `archiveFinishFromHistory`, `archiveHistoryEntry`, `collectArchiveHistorySHAs`, `archiveHistoryPathspec`, `archiveHistoryPathspecLimit` (20), `archiveFallbackLookupBudget` (`25 * time.Minute`), `archiveIsZeroSHA`, `archiveStatusTerminal`, `archiveBlobStatus`, `archiveBlobBatchSize` (512), `archiveFinishCacheEntry{blobSHA string; finish time.Time}`.
- `pkg/ops/archive_cleanup.go` — `ArchiveGitRunner` (`Run(ctx context.Context, dir string, env []string, stdin []byte, args ...string) (stdout []byte, stderr []byte, err error)`), `NewExecArchiveGitRunner`, `archiveCleanupOperation` fields `currentDateTime libtime.CurrentDateTime` and `git ArchiveGitRunner`.
- `pkg/ops/archive_cleanup_snapshot.go` — `archiveSnapshot` (`head string`, `entries map[string]archiveTreeEntry`, `fallbackFinishes map[string]archiveFinishCacheEntry`), `archiveTreeEntry{Mode, Type, SHA, Path string}`, `readSnapshot(ctx, cloneDir, head, tasksDir, goalsDir string) (*archiveSnapshot, error)`, `readBlobs(ctx, cloneDir string, shas []string) (map[string][]byte, error)`, `archiveDirPrefix`.
- `pkg/ops/archive_cleanup_test.go` — `recordingArchiveGitRunner`, `archiveCleanGitEnv`, `archiveGitIsolationEnv` (the env isolation the git fixture uses; those helpers live in `package ops_test` and are not visible from `package ops`).
- `pkg/ops/archive_cleanup_eligibility_internal_test.go` — the `package ops` internal Ginkgo test style and `archiveStepClock` (a stepping `libtime.CurrentDateTime`).

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-context-cancellation-in-loops.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-time-injection.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-linting-guide.md`

Errors use `github.com/bborbe/errors` (`errors.Wrap`, `errors.Wrapf`, `errors.Errorf` with `ctx`). Do not add a third-party dependency. New `.go` files carry the BSD license header. Follow `.golangci.yml` budgets (`funlen` 80 lines / 50 statements, `gocognit` 20, `nestif` 4, `dupl`): extract helpers instead of growing a function past them.
</context>

<requirements>
1. **New grid resolver** — add `pkg/ops/archive_fallback_grid.go` (package `ops`) with:
   ```go
   func (o *archiveCleanupOperation) resolveFallbackFinishTimesGrid(
       ctx context.Context,
       cloneDir string,
       snapshot *archiveSnapshot,
       tasksDir string,
       fallbackPaths []string,
       lookupStarted time.Time,
       budget time.Duration,
   ) (map[string]time.Time, int, error)
   ```
   Contract: returns the map of page path → resolved finish time for the pages it dated, the count of pages deferred because the budget ran out, and an error. It must not change the existing `resolveFallbackFinishTimes` / chunk-walk code in this prompt — this prompt adds the new resolver and its tests only; the next prompt wires it in and removes the old walk.

2. **Cache reuse** — for each path in `fallbackPaths`, if `snapshot.fallbackFinishes[pagePath]` exists and its `blobSHA` equals `snapshot.entries[pagePath].SHA`, copy its `finish` into the result and do not resolve that page again. Initialize `snapshot.fallbackFinishes` when it is nil. If no page is left to resolve, return the result, `0`, `nil` without any git call.

3. **First-parent commit grid** — read the first-parent history of `snapshot.head` in one git call, e.g. `git log --first-parent --format=%H %ct <head>`, and parse each line into the commit SHA and `time.Unix(seconds, 0).UTC()` (commit times are UTC). Split the newest-first list into consecutive intervals of `archiveGridIntervalSize` first-parent commits; define `const archiveGridIntervalSize = 128` in this file so the tests derive their expectations from the constant. An interval's older boundary is the first-parent commit immediately after the interval in the newest-first list (the interval's oldest commit's first parent); for the oldest interval that contains the root commit use git's empty tree `4b825dc642cb6eb9a060e54bf8d69288fbee4904` as the older boundary for the tree diff. The number of intervals depends only on the length of the first-parent history, never on the number of pages.

4. **One tree diff per interval** — for each interval run one
   `git diff --name-only -z --no-renames <olderBoundary> <newerCommit> -- :(literal)<tasksDir>`
   where `<newerCommit>` is the interval's newest first-parent commit and `<tasksDir>` is the literal tasks directory (trim a trailing `/`, use `.` when empty, as `archiveHistoryPathspec` does). Split the NUL-separated output into paths and keep only paths in the unresolved batch path set. When no batch path changed in the interval, run no range log for it. A non-zero git exit returns a wrapped error (`errors.Wrapf` with the command and trimmed stderr) so the run fails and nothing is committed.

5. **Range log only for changed paths** — for the unresolved batch paths that changed in an interval, run one
   `git log --format=commit:%ct --raw --no-renames -z <range> -- :(literal)<path>...`
   where `<range>` is `<olderBoundary>..<newerCommit>` and, for the root interval, just `<newerCommit>`; every pathspec is `:(literal)` + the full page path (page paths reach git only as literal pathspecs). Parse the output with `parseArchiveHistory(ctx, stdout, changedSet)` and append each path's entries newest-first (intervals are processed newest-first and git prints newest-first). A non-zero git exit returns a wrapped error.

6. **Finish-date selection** — keep the existing semantics of `archiveFinishFromHistory`: the finish date is the commit date of the status-setting commit (new blob terminal, old blob absent or non-terminal); when no terminal transition is found for a page, fall back to the newest commit touching the page (`entries[0].commitTime`). An edit after the finish while the page stays terminal must not move the date. Blob statuses come from `archiveBlobStatus` over blobs read through `o.readBlobs`, reading at most `archiveBlobBatchSize` (512) SHAs per call (cache the parsed status per SHA rather than retaining full page content). Factor a helper that reports whether a terminal transition was found while leaving `archiveFinishFromHistory` behaviour intact.

7. **Ordering, early stop and budget** — process intervals newest → oldest. A page is resolved as soon as its collected entries contain a status-setting transition; remove it from the pending set then (older intervals cannot change its date). Stop early once the pending set is empty. Before starting each interval check `budget > 0 && o.currentDateTime.Now().Time().Sub(lookupStarted) >= budget`; on expiry stop, keep the pages already resolved, and return `deferred` = the number of pending pages not yet resolved (a page that has entries but no terminal transition found when the budget stops is deferred, not dated). When the history is exhausted without a budget stop, any pending page that has entries gets the newest touching commit date; a pending page with no entries is unresolved (absent from the result, not deferred). Store every resolved page in `snapshot.fallbackFinishes[pagePath] = archiveFinishCacheEntry{blobSHA: snapshot.entries[pagePath].SHA, finish: finish}`.

8. **Memory** — hold only the first-parent commit grid (SHA + timestamp per commit) and the per-interval changed paths for the batch; never hold the whole page set or full page content beyond the bounded blob-read chunks.

9. **Tests** — add `pkg/ops/archive_fallback_grid_test.go` (package `ops`, Ginkgo v2 / Gomega) with a real git temp repository fixture built with `exec.CommandContext` and git isolation env (`GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_COUNT=0`, a temp `HOME`, author/committer name/email and `GIT_AUTHOR_DATE`/`GIT_COMMITTER_DATE`). Use `NewArchiveCleanupOperation(libtime.NewCurrentDateTime(), runner)` with a counting wrapper around `NewExecArchiveGitRunner(libtime.NewCurrentDateTime())` that records every `Run` call's `args`, and build the snapshot via `readSnapshot` (or construct one with `head` and `entries` and an initialized `fallbackFinishes`). Required `It(...)` descriptions (the spec's AC2 evidence):
   - `Archive fallback grid resolver dates the batch` — ordinary pages (one started non-terminal then completed; one added already terminal) resolve to the status-setting commit date, equal to the exact history walk (`readArchiveHistory` + `archiveFinishFromHistory`) or the literal expected dates; include a page finished, reopened and finished again with an identical blob inside one grid interval and assert the resolved date is another commit date at which the page was terminal.
   - `Archive fallback grid resolver keeps the status-setting commit date after an edit` — a page finished at date X and edited while staying terminal at date Y resolves to X, not Y.
   - `Archive fallback grid resolver issues a bounded git log count` — count every git call whose `args[0] == "log"` on the counting runner. Resolve a 5-page batch and a 60-page batch over the same history (the 60-page batch spans three old 20-path chunks), with the batch pages changing in the same commit(s). Assert both batches issue the same `git log` count, that the 60-page count is at most `ceil(firstParentCommits/archiveGridIntervalSize) + 1` (one first-parent listing plus at most one range log per interval) and strictly less than `60/20`, and that every range-log call's pathspec list contains only `:(literal)` pathspecs.
   - Also cover: cached finishes are reused with no git call; a budget stop returns the resolved pages and a positive deferred count (use a stepping `libtime.CurrentDateTime` like `archiveStepClock`); a page with no history entries is absent from the result and not deferred; a non-zero git exit (e.g. a fake runner returning an error) is wrapped into an error.
   - Existing `pkg/ops` tests stay green.

10. Before finishing, re-run `<verification>` and confirm it passes; walk each acceptance criterion of this prompt against the change.
</requirements>

<constraints>
- The existing `pkg/ops` archive test suite stays green and `go test ./...` exits 0.
- Do NOT change `resolveFallbackPages`, the touched check (`readArchiveFallbackTouched`), `selectArchiveFallbackBatch`, `archiveFallbackLookupBudget`, or the old chunk-walk path in this prompt — the next prompt wires the resolver in and removes the old walk.
- The lookup must fit the prod CronJob budget: 1 core, 8Gi memory, 4 h `activeDeadlineSeconds` — hold the first-parent commit grid and per-interval tree diffs, never the whole page set.
- The eligibility rules stay unchanged; `after_days` and the touched window stay `after_days` days.
- No new third-party dependency; errors use `github.com/bborbe/errors`; `libtime.CurrentDateTimeGetter` / `libtime.CurrentDateTime` for the injected clock (no `time.Now()`); follow `docs/dod.md` (Ginkgo v2 / Gomega, Counterfeiter mocks where needed, ≥ 80 % coverage on changed code).
- Page paths reach git only as `:(literal)` pathspecs, so a page name with glob metacharacters cannot widen the walk or date another page.
- A shallow or rewritten history yields an unresolved page, never a wrong-date move; the lookup reads git history only and writes nothing.
- Commit times are UTC; the cutoff comes from the injected clock.
- Do NOT update `CHANGELOG.md` or `docs/archive.md` in this prompt — prompt 3 handles them.
- Do NOT commit — dark-factory handles git.
</constraints>

<verification>
Run `go test ./pkg/ops -ginkgo.focus="(?i)archive (fallback|short history walk)" -ginkgo.fail-on-empty -ginkgo.v` — must exit 0 and list the named `Archive fallback grid resolver ...` cases.

Run `go test ./pkg/ops` — must exit 0.

Run `make precommit` — must exit 0.
</verification>
