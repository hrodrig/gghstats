package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/hrodrig/gghstats/internal/github"
	"github.com/hrodrig/gghstats/internal/store"
)

// Options configures a sync run.
type Options struct {
	Repos          []string // explicit repos; empty = auto-discover
	IncludePrivate bool
	Filter         string // filter expression (e.g. "hrodrig/*,!fork")
	SyncStars      bool   // fetch stargazer history (expensive for large repos)
	Workers        int    // concurrent repos. 1 = serial, 0 = 1 (sequential). Caller sets default.
}

// Run performs a full sync cycle: discover repos, fetch metrics, store.
// When opts.Workers >= 2, repos are processed concurrently by a worker
// pool. Errors from individual repos are logged and counted but do not
// abort the cycle. The returned RunResult always describes the cycle
// (even when err != nil from resolve failure).
func Run(gh *github.Client, db *store.Store, opts Options, rec ErrRecorder) (RunResult, error) {
	return RunContext(context.Background(), gh, db, opts, rec)
}

// RunContext is Run with cancellation: when ctx is done (e.g. SIGTERM), in-flight
// GitHub requests are aborted and no further repos are started.
func RunContext(ctx context.Context, gh *github.Client, db *store.Store, opts Options, rec ErrRecorder) (RunResult, error) {
	result := RunResult{RateLimitRemaining: -1}
	if gh != nil {
		result.RateLimitRemaining = gh.LastRateLimitRemaining()
	}

	repos, err := resolveTracked(ctx, gh, db, opts)
	if err != nil {
		result.Unreachable = isUnreachableErr(err)
		result.Success = false
		return result, fmt.Errorf("resolve repos: %w", err)
	}

	if len(repos) == 0 {
		slog.Warn("no repos to sync")
		result.Success = true
		return result, nil
	}

	today := time.Now().UTC().Format("2006-01-02")
	slog.Info("sync started", "repos", len(repos), "date", today, "workers", workerCount(opts.Workers))

	counter := newRepoFailCounter(rec)
	runWorkers(ctx, repos, workerOptions{
		Workers: workerCount(opts.Workers),
		Metrics: counter,
		Work: func(ctx context.Context, r github.Repo) error {
			return syncRepo(ctx, gh, db, r, today, opts.SyncStars, counter)
		},
	})

	result.ReposAttempted = len(repos)
	result.ReposFailed, result.FailedRepos = counter.snapshot()
	if gh != nil {
		result.RateLimitRemaining = gh.LastRateLimitRemaining()
	}

	if err := db.UpdateDeltasSince(today); err != nil {
		slog.Error("update deltas failed", "error", err)
	}

	if gh != nil {
		if err := syncFeaturedMeta(ctx, gh, db); err != nil {
			slog.Warn("featured metadata sync failed", "error", err)
		}
	}

	slog.Info("sync completed", "repos", len(repos), "failed", result.ReposFailed)
	result.Success = result.ReposFailed == 0
	if !result.Success {
		return result, fmt.Errorf("sync completed with %d failed repository traffic fetch(es)", result.ReposFailed)
	}
	return result, nil
}

func isUnreachableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"connection refused", "no such host", "i/o timeout", "timeout",
		"network is unreachable", "tls handshake", "dial tcp", "temporary failure",
		"connection reset", "eof",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// workerCount normalizes the user-supplied worker count to a safe minimum.
