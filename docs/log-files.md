# Log files

A page's log file holds the dated entries of its `# Progress` section. The log
lives outside the planning folders — under `logs/` in the vault — so vault-cli,
vault-api and semantic search list no log file as a task, goal or topic.

## Where a log file lives

Each page type has its own fixed log folder under the vault root:

| Page type | Log path |
|---|---|
| Topic | `<vault>/logs/topics/<Page Name> Log.md` |
| Goal | `<vault>/logs/goals/<Page Name> Log.md` |
| Task | `<vault>/logs/tasks/<Page Name> Log.md` |

The folder names `topics`, `goals` and `tasks` are fixed per page type and are
independent of the configured `topics_dir` / `goals_dir` / `tasks_dir`. The page
name is the page filename without `.md`. A page name containing `/` or `..` is
refused.

A newly created log file starts with the frontmatter:

```markdown
---
page_type: log
---
```

The log is appended to, never truncated. Every entry is written in one locked
write, so concurrent appends do not interleave.

## Entry format

An entry is a dated top-level bullet or a dated level-2 heading, kept
unchanged from the page:

```markdown
- 2026-01-01: colon-separated text
- 2026-01-01 — em-dash-separated text
- 2026-01-01 09:15 — bullet with a time
- 2026-01-01 09:15–10:45 — bullet with a time range
- 2026-01-01T09:15:30Z — ISO timestamp
- 2026-01-01T09:15+01:00 — ISO timestamp with offset
- 2026-01-01 14:16 (manager 6da09b05): bullet with an attribution
- 2026-01-01 (manager 6da09b05): attribution without a time
- 2026-01-01T14:16Z (goal manager, **SC7(a) ticked**). period-separated text
- 2026-01-01 13:20 local (goal manager `49b471f1`) — time-zone word
- 2026-01-01 22:0x — fuzzy minute
- 2026-01-01/02 — date range
## 2026-01-01 09:15 — heading entry
```

The separator after the date, time and optional attribution is `:`, an em dash
(U+2014, `—`) between two spaces, or a period and a space — never a bare space,
so an ordinary planning bullet like `- 2026-06-15 Renew domain` is not a log
entry. A time may be
`HH:MM`, `HH:MM–HH:MM`, `~HH:MM`, a fuzzy `HH:Mx` minute, or
`THH:MM[:SS][Z|±HH:MM]`, followed by an optional zone word (`local`, `UTC`,
`CET`, `manager`). An optional parenthetical attribution — `(manager 6da09b05)`,
`(goal manager, session `476751ff`)` — may sit between the time and the
separator; its body may carry parentheses of its own (`SC7(a)`), and the
closing parenthesis is the one followed by the separator. The time range in a
bullet uses an en dash (U+2013, `–`) between the two times. A dated heading
entry runs to the next heading; a dated bullet entry runs to the next top-level
list item or heading, so a heading line ends a bullet entry.

## Config block

The move is optional per vault and switched on per page type:

```yaml
vaults:
  main:
    name: main
    path: /vault/main
    log:
      move:
        topics: true
        goals: true
        tasks: true
```

An absent `log` block (or an absent `move` key) leaves every page type off and
behaves exactly as before. No validation runs at load time. Roll the move out
one page type at a time by switching on only that page type's flag.

## The move operation

The move takes the dated entries written in a page's `# Progress` section and
moves them, unchanged, into the page's log file. It runs on an explicit command,
never on a schedule or watcher.

A top-level dated bullet in any section **after** `# Progress` (for example a
stray entry appended under `# Related`) is also a dated entry and moves the same
way. In those sections an entry is the dated bullet line plus the lines that
follow it while they are blank or indented; it ends at the first non-blank line
at column 0 — a link (`- [[Some Link]]`), a label (`**Theme:** [[X]]`), a
paragraph or a heading — which stays on the page. Blank lines at the end belong
to the page, not to the entry. Sections before `# Progress` are not read, and a
page with no `# Progress` section is left unchanged.

Safety rules:

- **Log written first.** An entry is appended to the log file before it is
  removed from the page. If the page write fails, the entry exists in both the
  log file and the page.
- **Changed page skipped.** The page is re-read before the log write. If its
  bytes changed since the first read, the page is skipped with reason `changed`
  and neither the log nor the page is written.
- **Unparseable page skipped.** A page whose frontmatter cannot be parsed is
  skipped with reason `parse: <cause>`.
- **Refused path skipped.** A page whose log path is refused is skipped with
  reason `path: <cause>`.
- **Every skip is reported.** Each skipped page is reported with its name and
  reason.
- **Dry run writes nothing.** A dry run writes no file and reports every entry
  it would move.
- **No dated entry means no change.** A page whose `# Progress` section and the
  sections after it hold no dated entry — or that has no `# Progress` section —
  is left byte-identical and gets no log file.
- **Only the moved entries change.** Every byte outside the moved entries is
  preserved: frontmatter, the `Tags:` line, `# Status Summary` and the other
  sections. The page gets its `Log: [[<Page Name> Log]]` link line when missing,
  inserted below the `Tags:` line or directly after the frontmatter.
