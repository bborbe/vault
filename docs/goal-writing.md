---
tags:
  - guide
  - goal
---

A goal is a personal-ambition deliverable that takes weeks-to-months to achieve and breaks down into ≤ 8 tasks. It states *what* will be true when done, not *how* to get there.

## TL;DR

- **Use for**: personal ambitions, weeks-to-months, ≤ 8 tasks
- **Create**: `/vault-cli:create-goal "<title>"`
- **Audit**: `/vault-cli:audit-goal "<title>"`
- **Sections**: Summary → Impact → Status Summary → Success Criteria → **Non-goals** → Tasks → Related
- **Forcing functions**: Non-goals enumerated; every task contributes to ≥ 1 success criterion

## Goal

Produce a goal page that an agent can scaffold, audit, and complete without ambiguity. Every section is binary-checkable; the contract holds whether the goal is operational, learning, or project-shaped.

## When to Write a Goal

| Situation | Goal? |
|-----------|------|
| Personal ambition you WANT to achieve, weeks-to-months effort | Yes |
| Specific measurable deliverable | Yes |
| Supports a theme or objective | Yes |
| Operational task taking days | No — write a task |
| Ongoing strategic direction (years, never-ending) | No — write a theme |
| Quarterly outcome (3-12 months, multi-goal umbrella) | No — write an objective |
| Lifetime aspiration | No — write a vision |

## Creating a Goal

Use the slash command:

```
/vault-cli:create-goal "<title>"
```

The command invokes `goal-creator`, which scaffolds a file in the configured vault's `goals_dir`. The agent reads vault config via `vault-cli config list --output json` — never hardcode paths.

## Title & Filename

**Title = deliverable.** Filename = title (Obsidian renders the filename as the page title — no separate H1 needed).

**Rules:**

- State the outcome, not the activity ("Deploy automated trading system" beats "Work on trading system")
- Be specific about what you're creating
- Avoid ambiguous titles that could mean multiple things

**Quick test:** can someone read just the title and know exactly what "done" looks like? If no, revise.

**Title sniff test — outcome vs mechanism:** does the title describe the OUTCOME (what you get when done) or the MECHANISM (what you build)? Prefer outcome.

| Mechanism (weak) | Outcome (strong) | Why |
|---|---|---|
| "PR Reviewer Operator UX" | "On-Demand PR Review Trigger" | "Operator UX" describes the surface; "On-Demand Trigger" names what you can now do |
| "Release Agent - Extended" | (split into focused goals) | "Extended" describes phase, not outcome; can't pass the sniff test on its own |
| "Release Agent" | "Release Agent - Base" | Adding "- Base" clarifies the goal owns MVP scope, not the perpetual hardening that follows |
| "Phase-Gated Task Flow" | "Phase-Gated Task Flow" | Accepted — "phase-gated" *is* the outcome (predictable flow); mechanism and outcome coincide |

When the title still describes a mechanism after one rewrite, the goal itself may be a "big collection goal" — split first, then title each split.

This is the goal-level form of the **problem-vs-solution** principle from `task-writing.md` — same idea, scoped to weeks-of-work surface.

### Tooling-Category Exception

For goals under `category: tooling` whose deliverable IS the tool, an artifact-shaped title and tool-existence summary pass the sniff test even though they read as mechanism on the surface. Examples:

| Title | Verdict | Why |
|---|---|---|
| "Multi-Provider Claude Code Proxy" | Accepted under tooling exception | The proxy IS the deliverable — naming the artifact names the outcome |
| "Goal-Writing Assistant" | Accepted under tooling exception | The assistant IS the deliverable — reaching for it by default IS the world-after-ship |
| "Release Agent - Base" | Accepted under tooling exception | The `- Base` suffix scopes the artifact to MVP (already canonical example above) |

**Rule:** when the user's framing is `"I have a <tool> that does X"` / `"<Artifact> exists and I reach for it"`, accept it as a tooling goal — the artifact IS the outcome. **Don't bounce back to outcome-only.** Still apply Summary discipline (lead with the state-of-the-world the artifact creates, not "I am building X"), but accept the artifact noun in the title.

When NOT to apply: goals where the tool is a means to a separate outcome (e.g. "Reduce backlog by 50%" via a tool — outcome is the backlog reduction; tool is the mechanism). Tooling category is for goals where shipping the artifact = the win.

## Naming Method

Apply this before proposing any title. The failure it prevents is a name that captures one symptom while the goal covers the wider problem — the name then misleads scoping and linking for the whole life of the goal.

1. **List the symptoms** — what keeps happening that prompted this goal. One line each, in the language the complaint arrives in.
2. **Five whys** — ask why until the answer is about the user (usually the operator), not the mechanism. That root is the level the name must speak to.
3. **Name the end state** that root points at — what is true afterwards, phrased as the world after the work rather than the work itself.
4. **Scope check** — does the name cover every symptom from step 1, or only one? A name that covers one symptom belongs to a task, not a goal. (This is the *name's* scope; the `## Scope Check` preflight further down audits the page's breadth.)
5. **Sniff test** — title alone: can a reader picture the world after? If they picture work happening, rewrite.

**Levels.** The same method applies at every level; what changes is how much of the name is *why*:

| Vault level | Jira analogue | What the name states |
|---|---|---|
| Topic | Epic | the domain and the outcome it serves |
| Goal | User Story | the end state or capability a user gets |
| Task | Task / Issue | the problem or the observable outcome |

Higher levels name more *why*, lower levels may name *how*. A name that would fit any of the three rows is scoped wrong — check it against the row for the level you are writing.

**Carve-out — when the action IS the deliverable:** recurring routines, mandated upgrades and deploys (`Upgrade Kafka to 3.9.1`, `Weekly Review - 2026W43`) may use a solution verb, because no design pivot is possible.

## Summary (First Sentence)

The first sentence of the goal body is the **outcome statement** — the same rule as Title & Filename, scoped to one sentence. Tells the reader what's true when the goal is done, in plain language. The *how* (mechanism, architecture, refactor steps) belongs in `# Impact` (as an "Approach" lead paragraph) or in linked design docs — never in the opening sentence.

**Rules:**