// Zero or negative values collapse to 1 (serial); callers should pick a
// sensible default (e.g. 4) when leaving the field unset.
func workerCount(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func resolveRepos(ctx context.Context, gh *github.Client, opts Options) ([]github.Repo, error) {
	if len(opts.Repos) > 0 {
		// Build minimal Repo structs for explicit list — metadata will be fetched per-repo
		var repos []github.Repo
		for _, name := range opts.Repos {
			repos = append(repos, github.Repo{FullName: name})
		}
		return repos, nil
	}

	all, err := gh.ListReposCtx(ctx, opts.IncludePrivate)
	if err != nil {
		return nil, err
	}

	if opts.Filter == "" || opts.Filter == "*" {
		return all, nil
	}

	return applyFilter(all, opts.Filter), nil
}

func syncRepo(ctx context.Context, gh *github.Client, db *store.Store, repo github.Repo, today string, syncStars bool, rec ErrRecorder) error {
	slog.Info("syncing repository")

	repo, err := ensureRepoMetadata(ctx, gh, repo, rec)
	if err != nil {
		return err
	}
	if err := upsertRepoRecord(ctx, gh, db, repo, rec); err != nil {
		return err
	}
	// Use the post-metadata / post-rename canonical name for every write so
	// traffic is not left under a stale owner/name (#174 / W24).
	name := repo.FullName
	trafficErr := syncRepoTraffic(ctx, gh, db, name, rec)
	syncRepoSnapshots(ctx, gh, db, name, today, rec)
	syncRepoStars(ctx, gh, db, repo, name, today, syncStars, rec)
	return trafficErr
}

func ensureRepoMetadata(ctx context.Context, gh *github.Client, repo github.Repo, rec ErrRecorder) (github.Repo, error) {
	if repo.ID != 0 {
		return repo, nil
	}
	meta, err := gh.RepoCtx(ctx, repo.FullName)
	if err != nil {
		recordSyncErr(rec, "repo_meta")
		return repo, fmt.Errorf("repo metadata: %w", err)
	}
	return *meta, nil
}

func upsertRepoRecord(ctx context.Context, gh *github.Client, db *store.Store, repo github.Repo, rec ErrRecorder) error {
	name := repo.FullName
	if repo.ID > 0 {
		if oldName, found, err := db.RepoNameByGitHubID(repo.ID); err != nil {
			return fmt.Errorf("lookup repo by github_id: %w", err)
		} else if found && oldName != name {
			if err := db.RenameRepo(oldName, name, repo.ID); err != nil {
				return fmt.Errorf("rename repo %s -> %s: %w", oldName, name, err)
			}
		}
	}
	issues, prs := openIssueAndPRCounts(ctx, gh, db, repo, rec)
	if err := db.UpsertRepoWithVisibility(
		name, repo.DescriptionOrEmpty(),
		repo.StargazersCount, repo.ForksCount, repo.WatchersCount,
		issues, prs,
		repo.Fork, repo.Archived,
		repo.ParentFullName(), store.NormalizeGitHubVisibility(repo.Visibility, repo.Private),
	); err != nil {
		return fmt.Errorf("upsert repo: %w", err)
	}
	if repo.ID > 0 {
		if err := db.SetRepoGitHubID(name, repo.ID); err != nil {
			return fmt.Errorf("set repo github_id: %w", err)
		}
	}
	return nil
}

// openIssueAndPRCounts splits GitHub's open_issues_count (issues + PRs) into
// issues and PRs. When the PR listing fails, previously stored counts are kept
// rather than reporting prs=0 and inflating issues (W28). With no stored row,
// it falls back to the combined count as issues.
func openIssueAndPRCounts(ctx context.Context, gh *github.Client, db *store.Store, repo github.Repo, rec ErrRecorder) (issues, prs int) {
	name := repo.FullName
	list, err := gh.OpenPullRequestsCtx(ctx, name)
	if err != nil {
		recordSyncErr(rec, "open_prs")
		slog.Warn("open PRs failed")
		if prevIssues, prevPRs, found, readErr := db.RepoIssuePRCounts(name); readErr == nil && found {
			return prevIssues, prevPRs
		}
		return repo.OpenIssuesCount, 0
	}
	issues = repo.OpenIssuesCount - len(list)
	if issues < 0 {
		issues = 0
	}
	return issues, len(list)
}

func syncRepoTraffic(ctx context.Context, gh *github.Client, db *store.Store, name string, rec ErrRecorder) error {
	now := time.Now().UTC()
	var errs []error
	views, err := gh.ViewsCtx(ctx, name)
	if err != nil {
		recordSyncErr(rec, "views")
		slog.Warn("views failed")
		if stateErr := db.RecordTrafficMetricFailure(name, "views", err); stateErr != nil {
			slog.Error("record views failure")
		}
		errs = append(errs, fmt.Errorf("views: %w", err))
	} else {
		rows := make([]store.DayRow, 0, len(views.Views))
		for _, v := range views.Views {
			d := v.Timestamp.UTC().Format("2006-01-02")
			rows = append(rows, store.DayRow{Date: d, Count: v.Count, Uniques: v.Uniques})
		}
		coverageFrom, coverageTo := store.TrafficCoverageBounds(rows)
		if err := db.RecordTrafficMetricSuccess(name, "views", rows, now, coverageFrom, coverageTo); err != nil {
			errs = append(errs, fmt.Errorf("persist views: %w", err))
		}
	}
	clones, err := gh.ClonesCtx(ctx, name)
	if err != nil {
		recordSyncErr(rec, "clones")
		slog.Warn("clones failed")
		if stateErr := db.RecordTrafficMetricFailure(name, "clones", err); stateErr != nil {
			slog.Error("record clones failure")
		}
		errs = append(errs, fmt.Errorf("clones: %w", err))
	} else {
		rows := make([]store.DayRow, 0, len(clones.Clones))
		for _, c := range clones.Clones {
			d := c.Timestamp.UTC().Format("2006-01-02")
			rows = append(rows, store.DayRow{Date: d, Count: c.Count, Uniques: c.Uniques})
		}
		coverageFrom, coverageTo := store.TrafficCoverageBounds(rows)
		if err := db.RecordTrafficMetricSuccess(name, "clones", rows, now, coverageFrom, coverageTo); err != nil {
			errs = append(errs, fmt.Errorf("persist clones: %w", err))
		}
	}
	return errors.Join(errs...)
}

func syncRepoSnapshots(ctx context.Context, gh *github.Client, db *store.Store, name, today string, rec ErrRecorder) {
	refs, err := gh.ReferrersCtx(ctx, name)
	if err != nil {
		recordSyncErr(rec, "referrers")
		slog.Warn("referrers failed", "repo", name, "error", err)
	} else {
		for _, r := range refs {
			if err := db.UpsertReferrer(name, today, r.Referrer, r.Count, r.Uniques); err != nil {
				recordSyncErr(rec, "referrers")
				slog.Warn("persist referrer failed", "repo", name, "error", err)
			}
		}
	}
	paths, err := gh.PopularPathsCtx(ctx, name)
	if err != nil {
		recordSyncErr(rec, "paths")
		slog.Warn("paths failed", "repo", name, "error", err)
	} else {
		for _, p := range paths {
			if err := db.UpsertPath(name, today, p.Path, p.Title, p.Count, p.Uniques); err != nil {
				recordSyncErr(rec, "paths")
				slog.Warn("persist path failed", "repo", name, "error", err)
			}
		}
	}
}

func syncRepoStars(ctx context.Context, gh *github.Client, db *store.Store, repo github.Repo, name, today string, syncStars bool, rec ErrRecorder) {
	if !syncStars {
		if err := db.SetStar(name, today, repo.StargazersCount); err != nil {
			recordSyncErr(rec, "stargazers")
			slog.Warn("persist star count failed", "repo", name, "error", err)
		}
		return
	}

	cursor, err := db.GetStarSyncCursor(name)
	if err != nil {
		recordSyncErr(rec, "stargazers")
		slog.Warn("stargazers cursor read failed")
		return
	}

	current := repo.StargazersCount
	historyMax, err := db.MaxStarTotal(name)
	if err != nil {
		recordSyncErr(rec, "stargazers")
		slog.Warn("stargazers history max read failed")
		return
	}
	historyBehind := starHistoryBehindKPI(cursor, historyMax, current)

	if cursor.Synced && current == cursor.LastSeenStarCount && !historyBehind {
		slog.Info("stargazers skipped", "reason", "count_unchanged", "count", current)
		return
	}

	if !cursor.Synced || current < cursor.LastSeenStarCount || historyBehind {
		syncStarsFull(ctx, gh, db, name, current, historyMax, historyBehind, rec)
		return
	}
	syncStarsIncremental(ctx, gh, db, name, current, cursor, rec)
}

// starHistoryBehindKPI is true when SQLite series lags metadata while the cursor
// claims catch-up (or advanced past history).
func starHistoryBehindKPI(cursor store.StarSyncCursor, historyMax, current int) bool {
	return cursor.Synced && historyMax < current &&
		(cursor.LastSeenStarCount == current || historyMax < cursor.LastSeenStarCount)
}

func syncStarsFull(ctx context.Context, gh *github.Client, db *store.Store, name string, current, historyMax int, historyBehind bool, rec ErrRecorder) {
	stars, err := gh.StargazersCtx(ctx, name)
	if err != nil {
		recordSyncErr(rec, "stargazers")
		slog.Warn("stargazers failed")
		return
	}
	storeStarHistory(db, name, stars)
	if err := db.SetStarSyncCursor(name, current, newestStarredAt(stars)); err != nil {
		slog.Warn("stargazers cursor write failed")
	}
	mode := "full"
	if historyBehind {
		mode = "full_heal"
	}
	slog.Info("stargazers synced", "mode", mode, "stars", len(stars), "count", current, "history_max", historyMax)
}

func syncStarsIncremental(ctx context.Context, gh *github.Client, db *store.Store, name string, current int, cursor store.StarSyncCursor, rec ErrRecorder) {
	delta := current - cursor.LastSeenStarCount
	stars, err := gh.StargazersRecentCtx(ctx, name, delta, cursor.LastStarredAt)
	if err != nil {
		recordSyncErr(rec, "stargazers")
		slog.Warn("stargazers failed")
		return
	}
	if len(stars) == 0 && delta > 0 {
		slog.Warn("stargazers incremental empty", "delta", delta)
		return
	}
	storeStarHistoryIncremental(db, name, stars, cursor.LastSeenStarCount)
	newest := newestStarredAt(stars)
	if newest.IsZero() {
		newest = cursor.LastStarredAt
	}
	if err := db.SetStarSyncCursor(name, current, newest); err != nil {
		slog.Warn("stargazers cursor write failed")
	}
	slog.Info("stargazers synced", "mode", "incremental", "new", len(stars), "count", current)
}

// recordSyncErr is a nil-safe wrapper that increments the per-kind error
// counter when rec is configured.
func recordSyncErr(rec ErrRecorder, kind string) {
	if rec == nil {
		return
	}
	rec.ObserveSyncError(kind)
}

// storeStarHistory converts individual star events into daily cumulative counts.
// GitHub returns newest-first; we sort ascending so totals grow with time.
func storeStarHistory(db *store.Store, repo string, stars []github.Star) {
	if len(stars) == 0 {
		return
	}
	sorted := append([]github.Star(nil), stars...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].StarredAt.Before(sorted[j].StarredAt)
	})
	cumulative := 0
	for _, s := range sorted {
		cumulative++
		date := s.StarredAt.UTC().Format("2006-01-02")
		if err := db.SetStar(repo, date, cumulative); err != nil {
			slog.Warn("persist star history failed", "repo", repo, "error", err)
		}
	}
}

