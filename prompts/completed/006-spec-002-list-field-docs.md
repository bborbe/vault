---
status: completed
spec: [002-list-field-operations]
summary: 'Updated task, goal, and goals-and-topics docs with the new list fields and added a list field changelog entry under ## Unreleased; make precommit passes.'
execution_id: 15fc93f4-c1f0-5d63-a228-653762054ba5-exec-006-spec-002-list-field-docs
dark-factory-version: dev
created: "2026-12-31T12:40:00Z"
queued: "2026-12-31T12:17:06Z"
started: "2026-12-31T12:39:52Z"
completed: "2026-12-31T12:41:46Z"
branch: dark-factory/list-field-operations
task: 15fc93f4-c1f0-5d63-a228-653762054ba5
---

# Docs, changelog and precommit gate for the list field operations

<summary>
- The task, goal and goals-and-topics docs name the new list fields in their frontmatter samples and tables.
- The changelog records the list field operations under an `## Unreleased` section.
- The full precommit gate passes with the documentation and changelog in place.
- No code behaviour changes in this prompt.
</summary>

<objective>
Bring the repository docs and changelog in line with the new list field operations and confirm the full precommit gate passes.
</objective>

<context>
Read `docs/dod.md` — the definition of done used as this project's validation prompt.
Read `docs/task-writing.md` (`## Task Structure` → `### Frontmatter` YAML sample), `docs/goal-writing.md` (`## Goal Structure` → `### Frontmatter` YAML sample), `docs/goals-and-topics.md` (the goal and topic frontmatter tables), and `CHANGELOG.md` (header preamble and `## v0.11.0`).

The implemented behaviour from prompts 1–2:
- task add/remove `themes`, `objectives`; task remove-only `topics`
- goal add/remove `themes`, `objectives` (existing `topics` unchanged)
- topic add/remove `themes`; objective add/remove `themes`
- `task add topics` and `task set topics` with a non-empty value are refused (a topic contains goals, not tasks; link the goal to the topic instead)
- `set` on a populated `themes`, `objectives` or `topics` list refuses a non-empty value and names `add`/`remove`; an absent/empty field can be set; `set <field> ""` clears
- a refused list field names the allowed list fields for the page type and operation

Coding guides (in the container):
- `/home/node/.claude/plugins/marketplaces/coding/docs/changelog-guide.md`
- `/home/node/.claude/plugins/marketplaces/coding/docs/documentation-guide.md`
</context>

<requirements>
1. **`docs/task-writing.md`** — in the `## Task Structure` → `### Frontmatter` YAML sample, add `themes` and `objectives` list fields (with a short comment and one `- "[[...]]"` entry each), for example:
   ```yaml
   themes:                                          # optional — parent theme links
     - "[[Parent Theme]]"
   objectives:                                      # optional — parent objective links
     - "[[Parent Objective]]"
   ```
   Keep all existing sample lines intact.
2. **`docs/goal-writing.md`** — in the `## Goal Structure` → `### Frontmatter` YAML sample, add `objectives`:
   ```yaml
   objectives:                                      # optional
     - "[[Parent Objective]]"
   ```
   Keep the existing `themes` line and all other lines intact.
3. **`docs/goals-and-topics.md`** — in the goal frontmatter table add a row:
   `| \`objectives\` | Optional list of parent objective links. |`
   and in the topic frontmatter table add a row:
   `| \`themes\` | Optional list of parent theme links. |`
   Keep the existing rows intact.
4. **`CHANGELOG.md`** — add a `## Unreleased` section immediately above `## v0.11.0` (after the existing preamble, never above or inside it) with one bullet describing the list field operations, using a conventional prefix (`feat:`) and containing the lowercase phrase `list field`. Example:
   `- feat: list field operations accept task themes, objectives and topics (remove only), goal themes and objectives, topic themes and objective themes; task add/set topics is refused, set refuses a populated themes/objectives/topics list and names add/remove, and refused list fields name the allowed fields for the page type and operation`
   The bullet must make `awk '/^## /{sec=$0} /list field/{print sec}' CHANGELOG.md | sort -u` print `## Unreleased`.
5. Run the full gate and fix any formatting, licence or lint issue it reports in the changed files.
6. Before finishing, re-run `<verification>` and confirm it passes.
</requirements>

<constraints>
- Docs and changelog only; do not change code behaviour.
- Keep existing doc content and frontmatter sample lines intact; only add the named fields/rows.
- The `CHANGELOG.md` preamble (`# Changelog` title through the SemVer preamble) must not be moved or modified; `## Unreleased` goes directly above `## v0.11.0`.
- Do NOT commit — dark-factory handles git.
</constraints>

<verification>
Run `make precommit` — must exit 0.

Run `awk '/^## /{sec=$0} /list field/{print sec}' CHANGELOG.md | sort -u` — must print `## Unreleased`.

Run `grep -n 'themes' docs/task-writing.md` and `grep -n 'objectives' docs/task-writing.md` — each must print at least one line.

Run `grep -n 'objectives' docs/goal-writing.md` — must print at least one line.

Run `grep -n 'objectives' docs/goals-and-topics.md` and `grep -n 'themes' docs/goals-and-topics.md` — each must print at least one line.

Run `go test ./pkg/ops -run TestSuite -ginkgo.focus="List field" -ginkgo.v` — must exit 0.
</verification>
