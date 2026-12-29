---
status: completed
approved: "2026-12-28T22:54:46Z"
generating: "2026-12-28T23:01:30Z"
prompted: "2026-12-28T23:47:38Z"
verifying: "2026-12-29T01:28:46Z"
completed: "2026-12-29T01:28:53Z"
branch: dark-factory/page-log-files
task: aaf5f7cc-0558-5eda-affd-84df5361f92f
---

## Summary

- Every topic, goal and task page gets its own log file at `<vault>/logs/<topics|goals|tasks>/<page name> Log.md`, and the page carries the wikilink `Log: [[<page name> Log]]`.
- The vault library gains four things: the log path and entry format, an append operation, a tail operation that reads the newest entries from the end of the file, and a move operation that moves dated entries written in a page's `# Progress` section into its log file.
- The move is off by default and is switched on per page type in the vault config: `log.move.topics`, `log.move.goals`, `log.move.tasks`.
- The move writes the log file first, skips a page that changed since it was read, skips a page it cannot parse, and reports every skip.
- Reading the newest entries reads only the end of the file: at most 256 KiB for the newest 20 entries of a 50 MB log.

## Problem

Topic, goal and task pages absorb the log entries written onto them. Measured 2026-12-28 in `private-personal`: `23 Topics/Fleet Services Have One Owner Each.md` is 802,694 bytes with 485 round entries taking 730,812 bytes (91 %); the page's actual content is about 7 KB. `23 Topics/Development Pipeline Throughput.md` is 727,573 bytes with 164 dated entries. Across the vault, 44–52 % of all bytes sit in `# Progress` sections (topics 3.7 MB, goals 17.9 MB, tasks 266 MB).

The operator decided on 2026-12-28: every log entry of a topic, goal or task goes to that page's own log file; the page holds the plan, a short current status and a link to the log.

The vault library has no log path, no append, no tail and no move. Without one shared implementation every caller would invent its own file name and entry format, and the check that moves entries written straight to a page could not exist.

The dated entries already on disk come in several forms (measured 2026-12-28): `- YYYY-MM-DD: text` (28,427 in `25 Tasks`, 405 in `24 Goals`), `- YYYY-MM-DD — text` (19,027 in `25 Tasks`, 530 in `24 Goals`), `- YYYY-MM-DD HH:MM — text` and `- YYYY-MM-DDT... — text` (time-stamped bullets), and `## YYYY-MM-DD HH:MM — text` level-2 headings (846 across the two oversized topic pages, 28 dated bullets across all topics). The move must recognise these forms or it would skip most real entries.

## Goal

- One log file location and one entry format: `logs/<topics|goals|tasks>/<page name> Log.md`, entries as dated top-level bullets or dated level-2 headings, the page carrying `Log: [[<page name> Log]]`.
- The append operation adds one entry to the end of a page's log file and leaves the page's log link; two appends at the same time both land.
- The tail operation returns the newest N entries by reading only the end of the log file.
- The move operation moves dated entries written in a page's `# Progress` section, unchanged, into the log file — off unless the page type is switched on, writing the log file first, skipping a page that changed since it was read and a page it cannot parse, and reporting each skip; a dry run reports without writing.

## Non-goals

- Changing what managers, workers or the stuck-session check do; those are separate tasks.
- Moving the existing round entries of the two oversized topic pages.
- Cutting `# Status Summary` or `# Current Work` content.
- The `vault-cli log` commands and their output formatting: `bborbe/vault-cli` wraps these operations in a separate change.
- A daemon, schedule or watcher that runs the move: it is an explicit command.

## Assumptions

