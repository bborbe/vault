# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Unreleased

- feat: record the machine that created a Claude session in the new frontmatter field `claude_session_host` on tasks, goals and topics, so a reader on another machine can see why the session cannot be resumed there. `work-on` and `set … claude_session_id` write it together with the id, changing or removing the id removes it on every path, and `list` and `show` JSON carry it. **Breaking for Go callers:** `NewFrontmatterSetOperation`, `NewGoalSetOperation`, `NewTopicSetOperation`, `NewWorkOnOperation`, `NewGoalWorkOnOperation` and `NewTopicWorkOnOperation` take a trailing `domain.SessionHost`; pass `domain.ParseSessionHost(hostname)`, or `""` for unknown. Task: 8f46f9fd-0394-4bc2-9bfd-46078640db6e

## v0.14.0

- feat: archive cleanup resolves undated finished pages with a first-parent grid finish-date lookup in a bounded number of git calls — the first-parent history is split into fixed commit intervals, each interval gets one tree diff and only intervals that changed a batch page run a range log; the finish date is the status-setting commit, and an edit after the finish does not move it. The fallback finish-date lookup keeps the hard rule that a page any commit touched inside `after_days` days is never moved, reports unresolved pages as waiting for a later run, and logs the lookup path and dated count (`archive fallback lookup lookup=grid dated=<n>`) once per resolved batch. Task: 59413c81-652b-56a5-9417-656e11317dee

## v0.13.3

- fix: archive cleanup retries a rejected push in seconds instead of re-walking the history — the fallback window check (`git log --full-history --since`) and the open-referrer protection are cached on the snapshot and carried into the refetched snapshot, and only the commits between the previous head and the new head are applied to them: a fallback page touched by a commit inside the `after_days` window is marked touched, and a referrer those commits changed or added is re-read so a newly open referrer protects its pages. The batch is still re-validated against the new head (page presence and blob, goal status, protection, archive collisions) before the commit is rebuilt on the new head. Task: b0f34337-811d-4098-8b47-0b9ede4d22f3

## v0.13.2

- chore: update github.com/bborbe/boltkv to v1.18.4, github.com/bborbe/errors to v1.7.5, github.com/bborbe/run to v1.13.3, github.com/bborbe/validation to v1.5.16, github.com/onsi/ginkgo/v2 to v2.41.1, github.com/onsi/gomega to v1.47.7

## v0.13.1

- fix: the archive cleanup eligibility walk reads candidate page blobs in `git cat-file --batch` chunks of 512 and keeps only the frontmatter fields the rules use (`status`, `lock_id`, `lock_valid_until`, `recurring`, `goals`, `completed_date`) instead of holding every page's content and parsed frontmatter map in memory; the open-referrer scan reads its blobs in the same bounded chunks. Task: cc67ec85-726f-4aae-a188-410b8cd748f5

## v0.13.0

- feat: list add/remove operations cover every link list per page type — task `themes`, `objectives` and remove-only `topics`; goal `themes` and `objectives`; topic `themes`; objective `themes` — with a per-page-type allowed-field table whose unknown-field error names the allowed fields, domain accessors for the new fields that delete the key when emptied, and refusals for adding or setting a non-empty `topics` on a task pointing at linking the goal to the topic instead.
- fix: `set` refuses a non-empty value on a populated `themes`, `objectives` or `topics` list (naming `add` and `remove`) across task, goal, topic and objective, with no `--force` bypass; setting an absent or empty field, clearing with `""`, and the `blocked_by`, `tags` and `goals` contracts are unchanged, and removing the last list entry deletes the key.

## v0.12.0