// storeStarHistoryIncremental appends newest stars onto an existing cumulative base.
func storeStarHistoryIncremental(db *store.Store, repo string, newStars []github.Star, baseCount int) {
	if len(newStars) == 0 {
		return
	}
	sorted := append([]github.Star(nil), newStars...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].StarredAt.Before(sorted[j].StarredAt)
	})
	for i, s := range sorted {
		date := s.StarredAt.UTC().Format("2006-01-02")
		if err := db.SetStar(repo, date, baseCount+i+1); err != nil {
			slog.Warn("persist star history failed", "repo", repo, "error", err)
		}
	}
}

func newestStarredAt(stars []github.Star) time.Time {
	var newest time.Time
	for _, s := range stars {
		if s.StarredAt.After(newest) {
			newest = s.StarredAt
		}
	}
	return newest
}

// --- Filter logic ---
// Supports: "owner/*", "owner/repo", "*", "!fork", "!archived", negation with "!"

func applyFilter(repos []github.Repo, filter string) []github.Repo {
	includes, excludes, excludeFork, excludeArchived := parseFilterRules(filter)
	hasDirectIncludes := hasNonWildcardInclude(includes)
	var result []github.Repo
	for _, repo := range repos {
		if shouldIncludeRepo(repo, includes, excludes, excludeFork, excludeArchived, hasDirectIncludes) {
			result = append(result, repo)
		}
	}
	return result
}