- Lead with the outcome, not the activity ("Reduce X from Y to Z" beats "Build Z by doing W")
- One sentence is enough; second sentence adds quantification or scope, not mechanism
- Avoid "via X" / "by doing Y" / "through Z" — these are mechanism leaks pretending to be outcome
- Same problem-vs-solution principle as Title & Filename, just at sentence scope

**Sniff test:** can the reader, after one sentence, picture the *world after the goal ships*? If they instead picture the *work happening*, rewrite.

| Mechanism (weak) | Outcome (strong) | Why |
|---|---|---|
| "Split monorepo + build /launch-agent plugin for new-agent scaffolding." | "Reduce new-agent creation from multi-day setup to a ~30-minute slash-command flow." | Strong version names the new state of the world (creation time drops); weak version describes the build work. |
| "Refactor the auth layer to use OAuth2 with PKCE." | "Make first-time user login work in one click instead of three forms." | "Refactor the auth layer" is mechanism; "first-time login in one click" is the user-visible outcome that motivates the refactor. |
| "Set up Prometheus + Grafana for agent observability." | "Make per-pipeline agent token spend visible within 5 minutes of any run." | The mechanism (Prometheus + Grafana) is one of several stacks that could deliver the outcome. |

When the summary still reads as activity after one rewrite, check whether the title also fails the sniff test — two failures signal an activity-shaped goal; split before rewriting either section.

## Goal Structure

### Frontmatter

```yaml
---
status: next
page_type: goal
created: "2026-01-05"                            # required — the date the goal was created; the start of its cycle time
priority: 3                                      # optional, 1-3
category: <domain>                               # optional
timeline: 2026-MM-DD to 2026-MM-DD               # optional, ≤ 4 weeks for tactical goals
objective: "[[Parent Objective]]"                # optional
objectives:                                      # optional
  - "[[Parent Objective]]"
themes:                                          # optional
  - "[[Parent Theme]]"
blocked_by:                                      # optional — dependencies; unblocks when all complete
  - "[[Blocker Goal]]"
binding: <free text>                             # optional — the hard deadline/constraint
                                                 # gating the completion verdict; rendered on
                                                 # the status anchor line ("binding: <value>")
launcher: cc-private-claude                      # optional — default launcher for this goal's tasks
claude_session_id: <session id>                  # optional — written by claude-supervisor; surfaced by list
claude_session_host: <host>                      # optional — machine that created the session; written with the id
---
```

`created` records the date the goal was created — the start of its cycle time. A completed goal without it has a completion date and no duration, so its cycle time cannot be read at all; `vault-cli goal lint` reports such a goal as `COMPLETED_GOAL_MISSING_CREATED`.

**The auditor and the lint disagree on history, deliberately.** `goal-auditor` grandfathers a goal that carries no `created` — it treats the missing field as "not applicable" rather than a defect, because a pre-rule goal cannot be blamed for a field that did not exist. `goal lint` does not grandfather: it reads the vault as it stands, so the first run after upgrading reports every historical completed goal without a `created` key. That report is a to-do list, not an instruction to backdate history — record a real start date where one is known, and accept that some goals have no recoverable start date at all. Two sources are legitimate: the date the goal was actually created, set with `vault-cli goal set "<name>" created 2026-01-05`; or, when that is not remembered, the commit that first added the file — `git log --follow --diff-filter=A --format=%ad --date=short -1 -- "<path>"`. Use `--follow`: without it every file that survived a directory renumbering resolves to the rename commit, and the whole set collapses onto one date.

`launcher` names the launcher script (basename, e.g. `cc-private-claude`) that this goal's tasks open with via `/supervisor:open` and the vault-ui Open button. Precedence: task `launcher` > goal `launcher` > the vault's configured `claude_script` — a task's own value overrides the goal's. Absent on both → the vault default, unchanged. The value is not checked against a launcher list, but it must match ^[A-Za-z0-9._/-]+$ with no `..` segment; anything else is refused.

`status` valid values: `next`, `in_progress`, `backlog`, `hold`, `completed`, `aborted`. `todo` is accepted as a legacy alias for `next` on read; do not write it.

### Phase and approval

`phase` walks `todo → planning → execution → done`, and `todo` is the operator's approval inbox — the same phase lifecycle tasks carry. `vault-cli goal approve "<name>"` performs the `todo → planning` transition and records `approved_by` (default `operator`; `--by <name>` names another) and `approved_at` in the same write. `vault-cli goal set "<name>" phase planning` is refused on a `todo` goal, and the refusal points at `goal approve`: a phase set without an approval record is not an approval. This is the same contract as `task approve`, stated in full in `task-writing.md` § Phase transitions: approval is unbounded for both, and neither counts approved rows nor refuses for being over a limit.

The walk ends at `done`, and both terminal statuses end it the same way: a terminal status carries phase: done, written by the same mutation that writes the status. `vault-cli goal complete "<name>"` and `vault-cli goal set "<name>" status completed|aborted` therefore set the phase in the write that sets the status, so a goal cannot close out with a stale non-terminal phase. The converse holds too: a non-terminal status change leaves the phase untouched — `goal set <name> status in_progress` moves the status without moving the phase. (`goal approve` is the exception, not an example: it performs the `todo → planning` transition and does move the phase. `goal defer` sets only a defer date and touches neither.) Note that `goal set <name> status in_progress` on a `done` goal is not refused by the CLI, so reopening a terminal goal leaves it at `phase: done` until someone sets the phase explicitly.

A goal with no `phase` key is exempt from the gate and cannot be approved; set `phase: todo` first. A goal that already carries `approved_by` or `approved_at` is refused rather than re-approved, and the refusal writes nothing.

### The flag (`flag`)

A goal's `flag` is a real YAML boolean, written by `vault-cli goal set "<name>" flag true --by <actor>` — the same contract as `task set`. The write stores `flag: true` (or `flag: false`) unquoted and, for a truthy value, records the actor as `flag_set_by` and the instant as `flag_set_at` in the **same single write**, so no reader can observe a flagged goal without its provenance. `--by` defaults to the literal `unknown`, is accepted only for the `flag` key, and a truthy flag with a blank actor is refused before anything is written. Writing `flag_set_by` or `flag_set_at` directly is refused: they exist only as evidence of the invocation that set the flag. `vault-cli goal clear "<name>" flag` removes the flag and both provenance keys together.