- fix: `CountOperatorPrompts` now counts the operator's `queued_command` attachments — a message typed while a session is working is recorded as `type: "attachment"` with `attachment.type: "queued_command"`, `origin.kind: "human"`, `humanTurn: true`, not as a `type: "user"` row — with the same noise and command rules, and counts a queued message recorded both as an attachment and as a nearby user row (within 5 minutes) once. Also excludes two false counted rows: command output on a modern row (`<local-command-stdout>` and `<bash-stdout>` moved to the always-noise list) and the machine-written `FIRST STEP — readiness gate` template. Adds `CountOperatorPromptsBySession`, which returns one count per session and reports a missing transcript as `Missing: true` instead of 0. Measured on 2026-12-30 (the 64 sessions of tasks finished that day): the v0.11.1 filter counted 66, of which 2 were false rows, and missed 29 human `queued_command` prompts; the new filter counts 93. The v0.11.1 note's "manual count of 66" repeated the filter's own rules and is superseded.

## v0.11.1

- fix: `CountOperatorPrompts` no longer counts the housekeeping commands `/vault-cli:prepare-compact`, `/compact`, `/vault-cli:post-compact` and `/reload-plugins`, whoever sent them (operator decision 2026-12-31): the compaction trio attention-controller types after one click on a card and the plugin reload the operator or the supervisor sends are housekeeping, not steering. Both transcript shapes are excluded: a slash-command row naming one of them in its `<command-name>` tag (with and without `turnOrigin`) and a legacy row whose whole text is the bare command. Other commands (`/unblock`, `/ask`, `/effort`, `/vault-cli:work-on-task`, the operator-typed arm commands) and plain sentences that mention a command as text still count. Measured on 2026-12-30 (the 64 sessions of tasks finished that day): 26 of the 92 prompts the v0.10.6 filter counted were these commands, and the new filter counts 66 against a manual count of 66 from the raw transcripts.

## v0.11.0

- fix: archive cleanup caps how many pages without `completed_date` one run resolves from the git history (`FallbackMaxPagesPerRun`, default 60 in vault-cli via `--max-fallback-pages-per-run`): the exact history walk runs in chunks of 20 literal pathspecs, starts no new chunk after 25 minutes, and the fallback pages not reached — or left by the cap — are counted in the log as `archive fallback deferred to a later run` (unresolved ones as `archive fallback finish unresolved`). The fallback pages are picked with a time-based rotation (the window advances by the cap every hour) and no stored state, so a page that stays live because it is too young or unresolvable does not hold the same slots every run. Right before the move the selected fallback pages (at most the cap) are checked with one `git log --full-history --since=<after_days> --name-only` over their literal pathspecs: a page touched inside the window — also when the content came back to the same blob and on a merged side branch — is dropped from this run and counted as `archive fallback touched in window`. Removes the window diff added in v0.10.5.

## v0.10.6

- fix: `CountOperatorPrompts` no longer counts the messages a machine puts into a pane: `Fleet wake`, `attention gate:`, `attention cleared:`, `PARK NOW`, `Parked gate wake:` and `[manager-first]` rows — all carrying turnOrigin "human" and promptSource "typed"/"queued", identical to a typed prompt — and the supervisor round commands `/supervisor:topic-drive`, `/supervisor:goal-drive`, `/supervisor:fleet-drive` and `/supervisor:worker-drive` typed into a manager's pane by the detached sweep gate. Also excluded: the `[Request interrupted by user for tool use]` and `<bash-stdout>` legacy noise rows, and a compact summary row (`isCompactSummary: true`) even when it carries turnOrigin "human". Measured on the 2026-12-31 sample, the W52 count included 60 round commands, 41 fleet wakes, 19 PARK NOW and 1 attention gate line the operator did not type, and the 2026-12-30 day count included 6 `[manager-first]`, 8 `attention gate:`, 1 `Parked gate wake:`, 2 `Fleet wake`, 1 round command, 1 `[Request interrupted by user for tool use]` and 1 compact summary row. The scheduled-wakeup shape of the round commands was already excluded by its turnOrigin "scheduled"; the operator-typed arm commands (`/supervisor:goal-loop` and siblings) stay counted.

## v0.10.5