func parseFilterRules(filter string) (includes, excludes []string, excludeFork, excludeArchived bool) {
	for _, raw := range strings.Split(filter, ",") {
		rule := strings.TrimSpace(raw)
		if rule == "" {
			continue
		}
		switch {
		case rule == "!fork":
			excludeFork = true
		case rule == "!archived":
			excludeArchived = true
		case strings.HasPrefix(rule, "!"):
			excludes = append(excludes, rule[1:])
		default:
			includes = append(includes, rule)
		}
	}
	return includes, excludes, excludeFork, excludeArchived
}

func hasNonWildcardInclude(includes []string) bool {
	for _, inc := range includes {
		if inc != "*" {
			return true
		}
	}
	return false
}

func shouldIncludeRepo(repo github.Repo, includes, excludes []string, excludeFork, excludeArchived, hasDirectIncludes bool) bool {
	if excludeFork && repo.Fork {
		return false
	}
	if excludeArchived && repo.Archived {
		return false
	}
	if isExcluded(repo.FullName, excludes) {
		return false
	}
	return !hasDirectIncludes || matchesAny(repo.FullName, includes)
}

func matchesAny(name string, patterns []string) bool {
	for _, p := range patterns {
		if p == "*" {
			return true
		}
		if strings.HasSuffix(p, "/*") {
			prefix := p[:len(p)-2]
			if strings.HasPrefix(name, prefix+"/") {
				return true
			}
		} else if p == name {
			return true
		}
	}
	return false
}

func isExcluded(name string, excludes []string) bool {
	for _, ex := range excludes {
		if strings.HasSuffix(ex, "/*") {
			prefix := ex[:len(ex)-2]
			if strings.HasPrefix(name, prefix+"/") {
				return true
			}
		} else if ex == name {
			return true
		}
	}
	return false
}