- The page folders come from the vault config (`topics_dir` / `goals_dir` / `tasks_dir`, `Vault.GetTopicsDir()` etc.), while the log folder names are fixed `topics`, `goals`, `tasks` under `<vault>/logs/`.
- Every planning page has a `Tags:` line directly after its frontmatter (`docs/goals-and-topics.md`) and a `# Progress` section when it carries dated entries (`docs/task-format.md`).
- The log folder sits outside the planning folders, so vault-cli, vault-api and semantic search list no log file as a task, goal or topic (measured 2026-12-28 with a probe `logs/tasks/Probe Log.md`: `vault-cli task list` → 0 hits, `vault-api /api/v1/tasks` → 0 hits, semantic search returns it as a plain note path).
- The rollout switches each page type on separately (topics and goals first, tasks last), which is why `log.move` carries one boolean per page type.
- The date of a new entry is the injected clock's local date (`libtime.CurrentDateTimeGetter`), as `pkg/ops` does elsewhere.

## Acceptance Criteria

- [ ] **AC1 — Log path per page type.** The log path for a topic, a goal and a task is `<vault>/logs/topics/<page name> Log.md`, `<vault>/logs/goals/<page name> Log.md` and `<vault>/logs/tasks/<page name> Log.md`; a page name containing `/` or `..` is refused with an error and no file is created. — evidence: `go test ./pkg/ops -run TestSuite -ginkgo.focus="Log " -ginkgo.v` exits 0 and lists the named case; the test asserts the three path strings and that the refused path does not exist (`os.Stat` returns not-exist).
- [ ] **AC2 — Append writes the entry and the link.** An append writes `- <YYYY-MM-DD> — <text>` at the end of the log file, creates the file with the frontmatter `page_type: log` when it is missing, leaves the earlier bytes of the log file unchanged, indents continuation lines of a multi-line text by two spaces, and adds `Log: [[<page name> Log]]` directly below the page's `Tags:` line when the page has none (and adds no second line when it is already there). — evidence: the same `go test` invocation exits 0 and lists the named case; the test asserts the exact log file bytes and the exact page bytes before and after.
- [ ] **AC3 — Two simultaneous appends both land.** Two append operations started at the same time against the same log file leave both entries in the file and exactly two entries. — evidence: the same `go test` invocation exits 0 and lists the named case; the test asserts the log file has exactly two entry lines and contains both texts.
- [ ] **AC4 — Tail reads only the end of the file.** A generated 50 MB log with dated entries, asked for its newest 20 entries, returns exactly those 20 in order while counting at most 256 KiB read from the file; a version that reads the whole file fails the count assertion; a log whose 256 KiB window cuts an entry in half returns no partial entry; a missing log file returns an empty list and no error. — evidence: the same `go test` invocation exits 0 and lists the named case; the test wraps the reader in a byte counter and asserts `count <= 262144`, the 20 returned entries, no entry cut at the window start, and an empty result for a missing path.
- [ ] **AC5 — Move catches a stray entry and leaves a status edit alone.** A page whose `# Progress` holds one dated entry loses exactly that entry and the log file gains it unchanged; a page whose `# Status Summary` was edited and whose `# Progress` holds no dated entry is left byte-identical and no log file is created. — evidence: the same `go test` invocation exits 0 and lists both cases; the test asserts the page bytes before and after and that `os.Stat` of the second page's log file returns not-exist.
- [ ] **AC6 — Move recognises every dated form on disk.** A `# Progress` section holding one `- YYYY-MM-DD: text` bullet, one `- YYYY-MM-DD — text` bullet, one `- YYYY-MM-DD HH:MM — text` bullet, one `- YYYY-MM-DD HH:MM–HH:MM — text` bullet, one `- YYYY-MM-DDTHH:MM:SSZ — text` bullet, one `- YYYY-MM-DDTHH:MM+01:00 — text` bullet and one `## YYYY-MM-DD HH:MM — text` heading entry moves all seven unchanged to the log file in page order and leaves no dated entry on the page; the page gains the `Log: [[<page name> Log]]` line when missing. — evidence: the same `go test` invocation exits 0 and lists the named case; the test asserts the seven entry texts appear in the log file in page order, the page holds no line starting with a date, and the link line is on the page.
- [ ] **AC7 — Move safety — four cases.** (a) The log file is written before the page is rewritten: a page write that fails leaves the entry in the log file. (b) A page whose bytes changed between the read and the write is skipped. (c) A page that cannot be parsed is skipped. (d) Every skip is reported with the page name and the reason. — evidence: the same `go test` invocation exits 0 and lists one named case per rule; (a) asserts the log file holds the entry after the forced page-write failure, (b) asserts the page is unchanged and the skip list names it, (c) asserts the skip reason, (d) asserts the returned skip list has one item per skipped page.
- [ ] **AC8 — Config switches per page type.** A vault config without a `log` block moves nothing; `log.move.topics: true` moves topic pages only, `log.move.goals: true` goal pages only, `log.move.tasks: true` task pages only. — evidence: `go test ./pkg/config ./pkg/ops -run TestSuite -ginkgo.focus="Log " -ginkgo.v` exits 0 and lists the named cases; the test asserts which log files exist and which do not after each flag combination.
- [ ] **AC9 — Dry run writes nothing and reports.** A move run with the dry-run flag writes no file and returns one report item per entry it would move, naming the page and the entry. — evidence: the same `go test` invocation exits 0 and lists the named case; the test asserts every file is byte-identical and the report item count equals the entry count.
- [ ] **AC10 — Precommit and changelog.** `make precommit` exits 0 and `CHANGELOG.md` carries an `## Unreleased` bullet describing the log operations. — evidence: exit code 0 and `awk '/^## /{sec=$0} /log/{print sec}' CHANGELOG.md | sort -u` prints `## Unreleased`.

