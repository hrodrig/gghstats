package store

import (
	"path/filepath"
	"testing"
	"time"
)

func mustStore(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestOpenReadOnlyRejectsWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ro.db")
	rw, err := Open(path)
	mustStore(t, err)
	mustStore(t, rw.UpsertRepo("acme/public", "", 1, 0, 0, 0, 0, false, false, ""))
	rw.Close()

	ro, err := OpenReadOnly(path)
	mustStore(t, err)
	defer ro.Close()

	if err := ro.UpsertRepo("acme/other", "", 0, 0, 0, 0, 0, false, false, ""); err == nil {
		t.Fatal("OpenReadOnly must reject writes")
	}
}

func seedRenameFixture(t *testing.T, s *Store) {
	t.Helper()
	mustStore(t, s.UpsertRepo("acme/old", "desc", 10, 1, 1, 0, 0, false, false, ""))
	mustStore(t, s.SetRepoGitHubID("acme/old", 42))
	mustStore(t, s.UpsertView("acme/old", "2026-12-01", 33, 3))
	mustStore(t, s.UpsertClone("acme/old", "2026-12-01", 22, 2))
	mustStore(t, s.AddPin("acme/old"))
	mustStore(t, s.AddFeatured("acme/old"))
	mustStore(t, s.RecordTrafficMetricSuccess("acme/old", "views", []DayRow{{Date: "2026-12-01", Count: 33, Uniques: 3}}, time.Now().UTC(), "2026-12-01", "2026-12-01"))
}

func TestRepoNameByGitHubID(t *testing.T) {
	s := tempDB(t)
	seedRenameFixture(t, s)
	name, ok, err := s.RepoNameByGitHubID(42)
	if err != nil || !ok || name != "acme/old" {
		t.Fatalf("RepoNameByGitHubID = (%q,%v,%v), want acme/old", name, ok, err)
	}
	if _, ok, err := s.RepoNameByGitHubID(0); err != nil || ok {
		t.Fatalf("github_id 0 should miss: ok=%v err=%v", ok, err)
	}
}

func TestRenameRepoMovesTrafficPinsAndAlias(t *testing.T) {
	s := tempDB(t)
	seedRenameFixture(t, s)
	mustStore(t, s.RenameRepo("acme/old", "acme/new", 42))
	mustStore(t, s.SetRepoGitHubID("acme/new", 42))

	name, ok, err := s.RepoNameByGitHubID(42)
	if err != nil || !ok || name != "acme/new" {
		t.Fatalf("after rename RepoNameByGitHubID = (%q,%v,%v)", name, ok, err)
	}
	assertRenameSideEffects(t, s)
}

func assertRenameSideEffects(t *testing.T, s *Store) {
	t.Helper()
	var views, pinCount, featuredCount int
	mustStore(t, s.DB().QueryRow(`SELECT COALESCE(SUM(count),0) FROM views WHERE repo=?`, "acme/new").Scan(&views))
	if views != 33 {
		t.Fatalf("views after rename=%d want 33", views)
	}
	mustStore(t, s.DB().QueryRow(`SELECT COUNT(*) FROM pins WHERE name=?`, "acme/new").Scan(&pinCount))
	if pinCount != 1 {
		t.Fatalf("pins after rename: count=%d", pinCount)
	}
	mustStore(t, s.DB().QueryRow(`SELECT COUNT(*) FROM featured WHERE name=?`, "acme/new").Scan(&featuredCount))
	if featuredCount != 1 {
		t.Fatalf("featured after rename: count=%d", featuredCount)
	}
	canonical, ok, err := s.ResolveRepoAlias("acme/old")
	if err != nil || !ok || canonical != "acme/new" {
		t.Fatalf("alias = (%q,%v,%v)", canonical, ok, err)
	}
}

func TestSetRepoGitHubIDMergesSplitIdentity(t *testing.T) {
	s := tempDB(t)
	mustStore(t, s.UpsertRepo("acme/old", "", 1, 0, 0, 0, 0, false, false, ""))
	mustStore(t, s.SetRepoGitHubID("acme/old", 99))
	mustStore(t, s.UpsertView("acme/old", "2026-11-01", 5, 1))
	mustStore(t, s.UpsertRepo("acme/new", "", 2, 0, 0, 0, 0, false, false, ""))
	mustStore(t, s.SetRepoGitHubID("acme/new", 99))

	var n, views int
	mustStore(t, s.DB().QueryRow(`SELECT COUNT(*) FROM repos`).Scan(&n))
	if n != 1 {
		t.Fatalf("repos count=%d want 1", n)
	}
	name, ok, err := s.RepoNameByGitHubID(99)
	if err != nil || !ok || name != "acme/new" {
		t.Fatalf("merged name=(%q,%v,%v)", name, ok, err)
	}
	mustStore(t, s.DB().QueryRow(`SELECT COALESCE(SUM(count),0) FROM views WHERE repo=?`, "acme/new").Scan(&views))
	if views != 5 {
		t.Fatalf("merged views=%d", views)
	}
}
