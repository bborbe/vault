---
status: completed
approved: "2027-01-01T21:41:53Z"
generating: "2027-01-01T21:46:52Z"
prompted: "2027-01-01T22:02:14Z"
verifying: "2027-01-01T22:42:10Z"
completed: "2027-01-01T22:42:15Z"
branch: dark-factory/archive-fast-finish-lookup
task: 59413c81-652b-56a5-9417-656e11317dee
---

## Summary

- Undated finished pages (finished pages with no finish date on them) get their finish date from the vault history. Today the exact history walk dates at most 60 pages per run, in chunks of 20 paths under a 25-minute budget, and often defers part of them — so the ~43,000 undated pages in the private-agent vault cannot drain.
- The finish-date lookup reads the pages' history in a bounded number of git calls, so its cost no longer grows with the number of pages in the batch.
- It dates 200 pages in about 51 s on the laptop (the exact chunk walk took 36m03s for its first 20-path chunk at 1 core in a container), and gives each page a real finish date from its own history.
- The hard rule stays: a page any commit touched in the last 7 days is never moved.
- The run logs which lookup path it used and how many pages it dated.

## Problem

Measured 2027-01-01 on `private-agent/tasks`: 43,532 live pages, 43,338 finished, **43,062 finished without `completed_date`**; only 258 dated ones are older than 7 days. Inflow adds about 222 new undated pages per day.

The archive cleanup's fallback finish-date lookup dates at most 60 undated pages per run, in chunks of 20 literal pathspecs under a 25-minute budget. Prod run 4 deferred 40 of its 60 on that budget, and the prod evaluate phase takes 58 min to 1 h 49 m. Only about 13 undated pages are actually dated per successful run, so the backlog cannot drain and SC6 of [[Archive Finished Pages Automatically]] cannot be met.

Options measured on a copy of the vault (recorded, not chosen):