## Verification

### Container-executable (runs inside the YOLO container at prompt time)

- `make precommit` — lint, format, tests, checks
- `go test ./pkg/ops -run TestSuite -ginkgo.focus="Log " -ginkgo.v` — lists the named log cases
- `go test ./pkg/config -run TestSuite -ginkgo.focus="Log " -ginkgo.v` — lists the config switch cases
- `awk '/^## /{sec=$0} /log/{print sec}' CHANGELOG.md` — prints `## Unreleased`

### Operator-executable (runs on the host after PR merge / release)

- `git -C ~/code/vault show origin/master:CHANGELOG.md | head -20` — the released section names the log operations

## Desired Behavior

1. **Log path.** Given a vault path, a page type (topic, goal, task) and a page name, the log path is `<vault>/logs/topics/<page name> Log.md`, `<vault>/logs/goals/<page name> Log.md` or `<vault>/logs/tasks/<page name> Log.md`. A page name containing `/` or `..` is refused with an error. The pages folder is the vault config's `topics_dir` / `goals_dir` / `tasks_dir` (the `Get*Dir` getters), not a hardcoded name.
2. **Entry format.** An entry is one of two shapes, both in the page's `# Progress` section and both recognised in a log file:
   - a **dated bullet entry**: a top-level list item line (`- `) whose text begins with an ISO date `YYYY-MM-DD`, optionally followed by a time (` HH:MM`, ` HH:MM–HH:MM`, `THH:MM:SSZ`, `THH:MM+01:00`), then a separator `:` or ` — ` (space, em dash, space), then the text; it runs to the next top-level list item, the next heading, or the end of the section or file;
   - a **dated heading entry**: a level-2 heading (`## `) whose text begins with an ISO date (optionally with a time), then a separator `:` or ` — `, then the text; it runs to the next level-2 heading, the next level-1 heading, or the end of the file.
