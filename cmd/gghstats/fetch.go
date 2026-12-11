package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hrodrig/gghstats/internal/github"
	"github.com/hrodrig/gghstats/internal/store"
)

func runFetch(args []string) error {
	_, gf, err := parseGlobalFlags("fetch", args)
	if err != nil {
		return err
	}

	gh := github.NewClient(gf.Token)
	if err := applyOptionalGitHubBaseURL(gh); err != nil {
		return err
	}

	db, err := store.Open(gf.DB)
	if err != nil {
		return err
	}
	defer db.Close()

	today := time.Now().UTC().Format("2006-01-02")

	if err := upsertRepoFromGitHub(gh, db, gf.Repo); err != nil {
		return err
	}
	if err := fetchStoreTraffic(gh, db, gf.Repo); err != nil {
		return err
	}
	if err := fetchStoreReferrers(gh, db, gf.Repo, today); err != nil {
		return err
	}
	if err := fetchStorePaths(gh, db, gf.Repo, today); err != nil {
		return err
	}
	fmt.Printf("\nData saved to %s\n", gf.DB)
	return nil
}

// fetchStoreTraffic attempts both independent GitHub traffic endpoints so a
// failed metric cannot discard its successfully fetched sibling.
func fetchStoreTraffic(gh *github.Client, db *store.Store, repo string) error {
	var errs []error
	if err := fetchStoreViews(gh, db, repo); err != nil {
		errs = append(errs, err)
	}
	if err := fetchStoreClones(gh, db, repo); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func upsertRepoFromGitHub(gh *github.Client, db *store.Store, repo string) error {
	meta, err := gh.Repo(repo)
	if err != nil {
		return fmt.Errorf("fetch repo metadata: %w", err)
	}
	prs, err := gh.OpenPullRequests(repo)
	if err != nil {
		prs = nil
	}
	issuesOnly := meta.OpenIssuesCount - len(prs)
	if issuesOnly < 0 {
		issuesOnly = 0
	}
	if err := db.UpsertRepoWithVisibility(
		meta.FullName, meta.DescriptionOrEmpty(),
		meta.StargazersCount, meta.ForksCount, meta.WatchersCount,
		issuesOnly, len(prs),
		meta.Fork, meta.Archived,
		meta.ParentFullName(), store.NormalizeGitHubVisibility(meta.Visibility, meta.Private),
	); err != nil {
		return fmt.Errorf("store repo metadata: %w", err)
	}
	return nil
}

func fetchStoreViews(gh *github.Client, db *store.Store, repo string) error {
	views, err := gh.Views(repo)
	if err != nil {
		_ = db.RecordTrafficMetricFailure(repo, "views", err)
		return fmt.Errorf("fetch views: %w", err)
	}
	rows := make([]store.DayRow, 0, len(views.Views))
	for _, v := range views.Views {
		rows = append(rows, store.DayRow{Date: v.Timestamp.UTC().Format("2006-01-02"), Count: v.Count, Uniques: v.Uniques})
	}
	now := time.Now().UTC()
	coverageFrom, coverageTo := store.TrafficCoverageBounds(rows)
	if err := db.RecordTrafficMetricSuccess(repo, "views", rows, now, coverageFrom, coverageTo); err != nil {
		return fmt.Errorf("store views: %w", err)
	}
	fmt.Printf("views:     %d days stored (total: %d, uniques: %d)\n",
		len(views.Views), views.Count, views.Uniques)
	return nil
}

func fetchStoreClones(gh *github.Client, db *store.Store, repo string) error {
	clones, err := gh.Clones(repo)
	if err != nil {
		_ = db.RecordTrafficMetricFailure(repo, "clones", err)
		return fmt.Errorf("fetch clones: %w", err)
	}
	rows := make([]store.DayRow, 0, len(clones.Clones))
	for _, c := range clones.Clones {
		rows = append(rows, store.DayRow{Date: c.Timestamp.UTC().Format("2006-01-02"), Count: c.Count, Uniques: c.Uniques})
	}
	now := time.Now().UTC()
	coverageFrom, coverageTo := store.TrafficCoverageBounds(rows)
	if err := db.RecordTrafficMetricSuccess(repo, "clones", rows, now, coverageFrom, coverageTo); err != nil {
		return fmt.Errorf("store clones: %w", err)
	}
	fmt.Printf("clones:    %d days stored (total: %d, uniques: %d)\n",
		len(clones.Clones), clones.Count, clones.Uniques)
	return nil
}

func fetchStoreReferrers(gh *github.Client, db *store.Store, repo, today string) error {
	refs, err := gh.Referrers(repo)
	if err != nil {
		return fmt.Errorf("fetch referrers: %w", err)
	}
	for _, r := range refs {
		if err := db.UpsertReferrer(repo, today, r.Referrer, r.Count, r.Uniques); err != nil {
			return fmt.Errorf("store referrer %s: %w", r.Referrer, err)
		}
	}
	fmt.Printf("referrers: %d entries stored\n", len(refs))
	return nil
}

func fetchStorePaths(gh *github.Client, db *store.Store, repo, today string) error {
	paths, err := gh.PopularPaths(repo)
	if err != nil {
		return fmt.Errorf("fetch paths: %w", err)
	}
	for _, p := range paths {
		if err := db.UpsertPath(repo, today, p.Path, p.Title, p.Count, p.Uniques); err != nil {
			return fmt.Errorf("store path %s: %w", p.Path, err)
		}
	}
	fmt.Printf("paths:     %d entries stored\n", len(paths))
	return nil
}

// applyOptionalGitHubBaseURL sets Client.BaseURL when GGHSTATS_GITHUB_API_BASE_URL is set
// (e.g. GitHub Enterprise or integration tests against httptest).
// https is accepted for any host. http is accepted only for loopback hosts so the
// GitHub token is not sent in cleartext to a remote API root.
func applyOptionalGitHubBaseURL(c *github.Client) error {
	b := strings.TrimSpace(os.Getenv("GGHSTATS_GITHUB_API_BASE_URL"))
	if b == "" {
		return nil
	}
	if err := validateGitHubAPIBaseURL(b); err != nil {
		return err
	}
	c.BaseURL = strings.TrimRight(b, "/")
	return nil
}

func validateGitHubAPIBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("GGHSTATS_GITHUB_API_BASE_URL must be an absolute http or https URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if githubAPIBaseURLLoopback(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("GGHSTATS_GITHUB_API_BASE_URL http is allowed only for loopback hosts")
	default:
		return fmt.Errorf("GGHSTATS_GITHUB_API_BASE_URL must use https, or http on a loopback host")
	}
}

func githubAPIBaseURLLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