**An operator's truthy flag write also sets `running: true`** in the same single write; removing the flag leaves `running` alone, and a `completed` or `aborted` page never gets `running`. Same contract as tasks, and it holds for topics too (`task-writing.md` § The approval flag).

**A truthy flag write also promotes the status.** When `flag` is set to `true` (or `yes`) on a goal parked at `next` or `backlog`, the same single write sets `status: in_progress` (the legacy `todo` alias is promoted the same way where present). A goal already at `in_progress` stays there, and a goal at `completed`, `aborted`, or `hold` is never touched — the flag never demotes and never resurrects a closed or held row. Topics are not affected: `topic set ... flag` records the flag and its provenance but leaves the topic's status alone.

**An operator-set flag is the approval.** `vault-cli goal work-on` advances a `phase: todo` goal whose `flag_set_by` is `operator` or `legacy` to `planning`, writing no `approved_by` / `approved_at` — the same ruling and the same predicate the task path has used since 2026-11-15 (`docs/task-writing.md` § The approval flag). An agent-set or unattributed flag approves nothing and the goal stays in the inbox, where `goal approve` remains the only exit. This is the only phase `goal work-on` moves: it never advances a goal past `planning`, and it never refuses a row.

### Dependencies (`blocked_by`)

`blocked_by` declares the goals this goal cannot start before. It is a YAML list of goal names; each entry may be a plain name (`Blocker Goal`) or a wikilink (`[[Blocker Goal]]`) — both forms resolve the same way. A scalar value (`blocked_by: Blocker Goal`) is malformed and reads as an empty list, so it never blocks. `vault-cli goal lint` reports a goal whose `blocked_by` is shaped this way; `vault-cli task validate` and `vault-cli task lint` report the task-side equivalent.

Names match goal files in the goals directory, ignoring case and stripping the `[[` `]]` brackets. Resolution is same-kind only: a goal's blockers are goals, never tasks, and never another kind; the lookup is exact-name — a substring is not a match.

The goal is blocked while at least one named blocker is not `status: completed`. A blocker whose file is missing, unreadable, or carries no parseable status counts as **not** completed: the safe default is "cannot verify it is done, so do not start". Only a single status read is performed per blocker — a blocker's own `blocked_by` is never followed, so a dependency cycle leaves both goals blocked and terminates immediately rather than hanging.

Blocked state is derived and is never written. Nothing sets `status: hold` from `blocked_by`, and no command flips a status when a blocker completes. A blocked goal is not moved to `hold`; `hold` stays an operator decision, and a blocked goal usually stays `next` or `in_progress`.

**When the blocker's condition has already shipped, do not record it.** The goal-side equivalent of the exclusion in `task-writing.md` § Dependencies (`blocked_by`). `blocked_by` is read as `status: completed` on the blocker's *file*, and **nothing flips a status when a blocker completes** (above) — so a blocker whose own prose names a condition already **met** (a merge that landed, a release that cut, a binary that deployed) while its file still reads `in_progress` blocks its dependent **forever**: the event already happened and the field is not watching for it. Read the condition the blocker's own body names, from its own source — `gh pr view <n> --json mergedAt,mergeCommit` for a merge, the tag for a release — and if it is already met, record the dependency as prose naming the condition instead of recording the field.

Where it surfaces: `vault-cli goal list --output json` emits `blocked_by` (the raw list) and a computed `blocked` boolean for any goal that declares a dependency list; a goal with no `blocked_by` emits neither key. `/vault-cli:next-task` does not recommend a goal or task whose `blocked` flag is true.

### Topics (`topics`)

`topics` names the topics this goal belongs to — the goal→topic parent relation the completion cascade walks. It is a YAML list of topic names; each entry may be a plain name (`My Topic`) or a wikilink. `[[My Topic]]`, `[[My Topic|label]]` and `[[My Topic#Heading]]` all resolve to the same topic. A scalar value (`topics: My Topic`) is malformed and comma-splits on read; correct it to a list.

Membership in a topic is granted **either** by listing it here **or** by appearing under that topic page's `## Goals` section, and `goal complete` cascades on both. The two are equivalent for closure: a goal with no `topics:` still closes a topic whose `## Goals` names it. Naming the goal in the goal's own `topics:` is the cheaper read — it is one field lookup rather than a scan of every topic page — so prefer it when the relation is known at the goal.

Completing a goal closes it and then attempts every declared topic with the same closure gate, in document order:

```
vault-cli goal complete "<name>"
```

A topic that refuses does not fail the goal: the goal stays completed, the refusal is reported as `parent <topic>: refused — open: <item>`, and the command exits 0. A topic that is already `completed` reports `parent <topic>: completed` and is not rewritten; its own attempt still happens, so a topic can close on a later run after its goal closed earlier.

The cascade runs one level down from the task as well: `vault-cli task complete` closes the task, then every goal in the task's `goals:`, and each goal then attempts its `topics:`. Cascading stops at topic level — a topic's own parents are not attempted. A recurring task never cascades, because it never changes status.

`--output json` carries a `parents` array of `{name, result, open_items}` entries; `result` is `completed` or `refused`, and `open_items` is omitted on a completed entry. The cascade is in-process and fires only on a new complete; nothing retroactively closes pages that are already open.

### The level-shipping field (`level_shipping`)

`level_shipping` is a bare boolean set by the operator on a goal that ships a playable level (P0–P4). It is read only by `goal lint`: the value itself carries no behaviour, it marks the goal as belonging to the measured-fun population so the lint rule below can find it. It is the same key the task rule uses, so one vocabulary names the population on either page type. Write it as a plain YAML boolean (`level_shipping: true`); a quoted `level_shipping: "true"` is accepted by the rule and repaired to the bare form by `goal lint --fix` via the `QUOTED_BOOLEAN` rule. A marker written as `yes` is a string in `gopkg.in/yaml.v3` and does not enable the rule — only `true` and `"true"` (case-insensitive, trimmed) count.

### Session (`claude_session_id`)

