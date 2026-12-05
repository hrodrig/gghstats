package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func tempDB(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenCreatesDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "deep", "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	s.Close()

	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Error("database file not created")
	}
}

func TestVersionedMigrations(t *testing.T) {
	s := tempDB(t)

	var ver int
	if err := s.DB().QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != 9 {
		t.Errorf("user_version = %d, want 9", ver)
	}

	// repos table should exist
	var count int
	if err := s.DB().QueryRow("SELECT COUNT(*) FROM repos").Scan(&count); err != nil {
		t.Fatalf("repos table missing: %v", err)
	}

	var col string
	if err := s.DB().QueryRow(`SELECT name FROM pragma_table_info('repos') WHERE name = 'parent_full_name'`).Scan(&col); err != nil {
		t.Fatalf("parent_full_name column: %v", err)
	}
	if col != "parent_full_name" {
		t.Errorf("repos.parent_full_name column missing, got %q", col)
	}
	if err := s.DB().QueryRow(`SELECT name FROM pragma_table_info('repos') WHERE name = 'github_visibility'`).Scan(&col); err != nil {
		t.Fatalf("github_visibility column: %v", err)
	}

	if err := s.DB().QueryRow(`SELECT name FROM pragma_table_info('repos') WHERE name = 'last_seen_star_count'`).Scan(&col); err != nil {
		t.Fatalf("last_seen_star_count column: %v", err)
	}

	// stars table should exist
	if err := s.DB().QueryRow("SELECT COUNT(*) FROM stars").Scan(&count); err != nil {
		t.Fatalf("stars table missing: %v", err)
	}
}

func TestTrafficMetricStatePersistsExplicitZeroAndCoverage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "traffic.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	fetched := time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC)
	if err := s.RecordTrafficMetricSuccess("o/r", "views", []DayRow{{Date: "2026-08-25", Count: 0, Uniques: 0}}, fetched, "2026-08-14", "2026-08-27"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.ViewsByRange("o/r", "2026-08-25", "2026-08-26")
	if err != nil || len(rows) != 1 || rows[0].Count != 0 {
		t.Fatalf("explicit zero rows=%+v err=%v", rows, err)
	}
	st, err := s.TrafficMetricState("o/r", "views")
	if err != nil || st.LastSuccessAt != fetched.Format(time.RFC3339) || st.LatestObservedDate != "2026-08-25" {
		t.Fatalf("state=%+v err=%v", st, err)
	}
	coverage, err := s.TrafficCoverageDates("o/r", "views", st.LastSuccessAt)
	if err != nil || !coverage["2026-08-25"] || coverage["2026-08-26"] {
		t.Fatalf("coverage=%v err=%v", coverage, err)
	}
}

