# Park watches

A **park** is a session that ends itself while its task stays `in_progress` with a future `defer_date`. A **park watch** is the record that says who will wake it. `claude-supervisor` owns both sides: `park-event` writes the watches, and `claude-wrapper self-exit` reads them to decide whether a park may proceed. `/vault-cli:session-close` relies on that contract, which is why it is described here.

The rule this page exists for: **a park with no watch never wakes.** A session that exits into silence is indistinguishable from one that finished, so the exit is refused instead.

## Where the store lives

`$PARK_EVENT_STATE_DIR`, defaulting to `<home>/.claude/state/park-events/`. One JSON file per event key, plus `*.lock` files that are normal during a concurrent `register`.

The store path is **never** derived from `CLAUDE_CONFIG_DIR`.

## Record schema

```json
{
  "event": "<event key — what the wait is on>",
  "slug": "<filename stem>",
  "recheck": "2026-11-16T02:00:00+01:00",
  "sessions": ["11111111-2222-3333-4444-555555555555"]
}
```

`sessions` is the field the guard reads: a session may park only when its id appears in at least one record's `sessions` list. A record naming a different session does not count.

## The guard

`claude-wrapper self-exit` consults the store for a parked **task** and a parked **goal/topic** page, for the real exit exactly as for `--dry-run`. It is **read-only**.

| Condition | Behaviour |
|---|---|
| Store directory absent | **Refuse.** A missing directory is "no watch"; the first `register` creates it. |
| A record naming this session | **Allow** — `parked until <defer_date>`, exit 0. |
| Records naming only other sessions | **Refuse**, naming the session and the missing watch. |
| A malformed record | Skipped, one warning naming the file; the remaining records are still consulted. |
| A record with no `sessions` key, or a non-list value | Treated as **not a watch**, one warning naming the file. Never absorbed silently: a schema change would otherwise refuse every park for ever with no signal. |
| A `*.lock` file | Ignored entirely, no warning. |

The refusal is distinguishable from the existing "`defer_date` already elapsed" refusal by its wording, which names the session id and states that no registered park watch exists for it.

## Registering and inspecting

```bash
park-event register \
  --task "<task name>" --event "<what it waits on>" --recheck "<ISO instant>"
park-event list    # every watch
park-event due     # watches whose recheck instant has passed
```

`commands/session-close.md` Phase 4.5 names registration as a precondition of parking, so a session following the doctrine does not hit the refusal blind.

## What this is not

The guard closes the **accidental** silent park. It is not an enforcement boundary against a hostile session: `PARK_EVENT_STATE_DIR` is caller-controlled, and a session that can write the store can write a record naming itself and then pass. That is accepted — anyone who can write the store already controls the machine. Note the direction: pointing the store at an empty directory does **not** bypass the guard, it makes the guard refuse.
