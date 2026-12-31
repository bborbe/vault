---
status: completed
summary: 'Added a Claude-session premise-and-duplicate check to TaskApproveOperation.Execute with the # Check record parser, refusal messages, tests, and docs/changelog updates.'
execution_id: vault-premise-check-exec-004-premise-check-on-approval
dark-factory-version: v0.201.8
created: "2026-12-31T01:30:00Z"
queued: "2026-12-31T00:23:35Z"
started: "2026-12-31T01:06:55Z"
completed: "2026-12-31T01:21:32Z"
---

# Premise and duplicate check on the agent's task approval

<summary>
- Approving a task from inside a Claude Code session is refused when the task page carries no recorded check, and the refusal names the missing record
- The check is two dated records in a `# Check` section of the task page: a premise record (the task's main factual claim with the command and its output, or a source path and line) and a duplicate-search record (the search over open tasks and tasks finished in the last 30 days, with its hits)
- A premise record without the command and its output (or a source path and line) is refused, naming what is missing
- A duplicate-search record whose hits name an open task, or a task finished within the last 30 days, is refused, naming the duplicate
- The check decides by the caller, not by `approved_by`: it applies only when the call runs inside a Claude Code session (`CLAUDE_CODE_SESSION_ID` or `CLAUDECODE` set) — vault-ui's approve button, vault-api, a terminal and the operator flag path are never checked
- With both records in place the approval goes through exactly as before
</summary>

<objective>
Add a premise-and-duplicate check to `TaskApproveOperation.Execute` in `pkg/ops/task_approve.go`: when the call is made inside a Claude Code session (env `CLAUDE_CODE_SESSION_ID` or `CLAUDECODE` set), refuse the approval unless the task page's `# Check` section carries a dated premise record with evidence (a command and its output, or a source path and line) and a dated duplicate-search record whose hits name no open task and no task finished within the last 30 days; name the missing record in the refusal. Outside a Claude session the approval is unchanged.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.
Read `docs/task-writing.md` — the task page structure; add the `# Check` section there.
Read `pkg/ops/task_approve.go` — `taskApproveOperation.Execute`: the inbox guard is `isInboxPhase(phase, task.Status())`; `hasApprovalRecord(task)` branches to `advanceApprovedTask`; `resolveOwner` then the single `o.write`. The check goes after the `hasApprovalRecord` early return and before `resolveOwner`.
Read `pkg/ops/task_approve_test.go` — the Ginkgo v2 / Gomega `Describe("TaskApproveOperation")` block, `mocks.Storage`, `seedTask` (it seeds `domain.Content("")` — extend it or add a helper to pass the task body), `libtime.NewCurrentDateTime()` pinned with `libtimetest.ParseDateTime`. Also read `pkg/ops/write_task_caller_table_test.go` — its `WriteTask archived status rule across callers` block has an approve entry (line ~148) that seeds a body with no `# Check`.
Read `pkg/domain/task_frontmatter.go` — `Status()`, `Phase()`, `CompletedDate() *libtime.DateOrDateTime` (`.Time()` gives `time.Time`), and the status constants `domain.TaskStatusCompleted` / `domain.TaskStatusAborted`.
Read `pkg/storage/storage.go` — `TaskStorage.ListTasks(ctx, vaultPath) ([]*domain.Task, error)`; the mock is `mocks.Storage` (`ListTasksReturns`).
Read `pkg/ops/show.go` (or `pkg/ops/list.go`) for how a task's name is read (`task.Name`, the filename without `.md`).
Read `pkg/ops/closure_gate.go` — `frontmatterBody(doc)` returns the body after the frontmatter and `findSection(body, heading)` returns the lines of the first level-1 heading with the exact text, up to the next level-1 heading or end of body; reuse them for the `# Check` section instead of writing a new parser.
Read `docs/development-patterns.md` if present for the ops-layer conventions; error handling is `github.com/bborbe/errors` with `ctx` wrapping.
</context>

<requirements>
1. Caller detection: add `callerIsClaudeSession() bool` in `pkg/ops/task_approve.go` (or a sibling file in `pkg/ops`), returning true when `os.Getenv("CLAUDE_CODE_SESSION_ID") != ""` or `os.Getenv("CLAUDECODE") != ""`. Do not read `approved_by` — the check is by caller, not by approver.
2. Where: in `taskApproveOperation.Execute`, after the `hasApprovalRecord(task)` early return and before `resolveOwner`, run the check only when `callerIsClaudeSession()` is true. The `advanceApprovedTask` path (a row that already carries an approval record) and `pkg/ops/workon.go` (the operator flag path) are NOT changed.
3. The `# Check` section: the task body (the markdown after the frontmatter) may carry a level-1 heading whose trimmed line is exactly `# Check`; its content runs to the next line starting with `# ` (a level-1 heading) or the end of the body. A line in that section is a **record** when it matches, after trimming: `- ` + an ISO date `YYYY-MM-DD` + ` — ` (space, em dash U+2014, space; accept ` - ` too) + a kind + `: ` + body. The two kinds are `premise` and `duplicate search`.
4. Premise record grammar:
   - `- <date> — premise: <claim> — command: `<command>` — output: <output>` — the claim is non-empty, the command is a non-empty backticked span after `command:`, the output is non-empty text after `output:`.
   - or `- <date> — premise: <claim> — source: `<path>:<line>`` — the source is a non-empty backticked token matching `\S+:\d+` (a file path and a line number).
   - A premise record present without either evidence form is refused (see 6).
5. Duplicate-search record grammar:
   - `- <date> — duplicate search: <query> — hits: none` — the query is non-empty; `hits:` is followed by the word `none` (case-insensitive) when the search found nothing.
   - or `- <date> — duplicate search: <query> — hits: [[Task A]], [[Task B]]` — the hits are one or more `[[...]]` wikilinks.
   - A hits value that is neither `none` nor a list of `[[...]]` wikilinks is refused as malformed.
6. Refusals (all via `errors.Errorf(ctx, ...)` and returned as `MutationResult{Success: false, Error: err.Error()}, err` — nothing is written). Each message names what is missing:
   - no premise record: `refusing to approve %q: the page has no premise record — add a dated bullet to its # Check section: - YYYY-MM-DD — premise: <claim> — command: `<command>` — output: <output> (or source: `<path>:<line>`)`
   - premise record without evidence: `refusing to approve %q: the premise record carries no evidence — add the command and its output, or a source path and line (source: `<path>:<line>`)`
   - no duplicate-search record: `refusing to approve %q: the page has no duplicate-search record — add a dated bullet to its # Check section: - YYYY-MM-DD — duplicate search: <query> — hits: none`
   - malformed hits: `refusing to approve %q: the duplicate-search record's hits are neither none nor [[...]] wikilinks`
   - a hit names an open task: `refusing to approve %q: the duplicate search hits open task [[%s]] — the same work already exists`
   - a hit names a task finished within the last 30 days: `refusing to approve %q: the duplicate search hits [[%s]], finished %s — the same work already exists`
7. Duplicate resolution: call `o.taskStorage.ListTasks(ctx, vaultPath)` and index the tasks by `task.Name`. For each `[[Name]]` hit: skip a hit naming this task itself; if no task has that name, ignore it; if the task's `Status()` is `domain.TaskStatusCompleted` or `domain.TaskStatusAborted`, treat it as finished — refuse when `task.CompletedDate()` is non-nil and `now.Sub(completedDate.Time()) <= 30*24*time.Hour`, otherwise ignore; any other status is open — refuse. `now` is `now.Time()` from the `currentDateTime` already read in `Execute`.
8. Tests in `pkg/ops/task_approve_test.go` (Ginkgo v2 / Gomega, `mocks.Storage`, `os.Setenv` with restore in `BeforeEach`/`AfterEach`). Clear both env vars (`os.Unsetenv("CLAUDE_CODE_SESSION_ID")`, `os.Unsetenv("CLAUDECODE")`) in the `BeforeEach` of the `Describe("TaskApproveOperation")` block and restore their prior values in `AfterEach` — the container runs inside a Claude Code session where `CLAUDECODE` is set, so every existing approve spec and the approve entry in `pkg/ops/write_task_caller_table_test.go` (line 148) would otherwise be refused. Add the same clear/restore to the `WriteTask archived status rule across callers` `BeforeEach`, or give its approve entry a body carrying a valid `# Check` section:
   - with `CLAUDE_CODE_SESSION_ID` set (and also a case with only `CLAUDECODE` set):
     - a task with no `# Check` section is refused, the error names the premise record, and `WriteTask` is not called;
     - a task whose premise record has no command+output and no source path:line is refused, the error names the evidence;
     - a task with a valid premise record but no duplicate-search record is refused, the error names the duplicate-search record;
     - a task with a valid premise record (command+output) and `hits: none` is approved and written;
     - a task with a valid premise record by `source: <path>:<line>` and `hits: none` is approved and written;
     - a task whose hits name an open task (a `ListTasks` result with `status: in_progress`) is refused, the error names that task;
     - a task whose hits name a task with `status: completed` and `completed_date` within the last 30 days is refused;
     - a task whose hits name a task with `status: completed` and `completed_date` older than 30 days is approved;
     - a task whose `hits:` value is neither `none` nor `[[...]]` wikilinks is refused, the error names the malformed hits;
     - a task whose hits name a task with `status: aborted` and `completed_date` within the last 30 days is refused;
     - a task whose hits name the task being approved itself is skipped (approval proceeds);
     - the refusal applies for `--by operator` too (any `approved_by` value is refused).
   - with neither env var set: a task with no `# Check` section is approved exactly as before.
9. Update `docs/task-writing.md`: add a `## The check before approval` section describing the `# Check` section, the two dated record forms, and that an approval run inside a Claude Code session is refused without them. Also add `# Check` to the body-section list in `docs/task-format.md`, and note the Claude-session refusal where `docs/status-and-phase.md` describes the `vault-cli task approve` contract.
10. Add a `## Unreleased` entry to `CHANGELOG.md` (create the section above the top released section if absent), as one `- feat: …` bullet in the file's existing style.
11. Run `make test` until green, then `make precommit` once at the end.
</requirements>

<constraints>
- Do NOT change the approval write for callers outside a Claude Code session: vault-ui's approve button, vault-api, `vault-cli task approve` from a terminal, and the operator flag path (`pkg/ops/workon.go`) must behave exactly as before.
- Do NOT gate on `approved_by` — it defaults to `operator`, so it is not evidence of the caller.
- Do NOT change the `advanceApprovedTask` path (a row that already carries an approval record is advanced, not re-approved).
- Goal and topic approval (`pkg/ops/goal_approve.go`, `pkg/ops/topic_approve.go`) are out of scope — this check applies to task approval only.
- Error handling: `github.com/bborbe/errors` wrapping with `ctx`; never `fmt.Errorf`, never `context.Background()` in `pkg/`.
- Do NOT commit — dark-factory handles git.
- Existing tests must still pass.
</constraints>

<verification>
Run `make precommit` — must pass.
Run `grep -rn "callerIsClaudeSession" pkg/ops/` — the helper is defined and called.
Run `grep -rn "duplicate search" pkg/ops/` — the record parser is present.
Run `grep -c '^## Unreleased$' CHANGELOG.md` — must print `1`.
</verification>