- fix: archive cleanup settles age eligibility for pages without `completed_date` with a window diff instead of walking the whole history: the newest commit before `now - after_days` is found by commit date (`git rev-list -1 --before`), one tree diff against head (`git diff --name-only -z --no-renames`) lists the pages touched inside the window — those wait, every other page finished before the window — and the exact finish date is resolved from history only for the pages this run selects, in batches of at most 20 literal pathspecs; a fallback page whose finish cannot be resolved, or whose resolved finish is not older than `after_days` (a page reopened and completed again with the same bytes), stays live. A page edited after it finished therefore waits until its edit leaves the window. On the 43k-page vault the window read takes 0.04 s instead of 366 s for `git log --since --name-only` over the 56k commits of the last 7 days. Adds one `archive phase` log line with the duration of each phase (`prepare`, `fetch`, `snapshot`, `evaluate`).

## v0.10.4

- fix: `log move` moves every dated line inside a `# Progress` section — any top-level bullet or level-2 heading starting with an ISO date, without the separator rules (`- 2026-11-22 00:15+01:00 — …`, `- 2026-12-23T11:40+01:00 (…`, `- 2026-12-06, …`, `- 2026-12-14 14:1x, …`, `- 2026-10-18 Necessity: …`, `## 2026-10-19`, `## 2026-11-27 13:10`, `## 2026-09-23 CEST — …`). Outside `# Progress` the stray-bullet rule stays strict.

## v0.10.3

- docs: the task writing guide, task format and worked example put the dated log of work done in the task's log file (`logs/tasks/<task name> Log.md`) written with `vault-cli log append`; the task page carries no `# Progress` section and keeps the `Log:` link line that command adds.

## v0.10.2

- fix: `log move` finds two more dated-entry forms real pages carry: a stray top-level dated bullet in any section after `# Progress` — the entry is the dated bullet line plus the lines that follow while they are blank or indented; it ends at the first non-blank line at column 0 (a link, a label, a paragraph or a heading, which all stay on the page) — and bold text directly after the date or time (`- 2026-11-29 **…**`). A page with no `# Progress` section and sections before `# Progress` are still left alone. Before: 23 dated entries on five open pages stayed behind.

## v0.10.1

- fix: the dated-entry parser accepts the attribution forms real pages carry: an optional parenthetical attribution between the date/time and the separator (`- 2026-01-01 14:16 (manager 6da09b05): …`, `- 2026-01-01 (manager 6da09b05): …`), times without seconds (`THH:MMZ`), an optional zone word (`local`, `UTC`, `CET`, `manager`), fuzzy and approximate minutes (`22:0x`, `~23:00`), a `YYYY-MM-DD/DD` date range, and a `. ` separator. A bare space is still not a separator, so `- 2026-06-15 Renew domain` stays on the page. Before: 732 of 2,194 dated bullets on open topic and goal pages were not recognised, so `log move` left them on the page and exited 0.

## v0.10.0

- feat: `LogMoveOperation.Execute` accepts page names to move only those pages; a requested name that matches no page in an enabled folder returns an error and moves nothing, and an explicitly named page moves whatever its status. Without page names only open pages move — a page whose status is `completed` or `aborted` is skipped and reported with reason `closed`.

## v0.9.0

- feat: add the shared page log path, dated entry parser and formatter, log link helper and append operation for topic, goal and task pages.
- feat: add `LogTailOperation` to return the newest dated entries of a page log by reading only the last 256 KiB of the file.
- feat: add the log config block (`log.move.topics`, `log.move.goals`, `log.move.tasks`) and the log move operation that moves dated entries from a page's `# Progress` section into its log file, writing the log before the page, skipping changed or unparseable pages, reporting every skip and supporting a dry run.

## v0.8.0

- feat: completing a topic stamps `completed: "<date>"` in the same write as the status, as completing a goal already does, on both the direct close and the goal cascade; an already completed topic keeps its date. `ops.NewTopicCompleteOperation` now takes a `libtime.CurrentDateTime`.

