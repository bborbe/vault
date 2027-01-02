# Archive cleanup

Archive cleanup moves finished task pages out of the active task folder into the archive once they are old enough. This page describes how a finished page that has no `completed_date` on it gets its finish date.

## Finish-date lookup

A finished task page normally carries a `completed_date` in its frontmatter. When a finished page has no `completed_date`, archive cleanup falls back to the git history to find when the page finished: it dates the page from the commit that set its status to a terminal value, and then treats it like any other finished page.

### First-parent grid path

The lookup uses a first-parent grid over the first-parent history so a batch of pages is dated in a bounded number of git calls:

- the first-parent history is split into commit intervals;
- each interval gets one tree diff, which lists every path changed in that interval;
- only intervals that changed a page in the batch run a range log for those changed paths, to find the commit that touched the page.

The finish date is the status-setting commit — the commit where the page's status became terminal (the new blob is terminal and the old blob is absent or non-terminal). A later edit to the page after it finished does not move the date; if no status-setting commit is found, the newest commit touching the page is used.

### The touched window is a hard rule

A page that any commit touched inside the last `after_days` days is never moved by the fallback lookup, whatever the resolved finish date says. The check uses `git log --full-history` so it also sees a page that was reopened and finished again on a merged side branch, even when the content returned to the same blob. Such a page waits until its last touch leaves the window.

### Unresolved pages and the budget

A page whose finish date cannot be resolved (unresolved) is not dated and not moved; it waits for a later run. The lookup also runs under a 25-minute budget: when the budget runs out, the remaining pages are deferred to a later run and logged as deferred. A per-run batch cap and an hourly rotation spread the fallback pages across runs, so a page that keeps waiting does not hold the same slots every run.

### Logging

The run logs the lookup path it used (`lookup=grid`) and the count of pages it dated (`dated=<n>`) as `archive fallback lookup lookup=grid dated=<n>`. Deferred, touched and unresolved pages are logged separately with their counts.
