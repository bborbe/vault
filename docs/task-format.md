# Task format

A task is a Markdown file in a vault's tasks folder that describes one operational work item — its outcome, its success criteria, its subtasks and its progress. This page describes the task file format: its YAML frontmatter, its body sections and a worked example.

## Frontmatter

The frontmatter is a YAML block between two `---` lines at the top of the file. Two groups of fields appear on task pages: the fields defined by the vault library's `pkg/domain` package (read at `github.com/bborbe/vault-cli` `pkg/domain` revision `d1140ca7`), and the fields defined by the vault conventions and the agent tools.

### Fields defined in `pkg/domain`

| Field | Meaning |
|---|---|
| `status` | Lifecycle state of the task: `next`, `in_progress`, `backlog`, `completed`, `hold` or `aborted`. `todo` is a legacy alias for `next` on read. |
| `phase` | Inner lifecycle of an in-progress task: `todo`, `planning`, `execution`, `ai_review`, `human_review` or `done`. `in_progress` is a legacy alias for `execution` on read. |
| `page_type` | Page kind marker; `task` for a task page. |
| `goals` | List of parent goal links (for example `[[Parent Goal]]`). |
| `priority` | Priority number: `1` (highest) to `3`. |
| `assignee` | Who holds the baton: empty is the unclaimed inbox, a person's name, or an agent name. |
| `task_identifier` | Generated UUID that identifies the task. |
| `flag` | Approval flag. `flag: true` set by the operator is the approval. |
| `running` | Whether a session should be alive on this page. |
| `blocked_by` | List of task names or links this task cannot start before. |
| `launcher` | Launcher script basename that a worker for this task opens with. |
| `recurring` | Recurrence cadence for a routine task (for example `weekly`). |
| `defer_date` | Hide-until date: the task is hidden from the board until this date. |
| `planned_date` | Planned date. |
| `due_date` | Due date. |
| `created_date` | Creation date. |
| `completed_date` | Completion date. |
| `last_completed` | Last completion marker. |
| `last_completed_date` | Last completion date. |
| `claude_session_id` | Session working this task. |
| `tags` | Frontmatter tag list. |
| `metrics_sessions` | List of `{session_id, started_at}` work-on run records. |
| `metrics_completed_at` | Completion timestamp. |
| `metrics_interaction_count` | Interaction count. |
| `metrics_operator_prompt_count` | Operator prompt count. |
| `metrics_cycles` | Cycle records. |

### Fields defined by vault conventions and the agent tools

| Field | Meaning |
|---|---|
| `category` | Domain category of the task (for example `tooling`). |
| `role` | Session role: `agent`, `human` or `manager`. |
| `mode` | Session mode: `headless` or `interactive`. |
| `trigger_count` | Number of times the task has been triggered. |
| `task_type` | Task type used for routing. |
| `stage` | Stage name the task runs in. |
| `max_triggers` | Cap on the trigger count. |
| `retry_count` | Retired retry counter — do not write it. |
| `previous_assignee` | Assignee recorded before the task was parked. |
| `last_auto_resume` | Timestamp of the last automatic resume. |
| `managed_by` | Manager that owns this subject. |
| `target` | Spawn target. |
| `created` | Creation date. |
| `shipping` | Opt-in marker that a shipping task opens in the permission mode it needs. |
| `approved_at` | Instant the task was approved (`vault-cli task approve`). |
| `approved_by` | Approver recorded with the approval. |
| `flag_set_by` | Who last set `flag`: `operator` means the operator set it. |
| `flag_set_at` | RFC3339 timestamp of that same flag write. |

## Body sections

After the frontmatter and a separator line, a task page carries these sections in this order:

1. `Tags: [[Task]]` — the task tag line, before the content separator.
2. **Summary** — the first paragraph after the separator: one or two sentences stating what the task produces.
3. `# Impact` — why the task matters; names the parent goal's success criterion when one exists.
4. `# Success Criteria` — binary checkbox outcomes: what is true when the task ships. Each criterion carries a `so that …` intent clause and `Class: hard invariant` (or `Class: optimization target` with a stopping rule).
5. `# Definition of Done` — closure steps: how the outcome is verified to have shipped. Required for shipping-class tasks.
6. `# Out of Scope` — concrete deferrals.
7. `# Tasks` — actionable subtask checkboxes; each names the criterion it closes.
8. `# Open Questions` — optional; each question is answered on the same line as `- <question> → **<answer>**`.
9. `# Related` — optional; sister tasks, docs and runbooks.
10. `# Check` — dated premise and duplicate-search records required when the task is approved from inside a Claude Code session (see [`task-writing.md`](task-writing.md) § The check before approval).

The dated log of work done is not on the page: it lives in the task's log file, `logs/tasks/<task name> Log.md`, written with `vault-cli log append "<task>" --vault "<vault>" --text "<what happened>"` (which adds the page's `Log: [[<task name> Log]]` link line below `Tags:`). Never append a dated entry to the page's `# Progress` section — see [`log-files.md`](log-files.md).

## Worked example

See [`example-task.md`](example-task.md) for a complete task file in this format.
