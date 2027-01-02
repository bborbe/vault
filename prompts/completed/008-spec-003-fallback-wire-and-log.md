---
status: completed
spec: [003-archive-fast-finish-lookup]
summary: Wired the first-parent grid resolver into the fallback finish-date lookup, logged lookup=grid with the dated count, removed the old chunk walk, added/adapted tests for the grid path, and extended the Unreleased changelog entry.
execution_id: 59413c81-652b-56a5-9417-656e11317dee-exec-008-spec-003-fallback-wire-and-log
dark-factory-version: dev
created: "2027-01-01T22:05:00Z"
queued: "2027-01-01T22:17:11Z"
started: "2027-01-01T22:29:16Z"
completed: "2027-01-01T22:40:09Z"
branch: dark-factory/archive-fast-finish-lookup
task: 59413c81-652b-56a5-9417-656e11317dee
---

# Wire the grid resolver into the fallback finish-date lookup

<!-- Open questions for the reviewer:
- The spec's AC3 says the run logs "the count of pages it dated". This prompt defines `dated` as the batch pages that received a finish date and were appended to `finished` (resolved and not touched); pages that were touched or unresolved are not counted in `dated`. Confirm.
- AC4 names the existing `Archive fallback lookup budget` case as evidence. That internal test currently calls the removed `resolveFallbackFinishTimes` with a fake runner; this prompt rewrites its body to the grid resolver while keeping the `Describe("Archive fallback lookup budget")` name so the focus still matches.
- Several existing tests assert the old 20-path chunk-walk call shape (exact `git log --raw` count and literal pathspec lists). This prompt adapts them to the grid's call shape while preserving their intent (literal pathspecs, no re-walk on retry, bounded call count); their existing `It(...)` descriptions are kept unless noted.
-->

<summary>
- The archive cleanup's fallback finish-date lookup now uses the first-parent grid resolver instead of the 20-path chunk walk.
- The 7-day hard guard is unchanged: a page any commit touched inside the window is never dated or moved, including a reopen and finish on a merged side branch.
- Each run that resolves a fallback batch logs the lookup path it used and how many pages it dated.
- The fallback cap, hourly rotation, lookup budget and deferred / touched / unresolved logging keep their meaning.
- A page not reached or not resolved is counted and waits for a later run.
- Tests cover the window invariant, the logged lookup line, the dated count and budget deferral on the new path.
- Existing tests that asserted the old chunk-walk call shape are updated to the grid shape while keeping their intent.
</summary>

<objective>
Switch the archive cleanup's fallback finish-date lookup to the first-parent grid resolver, keep the 7-day touched guard and the batch/rotation/budget semantics, and log the lookup path and dated count so a run on the old walk cannot satisfy the verification.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.

