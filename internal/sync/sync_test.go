package sync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hrodrig/gghstats/internal/github"
	"github.com/hrodrig/gghstats/internal/store"
)

func TestResolveReposExplicit(t *testing.T) {
	t.Parallel()
	c := github.NewClient("tok")
	c.BaseURL = "http://should-not-be-called.example"

	repos, err := resolveRepos(context.Background(), c, Options{Repos: []string{"acme/a", "acme/b"}})
	if err != nil {
		t.Fatalf("resolveRepos: %v", err)
	}
	if len(repos) != 2 || repos[0].FullName != "acme/a" || repos[1].FullName != "acme/b" {
		t.Fatalf("got %+v", repos)
	}
}

func TestResolveReposAllUnfiltered(t *testing.T) {
	want := []github.Repo{{FullName: "x/y", StargazersCount: 3}}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/repos" {
			t.Errorf("path = %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode(want)
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL

	repos, err := resolveRepos(context.Background(), c, Options{Filter: "*"})
	if err != nil {
		t.Fatalf("resolveRepos: %v", err)
	}
	if len(repos) != 1 || repos[0].FullName != "x/y" {
		t.Fatalf("got %+v", repos)
	}
}

func TestResolveReposListReposError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`broken`))
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL

	_, err := resolveRepos(context.Background(), c, Options{Filter: "*"})
	if err == nil {
		t.Fatal("expected error from ListRepos")
	}
	if !strings.Contains(err.Error(), "list repos") {
		t.Errorf("error = %v", err)
	}
}

