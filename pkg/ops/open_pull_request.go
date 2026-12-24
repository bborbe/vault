// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
)

const (
	// openPullRequestOwner is the only GitHub owner whose open pull requests gate
	// a task close. Pull requests outside this owner are ignored.
	openPullRequestOwner = "bborbe"

	// openPullRequestSearchLimit is the page size passed to `gh search prs`.
	// `gh search prs` paginates natively up to this limit; the default page (30)
	// could hide a blocking pull request and silently pass the gate.
	openPullRequestSearchLimit = "1000"

	// openPullRequestLookupTimeout bounds the `gh search prs` call so a hung
	// GitHub request cannot hang a task close.
	openPullRequestLookupTimeout = 30 * time.Second
)

// OpenPullRequest is one open pull request in a bborbe repository.
type OpenPullRequest struct {
	Owner  string
	Repo   string
	Number int
	// Body is the pull request body, searched for a `Task: <task_identifier>` line.
	Body string
}

// Key renders the pull request as owner/repo#N.
func (p OpenPullRequest) Key() string {
	return fmt.Sprintf("%s/%s#%d", p.Owner, p.Repo, p.Number)
}

//counterfeiter:generate -o ../../mocks/open-pull-request-lister.go --fake-name OpenPullRequestLister . OpenPullRequestLister
type OpenPullRequestLister interface {
	// ListOpenPullRequests returns every open pull request in the bborbe GitHub
	// repositories. A nil error with an empty slice means there are none; a
	// non-nil error means GitHub could not be reached.
	ListOpenPullRequests(ctx context.Context) ([]OpenPullRequest, error)
}

// NewOpenPullRequestLister creates an OpenPullRequestLister backed by the gh CLI.
func NewOpenPullRequestLister() OpenPullRequestLister {
	return NewOpenPullRequestListerWithRunner(defaultGHRunner)
}

// NewOpenPullRequestListerWithRunner creates an OpenPullRequestLister with an
// injectable command runner. Intended for testing.
func NewOpenPullRequestListerWithRunner(
	runCmd func(ctx context.Context, args []string) ([]byte, error),
) OpenPullRequestLister {
	return &openPullRequestLister{runCmd: runCmd}
}

type openPullRequestLister struct {
	runCmd func(ctx context.Context, args []string) ([]byte, error)
}

// ghSearchPR is the subset of `gh search prs --json` fields the gate reads.
type ghSearchPR struct {
	Number     int    `json:"number"`
	Body       string `json:"body"`
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
}

// ListOpenPullRequests returns every open pull request in the bborbe GitHub
// repositories by running `gh search prs`. Any gh failure (not installed, not
// authenticated, network down, timeout) is returned as an error so the caller
// can refuse with a plain message rather than silently pass.
func (l *openPullRequestLister) ListOpenPullRequests(
	ctx context.Context,
) ([]OpenPullRequest, error) {
	lookupCtx, cancel := context.WithTimeout(ctx, openPullRequestLookupTimeout)
	defer cancel()
	output, err := l.runCmd(lookupCtx, []string{
		"gh", "search", "prs",
		"--owner", openPullRequestOwner,
		"--state", "open",
		"--limit", openPullRequestSearchLimit,
		"--json", "number,repository,body",
	})
	if err != nil {
		return nil, errors.Wrap(ctx, err, "list open pull requests")
	}
	var items []ghSearchPR
	if err := json.Unmarshal(output, &items); err != nil {
		return nil, errors.Wrap(ctx, err, "parse gh search prs output")
	}
	prs := make([]OpenPullRequest, 0, len(items))
	for _, item := range items {
		owner, repo, ok := splitNameWithOwner(item.Repository.NameWithOwner)
		if !ok || !strings.EqualFold(owner, openPullRequestOwner) {
			continue
		}
		prs = append(prs, OpenPullRequest{
			Owner:  owner,
			Repo:   repo,
			Number: item.Number,
			Body:   item.Body,
		})
	}
	return prs, nil
}