Existing code to read and follow:
- `pkg/ops/archive_cleanup_eligibility.go` — `resolveFallbackPages`, `resolveFallbackFinishTimes` (old chunk walk), `resolveFallbackChunk`, `readArchiveHistory`, `archiveHistoryPathspec`, `archiveHistoryPathspecLimit`, `readArchiveFallbackTouched` (the `git log --full-history --since` touched check, cached on `snapshot.fallbackTouched`), `selectArchiveFallbackBatch` (cap + time-based rotation), `archiveFallbackLookupBudget` (`25 * time.Minute`), `parseArchiveHistory`, `collectArchiveHistorySHAs`, `archiveFinishFromHistory`.
- `pkg/ops/archive_fallback_grid.go` (from prompt 1) — `resolveFallbackFinishTimesGrid`, `archiveGridIntervalSize`.
- `pkg/ops/archive_cleanup_snapshot.go` — `archiveSnapshot` (`fallbackFinishes`, `fallbackTouched`), `archiveFinishCacheEntry`.
- `pkg/ops/archive_cleanup_short_walk_test.go` — the `Describe("Archive short history walk")` cases and the fixture branch/merge helpers (`checkoutNewBranch`, `checkout`, `mergeBranch`, `mergeBranches`).
- `pkg/ops/archive_cleanup_rules_test.go` — `newArchiveRulesFixture`, `archiveRulesNow`, `f.writePage`, `f.writeRawPage`, `f.commit`, `f.push`, `f.options`, `f.operation`, `expectArchiveMoved`, `expectArchiveNotMoved`, `archiveRemotePaths`, `archiveRemoteBlob`, and the `Archive moves 1000 fallback pages in 50 history walk chunks` case.
- `pkg/ops/archive_cleanup_reject_test.go` — `recordingArchiveGitRunner`, `archiveGitCall`, `archiveGitLogCalls` (returns `git log` calls that carry `--raw`), `archiveGitLogPaths`, `archiveGitLogWindowCalls`, `archiveGitLogRangeCalls`, `archiveCallsAfterFirstPush`, `archiveInstallRejectFirstPushHook`, `archiveTriggerPushRunner`.
- `pkg/ops/archive_cleanup_eligibility_internal_test.go` — `Describe("Archive fallback batch rotation")`, `Describe("Archive fallback lookup budget")`, `archiveBudgetTestRunner`, `archiveStepClock`.
- `pkg/ops/archive_cleanup_scale_test.go` — the 40,000-page scale case and its chunk-count assertions.
- `pkg/ops/archive_cleanup_test.go` — `recordingArchiveGitRunner`, `archiveSequenceClock`, `archiveGitIsolationEnv`.
- `pkg/storage/page_test.go` — the slog capture pattern (`slog.SetDefault(slog.New(slog.NewTextHandler(&buf, ...)))` with the previous logger restored).

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-testing-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-error-wrapping-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-logging-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/go-linting-guide.md`

Errors use `github.com/bborbe/errors` (`errors.Wrap`, `errors.Wrapf`, `errors.Errorf` with `ctx`). Do not add a third-party dependency. Follow `.golangci.yml` budgets (`funlen` 80 lines / 50 statements, `gocognit` 20, `nestif` 4, `dupl`): extract helpers instead of growing a function past them.
</context>

<requirements>
1. **Wire the grid resolver into the fallback lookup** — in `resolveFallbackPages` (`pkg/ops/archive_cleanup_eligibility.go`), call `o.resolveFallbackFinishTimesGrid(ctx, cloneDir, snapshot, options.TasksDir, batch, now, archiveFallbackLookupBudget)` instead of `o.resolveFallbackFinishTimes`. Keep unchanged: `selectArchiveFallbackBatch` (the fallback cap bounds the batch and the time-based rotation rotates the window), `archiveFallbackLookupBudget` (25 minutes), the `archive fallback deferred to a later run` log for both cap-deferred and budget-deferred pages, `readArchiveFallbackTouched` (one `git log --full-history --since` over the batch's literal pathspecs, cached on `snapshot.fallbackTouched`, before any page is dated or moved), and the `archive fallback touched in window` and `archive fallback finish unresolved` log lines and counters. Remove the now-unused old chunk-walk code (`resolveFallbackFinishTimes`, `resolveFallbackChunk`, `readArchiveHistory`, `archiveHistoryPathspec`, `archiveHistoryPathspecLimit`) so no dead code remains; keep the helpers the grid resolver uses (`parseArchiveHistory`, `archiveHistoryEntry`, `collectArchiveHistorySHAs`, `archiveFinishFromHistory`, `archiveIsZeroSHA`, `archiveStatusTerminal`, `archiveBlobStatus`).

2. **Log the lookup path and dated count** — in `resolveFallbackPages`, when a non-empty batch was resolved by the grid resolver, emit exactly one structured line:
   `slog.Info("archive fallback lookup", "lookup", "grid", "dated", dated)`
   where `dated` is the number of batch pages that received a finish date and were appended to `finished` (resolved and not touched; touched and unresolved pages are not counted). Emit the line even when `dated` is 0 (for example when every batch page was touched or unresolved). Do not emit this line when no fallback batch was resolved. The text handler renders it as `lookup=grid dated=<n>`.

3. **New test for the 7-day invariant on the grid path** — add to `pkg/ops/archive_cleanup_short_walk_test.go` (inside `Describe("Archive short history walk")`) the case
   `Archive fallback grid resolver keeps a reopen and finish inside the window live`:
   a page completed before the window, reopened and finished again back to the same blob on a merged side branch inside the 7-day window (use the existing `checkoutNewBranch` / `mergeBranch` / `checkout` helpers and `f.commit` dates relative to `archiveRulesNow = 2026-12-23T12:00:00Z`); the run moves 0 pages, `expectArchiveNotMoved` holds, and the captured slog output contains `lookup=grid`. Keep the existing named cases `Archive keeps a fallback page touched inside the window live`, `Archive keeps a fallback page whose status was set again inside the window` and `Archive finds a reopen and finish hidden inside one merge` with their descriptions and assertions unchanged.

4. **New tests for logging, dated count and budget**:
   - `Archive fallback grid resolver logs lookup=grid and dated count` — capture slog output with `slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))` and restore the previous logger with `DeferCleanup`; run a fixture whose fallback batch dates N pages (e.g. 2); assert a captured line carries both `lookup=grid` and `dated=2` (use a line/regex scan over the buffer, not a single substring guess), and assert the pages moved.
   - `Archive fallback grid resolver defers the rest when the budget runs out` — drive a run with a clock that advances on every `Now()` call (e.g. a stepping `libtime.CurrentDateTime` like `archiveStepClock`, or an `ops.NewArchiveCleanupOperation` with a custom clock) so the 25-minute lookup budget is spent before the batch is fully resolved; capture slog output and assert the `archive fallback deferred to a later run` line with `count=<n>` for the remaining pages is logged and the deferred pages are not moved. Keep the test deterministic (no real waiting).
   - Update the internal case in `pkg/ops/archive_cleanup_eligibility_internal_test.go`: keep the `Describe("Archive fallback lookup budget")` name (the spec's AC4 evidence lists it) and rewrite its body to exercise the grid resolver — when the budget is spent, the pages already resolved are returned and the remaining pages are returned as deferred (`deferred > 0`). It must not call the removed `resolveFallbackFinishTimes`. Keep `Describe("Archive fallback batch rotation")` unchanged.

5. **Adapt existing tests that assert the old chunk-walk call shape** — keep each case's intent; `archiveGitLogCalls` already selects `git log` calls carrying `--raw` (grid range logs match; the first-parent listing does not), and `archiveGitLogPaths` returns the args after `--`:
   - `pkg/ops/archive_cleanup_reject_test.go`:
     - `Archive rejected push retry reuses the fallback finish time without a second history walk` — assert the grid lookup runs on the first attempt (range-log calls use `:(literal)` pathspecs for the batch) and that after the first push no grid range log and no first-parent listing (`git log --first-parent`) runs (the cached finish is reused).
     - `Archive rejected push retry walks the history only for the changed fallback page` — after the first push, the range-log calls name only `:(literal)25 Tasks/changed.md`; the unchanged page's finish is reused from the cache.
     - `Archive resolves the finish time of a fallback page whose name has glob characters` — assert every range-log call's pathspecs are `:(literal)` pathspecs and include `:(literal)25 Tasks/draft [WIP].md`.
     - `Archive rejected push retry re-evaluates a later batch without a second history walk` — assert the grid lookup is not repeated on the retry (no grid range log after the first push).
     - `Archive rejected push retry re-fetches the new head and re-applies the batch without a history walk` — keep asserting that the retry runs no raw history walk (`archiveGitLogCalls` empty), no window walk (`archiveGitLogWindowCalls` empty), and exactly one range walk over the two heads; no grid call runs on the retry, so the existing range-call assertion still holds.
   - `pkg/ops/archive_cleanup_rules_test.go`: update `Archive moves 1000 fallback pages in 50 history walk chunks` to the grid — all 1000 pages move to `2026/12/15`, and the number of `git log --raw` calls is bounded (at most one per grid interval, not 50 chunks of 20 paths); rename the `It` to reflect the grid (e.g. `Archive moves 1000 fallback pages with the grid resolver`).
   - `pkg/ops/archive_cleanup_scale_test.go`: in `Archive moves 1000 of 40000 pages in one run within limits`, replace the `chunks == 50` / `HaveLen(20)` assertions with the grid bound (number of `git log --raw` calls at most one per grid interval); keep the cat-file batch size ≤ 512 assertion and the moved/archived counts.
   - Existing tests must not be deleted unless their assertion is the obsolete chunk-walk shape; where one is adapted, keep the `It(...)` description unless this prompt renames it.

6. **Keep the failure-mode behaviour** — a page whose date the grid cannot resolve is counted unresolved and logged (`archive fallback finish unresolved`) and is not dated or moved; a git failure during the tree diff or range log fails the run (nothing committed); a page touched inside `after_days` days is kept and logged (`archive fallback touched in window`). The touched check and the 7-day invariant stay exactly as today.

7. Before finishing, re-run `<verification>` and confirm it passes; walk each acceptance criterion of this prompt against the change.
</requirements>

<constraints>
- The existing `pkg/ops` archive test suite stays green and `go test ./...` exits 0; the eligibility rules stay unchanged and `after_days` and the touched window stay `after_days` days.
- The touched check stays the hard 7-day guard: a page any commit touched in the last `after_days` days (including a reopen and finish on a merged side branch) is kept and never moved.
- The lookup must fit the prod CronJob budget: 1 core, 8Gi memory, 4 h `activeDeadlineSeconds` — hold the first-parent commit grid and per-interval tree diffs, never the whole page set.
- No new third-party dependency; errors use `github.com/bborbe/errors`; `libtime.CurrentDateTimeGetter` / `libtime.CurrentDateTime` for the injected clock (no `time.Now()`); follow `docs/dod.md` (Ginkgo v2 / Gomega, Counterfeiter mocks where needed, ≥ 80 % coverage on changed code).
- Page paths reach git only as `:(literal)` pathspecs, so a page name with glob metacharacters cannot widen the walk or date another page.
- A shallow or rewritten history yields an unresolved page, never a wrong-date move; the lookup reads git history only and writes nothing.
- Commit times are UTC; the cutoff comes from the injected clock.
- Do NOT update `CHANGELOG.md` or `docs/archive.md` in this prompt — prompt 3 handles them.
- Do NOT commit — dark-factory handles git.
</constraints>

<verification>
Run `go test ./pkg/ops -ginkgo.focus="(?i)archive (fallback|short history walk)" -ginkgo.fail-on-empty -ginkgo.v` — must exit 0 and list the existing named `Archive fallback ...` / `Archive short history walk` cases and the new `Archive fallback grid resolver ...` cases.

Run `go test ./pkg/ops` — must exit 0.

Run `go test ./...` — must exit 0.

Run `make precommit` — must exit 0.
</verification>
