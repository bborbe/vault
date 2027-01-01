---
status: completed
spec: [003-archive-fast-finish-lookup]
summary: Updated the CHANGELOG `## Unreleased` bullet and created `docs/archive.md` documenting the first-parent grid finish-date lookup; `make precommit` and all verification greps pass.
execution_id: 59413c81-652b-56a5-9417-656e11317dee-exec-009-spec-003-archive-docs
dark-factory-version: dev
created: "2027-01-01T22:05:00Z"
queued: "2027-01-01T22:19:49Z"
started: "2027-01-01T22:40:10Z"
completed: "2027-01-01T22:42:10Z"
branch: dark-factory/archive-fast-finish-lookup
task: 59413c81-652b-56a5-9417-656e11317dee
---

# Changelog and archive docs for the first-parent grid finish-date lookup

<!-- Open question for the reviewer: `CHANGELOG.md` has no `## Unreleased` section at the top (the newest heading is `## v0.13.3`). This prompt adds `## Unreleased` immediately above `## v0.13.3`, after the existing preamble, matching the layout of the earlier completed prompts. -->

<summary>
- The changelog records the faster fallback finish-date lookup under an `## Unreleased` heading.
- A new archive documentation page describes how a finished page without a finish date gets its finish date from the first-parent grid lookup.
- The docs state that a page touched inside the window is never moved and that an unresolved page waits for a later run.
- The full precommit gate passes with the documentation and changelog in place.
- No code behaviour changes in this prompt.
</summary>

<objective>
Record the first-parent grid finish-date lookup in the changelog and document it in a new archive docs page, so the shipped behaviour is described and the full precommit gate passes.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.
Read `CHANGELOG.md` (header preamble and `## v0.13.3`) and `docs/archive.md` does not exist yet — this prompt creates it.

The implemented behaviour from prompts 1–2:
- the archive cleanup's fallback finish-date lookup for finished pages without `completed_date` uses a first-parent grid resolver: the first-parent history is split into commit intervals, one tree diff per interval, and a range log only for the paths that changed inside an interval;
- the finish date is the status-setting commit (new blob terminal, old blob absent or non-terminal), falling back to the newest commit touching the page; an edit after the finish does not move the date;
- a page any commit touched in the last `after_days` days is never moved (the hard 7-day guard);
- a page whose date cannot be resolved (unresolved) is not dated and not moved and waits for a later run;
- the lookup budget (25 minutes) defers the remaining pages when it runs out;
- the run logs the lookup path it used (`lookup=grid`) and the count of pages it dated (`dated=<n>`).

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/changelog-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/documentation-guide.md`
</context>

<requirements>
1. **`CHANGELOG.md`** — add a `## Unreleased` section immediately above `## v0.13.3` (after the existing preamble; never above or inside the preamble) with one bullet using a conventional prefix (`feat:` or `fix:`) that contains the lowercase phrase `first-parent grid` and describes the change: the archive cleanup dates finished pages without `completed_date` with a first-parent grid finish-date lookup in a bounded number of git calls (one tree diff per commit interval, a range log only for changed paths), keeps the hard rule that a page touched inside `after_days` days is never moved, reports unresolved pages as waiting for a later run, and logs the lookup path and dated count. The bullet must make `awk '/^## /{sec=$0} /first-parent grid/{print sec}' CHANGELOG.md` print `## Unreleased`.
2. **Create `docs/archive.md`** with a `## Finish-date lookup` section (the heading line must match `^## Finish-date lookup` exactly once) describing:
   - the fallback finish-date lookup for finished task pages that have no `completed_date` on them;
   - the first-parent grid path: the first-parent history is split into commit intervals, one tree diff per interval, and a range log only for the paths that changed inside an interval;
   - the finish date is the status-setting commit (its status became terminal), not a later edit;
   - the hard rule that a page any commit touched inside `after_days` days is never moved (including a reopen and finish on a merged side branch);
   - a page whose date cannot be resolved (unresolved) waits for a later run and is not dated or moved;
   - the lookup budget defers the remaining pages to a later run;
   - the run logs the lookup path (`lookup=grid`) and the count of pages it dated (`dated=<n>`).
   Use the literal strings `first-parent grid`, `after_days` (or `never moved`), and `unresolved` (or `waits for a later run`) so the verification greps match. Keep the page concise and consistent with the other docs in `docs/`.
3. Run the full gate and fix any formatting, licence or lint issue it reports in the changed files.
4. Before finishing, re-run `<verification>` and confirm it passes.
</requirements>

<constraints>
- Docs and changelog only; do not change code behaviour.
- `CHANGELOG.md` preamble (`# Changelog` title through the SemVer preamble) must not be moved or modified; `## Unreleased` goes directly above `## v0.13.3`.
- The eligibility rules stay unchanged; `after_days` and the touched window stay `after_days` days.
- Do NOT commit — dark-factory handles git.
</constraints>

<verification>
Run `make precommit` — must exit 0.

Run `awk '/^## /{sec=$0} /first-parent grid/{print sec}' CHANGELOG.md` — must print `## Unreleased`.

Run `grep -n '^## Finish-date lookup' docs/archive.md` — must return exactly 1 line.

Run `grep -n 'first-parent grid' docs/archive.md` — must return at least 1 line.

Run `grep -nE 'after_days|never moved' docs/archive.md` — must return at least 1 line.

Run `grep -nE 'unresolved|waits for a later run' docs/archive.md` — must return at least 1 line.
</verification>