## v0.7.2

- fix: the archive history walk passes the resolved paths as literal pathspecs only when there are few of them (at most 20); above that it passes the literal tasks directory, because a per-path pathspec list of thousands makes `git log` slower than the directory walk.

## v0.7.1

- fix: archive cleanup retry after a rejected push reuses the fallback finish times resolved before the first push and walks the history only for the pages whose blob changed, reading the history through a literal pathspec so a page name with glob characters resolves, so the fetch→push window is seconds instead of minutes.

## v0.7.0

- feat: fail the test suite when the dependency graph contains a `kafka`, `cqrs` or `notification` package — a root-package Go test runs `go list -deps -test ./...` and rejects any matching package path.

## v0.6.0

- feat: **archive-aware task listing, `task check-name` and goal task-link sync:** `ListOperation` lists archived non-terminal pages with their archived path, `task check-name` checks the archive table, and `goal_task_link_sync` reads archived pages for goal task counts (moved from `bborbe/vault-cli` `feat/archive-cleanup`, code and tests).
- feat: **archive-aware page storage and index:** `storage.PageStorage.ListArchivedPages` lists the pages under `<tasks_dir>/archive/YYYY/MM/DD/`, `storage` reads/writes a task page's archive path (`TaskStorage.WriteTask` now takes the vault path and decides from the status being written whether an archived page moves back to its live path — non-terminal status moves back, completed or aborted stays in place), and `pkg/index` exposes the archive table seams used by the archive-aware list and cleanup code (moved from `bborbe/vault-cli` `feat/archive-cleanup`, code and tests).

## v0.5.0

- feat: **archive cleanup runner:** `pkg/ops.ArchiveCleanupOperation` moves finished task pages under `<tasks_dir>/archive/YYYY/MM/DD/` after `after_days`, skipping pages with a live lock (re-checked after a rejected push), recurring pages and pages whose goals are unfinished, with mocks and tests including the repeated-run idempotency test (moved from `bborbe/vault-cli` `feat/archive-cleanup`, code and tests).

## v0.4.0

- feat: add `pkg/storage`, `pkg/ops` and `pkg/index`, moved from `github.com/bborbe/vault-cli`, with their counterfeiter mocks regenerated in `mocks/` and the new `EscalationPublisher` mock; `Escalation` and the `EscalationPublisher` interface move here while `NewEscalationPublisher` and its Kafka, cqrs and notification imports stay in `vault-cli`.

## v0.3.1

- docs: move the vault-system writing guides from `bborbe/vault-cli` `docs/` into `docs/` — task, goal, objective, theme and vision writing, daily notes, park watches, session liveness, A2A default cluster, worker and manager launchers, baseline file — and link them from the README.

## v0.3.0

- feat: add the optional per-vault `archive` config block (`archive: {enabled, after_days}`): `Vault.Archive` is nil when the block is absent, so archiving is off unless a vault sets it; the loader refuses an enabled block whose `after_days` is below 1, naming `after_days`.

## v0.2.0

- feat: add the shared vault packages `pkg/domain`, `pkg/config` and `pkg/attention`, moved from `github.com/bborbe/vault-cli`, with the two config counterfeiter mocks regenerated in `mocks/`.
- fix: `TopicFrontmatter.SetField` handles `tags` like the other frontmatter types — stores a list and clears the key on an empty value.
- fix: `ThemeFrontmatter.SetStatus` takes a `context.Context` and validates with it instead of `context.Background()`.
- fix: thread `context.Context` through `SetStatus` (goal, objective, task, vision) and `TaskFrontmatter.SetLastCompleted`; the context-less accessors (`GetTime`, `Completed`, `coerceMetricsTime`) use `context.TODO()` instead of `context.Background()`.
- feat: generate the `A2ADefaultClusterWriter` counterfeiter mock in `mocks/a2a-default-cluster-writer.go`.

## v0.1.0

- feat: initial vault library module