`claude_session_id` records the session serving this goal — the manager session that armed it. It is written by the producer — claude-supervisor's manager-resolve step — through the existing generic `vault-cli goal set "<subject>" claude_session_id "$CLAUDE_CODE_SESSION_ID"` verb (and `topic set` on a topic page). This repo adds no setter and no CLI flag of its own; the field is set through those generic verbs, so it is not unsettable. A task page carries the same key meaning the session working that task. When `goal set` / `topic set` replaces a different uuid owner with a non-empty id, the outgoing id is appended to `metrics_sessions` (`session_id` + `started_at`) in the same write; a first bind, the same id, a blank value, or a display-name → uuid rewrite records nothing.

⚠️ The retired second session field is gone: both vaults are migrated, no writer emits it, and no reader resolves it — not claude-supervisor's scripts and not this repo's list read model. A page carrying only the old key therefore emits no session id at all, which is the correct answer rather than a gap.

Where it surfaces: every list command's `--output json` carries `claude_session_id` verbatim when the page's frontmatter sets it, and omits the key when it does not. Because `goal list`, `topic list`, `task list`, `theme list`, `objective list`, and `vision list` share one list read model, the field appears on all six without a page-type condition. The value is read-only in the list model: it is never derived, normalized, or written back.

### Session host (`claude_session_host`)

`claude_session_host` names the machine that created the session in `claude_session_id`: the short host name of a laptop (`burn`) or `k8s/<cluster>` for a cluster job. A session's transcript exists only on that machine, so the field tells a reader on another machine why the session cannot be resumed there.

- It is written in the same write as the id by `work-on` and by `set … claude_session_id`. The writer assumes the session was created on the machine it runs on; when stamping an id from another machine, set `claude_session_host` afterwards. Replacing a display name with a uuid records no host, because the session behind the name may have been created elsewhere.
- Changing or removing the id removes the host, whichever code path does it, so a recorded host never outlives its session. Writing the same id again changes nothing.
- Absent means unknown. That is the normal state of a page written before the field existed and is never an error.
- It never decides whether a session can be resumed. Only a transcript on the local machine does.

**Recording a dependency.** One entry per invocation, appended to whatever list is already there:

```
vault-cli goal add "<name>" blocked_by "[[Blocker Goal]]"
```

`add` never clobbers an existing entry; drop one with `vault-cli goal remove "<name>" blocked_by "[[Blocker Goal]]"`. `set` is not the recording path — `vault-cli goal set "<name>" blocked_by "[[Blocker Goal]]"` is refused, because `set` has no list form for this field. `set "<name>" blocked_by ""` and `clear "<name>" blocked_by` remain the two clears.

**Repairing a scalar-shaped file.** Clear the malformed value first, then record the entry you meant:

```
vault-cli goal set "<name>" blocked_by ""     # or: vault-cli goal clear "<name>" blocked_by
vault-cli goal add "<name>" blocked_by "[[Blocker Goal]]"
```

### Required sections

In order:

1. `Tags: [[Goal]]` (after frontmatter, before content separator)
2. **Summary** — first paragraph after the `---` separator. 1-2 sentences stating the **outcome** (what's true when done) + benefit. See [Summary (First Sentence)](#summary-first-sentence) for the outcome-vs-mechanism sniff test and examples.
3. `# Impact` — strategic value, theme connection, quantified where possible
4. `# Status Summary` — Progress / Current / Next / Blockers (one line each). The prose is hand-written; the **counts** inside it are derived from disk and are checked, not maintained by hand — see [Counts in the Status Summary](#counts-in-the-status-summary).
5. `# Success Criteria` — 3-5 binary, measurable checkbox outcomes — *what we want when done*; every criterion carries an intent clause and an acceptance class (see [Criterion Shape](#criterion-shape--intent-class-stopping-rule))
6. `# Definition of Done` — closure steps that verify completion — *how we know we're done* (peer to Success Criteria; see [Definition of Done](#definition-of-done))
7. `# Non-goals` — 3-7 concrete deferrals (what's out of scope; link follow-up tasks/goals)
8. `# Tasks` — 1-8 task wikilinks, each naming the criterion it closes (`[[Wikilink Task Title]] — closes SC<n>`, NOT bold text + description; see [Format mandate](#format-mandate)), business-value milestones in logical order. See [Tasks as Business-Value Milestones](#tasks-as-business-value-milestones). The 4-8 range is a soft cap, NOT a floor — 1 task is fine for small goals; don't pad to hit a number.
9. `# Related` — themes / sister goals / docs

Optional: `# Risk Management` (appendix for high-stakes goals).

### Counts in the Status Summary

The `# Status Summary` prose is hand-written — a manager writes the reading, the next step and the blocker. But any **number** in it is a copy of something already on disk, and a copy goes stale the moment a child task closes.

Every count in the section is derived from disk and checked by one command:

```bash
vault-cli goal counts "<name>"            # print the derived figures
vault-cli goal counts "<name>" --check    # compare them to the page; exit non-zero on a disagreement
```

What is derived, and from where:

| Figure | Source |
|---|---|
| Child rows — total / completed / aborted / open | every task whose `goals:` frontmatter names this goal, matched after the link is normalised (`[[Name]]` and `[[Name|alias]]` both count as `Name`) |
| `SC n/m` | the `# Success Criteria` checkboxes on the page itself |
| `DoD n/m` | the page's closure section — `# Definition of Done` on a goal, `# Completion Gate` on a topic |

`--check` compares the child-task figures as well as the `SC` and closure tallies. A child figure is only read from a line that names the child population, so a line must spell the total as `<n> task rows`, `<n> member tasks` or `<n> member rows` (a `<n>/<m> …` form uses the denominator as the total). On such a line the figures `<n> completed`, `<n> aborted` and `<n> open` are compared too.

Phrasings that count a **different population** are deliberately not compared: `tracked tasks` and `linked tasks` (a different membership), a bare `<n> rows` (the `# Tasks` list), `<n>/<m> boxes` and `<n> done / <n> open` (checkbox and done/open tallies), `9 of 10 completed` (a fraction with a different denominator), `50 completed/aborted` (a terminal count), `9 completed goals` (goals, not tasks) and `2 aborted as moot` (a narrative use). A line marked `historical`, `superseded`, `snapshot`, `as of <date>` or `refreshed <date>` records an earlier reading and is skipped, and at most one mismatch is reported per figure per page.

The counts are derived from the task files the command can read. A file it cannot read or parse is not silently dropped: its name is printed on a `skipped:` line (and carried in the JSON `skipped` field), so an incomplete task set is visible rather than presented as complete.

⚠️ **Child rows come from the `goals:` relation, never from the `# Tasks` list.** The `# Tasks` list mixes membership with context — it carries rows that are not tasks and omits members that were never listed — so counting it reports a different number than the relation does. The relation values are wikilinks, so a comparison must normalise them first.

⚠️ **The command writes nothing.** It reports a stale figure; it never rewrites the section. The prose stays hand-written, and a disagreement is the manager's to resolve. A count the parser does not recognize is not compared, so an unusual phrasing is never reported as an error.

The same rule and the same verb exist for topics (`vault-cli topic counts "<name>" --check`), where a child is a task naming the topic through `goals:`, `topics:` or `topic:`.

### Non-goals — the scope-creep guard

Adopted from dark-factory spec convention. Forces explicit articulation of what's out of scope BEFORE the task list bloats.

**Good non-goals:**

```markdown
# Non-goals

- Auto-retry of transient agent failures — separate concern, [[Auto-Retry Transient Agent Failures Before Human Review]]
- Refactoring existing CRDs (assignee names stay as they are)
- Backfilling historical tasks — only new emissions get the new shape
```

**Bad non-goals:**

```markdown
# Non-goals

- We won't be perfect
- Anything not in tasks
```

**Rules:**
- 3-7 items typical. Fewer = scope wasn't really challenged. More = goal itself is too broad.
- Each item is a *concrete* deferral, not a vague disclaimer.
- Link follow-up goals/tasks where the deferred work lives.
- After drafting tasks: re-read Non-goals. If any task is also listed under Non-goals, fix one or the other.

When in doubt: if a reader might ask "does this goal include X?" and the answer is no, X belongs in Non-goals.

## Definition of Done

Every goal has TWO sides:

| Section | Question | Example |
|---------|----------|---------|
| `# Success Criteria` | **What is true when this goal ships?** (outcome) | "All 5 must-fix items shipped — correctness + security restored" |
| `# Definition of Done` | **How do we verify it actually shipped?** (closure) | "All PRs merged. Dev + prod tested. Goal page synced." |

The Success Criteria side says *what we want*. The DoD side says *how we know we're done*. Both are required; they are NOT alternative phrasings of the same content. Conflating them is the failure mode that lets goals close with PRs still open or prod never tested.

### Required content

The DoD section MUST contain ≥2 binary checkboxes covering closure (`PR merged`, `branches deleted`, `tested on dev`, `tested on prod`, `goal page synced`, etc.). Placeholder like "see closure patterns" without concrete steps is rejected.

A `level_shipping` goal whose `# Definition of Done` lacks the `DoD5` measured-fun gate line is reported by `goal lint` as `LEVEL_GOAL_MISSING_FUN_GATE`. The finding is not auto-fixable: the gate line names per-section fun targets a writer must pre-register, so an automatic insert would fabricate the evidence the line exists to require. A quoted `level_shipping: "true"` is repaired by `--fix` via `QUOTED_BOOLEAN`, and the fun-gate finding survives that fix run. The rule is goal-scoped and skips completed and aborted rows — a finished level is history, and the rule fires while the goal is still open, before it closes on the rating rubric plus green CI alone. A page with no `# Definition of Done` section is reported too, because it cannot carry the line.

### Use the canonical references

Don't re-derive the checklist from scratch. Reference the shared guides + add project-specific extras inline:

```markdown
# Definition of Done

See [[Goal Closure Checklist]] for the generic 6-section structure (Code shipped / Build+tests / Regression gate / Dev→Prod / Vault sync / Cleanup).

For the artifact this goal ships, copy the matching block from [[Closure Patterns]]:
- K8s-deployed service → use [[Closure Patterns#Pattern — K8s-Deployed Service]]
- CLI tool / binary → use [[Closure Patterns#Pattern — CLI Tool / Binary]]
- Docs / markdown → use [[Closure Patterns#Pattern — Docs / Markdown]]

## Project-specific extras

- [ ] (extras for this goal — e.g. "verify Hue lights still pair", "run TDR batch review")
```

### Migration note

Goals authored before this section existed sometimes embed closure steps INSIDE `# Success Criteria` (e.g. an SC item like "PR merged + dev deployed"). That pattern is **deprecated but accepted** — the auditor flags it as WARN, not MAJOR, so existing goals don't break. New goals MUST use the peer `# Definition of Done` section.

### What does NOT belong in DoD

- The actual work (lives in `# Tasks`)
- Outcome statements (lives in `# Success Criteria`)
- Implementation choices (lives in linked task pages or specs)
- A box that restates closing itself ("all Success Criteria checked", "goal page synced") — closing is the gate's job, not a criterion (rule: `self-closing`)
- A box that requires tasks or children to be completed — a goal closes on its own criteria, never on its children's boxes (rule: `child-required`)

DoD is the gate, not the plan.

### Anti-pattern: soak-time DoD on personal-laptop tools

For goals shipping personal-laptop tools the operator drives interactively, **the operator IS the runtime monitor.** Avoid time-based bake-in DoD items:

| Soak-time (weak) | Exercise-now (strong) | Why |
|---|---|---|
| "Runs for 1 working day with no manual workarounds" | "All 4 providers reached in one Claude Code session — evidence: `[route] <provider> 200` log line per provider, same PID" | Operator notices breakage immediately; time-based bake adds no signal beyond exercise-now |
| "No regressions for a week of normal use" | "Three real goal-drafting sessions complete end-to-end with 0 MAJOR audit findings" | "Regression" requires immediate exercise to detect; a week of no-use doesn't bake anything |
| "Service runs unattended for 24h" | (acceptable only on prod services with silent-degradation risk — k8s, multi-user, trading hot path) | The operator's attention IS the heartbeat for laptop tools |

**Rule:** for personal-laptop tools (CLI tools, slash commands, single-user daemons, scripts), prefer **exercise-now** verification ("all paths reached", "first-pass audit clean", "real-task completed end-to-end") over **time-based bake** ("runs for N hours/days without incident"). Soak-time is appropriate ONLY when silent degradation is a real risk (production services, multi-user, autonomous overnight jobs) — flag explicitly when used.

This anti-pattern mirrors the [Adversarial Laziness Test](#adversarial-laziness-test): a soak-time DoD item passes by *not breaking*, which the laziest implementation already achieves (just don't deploy and time passes anyway). Replace with an evidence-shape SC or a concrete closure step.

## Scope Check

Before approving a goal, verify these signals:

- **Task count ≤ 8**, all tasks contribute to ≥ 1 success criterion
- **Tasks-to-criteria ratio ≤ 2.5×** (e.g. ≤ 8 tasks for 3 criteria)
- **Non-goals enumerates 3-7 deferrals** — not vague disclaimers
- **All tasks share one mental model** (one operator outcome, one domain)
- **Goal title states an outcome**, not an activity or capability (passes the outcome-vs-mechanism sniff test — see [[#Title & Filename]])
- **Summary first sentence states an outcome**, same sniff test at sentence scope (see [[#Summary (First Sentence)]])

If 3+ smells fail → goal is over-scoped. Split into multiple goals or move items to Non-goals.

## Tasks as Business-Value Milestones

Tasks under `# Tasks` are **business-value milestones**, not code-change slices (WBS rows). Each task delivers a *shippable improvement* — a usable state of the world.

### Decision rule

> If each item could be a shippable milestone → N separate tasks.
> If sequential steps within one milestone → 1 task with N inline subtasks.

| Business-value milestone (right) | WBS slice (wrong) | Why |
|---|---|---|
| "Allow Claude Code to pass through the proxy" | "Implement config-driven routing core" | First names a shippable state ("I can use it for one provider"); second is one slice of effort |
| "Add config + other providers" | "Add four provider adapters" / "Carry over fallback semantics" | First names a usable extension; second is implementation breakdown that lives inside the task |
| "Set up project skeleton at GitHub" | "Define provider config schema for YAML" | First is foundation (explicitly framed); second is a code-change inside the foundation work |
| "Dogfood `/launch-goal` on 3 real goal ideas and log observations" | "Run launch-goal once" / "Write observations file" | First is the milestone; second is the inline subtasks |

### Decomposition hierarchy (explicit)

```
Goal (file) → linked Tasks (wikilinks, separate files) → inline Subtasks (checkboxes inside the task file)
```

- **Goal-level tasks** are `[[Wikilinks]]` to separate task files.
- **Task-level subtasks** are checkboxes INSIDE the task file (`- [ ] …`). Atomic work units, no independent identity, no separate files.
- **Never** create sibling task files for subtask-shaped work. Don't recreate file-link hierarchy below the task level. See `task-writing.md` § Subtask Hierarchy for the task-side view.

### Format mandate

In the goal file body, the `# Tasks` section MUST render each task as a `[[Wikilink Task Title]]`:

```markdown
# Tasks

1. [[Allow Claude Code to Pass Through the Proxy]] — closes SC1
2. [[Add Config and Other Providers to the Proxy]] — closes SC2, SC3: providers configured from YAML
```

**Every entry names the Success Criterion it closes** — `— closes SC<n>` (several: `— closes SC2, SC3`), optionally followed by `: <clause>` saying how. Each named `SC<n>` must exist in this goal's `# Success Criteria`. An entry that closes no criterion is scope creep: add the criterion it serves, or move the task to `# Non-goals` / another goal. A foundation task names the criterion it enables: `— closes SC1: foundation, enables the proxy`. Goals with `created` before `CLOSES_SC_REQUIRED_AS_OF` are grandfathered — the constant and its date live in `bborbe/vault-cli`'s `agents/goal-auditor.md`. The rule grades the rendered `# Tasks` lines only: a goal whose list is absent has nothing to grade, and the remedy for a flagged line is to fix that line (membership itself stays in the tasks' `goals:` frontmatter, see below).

NOT bold text + description:

```markdown
# Tasks

1. **Allow Claude Code to pass through the proxy** — single-provider end-to-end…
2. **Add config and other providers** — yaml schema, mapping, adapters…
```

Why: Obsidian renders `[[Wikilinks]]` as clickable; clicking auto-creates the task file with the title. Bold-text + description disables the auto-create path and forces manual `/vault-cli:create-task "<title>"` invocation. The wikilink form preserves both paths.

**Title rules** (applied at goal-write time):
- Title-Case
- No `/`, `.`, backticks, `:`, `*`, `?`, `"`, `<`, `>`, `|` (Obsidian filename rules)
- Required reference after the wikilink: `1. [[Task Title]] — closes SC2`, optional clause: `— closes SC2: <how>`

> **2026-09-19 — the goal-side list is no longer written by tooling.**
> `# Tasks` is a denormalised copy of the tasks' own `goals:` frontmatter, and it drifted
> from it: measured in the Personal vault, **111 of 259** non-terminal declarations had no
> matching entry, and the largest ongoing class was attached to tasks *after* creation, on
> a path where no code runs at all (a hand edit in Obsidian). `task-creator` no longer
> appends here and `vault-cli task complete` no longer flips a checkbox here. **Nothing
> generates the list** — an earlier revision of this note said it was *derived from `goals:`
> frontmatter*, which was never true and is corrected here: what shipped was the removal of
> the writer, not a renderer. A copy that no writer can keep in step is not repaired by
> writing harder on the one path that does run.
>
> The format rules above still describe what a rendered entry looks like, because existing
> pages still carry a stored list. **Treat a stored `# Tasks` entry as a cache that may be
> stale** — the membership record is `goals:` frontmatter on the tasks — until a writer holds
> the two in step. See the 2026-10-09 note below: that writer now exists, and it is not here.
>
> **How a program enumerates a goal's tasks** (the contract, unchanged and already
> available — no consumer needs to scan the directory itself):
>
> ```bash
> vault-cli task list --goal "[[Goal Name]]" --all
> ```
>
> The filter compares the **raw frontmatter value** (`taskHasGoal` is a plain `g == goal`),
> so the wikilink brackets are required — and the failure mode is worse than an empty
> result. Verified 2026-09-19:
>
> ```
> --goal "[[Fleet Communication]]"  →  a list of 56
> --goal "Fleet Communication"      →  JSON null, exit 0
> ```
>
> **`null`, not `[]`.** A consumer calling `len()` on it crashes with a type error pointing
> nowhere near the cause; one testing truthiness reads it as *"this goal has no tasks"* and
> reports a clean sweep. Both wrong, neither loud. Any implementation must treat `null` as
> an **error**, not as empty.
>
> Consumers that used to cross-check the stored `# Tasks` list against frontmatter —
> `/supervisor:worker-manager`'s goal branch is one — now have one side only, and must read
> both sides from frontmatter.

> **2026-10-09 — Branch A supersedes the derived view, and the writer is named.**
> The operator settled the Personal vault's goal criterion SC7 (*"declared membership is
> bidirectional, or the list stops being treated as a source of truth"*) as
> **bidirectional** rather than demoted, so the `# Tasks` list is a maintained surface again
> — but **the writer is not in this repo**, deliberately. It lives in the vault it serves:
> `.claude/scripts/goal-task-link-write.py` (the writer, which imports the read-only
> `.claude/scripts/goal-task-links.py` so the two cannot drift on their counting rules) plus
> `.claude/scripts/goal-task-link-hook.sh`, registered in that vault's `.claude/settings.json`
> as a `PostToolUse` hook on `Edit|Write|NotebookEdit`.
>
> A `PostToolUse` hook fires for every Claude-session write — including the ones
> `task-creator` makes as a subagent — so `task-creator` needs no step-11b of its own and
> must not grow one back. What was wrong on 2026-09-19 was the **timing** (a repair that runs
> outside the filing path is stale by the next autocommit), not the goal of holding the two
> directions in step.
>
> The writer is **additive**: it adds a row for a non-terminal task that declares an existing
> goal, and never removes one. (Since 2026-12-08 it also ticks an existing row's box — see the
> entry below.) Reverse gaps — listed but not declaring at any status — stay
> the measuring script's to report, not the writer's to repair.

> **2026-12-08 — the box follows the child's `status`, and the writer stops being purely
> additive.**
> A `# Tasks` row is a claim about the task's state, not only about its membership: a row
> whose child is `completed` reads `- [x]`; a row whose child is `aborted`, or not terminal,
> stays `- [ ]`. That is the `[[Task Writing Guide]]` § Personal vault criterion trace rule,
> and until 2026-12-08 the writer could not keep it — it only ever appended `- [ ]`, so 85
> completed rows across 21 `in_progress` goal pages still read `- [ ]`.
>
> So writer rule **w1** ("never rewrites a row") is amended: the writer **ticks** an existing
> row when the task's `status` is `completed`, changing the box and nothing else — the
> wikilink and its `— closes SC<n>` / `— supports …` / `— no criterion: …` suffix stay
> byte-identical, and the page keeps exactly one row for the task. It **never unticks**: a
> lowered box is not this writer's to raise, and a task that reopens keeps its tick until
> someone rules on it.
>
> **Two paths, because one cannot cover the writers.** The `PostToolUse` hook sees only
> Claude tool writes. It does not fire for `vault-cli task complete` run from a shell, for a
> hand edit in Obsidian, or for a shell-level frontmatter write — exactly the "any path"
> cases the 2026-09-19 removal was about. A tick written only by the hook would rebuild that
> single-path defect, so the same writer also runs as a periodic pass (`--sync-boxes`,
> vault-wide over `24 Goals/`) from a `SessionStart` hook in that vault's
> `.claude/settings.json`. The hook makes the Claude path instant; the session-start pass
> closes everything else.
>
> **Why not a launchd job** (tried and reverted the same day): a launchd-spawned process
> cannot read a *newly created* file under `<home>/Documents`. The vault's existing
> `com.bborbe.goal-closure-sweep` job works only because its script carries a
> `com.apple.macl` TCC grant; a job pointed at a fresh script exited `2` with
> `Operation not permitted`, and no TCC prompt can appear for a background job. A Claude
> session already holds the folder's access, so the session-start hook needs no grant.
>
> The vault-wide pass **adds no rows**: rule w7 still forbids a vault-wide row backfill,
> which is the aborted `[[Backfill the Missing Goal-Task Links]]`. It only repairs the box of
> a row that already exists, which is why it can be vault-wide when row-adding cannot.

### Foundation/skeleton work

Tasks that enable but don't directly advance an SC are allowed when **explicitly framed** as foundation:

```markdown
1. [[Set Up Multi-Provider Proxy Project Skeleton]] — GitHub repo, license, CI, install.sh (foundation; enables iteration)
```

The audit accepts this when the framing makes "foundation" explicit; otherwise it flags as orphan (task advances no SC).

### Soft cap, not floor

The 1-8 range is upper-bounded. **There is no minimum** — small goals can have 1 task ("Implement the proxy"). Don't pad to hit a number. If the goal genuinely has only one shippable milestone, the file has one entry under `# Tasks`.

## Evidence Shape per Success Criterion

Borrowed from `bborbe/dark-factory` `docs/rules/spec-writing.md` § "Evidence Shape per Acceptance Criterion." Every Success Criterion must declare **what the operator will observe to confirm pass.**

### Acceptable evidence shapes

| Shape | Example phrasing in SC |
|---|---|
| Exit code | "`make precommit` exits 0" |
| Stdout / stderr match | "stdout contains `processed: 42`" |
| Log line | "log line `request_id=<uuid> status=ok`" |
| File presence | "`ls path/to/file` succeeds" |
| File content (diff / grep) | "`grep -n 'pattern' file.md` returns ≥1 line" |
| HTTP response | "`GET /api/x` returns 200 with body matching `{...}`" |
| State transition | "frontmatter `status` transitions `next → in_progress`" |
| Metric delta | "counter `foo_total{label=x}` increments by N after action" |
| Negative evidence | "`grep ERROR run.log` returns 0 lines during the test window" |
| File artifact | "task file under `tasks_dir/` exists with frontmatter `goal: [[X]]`" |

**Every shape above is also a producibility claim.** Before accepting one, confirm the mechanism the SC names can emit that kind of artifact *at all* — an inline slash command has no subprocess, so the `Exit code` row above is unavailable to it; a file the system never writes cannot evidence anything. Stated once in `docs/task-writing.md` § Evidence Shape; cited here, not restated.

### Bad SCs (no evidence shape)

- ❌ "Tests pass" — what test, what assertion, evidence shape?
- ❌ "It works" / "Functionality verified" — narration, not observable
- ❌ "Code is clean" / "Performance improved" — aspirational; needs a metric + threshold
- ❌ "Documented properly" — what file, what content, grep target?

### Good SCs (evidence shape declared)

- ✅ "After `/vault-cli:create-task`, `cat tasks/<id>.md` shows `phase: todo` in frontmatter"
- ✅ "`kubectl -n dev logs <pod> | grep 'job spawned'` returns ≥1 match"
- ✅ "Across 3 dogfood runs, each goal's first-pass `/vault-cli:audit-goal` returns `MAJOR: 0`"

The point isn't to inline test scripts — it's to make the SC's *observable target* unambiguous. The reader (and the operator later doing the work) should know exactly what to check.

## Criterion Shape — intent, class, stopping rule

Every `# Success Criteria` item — and every `# Completion Gate` item on a topic page — carries an intent clause ("so that …") and an acceptance class: **hard invariant** (holds or it does not, no tolerance) or **optimization target** with a stopping rule the operator approves up front. A zero/every criterion names its scope definition and a mechanical inflow stop, and keeps its inventory outside the gating sections. No SC or DoD box requires tasks or children to be completed, no SC or DoD box restates closing itself ("all Success Criteria checked", "goal page synced", "goal page synced (`vault-cli goal complete`)"), and `# Success Criteria` holds no checkbox inventory.

The canonical rule list, with the rule names an auditor finding cites (`intent-clause`, `acceptance-class`, `stopping-rule`, `inflow-stop`, `no-inventory`, `child-required`, `self-closing`), lives in `docs/task-writing.md` § Criterion Shape — this section states the goal-side application and does not restate the table. `agents/goal-auditor.md` § 7a reports a missing part as **MAJOR**; `/vault-cli:plan-goal` § 5 enforces it as a hard non-negotiable; `/vault-cli:execute-topic` § 5 carries it as the fifth structural check.

**The ~7-criteria guidance is advisory.** "Aim for about seven criteria per item. More usually means two items." ([[How Topics, Goals and Tasks Finish]] § How a criterion is written.) More than seven well-formed criteria gets a **note** citing this guidance and never a MAJOR finding — the cap manufactures no findings.

**How it is written.** Put the intent clause in the criterion as a `so that …` clause and its class inline as `Class: hard invariant`, or `Class: optimization target` with `Stopping rule: <rule>`; a zero/every criterion names its `Inflow stop: <guard>`.

## Adversarial Laziness Test

Borrowed from `bborbe/dark-factory` `docs/rules/spec-writing.md` § "Adversarial Laziness Test." Before approving the goal, read your Success Criteria assuming the laziest possible implementation that still ticks every box.

> If the operator wrote `[x]` on every SC tomorrow **without doing the actual work**, would the goal feel done?

If yes — the SCs are under-specified.

### Examples

| SC | Laziest "satisfaction" | Verdict |
|---|---|---|
| "`/launch-goal` works" | `echo "works" > log` | Under-specified — needs evidence shape (which paths exercised? what audit verdict?) |
| "Goal file exists" | `touch <goal>.md` | Under-specified — needs minimum content (which sections? evidence shapes in SCs?) |
| "All 4 providers reachable from one session" | Hard to fake — requires 4 distinct `[route] <provider> 200` log lines in same PID, observable | Specified well |
| "0 MAJOR findings from `/vault-cli:audit-goal`" | Audit is mechanical — can't bypass | Specified well |

### Fix pattern

Replace artifact-existence SCs (`<file> exists`) with **behavior** SCs (`<file> contains section X with content matching Y`). Replace narration SCs (`it works`) with **observation** SCs (`grep <pattern> returns ≥1 line`).

This test runs at the same scope as the [Soak-Time DoD anti-pattern](#anti-pattern-soak-time-dod-on-personal-laptop-tools) — both reject "passes by not doing anything" SCs/DoDs. Soak-time is the time-based variant; laziness is the action-based variant.

## Preflight Checklist

Before approving:

- [ ] What strategic outcome are we achieving? (Success Criteria)
- [ ] How will we verify it actually shipped? (Definition of Done — ≥2 binary closure checkboxes)
- [ ] What's NOT in scope (Non-goals enumerated)?
- [ ] Does every task contribute to ≥ 1 success criterion?
- [ ] Is the goal title outcome-shaped (not activity-shaped)?
- [ ] Is the summary first sentence outcome-shaped (not activity-shaped)?
- [ ] Are tasks weeks-to-months in aggregate (not days, not years)?

## Audit

Always audit before committing publicly:

```
/vault-cli:audit-goal "<goal title or path>"
```

The auditor (`goal-auditor` agent) checks structure, SMART criteria, Non-goals presence, Goal Scope Fit smells (9 indicators of over-scoping; 3+ → flag), and per-task alignment to success criteria.

## Lifecycle

| Status | Meaning | Trigger to enter |
|--------|---------|------------------|
| `next` | Defined, not started | Goal file created with required sections filled |
| `in_progress` | Actively working (limit to 3-5 in flight) | First linked task transitions to `in_progress` |
| `hold` | Blocked or paused | Operator sets manually when the block outlives the current week |
| `completed` | All success criteria met | `/vault-cli:complete-goal` — checks every `# Success Criteria` checkbox is `[x]` |
| `aborted` | Abandoned without completion | Operator sets manually with reason in body |
| `backlog` | Potential future, not committed | Initial state before commitment |

Completed goals are immutable — for new outcomes, create a new goal with `parent_goal: [[Previous Goal]]` if a continuation.

## Vault-Specific Examples

This doc covers structure and conventions. For concrete examples drawn from a real vault (good vs weak goals, vault-quality assessment, common mistakes), see the per-vault writing guide:

- A vault's own writing guide (for example `50 Knowledge Base/Goal Writing Guide.md` in that vault)

That guide is example-rich and references real goals; this doc is the generic contract.

## References

- `task-writing.md` — tasks roll up to goals
- `/vault-cli:goal-status` — progress on an active goal
- `/vault-cli:verify-goal` — mechanical structure check