func TestResolveReposAppliesFilter(t *testing.T) {
	all := []github.Repo{
		{FullName: "a/1"},
		{FullName: "a/2", Fork: true},
		{FullName: "b/1"},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(all)
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL

	repos, err := resolveRepos(context.Background(), c, Options{Filter: "*,!fork"})
	if err != nil {
		t.Fatalf("resolveRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("got %d repos, want 2", len(repos))
	}
}

func TestRunNoRepos(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]github.Repo{})
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL
	s := tempStore(t)

	if _, err := Run(c, s, Options{}, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestRunOneExplicitRepo(t *testing.T) {
	repoPath := "owner/repo"
	ts := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch p {
		case "/repos/" + repoPath:
			json.NewEncoder(w).Encode(github.Repo{ID: 1, FullName: repoPath, StargazersCount: 10})
		case "/repos/" + repoPath + "/pulls":
			json.NewEncoder(w).Encode([]github.PullRequest{})
		case "/repos/" + repoPath + "/traffic/views":
			json.NewEncoder(w).Encode(github.TrafficViews{
				Views: []github.DailyStat{{Timestamp: ts, Count: 5, Uniques: 3}},
			})
		case "/repos/" + repoPath + "/traffic/clones":
			json.NewEncoder(w).Encode(github.TrafficClones{
				Clones: []github.DailyStat{{Timestamp: ts, Count: 2, Uniques: 1}},
			})
		case "/repos/" + repoPath + "/traffic/popular/referrers":
			json.NewEncoder(w).Encode([]github.Referrer{})
		case "/repos/" + repoPath + "/traffic/popular/paths":
			json.NewEncoder(w).Encode([]github.PopularPath{})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, p)
		}
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL
	s := tempStore(t)

	_, err := Run(c, s, Options{Repos: []string{repoPath}}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	rows, err := s.ViewsByRange(repoPath, "2026-03-20", "2026-03-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Count != 5 {
		t.Fatalf("views: %+v", rows)
	}
}

func TestRunWithStarHistory(t *testing.T) {
	repoPath := "owner/repo"
	ts := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handleSyncTrafficFixture(t, w, r, repoPath, ts, 2) {
			return
		}
		if strings.HasPrefix(r.URL.Path, "/repos/"+repoPath+"/stargazers") {
			if r.Header.Get("Accept") != "application/vnd.github.v3.star+json" {
				t.Errorf("Accept header = %q", r.Header.Get("Accept"))
			}
			json.NewEncoder(w).Encode([]github.Star{{StarredAt: t2}, {StarredAt: t1}})
			return
		}
		t.Fatalf("unexpected request: %s", r.URL.Path)
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL
	s := tempStore(t)

	_, err := Run(c, s, Options{Repos: []string{repoPath}, SyncStars: true}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	rows, err := s.StarsByRepo(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("stars rows: got %d, want 2", len(rows))
	}
	if rows[0].Total != 1 || rows[1].Total != 2 {
		t.Fatalf("cumulative stars: %+v", rows)
	}
	cur, err := s.GetStarSyncCursor(repoPath)
	if err != nil || !cur.Synced || cur.LastSeenStarCount != 2 {
		t.Fatalf("cursor: %+v err=%v", cur, err)
	}
}

func TestRunStarHistoryIncrementalSkipsUnchanged(t *testing.T) {
	repoPath := "owner/repo"
	ts := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC)
	stargazerHits := 0
	starCount := 2

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handleSyncTrafficFixture(t, w, r, repoPath, ts, starCount) {
			return
		}
		if strings.HasPrefix(r.URL.Path, "/repos/"+repoPath+"/stargazers") {
			stargazerHits++
			if starCount == 2 {
				json.NewEncoder(w).Encode([]github.Star{{StarredAt: t2}, {StarredAt: t1}})
				return
			}
			json.NewEncoder(w).Encode([]github.Star{{StarredAt: t3}})
			return
		}
		t.Fatalf("unexpected request: %s", r.URL.Path)
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL
	s := tempStore(t)

	if _, err := Run(c, s, Options{Repos: []string{repoPath}, SyncStars: true}, nil); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if stargazerHits != 1 {
		t.Fatalf("first sync stargazerHits=%d want 1", stargazerHits)
	}

	if _, err := Run(c, s, Options{Repos: []string{repoPath}, SyncStars: true}, nil); err != nil {
		t.Fatalf("second Run (unchanged): %v", err)
	}
	if stargazerHits != 1 {
		t.Fatalf("unchanged sync should skip stargazers; hits=%d", stargazerHits)
	}

	starCount = 3
	if _, err := Run(c, s, Options{Repos: []string{repoPath}, SyncStars: true}, nil); err != nil {
		t.Fatalf("third Run (delta): %v", err)
	}
	if stargazerHits != 2 {
		t.Fatalf("incremental sync stargazerHits=%d want 2", stargazerHits)
	}

	rows, err := s.StarsByRepo(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[2].Total != 3 {
		t.Fatalf("after incremental: %+v", rows)
	}
}

func TestRunStarHistoryHealsWhenCursorAheadOfSeries(t *testing.T) {
	repoPath := "owner/repo"
	ts := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	times := []time.Time{
		time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 4, 12, 0, 0, 0, time.UTC),
	}
	stargazerHits := 0
	starCount := 4

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handleSyncTrafficFixture(t, w, r, repoPath, ts, starCount) {
			return
		}
		if strings.HasPrefix(r.URL.Path, "/repos/"+repoPath+"/stargazers") {
			stargazerHits++
			json.NewEncoder(w).Encode([]github.Star{
				{StarredAt: times[3]}, {StarredAt: times[2]}, {StarredAt: times[1]}, {StarredAt: times[0]},
			})
			return
		}
		t.Fatalf("unexpected request: %s", r.URL.Path)
	}))
	defer srv.Close()

	c := github.NewClient("tok")
	c.BaseURL = srv.URL
	s := tempStore(t)
	seedStarHistoryDesync(t, s, repoPath, times[1])

	if _, err := Run(c, s, Options{Repos: []string{repoPath}, SyncStars: true}, nil); err != nil {
		t.Fatalf("heal Run: %v", err)
	}
	if stargazerHits != 1 {
		t.Fatalf("heal should full-fetch stargazers; hits=%d", stargazerHits)
	}
	assertStarHistoryHealed(t, s, repoPath, 4)
}