3. **Append.** Appending takes an exclusive lock on the log file, opens it for append and writes the entry as one write (creating the file with `---\npage_type: log\n---\n\n` when it is missing), keeping all earlier bytes unchanged. A multi-line text becomes one bullet whose continuation lines are indented by two spaces. It then adds `Log: [[<page name> Log]]` to the page directly below the `Tags:` line when that line is missing (a page with no `Tags:` line gets the link line directly after the frontmatter's closing `---`). The entry's date is the injected clock's local date.
4. **Tail.** The newest N entries are read backwards from the end of the file in fixed chunks, reading at most 256 KiB in total. A partial entry at the start of the read window is dropped rather than returned. Entries are returned oldest to newest. A missing log file returns an empty list, not an error.
5. **Move.** For each switched-on page type the pages folder is read; every page whose `# Progress` section holds dated entries gets those entries appended unchanged to its log file in page order, then removed from the page, and the page gets the link line when missing. A page with no dated entry in `# Progress` is left byte-identical. The move takes a dry-run flag: with it, no file is written and the result lists every entry it would move with its page name and entry text.
6. **Config.** `log.move.topics`, `log.move.goals` and `log.move.tasks` are booleans on the per-vault config entry (`Vault.Log.Move`), defaulting to false; an absent `log` block means all three are off.

## Constraints

- The log file lives outside the planning folders; vault-cli, vault-api and semantic search list no log file as a task, goal or topic.
- Bytes outside the moved entries are not rewritten: the page keeps its frontmatter, its `Tags:` line, its `# Status Summary` and its other sections byte-identical.
- The move never deletes text: an entry is in the log file before it is removed from the page; if the page write fails after the log write, the entry exists in both.
- Append is atomic with respect to concurrent appends; no new third-party dependency (stdlib lock only).
- A dated entry cannot contain a heading line inside it: a heading line ends a bullet entry.
- The existing `pkg/ops` and `pkg/config` test suites stay green and `go test ./...` exits 0.
- The config `log` block is optional; a config without it behaves exactly as before.

## Failure Modes

| Trigger | Expected behavior | Detection | Recovery |
|---|---|---|---|
| Log directory missing | created on append | — | — |
| Log file write fails (permissions, disk full) | error returned; the page is not rewritten | non-zero exit, error text names the log path | free space or fix permissions, rerun |
| Page write fails after the log write | error reported; the entry stays in the log file and on the page | non-zero exit names the page | rerun the move; the duplicate log entry is the accepted cost; the page's `# Progress` no longer holds the entry after the rerun |
| Page changed since it was read | skipped and reported | skip list item with page name and reason `changed` | rerun the move; the skip list no longer names the page |
| Page cannot be parsed | skipped and reported | skip list item with page name and reason | fix the page, rerun; the skip list no longer names the page |
| Two appends at the same time | both entries written | — | — |
| Two moves at the same time | the second skips the page as changed | skip list item | rerun the second move |
| Process killed between the log write and the page write | entry exists in both | rerun finds the same entry on the page | rerun; the duplicate log entry is the accepted cost |
| Tail window holds fewer than N entries | returns the entries found in the 256 KiB window | returned count below N | ask for fewer entries |
| Log file missing on tail | empty result | empty list, exit 0 | — |
| Page without a `Tags:` line | the link line goes directly after the frontmatter's closing `---` | page diff | — |

## Security / Abuse Cases

- The command writes inside the vault path only; the log path is derived from the vault path, the page type and the page name, and a page name with `/` or `..` is refused.
- The log file is appended, never truncated; an entry is removed from a page only after the same text is in the log file.

## Suggested Decomposition

Prompts should be generated in this order — each row is a single prompt with a clear scope.

| # | Prompt focus | Covers DBs | Covers ACs | Depends on |
|---|---|---|---|---|
| 1 | Log path and entry-format helpers, append operation and page link | 1, 2, 3 | AC1, AC2, AC3 | — |
| 2 | Tail operation reading from the end of the file | 2, 4 | AC4 | prompt 1 |
| 3 | Per-vault `log` config block, move operation with the four safety rules, dry run and skip reporting | 5, 6 | AC5, AC6, AC7, AC8, AC9 | prompt 1 |
| 4 | Changelog bullet and precommit | — | AC10 | prompts 1–3 |

## Do-Nothing Option

Without the library operations the vault-cli commands cannot be written: every caller would invent its own log path and entry format, and the check that moves entries written straight to a page would have nothing to build on. The oversized topic pages keep growing with every manager round.