- whole-folder history walk: 38,608 pages in 989 s on the Mac, but the single `git log` over the 377k-commit history did not finish in 15+ min at 1 core in a container, and a 20-path chunk took 36m03s — does not fit the prod budget;
- **first-parent grid resolver: 200 pages in 51 s on the Mac, 200/200 equal to the exact walk on the first batch and 192/200 on a reopened batch** (the rest pick another real date in the page's history) — accepted by the 2026-12-31 rule;
- writer-side `completed_date`: stops the inflow but does not drain the 43,062 backlog and touches every writer.

## Goal

The archive cleanup dates undated finished pages with the first-parent grid resolver: fast enough that a prod run dates the run's page batch inside the 4 h deadline and below the 8Gi memory limit, keeps the 7-day hard invariant, and logs its lookup path and the count it dated.

## Non-goals

- The archive push retry (separate change, already shipped).
- Raising the archive cap to 1000 pages per hour (separate task).
- Writer-side `completed_date` on finish.
- Changing `after_days` or the eligibility rules (protected names, goal status, locks, recurring, archive collisions).
- Changing the touched check: it stays the hard 7-day guard.
- `bborbe/vault-cli` command wiring and its fallback cap flag (separate repo, pin bump after release).

## Assumptions

- The 2026-12-31 acceptance rule stands: hard — no page moves if any commit touched it in the last 7 days; the folder day may be any real finish day of the page. The 192/200 match on the reopened batch was accepted under this rule. Recorded in the task [[Archive Cleanup Dates Undated Pages Fast Enough to Drain the Agent Vault]] log, 2027-01-01.
- The touched window is `after_days` days (default 7); the cutoff comes from the injected clock, commit times from git are UTC.
- A page whose finish date cannot be resolved is not dated and not moved; it waits for a later run.

## Acceptance Criteria

- [ ] **AC1 — 7-day hard invariant holds.** A page reopened and finished again inside the 7-day window on a merged side branch is not dated and not moved by the faster lookup; a page any commit touched in the last `after_days` days is kept. — evidence: `go test ./pkg/ops -ginkgo.focus="(?i)archive (fallback|short history walk)" -ginkgo.fail-on-empty -ginkgo.v` exits 0 and lists the named `It(...)` cases, including the existing `Archive keeps a fallback page touched inside the window live`, `Archive keeps a fallback page whose status was set again inside the window` and `Archive finds a reopen and finish hidden inside one merge`; each asserts the page is not moved; the new case `Archive fallback grid resolver keeps a reopen and finish inside the window live` asserts the page is not moved and the run logged `lookup=grid`.
- [ ] **AC2 — first-parent grid lookup dates the batch with a finish date.** On a git repository whose page histories are known, the grid resolver dates the selected batch pages with a commit date at which the page was **terminal** (its finish date), not any commit that merely touched it: equal to the exact history walk for ordinary pages; on a page whose content changed and reverted to an identical blob inside one grid interval, another commit date at which the page was terminal. A page finished and then edited while staying terminal keeps the status-setting commit's date, not the edit's. The batch is resolved without one history walk per page: a wrapped git runner counts the `git log` invocations and the count does not grow with the number of pages. — evidence: the same `go test` invocation exits 0 and lists the named `It(...)` cases `Archive fallback grid resolver dates the batch`, `Archive fallback grid resolver keeps the status-setting commit date after an edit` and `Archive fallback grid resolver issues a bounded git log count`; the first two assert the resolved date; the counting case resolves two batches of 5 pages and 60 pages (the 60-page batch spans three 20-path chunks) and asserts both issue the same `git log` count, and that a 60-page batch issues at most one call per grid interval, not one per 20 pages.
- [ ] **AC3 — lookup path and dated count logged.** The run logs the lookup path it used (`grid`) and the count of pages it dated, in a line a run on the old walk does not emit. — evidence: the same `go test` invocation exits 0 and lists the named case `Archive fallback grid resolver logs lookup=grid and dated count`; it captures the log output and asserts the line carries `lookup=grid` and `dated=<n>`.
- [ ] **AC4 — batch, rotation and budget keep their meaning.** The fallback cap still bounds the batch, time-based rotation still rotates the window, the lookup budget still bounds the lookup, and a page not reached or not resolved is counted and waits for a later run. — evidence: the same `go test` invocation exits 0 and lists the existing `Archive fallback batch rotation` and `Archive fallback lookup budget` cases and the new case `Archive fallback grid resolver defers the rest when the budget runs out`, which asserts the remaining pages are counted deferred and the `archive fallback deferred to a later run` line is logged; the fallback lookup invokes the grid resolver (the `Archive fallback grid resolver logs lookup=grid and dated count` case asserts it); `go test ./pkg/ops` (unfocused) exits 0.
- [ ] **AC5 — precommit, changelog and docs.** `make precommit` exits 0; `CHANGELOG.md` gains a `## Unreleased` heading (if absent) with a bullet containing `first-parent grid`; `docs/archive.md` is created with a `## Finish-date lookup` section naming the first-parent grid path and stating that a page touched inside `after_days` days is never moved and that an unresolved page waits for a later run. — evidence: `make precommit` exit code 0; `awk '/^## /{sec=$0} /first-parent grid/{print sec}' CHANGELOG.md` prints `## Unreleased`; `grep -n '^## Finish-date lookup' docs/archive.md` returns exactly 1 line; `grep -n 'first-parent grid' docs/archive.md` returns ≥ 1 line; `grep -nE 'after_days|never moved' docs/archive.md` returns ≥ 1 line; `grep -nE 'unresolved|waits for a later run' docs/archive.md` returns ≥ 1 line.

## Verification

### Container-executable (runs inside the YOLO container at prompt time)

- `make precommit` — lint, format, tests, checks
- `go test ./pkg/ops -ginkgo.focus="(?i)archive (fallback|short history walk)" -ginkgo.fail-on-empty -ginkgo.v` — lists the named cases; every new case description contains the literal `archive fallback` so the focus matches
- `go test ./pkg/ops` — the existing suite stays green
- `go test ./...` — exits 0
- `awk '/^## /{sec=$0} /first-parent grid/{print sec}' CHANGELOG.md` — prints `## Unreleased`
- `grep -n '^## Finish-date lookup' docs/archive.md` — exactly 1 line
- `grep -n 'first-parent grid' docs/archive.md` — returns ≥ 1 line
- `grep -nE 'after_days|never moved' docs/archive.md` — returns ≥ 1 line
- `grep -nE 'unresolved|waits for a later run' docs/archive.md` — returns ≥ 1 line

### Operator-executable (runs on the host after PR merge / release)

- `git -C ~/code/vault fetch origin && git -C ~/code/vault show origin/master:CHANGELOG.md | sed -n '/## Unreleased/,/## v/p'` — the unreleased section names the first-parent grid lookup

## Desired Behavior

1. **First-parent grid lookup.** The fallback finish-date lookup resolves each undated page's finish date from the first-parent history in a grid of commit intervals: one tree diff per interval, then a range log only for the paths that changed inside that interval. A page whose history cannot be resolved is reported unresolved and waits for a later run, as today.
2. **Finish date, not last touch.** The date a page gets is a commit date at which the page was terminal — its status-setting commit (the new blob terminal, the parent blob absent or non-terminal), falling back to the newest commit touching the page only when no terminal transition is found, as today. An edit after the finish does not move the date.
3. **7-day hard invariant unchanged.** Before a page is dated and moved, the touched check (one `git log --full-history --since` over the batch's literal pathspecs) runs as today: a page any commit touched in the last `after_days` days — including a reopen and finish on a merged side branch — is kept and never moved.
4. **Lookup path logged.** The run logs the lookup path it used (`grid`) and the count of pages it dated, so a prod run on the old walk (which emits no such line) cannot satisfy the verification.
5. **Batch, rotation and budget keep their meaning.** The fallback cap bounds the batch, time-based rotation rotates the window, the lookup budget bounds the lookup, and deferred / touched / unresolved counts are logged as today.
6. **No per-page history walk.** The batch is resolved with a bounded number of git calls that does not grow with the number of pages in the batch.

## Constraints

- The existing `pkg/ops` archive test suite stays green and `go test ./...` exits 0.
- The lookup must fit the prod CronJob budget: 1 core, 8Gi memory, 4 h `activeDeadlineSeconds` — it holds the first-parent commit grid and per-interval tree diffs, never the whole page set.
- The eligibility rules stay unchanged; `after_days` and the touched window stay `after_days` days.
- No new third-party dependency; errors use `github.com/bborbe/errors`; `libtime.CurrentDateTimeGetter` for the cutoff (no `time.Now()`); follow `docs/dod.md` (Ginkgo v2 / Gomega, Counterfeiter mocks, ≥ 80 % coverage on changed code).
- `docs/archive.md` is created and `CHANGELOG.md` gains the `## Unreleased` bullet.

## Failure Modes

| Trigger | Expected behavior | Detection | Recovery |
|---|---|---|---|
| The grid cannot resolve a page's date | the page is reported unresolved, counted, and waits for a later run | `archive fallback finish unresolved` log count | re-run; check the page's history is visible with `git log -- <path>` on the clone |
| The lookup budget runs out before the batch is resolved | the remaining pages are deferred, counted | `archive fallback deferred to a later run` log count | the next hourly run rotates the window and dates them |
| A page was touched in the last `after_days` days (incl. reopened on a merged side branch) | the page is kept and never moved | `archive fallback touched in window` log count | — |
| A page's history is shallow or missing | the page is reported unresolved, not dated, not moved | unresolved count | `git -C <clone> fetch --unshallow`, `git -C <clone> rev-parse --is-shallow-repository` prints `false`, then re-run |
| The run crashes after dating pages, before the commit | nothing is written; the next run redoes the batch | no `archive: move` commit; the run exits non-zero | re-run |
| Commit times are UTC, the cutoff comes from the injected clock | the cutoff uses the injected clock; commit times are read as UTC | a test with a fixed clock | — |
| git exits non-zero during a tree diff or range log | the run fails and nothing is committed | non-zero run exit code | re-run; if it persists, run `git -C <clone> log -- <path>` on the clone and confirm the object store is intact |
| Peak memory reaches the 8Gi limit | the run fails and the operator sees the failure | pod terminated reason `OOMKilled` (`kubectl -n prod get pod <archive-pod> -o jsonpath='{.status.containerStatuses[0].lastState.terminated.reason}'`) and the run exit code | operator sets the fallback cap lower for one run (or waits for the next rotated batch) and re-runs; the run exits 0 and logs `lookup=grid dated=<n>` |

## Security / Abuse Cases

- Page paths reach git only as `:(literal)` pathspecs, so a page name with glob metacharacters cannot widen the walk or date another page.
- A shallow or rewritten history yields an unresolved page, never a wrong-date move; a page touched within `after_days` is never moved.
- The lookup reads git history only; it writes nothing.

## Suggested Decomposition

| # | Prompt focus | Covers DBs | Covers ACs | Depends on |
|---|---|---|---|---|
| 1 | First-parent grid resolver core (interval grid, tree diffs, range logs, finish-date selection) with tests | 1, 2, 6 | AC2 | — |
| 2 | Wire the resolver into the fallback lookup, keep the touched check, log lookup path + dated count, keep batch/rotation/budget, tests for the 7-day invariant | 3, 4, 5 | AC1, AC3, AC4 | prompt 1 |
| 3 | Changelog + `docs/archive.md` + full precommit gate | — | AC5 | prompts 1, 2 |

## Do-Nothing Option

The fallback lookup stays the exact chunk walk: about 13 undated pages dated per successful run, 43,062 undated finished pages in private-agent, and the backlog grows by about 222 new undated pages a day faster than it drains.
