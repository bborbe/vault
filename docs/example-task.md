---
status: in_progress
page_type: task
phase: execution
priority: 2
category: tooling
goals:
  - "[[Parent Goal]]"
assignee: bborbe
task_identifier: 00000000-0000-0000-0000-000000000000
flag: true
flag_set_by: operator
flag_set_at: 2026-01-01T09:00:00Z
blocked_by:
  - "[[Blocker Task]]"
planned_date: 2026-01-02
---
Tags: [[Task]] [[Category]]

---

Add a `--verbose` flag to the example command so that a failed run prints its diagnostic steps.

# Impact

Closes SC1 of [[Parent Goal]]: a failed run shows the steps that led to the failure.

# Success Criteria

- [ ] **SC1: The command prints diagnostic steps on failure.** The flag shows the steps, so that a reader can see where the run stopped. Class: hard invariant. Evidence: run the command with `--verbose` and confirm the step lines are printed.
- [ ] **SC2: The default output is unchanged.** No extra output without the flag, so that existing scripts keep their output. Class: hard invariant. Evidence: run without the flag and confirm the output matches the previous version.

# Definition of Done

- [ ] DoD1: The pull request is merged and the change is on the default branch.
- [ ] DoD2: The `--verbose` run is verified on the merged commit.

# Out of Scope

- Changing the default log format.

# Tasks

- [ ] Add the flag and the diagnostic output — SC1
- [ ] Verify the default output is unchanged — SC2
- [ ] Ship the pull request — DoD1, DoD2

# Progress

- 2026-01-01 — Created. The flag is not implemented yet.

# Open Questions

1. Should the steps print to standard error or standard output? → **Standard error.**

# Related

- [[Parent Goal]]