func seedStarHistoryDesync(t *testing.T, s *store.Store, repoPath string, cursorAt time.Time) {
	t.Helper()
	if err := s.UpsertRepo(repoPath, "", 4, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertStar(repoPath, "2026-01-01", 1); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertStar(repoPath, "2026-01-02", 2); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStarSyncCursor(repoPath, 4, cursorAt); err != nil {
		t.Fatal(err)
	}
}

func assertStarHistoryHealed(t *testing.T, s *store.Store, repoPath string, want int) {
	t.Helper()
	rows, err := s.StarsByRepo(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	max, err := s.MaxStarTotal(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	if max != want || len(rows) < want {
		t.Fatalf("after heal: max=%d rows=%+v want %d", max, rows, want)
	}
	cur, err := s.GetStarSyncCursor(repoPath)
	if err != nil || !cur.Synced || cur.LastSeenStarCount != want {
		t.Fatalf("cursor after heal: %+v err=%v", cur, err)
	}
}

// handleSyncTrafficFixture serves repo metadata + traffic endpoints used by star-history tests.
// Returns true when the request was handled (caller should return).
func handleSyncTrafficFixture(t *testing.T, w http.ResponseWriter, r *http.Request, repoPath string, ts time.Time, starCount int) bool {
	t.Helper()
	p := r.URL.Path
	switch p {
	case "/repos/" + repoPath:
		json.NewEncoder(w).Encode(github.Repo{ID: 1, FullName: repoPath, StargazersCount: starCount})
	case "/repos/" + repoPath + "/pulls":
		json.NewEncoder(w).Encode([]github.PullRequest{})
	case "/repos/" + repoPath + "/traffic/views":
		json.NewEncoder(w).Encode(github.TrafficViews{
			Views: []github.DailyStat{{Timestamp: ts, Count: 1, Uniques: 1}},
		})
	case "/repos/" + repoPath + "/traffic/clones":
		json.NewEncoder(w).Encode(github.TrafficClones{
			Clones: []github.DailyStat{{Timestamp: ts, Count: 1, Uniques: 1}},
		})
	case "/repos/" + repoPath + "/traffic/popular/referrers":
		json.NewEncoder(w).Encode([]github.Referrer{})
	case "/repos/" + repoPath + "/traffic/popular/paths":
		json.NewEncoder(w).Encode([]github.PopularPath{})
	default:
		return false
	}
	return true
}

func TestUpsertRepoRecordClampsNegativeIssues(t *testing.T) {
	repoPath := "owner/repo"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + repoPath + "/pulls":
			json.NewEncoder(w).Encode([]github.PullRequest{{}, {}, {}, {}, {}})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	gh := github.NewClient("tok")
	gh.BaseURL = srv.URL
	s := tempStore(t)

	repo := github.Repo{ID: 9, FullName: repoPath, OpenIssuesCount: 2}
	if err := upsertRepoRecord(context.Background(), gh, s, repo, nil); err != nil {
		t.Fatal(err)
	}
}

func TestUpsertRepoRecordOpenPRsFailure(t *testing.T) {
	repoPath := "owner/repo"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+repoPath+"/pulls" {
			http.Error(w, "nope", http.StatusBadGateway)
			return
		}
		t.Fatalf("unexpected path %s", r.URL.Path)
	}))
	defer srv.Close()

	gh := github.NewClient("tok")
	gh.BaseURL = srv.URL
	s := tempStore(t)

	repo := github.Repo{ID: 9, FullName: repoPath, OpenIssuesCount: 4, StargazersCount: 1}
	if err := upsertRepoRecord(context.Background(), gh, s, repo, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSyncRepoTrafficPartialFailure(t *testing.T) {
	repoPath := "owner/repo"
	ts := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + repoPath + "/traffic/views":
			http.Error(w, "views down", http.StatusBadGateway)
		case "/repos/" + repoPath + "/traffic/clones":
			json.NewEncoder(w).Encode(github.TrafficClones{
				Clones: []github.DailyStat{{Timestamp: ts, Count: 2, Uniques: 1}},
			})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	gh := github.NewClient("tok")
	gh.BaseURL = srv.URL
	s := tempStore(t)
	syncRepoTraffic(context.Background(), gh, s, repoPath, nil)

	rows, err := s.ClonesByRange(repoPath, "2026-03-20", "2026-03-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("clones: %+v", rows)
	}
}

func TestSyncRepoSnapshotsStoresReferrersAndPaths(t *testing.T) {
	repoPath := "owner/repo"
	today := "2026-03-20"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + repoPath + "/traffic/popular/referrers":
			json.NewEncoder(w).Encode([]github.Referrer{{Referrer: "google.com", Count: 3, Uniques: 2}})
		case "/repos/" + repoPath + "/traffic/popular/paths":
			json.NewEncoder(w).Encode([]github.PopularPath{{Path: "/README.md", Title: "readme", Count: 5, Uniques: 4}})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	gh := github.NewClient("tok")
	gh.BaseURL = srv.URL
	s := tempStore(t)
	if err := s.UpsertRepo(repoPath, "", 0, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	syncRepoSnapshots(context.Background(), gh, s, repoPath, today, nil)

	refs, err := s.ReferrersByRange(repoPath, today, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].Referrer != "google.com" {
		t.Fatalf("referrers: %+v", refs)
	}
	paths, err := s.PathsByRange(repoPath, today, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0].Path != "/README.md" {
		t.Fatalf("paths: %+v", paths)
	}
}

func TestSyncRepoStarsWithoutHistory(t *testing.T) {
	repoPath := "owner/repo"
	today := time.Now().UTC().Format("2006-01-02")
	s := tempStore(t)
	if err := s.UpsertRepo(repoPath, "", 0, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	repo := github.Repo{FullName: repoPath, StargazersCount: 42}
	syncRepoStars(context.Background(), github.NewClient("tok"), s, repo, repoPath, today, false, nil)

	rows, err := s.StarsByRepo(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Total != 42 {
		t.Fatalf("stars: %+v", rows)
	}
}

func TestStoreStarHistoryEmpty(t *testing.T) {
	s := tempStore(t)
	storeStarHistory(s, "owner/repo", nil)
	rows, err := s.StarsByRepo("owner/repo")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected no rows, got %+v", rows)
	}
}

func TestEnsureRepoMetadataSkipsFetchWhenPresent(t *testing.T) {
	gh := github.NewClient("tok")
	gh.BaseURL = "http://should-not-be-called.example"
	got, err := ensureRepoMetadata(context.Background(), gh, github.Repo{ID: 1, FullName: "o/r"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 1 {
		t.Fatalf("got %+v", got)
	}
}

func tempStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "sync.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestUpsertRepoRecordKeepsCountsWhenPRListFails(t *testing.T) {
	repoPath := "owner/repo"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer srv.Close()

	gh := github.NewClient("tok")
	gh.BaseURL = srv.URL
	gh.SetRetry(github.RetryConfig{})
	s := tempStore(t)
	if err := s.UpsertRepo(repoPath, "", 0, 0, 0, 3, 2, false, false, ""); err != nil {
		t.Fatal(err)
	}

	repo := github.Repo{ID: 9, FullName: repoPath, OpenIssuesCount: 9}
	if err := upsertRepoRecord(context.Background(), gh, s, repo, nil); err != nil {
		t.Fatal(err)
	}
	issues, prs, found, err := s.RepoIssuePRCounts(repoPath)
	if err != nil || !found || issues != 3 || prs != 2 {
		t.Fatalf("issues=%d prs=%d found=%v err=%v, want previous 3/2", issues, prs, found, err)
	}
}

func TestRunContextCanceled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request expected, got %s", r.URL.Path)
	}))
	defer srv.Close()
	gh := github.NewClient("tok")
	gh.BaseURL = srv.URL
	s := tempStore(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunContext(ctx, gh, s, Options{Filter: "*"}, nil); err == nil {
		t.Fatal("want error for canceled context")
	}
}