func TestTrafficMetricSuccessAcceptsLaterGitHubRevision(t *testing.T) {
	s := tempDB(t)
	first := time.Date(2026, 8, 27, 10, 0, 0, 0, time.UTC)
	later := first.Add(time.Hour)
	if err := s.RecordTrafficMetricSuccess("o/r", "clones", []DayRow{{Date: "2026-08-26", Count: 2, Uniques: 1}}, first, "2026-08-14", "2026-08-27"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTrafficMetricSuccess("o/r", "clones", []DayRow{{Date: "2026-08-26", Count: 5, Uniques: 3}}, later, "2026-08-14", "2026-08-27"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ClonesByRange("o/r", "2026-08-26", "2026-08-26")
	if err != nil || len(rows) != 1 || rows[0].Count != 5 || rows[0].Uniques != 3 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestTrafficMetricSuccessAcceptsDownwardGitHubRevision(t *testing.T) {
	s := tempDB(t)
	first := time.Date(2026, 8, 27, 10, 0, 0, 0, time.UTC)
	if err := s.RecordTrafficMetricSuccess("o/r", "views", []DayRow{{Date: "2026-08-26", Count: 9, Uniques: 6}}, first, "2026-08-14", "2026-08-27"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTrafficMetricSuccess("o/r", "views", []DayRow{{Date: "2026-08-26", Count: 4, Uniques: 3}}, first.Add(time.Hour), "2026-08-14", "2026-08-27"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ViewsByRange("o/r", "2026-08-26", "2026-08-26")
	if err != nil || len(rows) != 1 || rows[0].Count != 4 || rows[0].Uniques != 3 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestTrafficCoverageIsOnlyTheLatestResponse(t *testing.T) {
	s := tempDB(t)
	fetched := time.Date(2026, 8, 27, 10, 0, 0, 0, time.UTC)
	if err := s.RecordTrafficMetricSuccess("o/r", "views", []DayRow{{Date: "2026-08-25", Count: 1, Uniques: 1}}, fetched, "2026-08-25", "2026-08-27"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTrafficMetricSuccess("o/r", "views", []DayRow{{Date: "2026-08-26", Count: 0, Uniques: 0}}, fetched, "2026-08-25", "2026-08-27"); err != nil {
		t.Fatal(err)
	}
	coverage, err := s.TrafficCoverageDates("o/r", "views", fetched.Format(time.RFC3339))
	if err != nil || coverage["2026-08-25"] || !coverage["2026-08-26"] {
		t.Fatalf("coverage=%v err=%v", coverage, err)
	}
}

func TestTrafficMetricSuccessEmptyResponsePreservesWatermark(t *testing.T) {
	s := tempDB(t)
	fetched := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	if err := s.RecordTrafficMetricSuccess("o/r", "clones", []DayRow{{Date: "2026-11-24", Count: 3, Uniques: 1}}, fetched, "2026-11-10", "2026-11-24"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTrafficMetricSuccess("o/r", "clones", nil, fetched.Add(time.Hour), "2026-11-10", "2026-11-24"); err != nil {
		t.Fatal(err)
	}
	st, err := s.TrafficMetricState("o/r", "clones")
	if err != nil {
		t.Fatal(err)
	}
	if st.LatestObservedDate != "2026-11-24" {
		t.Fatalf("watermark=%q, want 2026-11-24", st.LatestObservedDate)
	}
	completed := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	stale, obs, err := metricIsUpstreamStale(s, "o/r", "clones", completed.AddDate(0, 0, -3).Format("2006-01-02"))
	if err != nil || !stale || obs != "2026-11-24" {
		t.Fatalf("stale=%v obs=%q err=%v", stale, obs, err)
	}
}

func TestMigrateV8ResumesAfterPartialColumnAddition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "partial-v8.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, migrate := range []migrationFunc{migrateV1, migrateV2, migrateV3, migrateV4, migrateV5, migrateV6, migrateV7} {
		if err := migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`ALTER TABLE repos ADD COLUMN github_visibility TEXT NOT NULL DEFAULT 'unknown'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA user_version = 7`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var policy string
	if err := s.DB().QueryRow(`SELECT report_policy FROM repos LIMIT 1`).Scan(&policy); err != sql.ErrNoRows {
		t.Fatalf("report_policy query err=%v", err)
	}
	var version int
	if err := s.DB().QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 9 {
		t.Fatalf("version=%d err=%v", version, err)
	}
}

func TestReOpenPreservesMigrationVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	s1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s1.UpsertView("r", "2026-01-01", 10, 5)
	s1.Close()

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	rows, err := s2.ViewsByRange("r", "2026-01-01", "2026-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Count != 10 {
		t.Errorf("data not preserved across reopen")
	}
}

func TestUpsertAndQueryViews(t *testing.T) {
	s := tempDB(t)

	if err := s.UpsertView("owner/repo", "2026-03-20", 10, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertView("owner/repo", "2026-03-21", 20, 8); err != nil {
		t.Fatal(err)
	}
	// Upsert same date with lower value — replace semantics (GitHub revision wins)
	if err := s.UpsertView("owner/repo", "2026-03-20", 8, 4); err != nil {
		t.Fatal(err)
	}

	rows, err := s.ViewsByRange("owner/repo", "2026-03-19", "2026-03-22")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[0].Count != 8 || rows[0].Uniques != 4 {
		t.Errorf("rows[0] = %+v, want count=8 uniques=4 (replaced)", rows[0])
	}

	// Upsert same date with higher value — should update
	if err := s.UpsertView("owner/repo", "2026-03-20", 15, 6); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.ViewsByRange("owner/repo", "2026-03-20", "2026-03-20")
	if rows[0].Count != 15 {
		t.Errorf("rows[0].Count = %d, want 15 (replaced)", rows[0].Count)
	}
}

func TestUpsertAndQueryClones(t *testing.T) {
	s := tempDB(t)

	if err := s.UpsertClone("r", "2026-03-20", 50, 20); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertClone("r", "2026-03-21", 30, 10); err != nil {
		t.Fatal(err)
	}

	rows, err := s.ClonesByRange("r", "2026-03-20", "2026-03-21")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[1].Count != 30 {
		t.Errorf("rows[1].Count = %d, want 30", rows[1].Count)
	}
}

func seedTwoReposCloneFixture(t *testing.T, s *Store) {
	t.Helper()
	if err := s.UpsertClone("a/r", "2026-03-10", 10, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertClone("a/r", "2026-03-11", 20, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertClone("b/r", "2026-03-10", 100, 30); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertClone("b/r", "2026-03-12", 1, 1); err != nil {
		t.Fatal(err)
	}
}

func TestCloneDateExtentForRepos_multiRepo(t *testing.T) {
	s := tempDB(t)
	seedTwoReposCloneFixture(t, s)
	minD, maxD, ok, err := s.CloneDateExtentForRepos([]string{"a/r", "b/r"})
	if err != nil || !ok || minD != "2026-03-10" || maxD != "2026-03-12" {
		t.Fatalf("extent min=%q max=%q ok=%v err=%v", minD, maxD, ok, err)
	}
}

func TestTrafficDateExtentForRepo(t *testing.T) {
	s := tempDB(t)
	s.UpsertClone("a/b", "2026-03-10", 1, 1)
	s.UpsertView("a/b", "2026-01-15", 2, 1)

	minD, maxD, ok, err := s.TrafficDateExtentForRepo("a/b")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected extent")
	}
	if minD != "2026-01-15" {
		t.Errorf("min = %q, want 2026-01-15", minD)
	}
	if maxD != "2026-03-10" {
		t.Errorf("max = %q, want 2026-03-10", maxD)
	}

	_, _, ok2, err := s.TrafficDateExtentForRepo("none/here")
	if err != nil {
		t.Fatal(err)
	}
	if ok2 {
		t.Error("expected no extent for missing repo")
	}
}

func TestAggregatedClonesByDayForRepos_multiRepo(t *testing.T) {
	s := tempDB(t)
	seedTwoReposCloneFixture(t, s)
	rows, err := s.AggregatedClonesByDayForRepos([]string{"a/r", "b/r"}, "2026-03-10", "2026-03-12")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("want 3 days got %d %+v", len(rows), rows)
	}
	if rows[0].Date != "2026-03-10" || rows[0].Count != 110 {
		t.Errorf("first day: %+v", rows[0])
	}
	if rows[1].Date != "2026-03-11" || rows[1].Count != 20 {
		t.Errorf("second day: %+v", rows[1])
	}
	if rows[2].Date != "2026-03-12" || rows[2].Count != 1 {
		t.Errorf("third day: %+v", rows[2])
	}
}

func TestCloneDateExtentForRepos_emptyList(t *testing.T) {
	s := tempDB(t)
	_, _, okEmpty, err := s.CloneDateExtentForRepos(nil)
	if err != nil || okEmpty {
		t.Fatalf("empty repo list: ok=%v err=%v", okEmpty, err)
	}
}

func TestAggregatedClonesByDayForRepos_nilRepoList(t *testing.T) {
	s := tempDB(t)
	got, err := s.AggregatedClonesByDayForRepos(nil, "2026-01-01", "2026-12-31")
	if err != nil || got != nil {
		t.Fatalf("aggregated nil repos: %v err=%v", got, err)
	}
}

func TestUpsertAndQueryReferrers(t *testing.T) {
	s := tempDB(t)

	if err := s.UpsertReferrer("r", "2026-03-20", "google.com", 40, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertReferrer("r", "2026-03-20", "github.com", 20, 5); err != nil {
		t.Fatal(err)
	}
	// Upsert same key — replace semantics
	if err := s.UpsertReferrer("r", "2026-03-20", "google.com", 45, 12); err != nil {
		t.Fatal(err)
	}

	rows, err := s.ReferrersByRange("r", "2026-03-20", "2026-03-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[0].Count != 45 {
		t.Errorf("google.com count = %d, want 45", rows[0].Count)
	}
}

func TestUpsertAndQueryPaths(t *testing.T) {
	s := tempDB(t)

	if err := s.UpsertPath("r", "2026-03-20", "/repo", "Repo", 100, 20); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPath("r", "2026-03-20", "/repo/issues", "Issues", 50, 10); err != nil {
		t.Fatal(err)
	}

	rows, err := s.PathsByRange("r", "2026-03-20", "2026-03-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[0].Path != "/repo" {
		t.Errorf("first path = %q, want /repo", rows[0].Path)
	}
}

func TestListReposSortByNameAsc(t *testing.T) {
	s := tempDB(t)
	s.UpsertRepo("z/last", "", 1, 0, 0, 0, 0, false, false, "")
	s.UpsertRepo("a/first", "", 99, 0, 0, 0, 0, false, false, "")

	repos, err := s.ListRepos("name", "asc")
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 || repos[0].Name != "a/first" || repos[1].Name != "z/last" {
		t.Fatalf("order: %+v", repos)
	}
}

// TestListReposAllSortVariants exercises every whitelisted ORDER BY branch in queryListReposRows.
func TestListReposAllSortVariants(t *testing.T) {
	s := tempDB(t)
	// a/r: low stars, high forks, low total views, high total clones
	s.UpsertRepo("a/r", "", 1, 100, 0, 0, 0, false, false, "")
	// z/r: high stars, low forks, high total views, low total clones
	s.UpsertRepo("z/r", "", 100, 1, 0, 0, 0, false, false, "")
	s.UpsertView("a/r", "2026-01-01", 10, 5)
	s.UpsertView("z/r", "2026-01-01", 1000, 500)
	s.UpsertClone("a/r", "2026-01-01", 1000, 100)
	s.UpsertClone("z/r", "2026-01-01", 10, 5)
	today := time.Now().UTC().Format("2006-01-02")
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	s.UpsertClone("a/r", yesterday, 50, 10)
	s.UpsertClone("a/r", today, 50, 10)
	s.UpsertClone("z/r", today, 1, 1)

	tests := []struct {
		sort, dir, wantFirst string
	}{
		{"name", "asc", "a/r"},
		{"name", "desc", "z/r"},
		{"stars", "asc", "a/r"},
		{"stars", "desc", "z/r"},
		{"forks", "asc", "z/r"},
		{"forks", "desc", "a/r"},
		{"total_views", "asc", "a/r"},
		{"total_views", "desc", "z/r"},
		{"total_clones", "asc", "z/r"},
		{"total_clones", "desc", "a/r"},
		{"clones_1d", "desc", "a/r"},
		{"clones_1d", "asc", "z/r"},
		{"clones_7d", "desc", "a/r"},
		{"clones_7d", "asc", "z/r"},
		{"clones_30d", "desc", "a/r"},
		{"clones_30d", "asc", "z/r"},
	}
	for _, tt := range tests {
		t.Run(tt.sort+"_"+tt.dir, func(t *testing.T) {
			repos, err := s.ListRepos(tt.sort, tt.dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(repos) != 2 {
				t.Fatalf("want 2 repos, got %d", len(repos))
			}
			if repos[0].Name != tt.wantFirst {
				t.Errorf("first = %q, want %q", repos[0].Name, tt.wantFirst)
			}
		})
	}
}

func TestListReposInvalidSortUsesDefault(t *testing.T) {
	s := tempDB(t)
	s.UpsertRepo("r1", "", 0, 0, 0, 0, 0, false, false, "")
	s.UpsertRepo("r2", "", 0, 0, 0, 0, 0, false, false, "")
	s.UpsertView("r1", "2026-01-01", 100, 50)
	s.UpsertView("r2", "2026-01-01", 10, 5)

	repos, err := s.ListRepos("not-a-valid-key", "desc")
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("want 2 repos, got %d", len(repos))
	}
	// Default is total_views desc — r1 should rank first.
	if repos[0].Name != "r1" {
		t.Errorf("first = %q, want r1 (higher views)", repos[0].Name)
	}
}

func TestPopularPathsAggregated(t *testing.T) {
	s := tempDB(t)
	// Same monotonic shape as TestUpdateDeltas referrers — deltas sum to cumulative net new traffic.
	if err := s.UpsertPath("r", "2026-03-20", "/doc", "Doc", 40, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPath("r", "2026-03-21", "/doc", "Doc", 50, 15); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPath("r", "2026-03-22", "/doc", "Doc", 55, 16); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateDeltas(); err != nil {
		t.Fatal(err)
	}

	items, err := s.PopularPaths("r", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	if items[0].Name != "/doc" || items[0].Count != 55 {
		t.Errorf("item = %+v, want path /doc count_delta sum 55", items[0])
	}
	if items[0].Uniques != 16 {
		t.Errorf("uniques_delta sum = %d, want 16", items[0].Uniques)
	}
}

func TestUpsertRepoAndList(t *testing.T) {
	s := tempDB(t)

	if err := s.UpsertRepo("hrodrig/pgwd", "Postgres Watch Dog", 178, 5, 178, 3, 1, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("hrodrig/gghstats", "GitHub stats", 10, 0, 10, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	s.UpsertView("hrodrig/pgwd", "2026-03-20", 100, 50)
	s.UpsertClone("hrodrig/pgwd", "2026-03-20", 30, 10)

	repos, err := s.ListRepos("stars", "desc")
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("got %d repos, want 2", len(repos))
	}
	if repos[0].Name != "hrodrig/pgwd" {
		t.Errorf("first repo = %q, want hrodrig/pgwd (highest stars)", repos[0].Name)
	}
	if repos[0].TotalViews != 100 {
		t.Errorf("total views = %d, want 100", repos[0].TotalViews)
	}
}

func TestRepoByName(t *testing.T) {
	s := tempDB(t)

	s.UpsertRepo("a/b", "desc", 5, 1, 5, 0, 0, false, false, "")
	s.UpsertView("a/b", "2026-01-01", 10, 5)
	today := time.Now().UTC().Format("2006-01-02")
	s.UpsertClone("a/b", today, 7, 3)

	r, err := s.RepoByName("a/b")
	if err != nil {
		t.Fatal(err)
	}
	if r == nil {
		t.Fatal("expected repo, got nil")
	}
	if r.Stars != 5 {
		t.Errorf("stars = %d, want 5", r.Stars)
	}
	if r.Clones1d != 7 {
		t.Errorf("clones_1d = %d, want 7", r.Clones1d)
	}
	if r.Clones7d != 7 {
		t.Errorf("clones_7d = %d, want 7", r.Clones7d)
	}
	if r.Clones30d != 7 {
		t.Errorf("clones_30d = %d, want 7", r.Clones30d)
	}

	r2, err := s.RepoByName("nonexistent")
	if err != nil {
		t.Fatal(err)
	}
	if r2 != nil {
		t.Error("expected nil for nonexistent repo")
	}
}

func TestClones1dUsesYesterdayWhenTodayMissing(t *testing.T) {
	s := tempDB(t)
	s.UpsertRepo("a/b", "", 0, 0, 0, 0, 0, false, false, "")
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	s.UpsertClone("a/b", yesterday, 42, 10)

	r, err := s.RepoByName("a/b")
	if err != nil {
		t.Fatal(err)
	}
	if r.Clones1d != 42 {
		t.Errorf("clones_1d = %d, want 42 (yesterday when today row missing)", r.Clones1d)
	}
}

func TestClones1dPrefersTodayOverYesterday(t *testing.T) {
	s := tempDB(t)
	s.UpsertRepo("a/b", "", 0, 0, 0, 0, 0, false, false, "")
	today := time.Now().UTC().Format("2006-01-02")
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	s.UpsertClone("a/b", yesterday, 10, 5)
	s.UpsertClone("a/b", today, 99, 20)

	r, err := s.RepoByName("a/b")
	if err != nil {
		t.Fatal(err)
	}
	if r.Clones1d != 99 {
		t.Errorf("clones_1d = %d, want 99 (today when both exist)", r.Clones1d)
	}
}

func TestUpsertForkWithParent(t *testing.T) {
	s := tempDB(t)

	if err := s.UpsertRepo("you/book", "fork desc", 1, 0, 1, 0, 0, true, false, "rust-lang/book"); err != nil {
		t.Fatal(err)
	}
	r, err := s.RepoByName("you/book")
	if err != nil {
		t.Fatal(err)
	}
	if r == nil {
		t.Fatal("expected repo")
	}
	if !r.Fork || r.ParentFullName != "rust-lang/book" {
		t.Fatalf("fork/parent: fork=%v parent=%q", r.Fork, r.ParentFullName)
	}
}

func TestUpsertAndQueryStars(t *testing.T) {
	s := tempDB(t)

	s.UpsertStar("r", "2026-01-01", 10)
	s.UpsertStar("r", "2026-01-15", 15)
	s.UpsertStar("r", "2026-02-01", 20)
	// Lower value should not overwrite
	s.UpsertStar("r", "2026-02-01", 18)

	rows, err := s.StarsByRepo("r")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if rows[2].Total != 20 {
		t.Errorf("last star total = %d, want 20 (MAX kept)", rows[2].Total)
	}

	max, err := s.MaxStarTotal("r")
	if err != nil {
		t.Fatal(err)
	}
	if max != 20 {
		t.Errorf("MaxStarTotal = %d, want 20", max)
	}
	empty, err := s.MaxStarTotal("missing")
	if err != nil {
		t.Fatal(err)
	}
	if empty != 0 {
		t.Errorf("MaxStarTotal(missing) = %d, want 0", empty)
	}
}

func TestStarSyncCursor(t *testing.T) {
	s := tempDB(t)
	if err := s.UpsertRepo("o/r", "", 3, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	cur, err := s.GetStarSyncCursor("o/r")
	if err != nil {
		t.Fatal(err)
	}
	if cur.Synced || cur.LastSeenStarCount != -1 {
		t.Fatalf("default cursor: %+v", cur)
	}

	at := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	if err := s.SetStarSyncCursor("o/r", 3, at); err != nil {
		t.Fatal(err)
	}
	cur, err = s.GetStarSyncCursor("o/r")
	if err != nil {
		t.Fatal(err)
	}
	if !cur.Synced || cur.LastSeenStarCount != 3 {
		t.Fatalf("after set: %+v", cur)
	}
	if !cur.LastStarredAt.Equal(at) {
		t.Fatalf("LastStarredAt = %v, want %v", cur.LastStarredAt, at)
	}
}

func TestUpdateDeltas(t *testing.T) {
	s := tempDB(t)

	s.UpsertReferrer("r", "2026-03-20", "google.com", 40, 10)
	s.UpsertReferrer("r", "2026-03-21", "google.com", 50, 15)
	s.UpsertReferrer("r", "2026-03-22", "google.com", 55, 16)

	if err := s.UpdateDeltas(); err != nil {
		t.Fatal(err)
	}

	// Check deltas via PopularReferrers (uses count_delta/uniques_delta)
	items, err := s.PopularReferrers("r", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	// Day 1: delta = MAX(0, 40-0)=40, Day 2: 50-40=10, Day 3: 55-50=5 => total 55
	if items[0].Count != 55 {
		t.Errorf("total count_delta = %d, want 55", items[0].Count)
	}
}

func referrerDelta(t *testing.T, s *Store, repo, date, referrer string) (countDelta, uniquesDelta int) {
	t.Helper()
	err := s.db.QueryRow(
		`SELECT count_delta, uniques_delta FROM referrers WHERE repo=? AND date=? AND referrer=?`,
		repo, date, referrer,
	).Scan(&countDelta, &uniquesDelta)
	if err != nil {
		t.Fatalf("referrerDelta: %v", err)
	}
	return countDelta, uniquesDelta
}

func pathDelta(t *testing.T, s *Store, repo, date, path string) (countDelta, uniquesDelta int) {
	t.Helper()
	err := s.db.QueryRow(
		`SELECT count_delta, uniques_delta FROM paths WHERE repo=? AND date=? AND path=?`,
		repo, date, path,
	).Scan(&countDelta, &uniquesDelta)
	if err != nil {
		t.Fatalf("pathDelta: %v", err)
	}
	return countDelta, uniquesDelta
}

func TestUpdateDeltasSince_ParityWithFull(t *testing.T) {
	s := tempDB(t)
	s.UpsertReferrer("r", "2026-03-20", "google.com", 40, 10)
	s.UpsertReferrer("r", "2026-03-21", "google.com", 50, 15)
	s.UpsertReferrer("r", "2026-03-22", "google.com", 55, 16)
	s.UpsertPath("r", "2026-03-20", "/doc", "Doc", 40, 10)
	s.UpsertPath("r", "2026-03-21", "/doc", "Doc", 50, 15)
	s.UpsertPath("r", "2026-03-22", "/doc", "Doc", 55, 16)

	if err := s.UpdateDeltas(); err != nil {
		t.Fatal(err)
	}
	wantRC, wantRU := referrerDelta(t, s, "r", "2026-03-22", "google.com")
	wantPC, wantPU := pathDelta(t, s, "r", "2026-03-22", "/doc")

	// Reset recent deltas to garbage; leave day-20 as after full rebuild.
	if _, err := s.db.Exec(
		`UPDATE referrers SET count_delta=999, uniques_delta=999 WHERE date=?`,
		"2026-03-22",
	); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(
		`UPDATE paths SET count_delta=999, uniques_delta=999 WHERE date=?`,
		"2026-03-22",
	); err != nil {
		t.Fatal(err)
	}

	if err := s.UpdateDeltasSince("2026-03-22"); err != nil {
		t.Fatal(err)
	}
	gotRC, gotRU := referrerDelta(t, s, "r", "2026-03-22", "google.com")
	gotPC, gotPU := pathDelta(t, s, "r", "2026-03-22", "/doc")
	if gotRC != wantRC || gotRU != wantRU {
		t.Errorf("referrer 03-22 deltas = (%d,%d), want (%d,%d)", gotRC, gotRU, wantRC, wantRU)
	}
	if gotPC != wantPC || gotPU != wantPU {
		t.Errorf("path 03-22 deltas = (%d,%d), want (%d,%d)", gotPC, gotPU, wantPC, wantPU)
	}
}

func TestUpdateDeltasSince_LeavesOlderRowsUntouched(t *testing.T) {
	s := tempDB(t)
	s.UpsertReferrer("r", "2026-03-20", "google.com", 40, 10)
	s.UpsertReferrer("r", "2026-03-21", "google.com", 50, 15)
	if err := s.UpdateDeltas(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(
		`UPDATE referrers SET count_delta=42, uniques_delta=7 WHERE date=?`,
		"2026-03-20",
	); err != nil {
		t.Fatal(err)
	}
	s.UpsertReferrer("r", "2026-03-22", "google.com", 55, 16)
	if err := s.UpdateDeltasSince("2026-03-22"); err != nil {
		t.Fatal(err)
	}
	c, u := referrerDelta(t, s, "r", "2026-03-20", "google.com")
	if c != 42 || u != 7 {
		t.Errorf("older row mutated: count_delta=%d uniques_delta=%d", c, u)
	}
	c22, _ := referrerDelta(t, s, "r", "2026-03-22", "google.com")
	if c22 != 5 { // 55-50
		t.Errorf("03-22 count_delta=%d, want 5", c22)
	}
}

func TestHasRepos(t *testing.T) {
	s := tempDB(t)

	has, err := s.HasRepos()
	if err != nil {
		t.Fatal(err)
	}
	if has {
		t.Error("empty DB should have no repos")
	}

	s.UpsertRepo("a/b", "", 0, 0, 0, 0, 0, false, false, "")
	has, _ = s.HasRepos()
	if !has {
		t.Error("should have repos after insert")
	}
}

func TestDateRange(t *testing.T) {
	s := tempDB(t)

	earliest, latest, err := s.DateRange("r")
	if err != nil {
		t.Fatal(err)
	}
	if earliest != "" || latest != "" {
		t.Errorf("empty db: earliest=%q, latest=%q", earliest, latest)
	}

	s.UpsertView("r", "2026-01-15", 1, 1)
	s.UpsertView("r", "2026-03-20", 1, 1)
	s.UpsertView("r", "2026-02-10", 1, 1)

	earliest, latest, err = s.DateRange("r")
	if err != nil {
		t.Fatal(err)
	}
	if earliest != "2026-01-15" {
		t.Errorf("earliest = %q, want 2026-01-15", earliest)
	}
	if latest != "2026-03-20" {
		t.Errorf("latest = %q, want 2026-03-20", latest)
	}
}

func TestIsolationBetweenRepos(t *testing.T) {
	s := tempDB(t)

	s.UpsertView("repo-a", "2026-03-20", 10, 5)
	s.UpsertView("repo-b", "2026-03-20", 99, 50)

	rows, err := s.ViewsByRange("repo-a", "2026-03-20", "2026-03-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Count != 10 {
		t.Errorf("repo-a: got count=%d, want 10", rows[0].Count)
	}
}

func TestAlertDebounce(t *testing.T) {
	s := tempDB(t)

	stamp, err := s.AlertDebounceGet("missing")
	if err != nil || stamp != "" {
		t.Fatalf("empty get: stamp=%q err=%v", stamp, err)
	}
	if err := s.AlertDebounceSet("rule-a", "2026-07-22"); err != nil {
		t.Fatal(err)
	}
	stamp, err = s.AlertDebounceGet("rule-a")
	if err != nil || stamp != "2026-07-22" {
		t.Fatalf("after set: stamp=%q err=%v", stamp, err)
	}
	if err := s.AlertDebounceSet("rule-a", "fired"); err != nil {
		t.Fatal(err)
	}
	stamp, err = s.AlertDebounceGet("rule-a")
	if err != nil || stamp != "fired" {
		t.Fatalf("upsert: stamp=%q err=%v", stamp, err)
	}
	if err := s.AlertDebounceDelete("rule-a"); err != nil {
		t.Fatal(err)
	}
	stamp, err = s.AlertDebounceGet("rule-a")
	if err != nil || stamp != "" {
		t.Fatalf("after delete: stamp=%q err=%v", stamp, err)
	}
	if err := s.AlertDebounceDelete("never-set"); err != nil {
		t.Fatalf("delete missing key should be idempotent: %v", err)
	}
}

func TestFleetSums(t *testing.T) {
	s := tempDB(t)

	clones, err := s.SumClonesAll()
	if err != nil || clones != 0 {
		t.Fatalf("empty SumClonesAll = %d err=%v", clones, err)
	}
	views, err := s.SumViewsAll()
	if err != nil || views != 0 {
		t.Fatalf("empty SumViewsAll = %d err=%v", views, err)
	}

	if err := s.UpsertClone("o/r", "2026-07-01", 10, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertClone("o/r", "2026-07-02", 5, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertView("o/r", "2026-07-01", 20, 4); err != nil {
		t.Fatal(err)
	}

	clones, err = s.SumClonesAll()
	if err != nil || clones != 15 {
		t.Fatalf("SumClonesAll = %d err=%v, want 15", clones, err)
	}
	views, err = s.SumViewsAll()
	if err != nil || views != 20 {
		t.Fatalf("SumViewsAll = %d err=%v, want 20", views, err)
	}
}

func TestDayCount(t *testing.T) {
	s := tempDB(t)
	if err := s.UpsertClone("o/r", "2026-07-01", 10, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertView("o/r", "2026-07-01", 20, 4); err != nil {
		t.Fatal(err)
	}

	n, err := s.DayCount("clones", "o/r", "2026-07-01")
	if err != nil || n != 10 {
		t.Fatalf("DayCount clones = %d err=%v", n, err)
	}
	n, err = s.DayCount("views", "o/r", "2026-07-99")
	if err != nil || n != 0 {
		t.Fatalf("missing day = %d err=%v", n, err)
	}
	if _, err := s.DayCount("stars", "o/r", "2026-07-01"); err == nil {
		t.Fatal("want error for unsupported table")
	}
}

func TestMigrateV9AndRepoAliases(t *testing.T) {
	s, err := Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	// Restart-safe: calling migrateV9 again should succeed without error.
	if err := migrateV9(s.DB()); err != nil {
		t.Fatalf("migrateV9 idempotent: %v", err)
	}
	if err := s.UpsertRepo("owner/new", "desc", 1, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatalf("UpsertRepo: %v", err)
	}
	if err := s.SetRepoGitHubID("owner/new", 123456); err != nil {
		t.Fatalf("SetRepoGitHubID: %v", err)
	}
	var gotID int64
	if err := s.DB().QueryRow(`SELECT github_id FROM repos WHERE name=?`, "owner/new").Scan(&gotID); err != nil || gotID != 123456 {
		t.Fatalf("github_id = %d, err = %v; want 123456", gotID, err)
	}
	if err := s.RecordRepoAlias("owner/old", "owner/new", 123456); err != nil {
		t.Fatalf("RecordRepoAlias: %v", err)
	}
	canonical, ok, err := s.ResolveRepoAlias("owner/old")
	if err != nil || !ok || canonical != "owner/new" {
		t.Fatalf("ResolveRepoAlias(owner/old) = (%q, %v, %v), want (owner/new, true, nil)", canonical, ok, err)
	}
	if _, ok, err := s.ResolveRepoAlias("owner/missing"); err != nil || ok {
		t.Fatalf("ResolveRepoAlias(owner/missing) = (%v, %v), want (false, nil)", ok, err)
	}
}
