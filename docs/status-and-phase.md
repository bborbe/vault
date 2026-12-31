# Status and phase

A task has two independent lifecycle fields. `status` records where the task stands in the work lifecycle; `phase` records where it stands in the approval and planning lifecycle. A task can be `in_progress` while it is still at `phase: todo`, waiting in the approval inbox.

## Status values

The canonical status values are defined in `AvailableTaskStatuses` in `pkg/domain` (revision `d1140ca7`):

| Value | Meaning |
|---|---|
| `next` | Defined and queued, not yet started. |
| `in_progress` | Actively being worked on. |
| `backlog` | Not committed yet; potential future work. |
| `completed` | The task is finished; every success criterion is met. |
| `hold` | Paused. The operator sets it; an agent never writes it. |
| `aborted` | Cancelled without completion; requires `aborted_reason` and `gate_successor`. |

`todo` is a legacy alias for `next` on read. It is accepted but never written.

## Phase values

The canonical phase values are defined in `AvailableTaskPhases` in `pkg/domain` (revision `d1140ca7`):

| Value | Meaning |
|---|---|
| `todo` | The operator's approval inbox — filed, not yet approved. |
| `planning` | Success criteria and subtasks are being sharpened against the goal. |
| `execution` | The work is being done. |
| `ai_review` | Output is ready for automated review. |
| `human_review` | Output is ready for the operator's verdict. |
| `done` | Terminal; written with a terminal status. |

`in_progress` is a legacy alias for `execution` on read. It is accepted but never written.

## Lifecycle

Status moves through the vault commands: a task starts at `next` (or `backlog`), enters `in_progress` when work starts, and ends at `completed` or `aborted`. `hold` is operator-only.

Phase moves through the lifecycle commands:

| From → to | Command |
|---|---|
| `todo → planning` | `vault-cli task approve` (records `approved_by` and `approved_at`), or `vault-cli task work-on` on an operator-flagged `todo` task |
| `planning → execution` | `/vault-cli:execute-task` — the only command that flips this boundary |
| `execution → ai_review` / `human_review` | agent-driven, or `vault-cli task request-review` when only the operator's verdict remains |
| `human_review → done` | `/vault-cli:complete-task` |

Phase changes only through the lifecycle commands; never set `phase` directly.

## Approval and the flag

`flag: true` set by the operator is the approval. `flag_set_by` and `flag_set_at` record who set the flag and when, in the same write. A flag set by an agent is not an approval. `approved_by` and `approved_at` are written by `vault-cli task approve`; a flag write does not write them.

When `vault-cli task approve` is called from inside a Claude Code session (`CLAUDE_CODE_SESSION_ID` or `CLAUDECODE` set), it refuses the approval unless the task page's `# Check` section carries a dated premise record with evidence and a dated duplicate-search record with no open or recently finished hit; the refusal names the missing record and nothing is written. Approval from outside a Claude session (vault-ui, vault-api, a terminal) is unchanged. See [`task-writing.md`](task-writing.md) § The check before approval.

## Dependencies and dates

`blocked_by` is a YAML list of task names; the task is blocked while any named blocker is not `completed`. Blocked state is derived — it is never written as `status: hold`.

`defer_date` is a hide-until visibility gate: the task is hidden until that date. Auto-start at the date happens only with `flag: true`. Any task carrying a calendar date (`planned_date`, `defer_date` or `due_date`) is a commitment, so its status is `in_progress` or terminal.