// defaultGHRunner runs the gh CLI and returns its stdout. On a non-zero exit
// the stderr text is folded into the error so the caller can say plainly that
// GitHub was unreachable.
func defaultGHRunner(ctx context.Context, args []string) ([]byte, error) {
	started := time.Now()
	cmd := exec.CommandContext(
		ctx,
		args[0],
		args[1:]...) //#nosec G204 -- args are fixed literals, never a shell
	var stderr strings.Builder
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	slog.Info(
		"gh search prs completed",
		"args", args,
		"latency", time.Since(started),
		"err", err,
	)
	if err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return nil, errors.Wrapf(ctx, err, "%s", detail)
		}
		return nil, errors.Wrap(ctx, err, "run gh")
	}
	return output, nil
}

// splitNameWithOwner splits a GitHub nameWithOwner ("owner/repo") into its
// parts, rejecting values without exactly one non-empty owner and repo.
func splitNameWithOwner(nameWithOwner string) (owner, repo string, ok bool) {
	parts := strings.SplitN(nameWithOwner, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// openPullRequestsNamingTask returns the open pull requests whose body names
// taskIdentifier in a `Task: <task_identifier>` line, matched
// case-insensitively. The leading `\b` keeps a substring such as `MyTask: <id>`
// from matching, and the trailing `\b` keeps a longer identifier that starts
// with the same prefix from matching. A blank identifier names nothing, so no
// GitHub query is made for it.
func openPullRequestsNamingTask(
	ctx context.Context,
	lister OpenPullRequestLister,
	taskIdentifier string,
) ([]OpenPullRequest, error) {
	identifier := strings.TrimSpace(taskIdentifier)
	if identifier == "" {
		return nil, nil
	}
	prs, err := lister.ListOpenPullRequests(ctx)
	if err != nil {
		return nil, err
	}
	pattern := regexp.MustCompile(`(?i)\bTask:\s*` + regexp.QuoteMeta(identifier) + `\b`)
	blocking := make([]OpenPullRequest, 0, len(prs))
	for _, pr := range prs {
		if pattern.MatchString(pr.Body) {
			blocking = append(blocking, pr)
		}
	}
	return blocking, nil
}

// openPullRequestLookupError reports that the open-pull-request lookup could
// not be performed. The gate fails closed: an unreachable GitHub is refused
// with a plain message, never a silent pass.
func openPullRequestLookupError(ctx context.Context, taskName string, err error) error {
	return errors.Wrapf(
		ctx,
		err,
		"cannot check open pull requests for task %q — GitHub unreachable",
		taskName,
	)
}

// openPullRequestRefusalError reports the open pull requests that block a task
// close, each named as owner/repo#N.
func openPullRequestRefusalError(
	ctx context.Context,
	action, taskName string,
	blocking []OpenPullRequest,
) error {
	return errors.Errorf(
		ctx,
		"%s task %q: open pull requests name it: %s",
		action,
		taskName,
		strings.Join(openPullRequestKeys(blocking), ", "),
	)
}

// openPullRequestKeys renders the blocking pull requests as owner/repo#N.
func openPullRequestKeys(blocking []OpenPullRequest) []string {
	keys := make([]string, 0, len(blocking))
	for _, pr := range blocking {
		keys = append(keys, pr.Key())
	}
	return keys
}

// openPullRequestBlock returns the refusal result for a task close, or
// (MutationResult{}, false, nil) when the close may proceed. action is the
// refusal verb phrase, e.g. "refusing to complete". GitHub being unreachable is
// also a refusal — the gate never silently passes.
func openPullRequestBlock(
	ctx context.Context,
	lister OpenPullRequestLister,
	task *domain.Task,
	action string,
) (MutationResult, bool, error) {
	blocking, err := openPullRequestsNamingTask(ctx, lister, task.TaskIdentifier())
	if err != nil {
		lookupErr := openPullRequestLookupError(ctx, task.Name, err)
		return MutationResult{
			Success: false,
			Reason:  "github_unreachable",
			Error:   lookupErr.Error(),
		}, true, lookupErr
	}
	if len(blocking) == 0 {
		return MutationResult{}, false, nil
	}
	refusalErr := openPullRequestRefusalError(ctx, action, task.Name, blocking)
	return MutationResult{
		Success:              false,
		Reason:               "open_pull_requests",
		Error:                refusalErr.Error(),
		BlockingPullRequests: openPullRequestKeys(blocking),
	}, true, refusalErr
}
