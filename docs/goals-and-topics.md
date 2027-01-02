# Goals and topics

A goal is a larger outcome that a task contributes to; a topic is the cross-cutting domain container that groups goals. A task links its parent goal in its `goals:` field, and a goal links its topics in its `topics:` field.

## Goals

A goal is a deliverable that takes weeks to months and breaks down into at most eight tasks. Its filename is its title.

### Goal frontmatter

| Field | Meaning |
|---|---|
| `status` | Lifecycle state of the goal: `next`, `in_progress`, `backlog`, `completed`, `hold` or `aborted`. |
| `page_type` | Page kind marker; `goal` for a goal page. |
| `created` | The date the goal was created — the start of its cycle time. |
| `priority` | Priority number: `1` (highest) to `3`. |
| `category` | Domain category of the goal. |
| `timeline` | Optional date range for a tactical goal. |
| `objective` | Optional parent objective link. |
| `objectives` | Optional list of parent objective links. |
| `themes` | Optional list of parent theme links. |
| `topics` | List of topic names this goal belongs to. |
| `blocked_by` | List of goal names this goal cannot start before. |
| `binding` | Optional hard deadline or constraint gating the completion verdict. |
| `launcher` | Optional default launcher for this goal's tasks. |
| `claude_session_id` | Optional session serving this goal. |
| `claude_session_host` | Machine that created `claude_session_id`: a short host name or `k8s/<cluster>`. Absent means unknown. |
| `phase` | Approval and planning phase, the same vocabulary as a task's. |

### Goal sections

1. `Tags: [[Goal]]`
2. **Summary** — one or two sentences stating the outcome.
3. `# Impact` — strategic value and theme connection.
4. `# Status Summary` — Progress / Current / Next / Blockers.
5. `# Success Criteria` — binary checkbox outcomes; each carries an intent clause and an acceptance class.
6. `# Definition of Done` — closure steps that verify completion.
7. `# Non-goals` — concrete deferrals.
8. `# Tasks` — links to the tasks that close each criterion: `[[Task]] — closes SC<n>`.
9. `# Related` — themes, sister goals and docs.

## Topics

A topic is a domain container that groups goals. Its page carries `page_type: topic`.

### Topic frontmatter

| Field | Meaning |
|---|---|
| `status` | Lifecycle state of the topic: `next`, `in_progress`, `backlog`, `completed`, `hold` or `aborted`. |
| `page_type` | Page kind marker; `topic` for a topic page. |
| `phase` | Approval and planning phase, the same vocabulary as a task's. |
| `priority` | Priority number. |
| `themes` | Optional list of parent theme links. |
| `assignee` | Who holds the baton for the topic. |
| `running` | Whether a session should be alive on this page. |
| `claude_session_id` | Session serving this topic. |
| `claude_session_host` | Machine that created `claude_session_id`: a short host name or `k8s/<cluster>`. Absent means unknown. |
| `metrics_sessions` | List of `{session_id, started_at}` session records. |

### Topic sections

1. `Tags: [[Topic]]` plus the domain tag.
2. **Summary** — what the domain is and what it delivers.
3. `# Impact` — why the domain matters.
4. `# Status Summary` — the current reading and next step.
5. `# Success Criteria` — what the domain delivered.
6. `# Completion Gate` — the checklist (`G1…Gn`) that says when the topic may close.
7. `## Goals` — the topic's member goals.
8. `# Related` — related guides and docs.

### How goals and topics connect

Membership in a topic is granted either by listing it in the goal's `topics:` field or by appearing under the topic page's `## Goals` section. Completing a goal attempts to close each topic it belongs to when the topic's completion gate is met. A topic does no work itself: its goals are the work.
