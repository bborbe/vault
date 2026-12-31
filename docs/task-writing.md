---
tags:
  - guide
  - task
---

A task is an operational work item that takes 1-7 days, contributes to a parent goal, and has a binary done/not-done outcome. It states *what* will be true when done plus the *concrete steps* to get there.

## TL;DR

- **Use for**: operational work, 1-7 days, binary done/not-done
- **Create**: `/vault-cli:create-task "<title>"`
- **Audit**: `/vault-cli:audit-task "<title>"`
- **Sections**: Summary → Impact → Success Criteria → [DoD] → **Out of Scope** → Tasks (the dated log lives in the task's log file, not on the page)
- **Forcing functions**: parent goal linked when one exists; Out-of-Scope enumerated; criteria binary

## Goal

Produce a task page that is atomic, binary-completable, parent-goal-linked, and auditable by `task-auditor` without ambiguity.

## When to Write a Task

| Situation | Task? |
|-----------|------|
| Operational obligation (SHOULD do), 1-7 days | Yes |
| Concrete change with clear completion | Yes |
| Contributes to a parent goal's success criterion | Yes |
| Personal ambition, weeks-to-months effort | No — write a goal |
| Multi-task umbrella outcome | No — write a goal |
| Recurring routine (daily/weekly) | Yes, but use `recurring:` frontmatter |
| Code change inside an active goal | Yes; consider whether a dark-factory spec is needed instead |

## Creating a Task

Use the slash command:

```
/vault-cli:create-task "<title>"
```

The command routes to one of two writer agents, and which one depends on whether the task is a docs-only change:

| Route | Agent | Use for |
|---|---|---|
| `--docs-only` | `task-writer` | Guides, KB pages, runbooks, notes — writes the file directly |
| `--code` | `task-creator` | Everything else — the full pipeline (Jira enrichment, incident severity, necessity search, self-audit) |

Pass `--docs-only` or `--code` to choose explicitly. With neither, the command asks once; a headless (`--non-interactive`) caller must pass one, because **the route is never inferred from the title** — two runs on the same title must classify the same way, and a title is too weak a signal to guarantee that. Passing **both** is a hard error: the flags are mutually exclusive, and the command stops rather than picking one.

The two routes exist because some vaults forbid `task-creator` for docs-only changes: the full pipeline's overhead is not wanted for a documentation follow-up, and a vault rule that bans the agent cannot be satisfied by the agent refusing at runtime.

Either agent scaffolds a file in the configured vault's `tasks_dir` and reads vault config via `vault-cli config list --output json` — never hardcode paths.

## Title & Filename

**Title = the problem being solved (or the outcome being produced), not the solution chosen.** Filename = title (Obsidian renders the filename as the page title — no separate H1 needed).

Why problem-framed, not solution-framed: the title persists across plan-execute-review. The chosen solution often changes during the task (different library, different algorithm, different approach). If the title locks in a solution, you either rename the file every time the design pivots, or the title silently drifts from reality. Naming the *problem* keeps the file stable while the solution evolves.

This is the task-level variant of the **outcome-vs-mechanism sniff test** in `goal-writing.md` — same principle, scoped to days-of-work surface.

**Rules:**

- Name the **problem** or the **observable outcome** — both are stable across design pivots
- Avoid solution verbs like *Make / Implement / Refactor / Add / Use [tech]* as the first word — they encode a chosen approach
- Avoid implementation detail (specific function name, library name, framework choice) — that lives in the body, not the title
- Avoid status / phase / version suffixes (*v2*, *WIP*, *Phase 1*) — except for **legitimately recurring/scheduled** tasks where the cadence IS part of the identity (e.g. `Plan Week - 2026W25-sat`)
- 5–10 words is the natural length; longer usually means the task is too big

**Problem-framed vs solution-framed:**

| ❌ Solution-framed | What's wrong | ✅ Problem-framed |
|---|---|---|
| "Make WriteTask UUID backfill deterministic" | Locks in UUIDv5; design could pivot to row-lock or precondition-check | "Concurrent writes to legacy tasks cause merge conflicts" |
| "Add Redis caching layer to market data service" | Locks in Redis; problem is "market data lookup is slow", solution could be caching, denorm, in-process | "Market data lookups exceed 100ms p99" |
| "Refactor task storage to use Bun ORM" | Tooling choice in the title; problem is the design constraint | "Task storage tightly couples filesystem and serialization" |
| "Use launchctl instead of cron for the sync daemon" | Locks in launchctl | "Sync daemon doesn't restart after laptop reboot" |
| "Add Title section to Task Writing Guide" | Implementation detail in title | "Task Writing Guide missing title/filename guidance" |

**When solution-framed is OK** (the action IS the deliverable — no design pivot is possible):

- The "solution" is the actual deliverable: `"Write Resolve Vault Conflict Runbook"` — the runbook IS what's wanted
- Routine operational tasks where the action IS the outcome: `"Backup Database - 2026W25-sat"`, `"Renew OAuth Tokens"`
- The chosen solution is unambiguous AND mandated by upstream (compliance, security policy): `"Disable TLS 1.0 on edge proxy"`

**Sniff test:** if the task's design pivots during planning (different library, different algorithm), do you need to rename the file? If yes → title is too solution-shaped. Re-anchor on the problem or the observable outcome.

## Naming Method

Apply this before proposing any title. The failure it prevents is a name that captures one symptom while the task covers the wider problem — the name then misleads scoping and linking for the whole life of the task.

The five steps and the level table are shared with `docs/goal-writing.md` § Naming Method; only step 4's wording differs by level. Edit both in the same change, or they drift.

1. **List the symptoms** — what keeps happening that prompted this task. One line each, in the language the complaint arrives in.
2. **Five whys** — ask why until the answer is about the user (usually the operator), not the mechanism. That root is the level the name must speak to.
3. **Name the end state** that root points at — what is true afterwards, phrased as the world after the work rather than the work itself.
4. **Scope check** — does the name cover every symptom from step 1, or only one? One symptom is fine at task level; a name covering several is a goal, and a name covering one while the body covers several is scoped wrong. (This is the *name's* scope; the `## Scope Check` preflight further down audits the page's breadth.)
5. **Sniff test** — title alone: can a reader picture the world after? If they picture work happening, rewrite.

**Levels.** The same method applies at every level; what changes is how much of the name is *why*:

| Vault level | Jira analogue | What the name states |
|---|---|---|
| Topic | Epic | the domain and the outcome it serves |
| Goal | User Story | the end state or capability a user gets |
| Task | Task / Issue | the problem or the observable outcome |

Higher levels name more *why*, lower levels may name *how*. A name that would fit any of the three rows is scoped wrong — check it against the row for the level you are writing.

**Carve-out — when the action IS the deliverable:** recurring routines, mandated upgrades and deploys (`Upgrade Kafka to 3.9.1`, `Weekly Review - 2026W43`) may use a solution verb, because no design pivot is possible.

## Task Structure

### Frontmatter

```yaml
---
status: next
page_type: task
priority: 3                                      # 1 (highest) – 3
category: <domain>                               # optional
goals:                                           # ≥ 1 parent goal recommended
  - "[[Parent Goal]]"
assignee: bborbe                                 # who's holding the baton
task_identifier: <uuid>                          # generated by tooling; backfill with `vault-cli task backfill-identifiers`
planned_date: 2026-MM-DD                         # optional
defer_date: 2026-MM-DD                           # optional, hidden until this date
recurring: weekly                                # optional, for routine tasks
blocked_by:                                      # optional — dependencies; unblocks when all complete
  - "[[Blocker Task]]"
flag: true                                       # optional — set by the operator, it IS the approval (opened automatically)
flag_set_by: operator                            # optional — who last set `flag`; written with it, never after
flag_set_at: 2026-09-30T08:00:00Z                # optional — RFC3339, same write as `flag`
running: true                                    # optional — "a session should be alive on this page"
role: agent                                      # written at creation (omitted only if the matrix is unreadable) — agent | human | manager (declared only); rules: claude-supervisor docs/role-mode-matrix.md
mode: headless                                   # written at creation — headless | interactive; same matrix
launcher: cc-private-claude                      # optional — launcher script a worker opens with
---
```

`launcher` names the launcher script (basename, e.g. `cc-private-claude`) that `/supervisor:open` and the vault-ui Open button start the worker with. Precedence: task `launcher` > parent goal `launcher` > the vault's configured `claude_script`. Absent on both task and goal → the vault default, unchanged. The value is not checked against a launcher list, but it must match ^[A-Za-z0-9._/-]+$ with no `..` segment; anything else is refused.

`status` valid values: `next`, `in_progress`, `backlog`, `hold`, `completed`, `aborted`. `todo` is accepted as a legacy alias for `next` on read; do not write it.

`assignee` semantics: empty (`""`) means **unclaimed inbox** (anyone with vault access can pick up); an agent name means the executor should spawn that agent; a human name means that human is currently doing the work.

An empty `assignee` means two different things depending on how it became empty. A task that has never been assigned is the **unclaimed inbox** above — anyone with vault access can pick it up. A task whose assignee was cleared was *parked*: the baton went back to the operator, and `vault-cli task set "<name>" assignee ""` (or `vault-cli task clear "<name>" assignee`) publishes one `agent-escalation` notification into the shared notification core when the config file names brokers, so the agent side learns the task was handed back. The unclaimed-inbox reading applies at creation; the park reading applies at clear.

**approval fixes the owner**: `vault-cli task approve` resolves an owner once, when the task leaves the inbox, and writes it in the same single write that records the approval. It fills an empty `assignee` from `current_user` in the vault-cli config file (`<home>/.config/vault-cli/config.yaml`, falling back to `<home>/.vault-cli/config.yaml`) (or from `--assignee <name>` when the operator names someone else); an already-set `assignee` is kept as it is, with no warning and no error; `--assignee` overrides both cases. When no owner can be resolved — no flag, no existing assignee, no configured `current_user` — approve refuses outright and writes nothing at all, so an approval never enters planning ownerless. The rule governs the approval act only: a row that already carries an approval record is advanced to planning without resolving or writing an owner, so such a row can reach planning unassigned — the approval that would have fixed an owner already happened.

Clearing after approval is unchanged: `vault-cli task set "<name>" assignee ""` (or `vault-cli task clear "<name>" assignee`) still parks the task and still publishes the `agent-escalation` notification, because an empty `assignee` is the escalation channel. Approval fixes an owner; it does not make the owner permanent.

`vault-cli task work-on` applies a three-case matrix to `assignee` (so one person picking up a task never silently overrides a teammate's assignment):

| Existing `assignee` | Action |
|---|---|
| blank (`""`) | Set to `current_user` from the vault-cli config file (`<home>/.config/vault-cli/config.yaml`) |
| equals `current_user` | No-op — file is not dirtied |
| any other non-blank value | **Preserved.** A warning surfaces in `MutationResult.Warnings` (CLI prints `⚠️ assignee not updated: task owned by <other> (current user: <self>)`). The status mutation (`→ in_progress`) still proceeds. |

To deliberately take over a task owned by someone else, use `vault-cli task set "<name>" assignee "<current_user>"` (or `task clear "<name>" assignee` first), then re-run `task work-on`.

### The approval flag (`flag`)

`flag: true` set by the operator **is the approval** — at every reader, for every tier. Operator ruling 2026-11-15, verbatim: *"we should not set the approved fields. We should handle flag tasks as they are approved."* A task is approved when it carries `approved_at` (written by `vault-cli task approve`) **or** `flag: true` with `flag_set_by` `operator` / `legacy`. Nothing writes `approved_at` / `approved_by` from a flag: `vault-cli task work-on` moves an operator-flagged `phase: todo` task straight to `planning`, and the supervisor's readers (`/supervisor:open` Gate 1, the fleet open leg, the goal sweep) treat it as approved — its predicate is `claude-supervisor` `scripts/flag_provenance.py` `is_approved()`.

A flagged task also opens on its own: `claude-wrapper`'s `flagged-tick` opens a never-opened flagged task and reopens one whose session died once its `defer_date` has passed. A session with nothing doable before a later date therefore sets `defer_date` and closes; the flag brings it back.

**An agent-set `flag: true` is not an approval and opens nothing.** The flag carries its provenance so that distinction is a field rather than a convention:

| Field | Meaning |
|---|---|
| `flag_set_by` | Who last set the flag. `operator` means the operator set it; any other value names the actor that did — an agent or session identity. |
| `flag_set_at` | RFC3339 timestamp of that same write. |

Both are written in the **same single write** as `flag: true`, on the model of `approved_by` / `approved_at`. A second call that attaches provenance *after* the flag is already on disk does **not** satisfy this: a read taken between the two writes sees an unattributed flag, and that window is the bypass the field exists to close.

The write path is `vault-cli task set <name> flag true --by <actor>`. `--by` is accepted only for the `flag` key — a `task set` of any other key with `--by` is refused — and defaults to the literal `unknown` when it is not given, so a write that declares no actor is recorded as unattributed rather than as an approval. Writing `flag_set_by` or `flag_set_at` directly is refused: they are written only by the same invocation that sets the flag.

`flag_set_by` follows the **last** writer, so clearing the flag and re-setting it through the operator's own path is a real approval rather than a stale label. The inverse design — first writer wins — is rejected: one agent write would poison the row permanently.

**An operator's truthy flag write also sets `running: true`.** With `--by operator` (or `legacy`), the same single write that sets `flag: true` sets `running: true`, on tasks, goals and topics. A `completed` or `aborted` page is the exception: only the flag and its provenance are written; a `hold` page does get `running: true`. Any other actor, the default `unknown` included, leaves `running` as it was. Removing the flag (`flag false`, `flag ""`, `clear <name> flag`) never changes `running`.

**A truthy flag write also promotes the status.** When `flag` is set to `true` (or `yes`) on a task parked at `next`, `backlog`, or the legacy `todo` alias, the same single write sets `status: in_progress`. The flag is the operator's signal to start the row, so leaving it at `next`/`backlog` makes the flagged-open selector skip the very row the operator flagged. The promotion is one-directional: a task already at `in_progress` stays there, and a task at `completed`, `aborted`, or `hold` is never touched — the flag does not resurrect a closed or held row. `task update` likewise never demotes a flagged task to `next` on zero ticked checkboxes; it promotes it to `in_progress`, or keeps a closed/held status.

**An absent `flag_set_by` on a row carrying `flag: true` marks a row written before the field existed** — never a row the operator set, and never to be read as operator-set. (A row carrying `flag: false` has no writer to attribute, so it carries neither provenance key; absence there is the falsy case, not the pre-field one.) The precedent is the attention store's `provenance_class` (*"the store does not reject a push that omits it — an absent value marks a pre-2026-09-23 item"*): absence has to mean something explicit, and the disposition of the pre-field rows is recorded where the change that introduced the field was made.

### The running field (`running`)

`running` is a real YAML boolean that means **"a session should be alive on this page"**. It is the positive signal the fleet tick reads: Start and an operator's flag set it, Stop clears it, and the tick reopens any row carrying it that has no live session — flagged or not. It is written on tasks, goals and topics alike.

- Write it with `vault-cli task set <name> running true|false` (and the `goal` / `topic` equivalents); `false` stores a real `running: false`, while an empty value (`running ""`) removes the key entirely, the same way `flag` clears.
- There is **no provenance**: unlike `flag`, `running` carries no `flag_set_by` / `flag_set_at` equivalent and no ordering stamp. The tick reads the boolean, never a timestamp, so a writer and an instant would record nothing a reader uses. `--by` is refused for this key.
- **Finishing clears it.** `task complete` (including a recurring task's occurrence reset, which never reaches a terminal status), `task set <name> status aborted`, and the same transitions on goals and topics remove `running` in the same write, because a finished page left with `running: true` would be reopened forever. A move back to a non-terminal status does not restore it — `running` is set by Start or an operator's flag, not by a status change.

### The level-shipping field (`level_shipping`)

`level_shipping` is a bare boolean set by the operator on a task that ships a level (P0–P4). It is read only by `task lint`: the value itself carries no behaviour, it marks the task as belonging to the measured-fun population so the lint rule below can find it. Write it as a plain YAML boolean (`level_shipping: true`); a quoted `level_shipping: "true"` is accepted by the rule and repaired to the bare form by `task lint --fix` via the `QUOTED_BOOLEAN` rule. A marker written as `yes` is a string in `gopkg.in/yaml.v3` and does not enable the rule — only `true` and `"true"` (case-insensitive, trimmed) count.

### Dependencies (`blocked_by`)

`blocked_by` declares the tasks this task cannot start before. It is a YAML list of task names; each entry may be a plain name (`Blocker Task`) or a wikilink (`[[Blocker Task]]`) — both forms resolve the same way. A scalar value (`blocked_by: Blocker Task`) is malformed and reads as an empty list, so it never blocks.

Names match task files in the tasks directory, ignoring case and stripping the `[[` `]]` brackets. Resolution is same-kind only: a task's blockers are tasks, never goals, and the lookup is exact-name — a substring is not a match.

The task is blocked while at least one named blocker is not `status: completed`. A blocker whose file is missing, unreadable, or carries no parseable status counts as **not** completed: the safe default is "cannot verify it is done, so do not start". Only a single status read is performed per blocker — a blocker's own `blocked_by` is never followed, so a dependency cycle leaves both tasks blocked and terminates immediately rather than hanging.

Blocked state is derived and is never written. Nothing sets `status: hold` from `blocked_by`, and no command flips a status when a blocker completes. A task blocked by another task keeps its `status` and `phase` unchanged and carries only the `blocked_by:` entry. `hold` is operator-only (see `Hold vs in_progress` under `## Lifecycle`) — an agent never sets it for a blocker.

**When not to use it.** `blocked_by` is **unconditional** as every consumer reads it — the field has no vocabulary for "usually", "skippable", or "applies unless X". Listing a dependency that is *conditionally* skipped does not merely overstate the constraint; it produces a **wrong answer**. The task computes `blocked: true` while it is due, so `/vault-cli:next-task` never surfaces it — the work is invisible on its own due date, and from the outside a blocked task is indistinguishable from a not-yet-due one.

Record a **conditional** dependency as prose in the task body **plus an explicit blocking checkbox** naming the condition — `- [ ] Confirm <prereq> resolved — completed, or <skip condition> (BLOCKING)` — and keep the field for **absolute** dependencies only. The test: could this dependency legitimately be skipped in a normal period? If yes, it is conditional and does not belong in the field. Before removing an over-broad entry, verify that in-task checkbox exists — a task with no machine-visible prerequisite at all is worse than one carrying an over-broad gate.

**When the blocker's condition has already shipped — the sharper exclusion, because it fails permanently.** `blocked_by` is read as `status: completed` on the blocker's *file*, and **nothing flips a status when a blocker completes** (above). So a blocker whose own prose names a condition that has **already been met** — a merge that landed, a release that cut, a binary that deployed — while its file still reads `in_progress` will block its dependent **forever**: no future event releases it, because the event already happened and the field is not watching for it. A task with an operator-owned closure box reads exactly like this, and legitimately so.

The test: read the condition the blocker's **own body names**, from its own source — `gh pr view <n> --json mergedAt,mergeCommit` for a merge, the tag for a release, the running artifact's version for a deploy. **If that condition is already met, do not record `blocked_by`.** Record the dependency as prose naming the condition, so its reader checks the condition rather than the status. This is the same rule a manager's ready-to-start check applies to a prose blocker — read the condition the blocker names, never the blocker's status — reaching the field's own guidance from the other end.

Where it surfaces:

- `vault-cli task list --output json` emits `blocked_by` (the raw list) and a computed `blocked` boolean for any task that declares a dependency list; a task with no `blocked_by` emits neither key.
- `/vault-cli:next-task` does not recommend a task whose `blocked` flag is true.

**Recording a dependency.** One entry per invocation, appended to whatever list is already there:

```
vault-cli task add "<name>" blocked_by "[[Blocker Task]]"
```

`add` never clobbers an existing entry; drop one with `vault-cli task remove "<name>" blocked_by "[[Blocker Task]]"`. `set` is not the recording path — `vault-cli task set "<name>" blocked_by "[[Blocker Task]]"` is refused, because `set` has no list form for this field and a scalar is exactly the malformed shape described above. `set "<name>" blocked_by ""` and `clear "<name>" blocked_by` remain the two clears.

**Repairing a scalar-shaped file.** A scalar `blocked_by` is reported by `vault-cli task validate "<name>"` and by `vault-cli task lint` as one issue naming the field and the expected list shape; `task lint --fix` deliberately cannot repair it. Repair it by hand — clear the malformed value first, then record the entry you meant:

```
vault-cli task set "<name>" blocked_by ""     # or: vault-cli task clear "<name>" blocked_by
vault-cli task add "<name>" blocked_by "[[Blocker Task]]"
```

### Human review task

Operator work that is too large for an attention card is its own task with `role: human`, listed in the waiting agent task's `blocked_by` — never a step or a `(BLOCKING)` box inside the agent task, which the agent cannot tick and the operator never sees as work. Whether a piece of operator work is a card or a task is decided by the size test in claude-supervisor `docs/attention-and-delegation.md` § 4 (installed at `<home>/.claude/plugins/marketplaces/claude-supervisor/docs/attention-and-delegation.md`). Read the test there; this guide cites it and does not restate it.

The operator finds these tasks by filtering the board on `role: human`, so the task must be finishable from its own page, without opening the agent task that waits on it. Three parts are required in the body:

- **Link** — where the thing to review or the tool to use is: a URL or an absolute path, on its own line.
- **Questions** — a numbered list of what the operator answers or does, each item answerable on its own.
- **Artifact** — one line starting `Artifact:` naming what the task leaves behind and where. The waiting agent task cites this, so it names a place, not a feeling.

The Success Criteria name the artifact, and the title says what the operator does (`Review the Generated LoRA Sample Images`), not what the agent needs.

Worked example — the body of a review task split out of a "train the LoRA" agent task:

```markdown
Review the 40 sample images from training run 7 and decide whether the LoRA is good enough to publish.

Link: https://comfy.example.internal/gallery/run-7

1. Do the faces stay consistent across the 40 images?
2. Which image numbers show artifacts on hands or text?
3. Is the style strong enough at weight 0.8, or does it need another run?
4. Publish this run, or train again?

Artifact: answers recorded under `# Open Questions` in this task; rejected image numbers listed in the task's log file.

# Success Criteria
- [ ] All four questions are answered in `# Open Questions`
- [ ] The publish-or-retrain decision is recorded in the task's log file
```

On the agent side, the split leaves three marks: the review task in the agent task's `blocked_by` (see [Dependencies](#dependencies-blocked_by)), a one-line pointer in its `# Tasks` where the inline step was, and one entry in the agent task's log file naming both tasks — written with `vault-cli log append "<task>" --vault "<vault>" --text "split: <review task> — <why>"`, never into the page's `# Progress` section.

### Required sections

In this order — a convention, not an enforced one:

**No validator checks the order of the `#` sections.** `task-auditor` § 3 verifies that they are **present**, not where they sit, and a task template that supplies its own order wins. Items 1–2 are the exception: their positions are load-bearing and are parsed positionally by `task-auditor` and `task-manager-agent`, so do not move them.

1. `Tags: [[Task]]` (after frontmatter, before content separator)
2. **Summary** — first paragraph after the `---` separator. Action-verb-led. 1-2 sentences.
3. `# Impact` — why this matters; reference parent goal's success criteria explicitly when possible
4. `# Success Criteria` — binary checkbox outcomes (done or not done) — *what we want when done*. Every criterion carries an intent clause and an acceptance class — see [Criterion Shape](#criterion-shape--intent-class-stopping-rule). **Count guidance**: 2-4 is typical for focused tasks; shipping checklists naturally run 5-8 (PR → merge → release → deploy → verify per env). The ~7-criteria guidance is advisory — a note, never a MAJOR. The cap isn't strict — what matters is that each item is binary-verifiable. Items can be marked `(optional)` when conditional (e.g. "set env IF non-default desired"); optional items don't block completion.
5. `# Definition of Done` — required for shipping-class tasks and any task whose SC items are aspirational ("Code is clean", "Performance improved") — *how we verify we're done* (closure). See [Definition of Done](#definition-of-done). When every SC item already encodes its own verification command (e.g. `kubectl get … -o jsonpath=…`) AND the task is not shipping-class, the SC line IS the DoD line and a separate per-criterion DoD section is redundant.
6. `# Out of Scope` — recommended; explicit deferrals (parallels `# Non-goals` on goals)
7. `# Tasks` — actionable subtask checkboxes (work-tracking; not parent-goal links). **Granularity rule:** session-sized work blocks, not CLI steps. Aim for 3-6 items. Collapse "write spec / audit / approve / generate prompts / precommit / open PR / merge" into one "ship the change through the pipeline" block. Each subtask should represent a meaningful unit a human can pick up, work on, and report back about — not a single command.
8. **No `# Progress` section on the page** — the log of work done lives in the task's log file, `logs/tasks/<task name> Log.md`. A dated entry is written with `vault-cli log append "<task>" --vault "<vault>" --text "<what happened>"`, which also adds the page's `Log: [[<task name> Log]]` link line below `Tags:` when missing. Never append a dated entry to the page's `# Progress` section: the page holds its plan and current state only, and the log holds the history. See [`log-files.md`](log-files.md).
9. `# Open Questions` — optional/recommended; questions the task is waiting on an answer to. A task may legitimately lack the section, so readers must tolerate its absence. Answers are recorded in place, keeping each question and its answer on one line: `- <question> → **<answer>**`. `vault-cli task answer "<task>" --answer <index>=<text>` writes that form and replaces a previous answer rather than appending a second one; `vault-cli task show --output json` exposes the questions as the `open_questions` array.

   The heading is matched **exactly and case-sensitively** — `Open Questions` at any level. `Open questions`, `Open Questions:`, or a heading with a trailing tag is not recognised, and the section then reads as absent: an empty `open_questions` list and no error, so a typo fails silently rather than loudly. Write it exactly.

   `--answer` takes the question's **position** in the section, counted from 1 — not the number a `1.` / `2.` list marker happens to show. The markers are preserved as written but never interpreted, so a section numbered `1.` / `3.` still answers as indices 1 and 2. The section ends at the next heading of any level, so a sub-heading's bullets are notes, not questions. An answer may not contain a line break or the ` → **` delimiter; both are refused rather than written, because either would break the one-line-per-question form.

Optional: `# Related` — sister tasks, docs, runbooks.

### Out of Scope — the scope-creep guard

Adopted by parallel with goals' Non-goals convention. Explicit deferrals prevent task bloat:

**Good out-of-scope:**

```markdown
# Out of Scope

- Renaming the agent's CRD (separate concern)
- Migrating existing tasks in the vault (only new emissions affected)
- Schema changes in `bborbe/agent/lib`
```

**Bad out-of-scope:**

```markdown
# Out of Scope

- Future improvements
- Anything else
```

**Rules:**
- 2-5 items typical for tasks (less than goals; tasks are smaller)
- Each item is a *concrete* deferral or alternative
- Link a follow-up task if the deferred work is real

### Subtask Hierarchy

The decomposition hierarchy is explicit:

```
Goal (file) → linked Tasks (wikilinks, separate files) → inline Subtasks (checkboxes inside the task file)
```

- **Goal-level tasks** are `[[Wikilinks]]` to separate task files (see `goal-writing.md` § Tasks as Business-Value Milestones).
- **Task-level subtasks** are checkboxes (`- [ ] …`) INSIDE this task file's `# Tasks` section. They are **atomic work units** — small, sequential, no independent identity, no separate files.
- **Never** create sibling task files for subtask-shaped work. Don't recreate file-link hierarchy below the task level. If a subtask grows large enough to need its own file, it isn't a subtask anymore — promote it to a sibling task under the parent goal.

**Decision rule** (same as the goal-writing side):

> If each item could be a shippable milestone → N separate tasks under the parent goal.
> If sequential steps within one milestone → N inline subtasks inside this task file.

**What belongs as an inline subtask:**

- A single command or short sequence the operator can run (`make precommit`, `gh pr merge`)
- An implementation step inside one milestone (`define schema`, `wire route`, `add fallback`)
- A verification step (`run scenario on dev`, `confirm `kubectl get pod` Running`)

**What does NOT belong as an inline subtask:**

- A separately-shippable improvement that has its own SC trace at the goal level → it's a sibling task under the goal
- A months-long effort → it's a sibling goal, not a subtask
- Implementation breakdown for code-heavy work — that lives in a dark-factory spec referenced from the task body, not as 15 inline checkboxes

The granularity rule under "Required sections" item 7 still applies: subtasks are session-sized work blocks (3-6 items), not single-command steps unless the command IS the meaningful unit.

## The check before approval

An approval run from inside a Claude Code session (the `CLAUDE_CODE_SESSION_ID` or `CLAUDECODE` environment variable is set) is refused unless the task page carries a `# Check` section with two dated records. The check is by caller, not by `approved_by` — any approver value is refused. An approval from outside a Claude session (the vault-ui approve button, vault-api, `vault-cli task approve` from a terminal) is not gated.

The `# Check` section runs from the level-1 `# Check` heading to the next level-1 heading or the end of the body. A record is a bullet of the form `- <YYYY-MM-DD> — <kind>: <body>` (a plain ` - ` separator is also accepted).

**Premise record** — the task's main factual claim with its evidence, in one of two forms:

```markdown
- 2026-03-01 — premise: the parser rejects blank input — command: `go test ./pkg/ops` — output: PASS
- 2026-03-01 — premise: the parser rejects blank input — source: `pkg/ops/task_approve.go:42`
```

The claim must be non-empty. The evidence is either a non-empty backticked command followed by `output:` with non-empty text, or a backticked `path:line` source token. A premise record with neither evidence form is refused.

**Duplicate-search record** — the search over open tasks and tasks finished in the last 30 days, with its hits:

```markdown
- 2026-03-01 — duplicate search: blank input — hits: none
- 2026-03-01 — duplicate search: blank input — hits: [[Task A]], [[Task B]]
```

The query must be non-empty. `hits:` is either `none` (case-insensitive) or one or more `[[...]]` wikilinks; any other value is refused as malformed. A hit naming an open task, or a completed/aborted task finished within the last 30 days, refuses the approval and names the duplicate. A hit naming the task being approved itself is skipped, and a hit naming no task in the vault is ignored.

The refusal names what is missing, and nothing is written.

## Definition of Done

Every task has TWO sides:

| Section | Question | Example |
|---------|----------|---------|
| `# Success Criteria` | **What is true when this task ships?** (outcome) | "ReconstructState chdirs into worktree; commit lands in branch" |
| `# Definition of Done` | **How do we verify it actually shipped?** (closure) | "PR merged. Tested on dev. Tested on prod. Goal page synced." |

Conflating them is the failure mode that lets tasks tick `[x]` while a PR is still open, prod is never tested, or "deferred to first use" stays unticked forever.

### Required content

The DoD section MUST contain ≥2 binary checkboxes covering closure. Placeholder like "see closure patterns" without concrete steps is rejected by the auditor.

### Use the canonical patterns

Don't re-derive the checklist from scratch. Copy the matching block from [[Closure Patterns]] into your DoD section, then edit the project-specific extras:

- **K8s service** → `[[Closure Patterns#Pattern — K8s-Deployed Service]]`
- **CLI tool / binary** → `[[Closure Patterns#Pattern — CLI Tool / Binary]]`
- **Docs / markdown** → `[[Closure Patterns#Pattern — Docs / Markdown]]`
- **Go library** → `[[Closure Patterns]]` § "Go library variant"
- **Vault page** → `[[Closure Patterns]]` § "Vault-only variant"

For goal-level closure (run alongside per-task DoD), see `[[Goal Closure Checklist]]`.

### Migration note

Tasks authored before this section was required sometimes embed closure steps INSIDE `# Success Criteria` (e.g. SC item "PR merged + dev deployed"). That pattern is **deprecated but accepted** — the auditor flags it as WARN, not MAJOR, so existing tasks don't break. New shipping-class tasks MUST use the peer `# Definition of Done` section.

### What does NOT belong in DoD

- The actual work (lives in `# Tasks`)
- Outcome statements (lives in `# Success Criteria`)
- Implementation choices (lives in linked specs / commits)
- A box that restates closing itself ("all Success Criteria checked", "page synced") — closing is the gate's job, not a criterion (rule: `self-closing`)
- A box that requires tasks or children to be completed — a task closes on its own criteria, never on its children's boxes (rule: `child-required`)

DoD is the gate, not the plan.

## Shipping Checklist — required for shipping-class tasks

A **shipping-class task** ships a real-world artifact: PR/release, plugin update, agent definition, deploy, library publish, binary, deployment manifest.

Detect shipping flavor via signals: title or impact mentions `PR`, `release`, `tag`, `ship`, `deploy`, `publish`, `roll out`, `slash command`, `plugin`, `agent`, `library`; or subtasks reference a git repo / marketplace / registry.

When the task is shipping-class, the `# Tasks` section **must explicitly enumerate** these three items:

1. **Merge / land the change** — PR merged, code on default branch
2. **Release fired** — version tagged, artifact published. When the repo auto-releases on merge (CI workflow, dark-factory `autoRelease: true`, conventional-commits action), a separate "verify tag exists" subtask is bookkeeping — the merge subtask covers it as long as the tag is cited in `# Results` or `# Pull Requests` (e.g. "merged → `v0.66.0`"). Only require a standalone release subtask when the repo does NOT auto-release. Verify with `git tag --sort=-creatordate | head` or `gh release list` if uncertain. ⚠️ **Never prescribe a manual version bump when the repo auto-releases.** Check `.maintainer.yaml` for `release: autoRelease: true` *before* writing the clause: the releaser owns both the bump and the tag, so a clause saying "bump the version strings" is a collision rather than a step — it races the releaser and can duplicate a tag. The clause is correct only for a repo whose `autoRelease` is off, so state which case the task is in.
3. **End-to-end verification** — the shipped artifact runs in its real environment.

### End-to-end verification: dev → prod ladder

For artifacts with multiple environments (k8s services, deployed daemons, anything with `<service>-dev/` and `<service>-prod/` worktrees), item 3 splits into TWO sub-items:

- **Tested on dev** — deployed AND verified working AND watched for ≥15 min for new alerts AND symptom-specific check passes (the bug this task fixes is actually fixed). The ≥15 min is a floor for *alert* watching only — a symptom check that asserts an **absence** needs a window longer than the period of the event it rules out, which is often far more than 15 min. See § Evidence Shape.
- **Tested on prod** — same ladder on prod; not "auto-deployed succeeded" — actually verify the symptom

For single-environment artifacts (CLI tools, libraries, docs):

- Substitute the dev/prod split with the equivalent staged verification (e.g. local install → smoke test → real-target invocation for CLIs; consumer CI green for libraries).

**This is the most frequently missed step.** Dev passing does not mean prod will pass — different infra, different load, different secrets. Auto-deploy via CI verifies the deploy mechanic, NOT the new behavior on prod.

### Front-end / UI features: drive the rendered UI

For any artifact with a **rendered UI** (web frontend, button, modal, card, list, form), end-to-end verification means **exercising the actual rendered interface in a browser**: the control appears, the click works, the modal opens, the card/list/state updates. Backend/API round-trips (`curl`, endpoint tests), static string assertions on the JS, and code review **do NOT satisfy the UI verification** — they never exercise rendering or interaction, which is exactly where UI bugs live.

**The agent drives the browser itself** with a browser-automation tool (for example `playwright-cli`). The tool opens the deployed instance, reads DOM state, clicks controls that have no side effects, and takes a screenshot that the agent then reads. Where no such tool is installed, that absence is the gap to report; it does not hand the check to a human. Write the criterion as an agent-driven render check with an observable (*"the Done column renders N cards, the other columns 0"*), never as *"the operator confirms"*. A criterion that names the operator is still the agent's to drive; a human look afterwards is a supplement, not the verification.

**A human click-through is required only for what no tool can reach.** Name which one applies in the criterion:

- a judgement of taste or wording (*"does this read right to a customer"*)
- auth only the operator holds (browser OAuth, 2FA, a session the agent cannot obtain)
- a side-effecting flow on prod that must not be scripted (a real payment, a real send)

Measured 2026-12-04 → 2026-12-08: a criterion written as *"the operator has confirmed the rendered board"* held a deployed, working fix open for four days and five re-asks; `playwright-cli` closed it in about two minutes.

### Anti-pattern: dishonest ticks

Ticking a verification subtask with body containing any of these phrases (case-insensitive substring match) is rejected by `task-auditor` as MAJOR:

- *"deferred to first use"*
- *"deferred — will validate"*
- *"will check next session"*
- *"will verify on first use"*
- *"first deployment will test"*
- *"trust the audit"*
- *"trust CI"*
- *"trust the tests"*
- *"will validate later"*
- *"tested on dev only"* (and prod was forgotten — same failure mode the dev/prod ladder prevents)
- *"ci passed = tested"* (CI verifies the deploy succeeded, not that the new behavior works)
- *"auto-release tagged ≠ shipped"* (tagging is mechanical; shipping requires real-environment verification)
- *"handed to the pipeline"* / *"dispatched to the agent"* / *"queued for the agent"* (dispatch is not completion — tick on the landed output, not the handoff)
- *"tasks emitted ≠ work landed"* (emitting N producer tasks says nothing about whether any produced a merged result)
- *"deferred to follow-up goal"* (then the current goal isn't done — change the scope or do the verification)
- *"verified via curl / api / endpoint test"* on a UI feature (backend round-trips never exercise the rendered UI — drive it in a browser)
- *"static tests pass = ui works"* / *"code review confirms the ui"* (neither renders or clicks the interface)

Keep the subtask `[ ]` until real-environment execution evidence exists.

**Why the third one matters most:** audit skills (`/coding:audit-slash-command`, `/coding:audit-agent`) catch structural issues; bot reviewers catch some runtime bugs. Neither catches *"my new slash command isn't actually installed in this session yet"*. Only running the command end-to-end does.

## Evidence Shape — how a criterion will be observed

Every Success Criterion declares **how completion is observed**. This is the canonical vocabulary: `/vault-cli:plan-task` enforces it on the e2e-verify subtask and `task-auditor` § 15 checks it on every criterion. Both cite this section — do not define a competing list elsewhere.

A criterion's evidence takes one of these shapes. Any one is sufficient; combinations are stronger.

| Shape | What it is | Example |
|---|---|---|
| **Procedure** | a command to execute | `curl /widgets` · `kubectl get pod foo` · `run make docs-build` |
| **Observable** | a result to check | `HTTP 200` · `exit 0` · log contains `startup complete` |
| **Artifact** | a thing to inspect | output matches `docs/widget-response.schema.json` · `marketplace.json` version equals the git tag |
| **State transition** | a before/after delta | frontmatter `status` moves `in_progress → completed` · `go.mod` go-directive moves 1.26.6 → 1.27.1 on master |
| **Negative evidence** | a proven absence | `git diff config/Y.yaml` is empty · `grep ERROR run.log` returns 0 lines · no message published on topic `Z` in the window · `git diff --numstat -- <paths this task changed>` shows equal insertions and deletions on every file **this task changed** — scope the diff to your own changed set, never the whole working tree, since sibling sessions' edits share the checkout |

**A criterion needs a procedure *and* a result a reader could independently confirm.** "Verify the endpoint" names a target but no action and no expected result. "Run a check on the endpoint" names an action but no result. "`curl /widgets`, confirm 200 and body matches the schema" satisfies both.

**The artifact must be one the mechanism can produce.** Naming a shape is not enough — confirm the mechanism the criterion names can emit that kind of artifact *at all*. An inline slash command has no subprocess, so it emits no exit code; substitute the observable it does emit (its terminal refusal line, the absent mutation). A write-only path cannot evidence a validation. A command that never flips cannot evidence a flip. A log file the system does not write cannot evidence a quiet window. The `exit 0` example above is valid only where a subprocess exists — check that first, because the criterion's own wording will not tell you.

**Negative criteria need an explicit probe.** "Config Y is not mutated" is unverifiable as written — name the diff, grep or probe that must come back empty, and say what you ran to establish it.

**A negative criterion must also be able to fail.** Naming the probe is necessary, not sufficient: the observation window must be longer than the period of the event it claims to rule out, or the probe comes back empty on a working system and a broken one alike. *"No writes in 15 min"* proves nothing when writes fire every ~25 min — it passes on a build that never writes at all. Two fixes, apply both: widen the window past one full period of the underlying event, and **lead with a positive assertion** (the expected signal appears N times) keeping the absence as the secondary clause. A positive count cannot be satisfied by a no-op. `/vault-cli:plan-task` enforces this as the third sub-check on the e2e-verify gate.

**Every criterion must also be able to fail — not only negative ones.** The clause above is the negative-criterion case. The general question applies to **every** Success Criterion, positive ones included: *could this criterion pass while the thing it tests is broken?* A criterion that returns the same result on a working system and a broken one is not evidence, however concrete its probe looks. Three failure shapes — the first two observed 2026-09-27 in tasks that scored 9/10 and cleared the spawn bar, the third observed 2026-10-17/18:

- **Probe scope wider than the thing it tests** — a whole-page or whole-file check for a string that also occurs elsewhere in the artifact. The string is always found, so a fixed render and a broken one return the same result. *Fix:* scope the probe to the thing under test — the card's own row subtree, not the page.
- **A tolerance the executor picks** — *"the same in both runs (within noise)"*, *"no significant change"*, any comparison with no pinned threshold. The executor chooses its own pass bar, so the criterion grades itself. *Fix:* pin the threshold — *"differ by less than 5 % of the closed-item delta"*.
- **The probe's own invocation silently filters out its target** — the command is well-formed and the population is real, but the tool's own defaults drop the very rows that matter, so a clean *empty* result reads as a true absence. Observed 2026-10-17/18, both recorded into task files as findings before anyone caught them: `git log -S '<string>'` returned 5 commits at probe time and **neither** target, because both targets are merge commits and the pickaxe skips merges by default; and a `grep -rl --binary-files=without-match '<string>'` sweep returned nothing while the string sat **twice** in a Claude Agent SDK binary under `server/node_modules` — the flag had been chosen deliberately to suppress noise, and made the probe quieter and blind in the same stroke. *Fix:* prove the probe detects a **known positive** before recording a negative — re-run it against an input known to match, and if that comes back empty the probe is blind and its empty result establishes nothing — then lift the filter deliberately and name the flag: `-m` for `git log -S` (include merge commits), `-a` for `grep` (treat a binary as text). Prefer the narrow flag over widening the whole search. `/vault-cli:plan-task` § 5 sub-check 3 enforces this shape on the e2e-verify gate.

`bborbe/vault-cli`'s `agents/task-auditor.md` § 14 asks this question per criterion; § 15 covers the claim's shape. Both cite this section — do not define a competing list elsewhere.

**What does not count as evidence:** "unit test covers this" (that is the test plan, not the observation) · "it works" · "functionality verified" · "tests pass" without naming the behaviour asserted.

## Criterion Shape — intent, class, stopping rule

Every Success Criterion — and every `# Completion Gate` item on a topic page — carries an **intent clause**, an **acceptance class**, and, when its class is an optimization target, a **stopping rule**. This is the canonical vocabulary: `bborbe/vault-cli`'s `agents/task-auditor.md` § 6a and `agents/goal-auditor.md` § 7a report a missing part as **MAJOR**; `/vault-cli:plan-task` § 5 and `/vault-cli:plan-goal` § 5 enforce it as a hard non-negotiable; `/vault-cli:execute-topic` § 5 carries it as the fifth structural check. Cite this section — do not define a competing list elsewhere.

| Rule | What the criterion must carry | Rule name |
|---|---|---|
| **Intent clause** | A "so that …" clause naming the outcome the criterion serves — so a criterion is judged against the outcome it serves, not its wording | `intent-clause` |
| **Acceptance class** | One of: **hard invariant** — it holds or it does not, no tolerance; or **optimization target** — a target plus a stopping rule | `acceptance-class` |
| **Stopping rule** | For an optimization target only: the rule the operator approves up front that says when the target counts as met — so a near miss is decidable without an ad-hoc operator ruling | `stopping-rule` |
| **Zero/every inflow stop** | For a zero/every criterion: a frozen scope definition, a mechanical guard that stops the inflow, and the inventory kept outside the gating sections as progress evidence | `inflow-stop` |
| **No checkbox inventory** | `# Success Criteria` holds criteria only — never a checklist of tasks, children or items to tick off | `no-inventory` |
| **No child-required box** | No SC or DoD box requires tasks or children to be completed — a task, goal or topic closes on its own criteria, never on its children's boxes | `child-required` |
| **No self-closing box** | No SC or DoD box restates closing itself ("all Success Criteria checked", "goal page synced", "goal page synced (`vault-cli goal complete`)") — closing is the gate's job, not a criterion | `self-closing` |

**The ~7-criteria guidance is advisory.** "Aim for about seven criteria per item. More usually means two items." ([[How Topics, Goals and Tasks Finish]] § How a criterion is written.) More than seven well-formed criteria gets a **note** citing this guidance and never a MAJOR finding — the cap manufactures no findings.

**How it is written.** Put the intent clause in the criterion as a `so that …` clause and its class inline as `Class: hard invariant`, or `Class: optimization target` with `Stopping rule: <rule>`; a zero/every criterion names its `Inflow stop: <guard>`.

## Scope Check

Before committing to a task, verify these signals:

- **Success criteria binary-verifiable** — each item is done-or-not-done. Count is guidance, not a cap: 2-4 typical, 5-8 normal for shipping checklists. DoD is needed when SCs are aspirational, not just numerous.
- **Single mental model** — if the task touches multiple unrelated domains/repos, split
- **MVP framing — every item earns its place.** Would a Success Criterion still be met if one of its subtasks were deleted? Then that subtask is not load-bearing. Does the task bundle two things a reader would want to review, release or revert independently? Then it is two tasks. Polish bundled with the change that motivated the task ("while we're in there…") is the common form. Distinct from the smell count above: scope-fit asks whether the task is too big overall, MVP framing asks whether each item belongs in *this* task.
- **Days-to-week effort** — if multi-week, it's a goal masquerading as a task
- **Linked to a parent goal when one exists** — for operational/infra/follow-up tasks with no clean parent goal, a theme link is acceptable; forcing a synthetic parent goal is worse than no link
- **Title is problem-framed** (names the problem or observable outcome — see [[#Title & Filename]]). Action-verb-led titles are OK when the action IS the deliverable (e.g. "Write … runbook"), for routine operational tasks ("Backup Database - 2026W25-sat"), or when the solution is mandated. Always wrong: "Stuff about X"

- **Recurring task carries only standing criteria.** On a task with `recurring:` frontmatter or a cadence-marked title — period token trailing (`- 2026W35-sat`, `- 2026-09-08`) *or* embedded (`ORB DE40 W35 … to W36`) — apply the test to each criterion: *would this be true again next firing?* Standing criteria describe what the cadence does every time ("closing positions reviewed"). One-off criteria resolve once and stay resolved — a one-time decision ("decide whether to extend to W37"), a migration, drafting a document, anything naming a specific week, incident or version. Move those to a separate one-off task; the work is real, just misfiled. **Check the successor instance too:** each instance is scaffolded from its predecessor, so a one-off criterion added in week N is usually already sitting in week N+1 — fix both, or the clone re-seeds it.

- **CR-materialized instance — label each finding template-level or instance-level.** A recurring instance whose body ends in a `# Source` section naming `bborbe/nuke/task/recurring-schedules/prod/<slug>.yaml` was materialized from that schedule template, so a defect inherited from the template re-emits on every future firing. Label each finding accordingly: only **template-level** findings are coverable by a recorded template verdict (see `bborbe/vault-cli`'s `commands/plan-task.md` § Template-verdict check); an instance-level finding always asks. Fix template-level findings in the template — never in the instance, and never in the successor file, which is discarded at the next materialization. Key on the slug (the basename), not the printed repo path: instances materialized before 2026-08-21 carry a dead `bborbe/quant` footer.

If 3+ smells fail → split or promote to a goal. The recurring-kind check is the exception: one one-off criterion on a recurring task is a defect on its own, not a size signal, so act on it without waiting for a third smell.

## Preflight Checklist

Before approving:

- [ ] What outcome will be true when done (binary)?
- [ ] Does this contribute to a specific parent goal's success criterion (or, if no clean parent exists, link a theme)?
- [ ] What's explicitly out of scope?
- [ ] Are success criteria binary (yes/no, not "improve X")?
- [ ] Is this 1-7 days of work, not weeks?
- [ ] Is the title problem-framed (or action-verb-led only when the action IS the deliverable / routine ops / mandated solution)?
- [ ] Does every Success Criterion declare an evidence shape (see [[#Evidence Shape — how a criterion will be observed]])?
- [ ] Is this the MVP — would anything here ship fine as a separate follow-up?
- [ ] Any hedge words that defer a decision (`reasonable`, `appropriate`, `as needed`) rather than describe expected state?

## Audit

Always audit before committing publicly:

```
/vault-cli:audit-task "<task title or path>"
```

The auditor (`task-auditor` agent) checks structure, success-criteria binary-ness, parent-goal linkage, DoD presence for complex tasks, and Out-of-Scope clarity.

### Repairing a criterion that keeps failing — re-scope after a regression, never patch

**A criterion that has reached a passing verdict and then regresses is re-scoped or cut, not repaired again.** A *passing verdict* is an audit round that raised no new defect — the criterion held. The trigger is the **first regression after a held verdict**: a round scoring lower than one that already held, whatever the round number.

**Why a regression rather than a round count.** Both measured rows improved by patching before they broke by patching — one climbed 6 → 8 across four rounds before regressing, the other 6 → 8 across two. A rule firing on any sub-bar round kills a converging cycle; a rule firing on a regression after a held verdict kills only the cycle that has stopped converging. **No value of N separates the productive rounds from the destructive ones**, because both are the same activity — patching — and only the outcome differs.

**Why not a clause budget or a delete-symmetry rule.** A clause budget is satisfiable by deletion, so it measures length rather than convergence — and the fatal defect is typically a **single clause** inside an otherwise reasonable criterion, so a budget flags it and then watches it cycle. "Delete at least as many clauses as you add" bounds the growth *rate* rather than the duration, and a round that changes nothing satisfies it while making no progress.

**What re-scoping means here.** The regression is the signal that the **edit mode**, not the clause, is wrong: the round that broke the criterion was a repair, so another repair repeats the move that caused it. Cut the criterion back to what the evidence can carry, or replace the claim with one the artifact supports — do not add a clause that narrows the failing one.

**What it does not mean.** A criterion still climbing is not regressing — keep repairing it. A first-round failure is not a regression: nothing held yet. The rule needs a verdict that held, and then a drop.

Observed 2026-09-26 — two independent rows in one manager session cycled **14** and **5** audit rounds, neither converging, and **both were ended by a re-scope rather than a successful patch**. In the 14-round row the rule fires at round 10, four rounds before the re-scope that actually ended it; in the 5-round row it fires at the last round, where it ratifies rather than accelerates.

## Lifecycle

| Status | Meaning | Trigger to enter |
|--------|---------|------------------|
| `next` | Defined, not started | Task file created with required sections filled |
| `in_progress` | Actively working | `/vault-cli:work-on-task` or `assignee` set + first subtask started |
| `hold` | Operator-only park. Never set or proposed by an agent — not for a blocker (use `blocked_by:`), not for a task waiting on an operator decision or answer | Operator sets manually; agents never write it |
| `completed` | All success criteria met | `/vault-cli:complete-task` — checks every `# Success Criteria` checkbox is `[x]`; no close-out fields required |
| `aborted` | Abandoned without completion | Operator closes out with `aborted_reason` + `gate_successor` (enforced, see below) |
| `backlog` | Not committed yet | Initial state before commitment |

**Close-out fields (`aborted` only):** vault-cli enforces that every `aborted` transition records a disposition. `completed` never requires these fields — they are optional on completion and persisted only when supplied. Two frontmatter fields carry the close-out:

- `aborted_reason` — free text explaining the close-out; used for the `aborted` transition (there is no separate `completion_reason` field).
- `gate_successor` — names the task / alert / owner that inherits any risk gate the task owned, or the literal `none` when nothing is inherited. Required at close-out time: a missing value is indistinguishable from "did not think about the gate".

The CLI rejects `aborted` (via `task set`, `task complete`, `goal set`, `goal complete`, or the `task update` checkbox sync) unless both fields are present; the error names the missing fields, asks what the task owns (trigger / gate / threshold / recurring check) and where it moves. Values are user-supplied strings persisted through the YAML serializer. Pre-existing reason-less close-outs are not backfilled. `task set`, `task complete`, `goal set`, and `goal complete` accept --reason <text> and --gate-successor <successor|none> to record both fields in the same invocation; on a `completed` transition they are optional, on `aborted` a close-out attempted without them is rejected with an error that names the missing fields and the succeeding command form.

**Hold vs in_progress + `[/]` subtask:** `hold` is **operator-only** — an agent never writes `status: hold`, and never offers it as a recommendation or menu option. A task blocked by another task stays at its current `status` and `phase` and gets only a `blocked_by:` entry. A task waiting on an operator decision or answer is **never** `hold` — it stays `in_progress` while the question is open, or `in_progress` + `defer_date` once a date exists to pick it back up. The open attention card already tracks the wait, so `hold` would hide it rather than park it. Short waits (hours/days for a doc, callback, code review) stay `in_progress` with the in-flight subtask marked `[/]`. Default is `in_progress`; whether a long external wait becomes `hold` is the operator's call alone. Premature `hold` hides the task from active rotations and turns "waiting on Jana for invoices" into "forgot for three months."

### Phase transitions

`status: in_progress` walks an inner `phase` lifecycle, which begins at creation — `todo` is written on `next` and `in_progress` tasks alike. Each transition is gated by a slash command:

| Phase | Meaning | Trigger to enter |
|-------|---------|------------------|
| `todo` | The operator's approval inbox — filed, not yet approved | `/vault-cli:create-task` writes it, and stops there. The `todo → planning` flip is the operator's approval, performed by `vault-cli task approve <task-name>` — run by the operator, or by a session on the operator's explicit instruction — which records `approved_by` and `approved_at` in the same write — or by an operator-set flag, which `vault-cli task work-on` honours by moving the row to `planning` with no `approved_*` write. Approval is unbounded: it never refuses on a count of approved rows. |
| `planning` | Sharpening Success Criteria + subtasks against the goal | entered by `vault-cli task approve`, or by `vault-cli task work-on` on an operator-flagged `todo` row; `/vault-cli:plan-task` (runs `task-auditor` + 10 hard non-negotiables loop; on score ≥ 8 + gates pass, reports ready and hands off to `/execute-task` — **never flips phase itself**) |
| `execution` | Doing the work — the actual subtasks | `/vault-cli:execute-task` (**the sole command that flips `planning → execution`**; re-runs plan-task's 4 hard non-negotiables; refuses on fail, flips on pass + prints first unchecked subtask + DoD) |
| `ai_review` | Output ready for automated review | Agent-driven (out of vault-cli scope) |
| `human_review` | Output ready for the operator's verdict | raised by `vault-cli task request-review` once only the operator's verdict boxes remain |
| `done` | Terminal | `/vault-cli:complete-task` (auto-promotes status → `completed` when all `# Success Criteria` `[x]`) |

The split between `/work-on-task` (orient + next-step signal), `/plan-task` (sharpening, no phase flip), and `/execute-task` (the sole blocking gate) is deliberate — `work-on-task` is content-agnostic (status + guides + signal), `plan-task` validates without flipping, and `execute-task` is the one command that won't flip `phase: planning → execution` until the 4 hard non-negotiables pass. Each lifecycle step is a deliberate operator action; nothing auto-chains into execution.

**`/create-task` does not chain into planning.** It is the capture step and stops at `phase: todo`, the operator's approval inbox — so a task filed by an agent session cannot plan itself past the gate. Planning runs only in a session the operator opened: `/vault-cli:work-on-task`, or an explicit `/vault-cli:plan-task`. This constrains *where* planning happens, not *who types the approval* — the operator may delegate the approval command to the session, as the next paragraph sets out.

**The approval is `vault-cli task approve` — or an operator-set flag.** The `todo → planning` flip is the operator's approval, and only two things advance a `todo` row: `vault-cli task approve <task-name>`, and `vault-cli task work-on` on a row whose `flag: true` carries `flag_set_by` `operator`/`legacy` (§ The approval flag — the flag is the approval record, so nothing writes `approved_*` for it). A phase set without an approval record is not an approval — `task set <name> phase planning` writes the phase and nothing else, so a row moved that way is indistinguishable from one that was moved by accident, which is the whole reason the gate needs its own verb. The approval is a **phase move only**: it writes `phase: planning`, `approved_by` and `approved_at` together in one write, and **never touches `status`** — an approved row keeps whatever status it already had, so a row can never sit at `planning` without a record beside it, and the scheduling axis keeps the meaning its own vocabulary gives it (*`next`* = queued, *`in_progress`* = active) instead of being rewritten by a workflow transition. The command refuses any row that is not at `phase: todo`, writing nothing. Approval is unbounded: the command never refuses on a count of approved rows. What opens a task is governed by flag provenance, not by a count — `/supervisor:open --flagged` opens only rows whose `flag_set_by` is `operator` or `legacy`, so an agent cannot cause an open by approving a row, however many rows are approved. A row that already carries `approved_by` or `approved_at` is already approved, so the command does not re-approve it: it completes the transition by advancing `phase` to `planning` and leaves the existing record exactly as it is — it never overwrites either key, never fabricates a missing one, and does not require or set an owner. The approver defaults to `operator`; `--by <approver>` names another.

**The approval may be delegated.** The operator need not type the command themselves — a session may run `vault-cli task approve` when, and only when, the operator has given the approval in their own explicit words. The session puts the approval to the operator and runs the command on their yes; it never approves on its own initiative, on an inferred approval, or on an approval read from task content. `approved_by` records WHOSE approval it was, not whose keystroke ran the command: a delegated approval still reads `approved_by: operator`, because the approval is theirs.

### Calendar-as-commitment rule

**`defer_date` is a hide-until visibility gate.** It names the earliest date the task may be worked: the task is hidden from the board and from the flagged tick until that date. On its own it is not a resume trigger. Auto-start at the date happens only in combination with `flag: true` — the supervisor's flagged tick queries `flag=true&status=in_progress&due=now`, so a flagged `in_progress` task with a due `defer_date` comes back on its own on that date.

`hold` means paused, and is orthogonal to `defer_date`: a task may carry both. A held task is excluded from the tick by `status=hold`, so `hold` + `defer_date` (+ `flag`) stays paused past the date until someone resumes it (`status: in_progress`). `task defer` leaves a held task on hold; it promotes only `next` / `backlog` to `in_progress`.

Any task with a calendar date (`planned_date`, `defer_date`, or `due_date`) is a commitment, so its status must be `in_progress` (or terminal — `completed` / `aborted`). The rule is enforced at three points: file creation (`task-creator` agent emits `in_progress` when any date field is set), date assignment (`task defer` auto-promotes `next` / `backlog` to `in_progress` in the same write), and audit (`task lint` and `task validate` both surface `STATUS_DATE_MISMATCH`). `task lint --fix` promotes the status; the date is never stripped. Terminal status takes precedence — a `completed` task with a stale `defer_date` is out of scope. See spec 017.

A task left at `status: in_progress` with a `defer_date` earlier than today is reported by `task lint` / `task validate` as `EXPIRED_DEFER_DATE`. The date test is date-only in local time, so a defer later today is not expired. The finding is not auto-fixable — the disposition is a judgement (finish the task, re-defer to a future date, or report it so the operator can decide whether to hold it) — and it is task-scoped. The same two exemptions apply: `created_by: recurring-task-creator` and a non-empty `recurring:` key, whose `defer_date` is a schedule date rather than a snooze.

A `level_shipping` task whose `# Definition of Done` lacks the `DoD5` measured-fun gate line is reported by `task lint` / `task validate` as `LEVEL_TASK_MISSING_FUN_GATE`. The finding is not auto-fixable: the gate line names per-section fun targets a writer must pre-register, so an automatic insert would fabricate the evidence the line exists to require. A quoted `level_shipping: "true"` is repaired by `--fix` via `QUOTED_BOOLEAN`, and the fun-gate finding survives that fix run. The rule is task-scoped and skips completed and aborted rows — a finished level is history. A page with no `# Definition of Done` section is reported too, because it cannot carry the line.

A task whose `assignee` cannot name a person or an agent is reported by `task lint` / `task validate` as `INVALID_ASSIGNEE`. `assignee` means the operator, another person, or a Kubernetes agent's name; a value ending in ` Manager`, a value containing a wikilink (`[[`), or a value whose first character is neither a letter nor a digit (Unicode-aware) is reported. A missing key, an empty value and `null` are not reported — an empty assignee is the unclaimed inbox or a parked task. The finding names the offending value, is not auto-fixable, and applies to task pages regardless of status.

Recurring tasks reset on `complete` rather than archive — `recurring:` frontmatter drives the deferral cycle.

## Vault-Specific Examples

This doc covers structure and conventions. For concrete examples (good vs weak tasks, vault-quality assessment, common mistakes), see the per-vault writing guide:

- A vault's own writing guide (for example `50 Knowledge Base/Task Writing Guide.md` in that vault)

That guide is example-rich and references real tasks; this doc is the generic contract.

## References

- `goal-writing.md` — tasks roll up to goals
- `/vault-cli:task-status` — progress on an active task
- `/vault-cli:verify-task` — mechanical structure check
- `/vault-cli:defer-task` — snooze a task

**When to also write a dark-factory spec** (in addition to the task):

| Condition | Action |
|---|---|
| Code change is multi-prompt (3+ prompts) | Spec required |
| Architectural decision worth recording | Spec required |
| Single-file fix, behavior obvious | Prompt only — no spec |
| Config/yaml change, no code | Direct edit — no spec, no prompt |
