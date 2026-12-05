package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestOpenReadOnlyRejectsWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ro.db")
	rw, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := rw.UpsertRepo("acme/public", "", 1, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatalf("UpsertRepo: %v", err)
	}
	rw.Close()

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()

	if err := ro.UpsertRepo("acme/other", "", 0, 0, 0, 0, 0, false, false, ""); err == nil {
		t.Fatal("OpenReadOnly must reject writes")
	}
}

func TestRepoNameByGitHubIDAndRenameRepo(t *testing.T) {
	s := tempDB(t)
	if err := s.UpsertRepo("acme/old", "desc", 10, 1, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGitHubID("acme/old", 42); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertView("acme/old", "2026-12-01", 33, 3); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertClone("acme/old", "2026-12-01", 22, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPin("acme/old"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddFeatured("acme/old"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTrafficMetricSuccess("acme/old", "views", []DayRow{{Date: "2026-12-01", Count: 33, Uniques: 3}}, time.Now().UTC(), "2026-12-01", "2026-12-01"); err != nil {
		t.Fatal(err)
	}

	name, ok, err := s.RepoNameByGitHubID(42)
	if err != nil || !ok || name != "acme/old" {
		t.Fatalf("RepoNameByGitHubID = (%q,%v,%v), want acme/old", name, ok, err)
	}

	if err := s.RenameRepo("acme/old", "acme/new", 42); err != nil {
		t.Fatalf("RenameRepo: %v", err)
	}
	if err := s.SetRepoGitHubID("acme/new", 42); err != nil {
		t.Fatalf("SetRepoGitHubID after rename: %v", err)
	}

	name, ok, err = s.RepoNameByGitHubID(42)
	if err != nil || !ok || name != "acme/new" {
		t.Fatalf("after rename RepoNameByGitHubID = (%q,%v,%v)", name, ok, err)
	}
	var views int
	if err := s.DB().QueryRow(`SELECT COALESCE(SUM(count),0) FROM views WHERE repo=?`, "acme/new").Scan(&views); err != nil || views != 33 {
		t.Fatalf("views after rename=%d err=%v want 33", views, err)
	}
	var pinCount, featuredCount int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM pins WHERE name=?`, "acme/new").Scan(&pinCount); err != nil || pinCount != 1 {
		t.Fatalf("pins after rename: count=%d err=%v", pinCount, err)
	}
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM featured WHERE name=?`, "acme/new").Scan(&featuredCount); err != nil || featuredCount != 1 {
		t.Fatalf("featured after rename: count=%d err=%v", featuredCount, err)
	}
	canonical, ok, err := s.ResolveRepoAlias("acme/old")
	if err != nil || !ok || canonical != "acme/new" {
		t.Fatalf("alias = (%q,%v,%v)", canonical, ok, err)
	}
	if _, ok, err := s.RepoNameByGitHubID(0); err != nil || ok {
		t.Fatalf("github_id 0 should miss: ok=%v err=%v", ok, err)
	}
}

func TestSetRepoGitHubIDMergesSplitIdentity(t *testing.T) {
	s := tempDB(t)
	if err := s.UpsertRepo("acme/old", "", 1, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGitHubID("acme/old", 99); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertView("acme/old", "2026-11-01", 5, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("acme/new", "", 2, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	// Assigning the same github_id to the new name must merge via RenameRepo.
	if err := s.SetRepoGitHubID("acme/new", 99); err != nil {
		t.Fatalf("SetRepoGitHubID merge: %v", err)
	}
	var n int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM repos`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("repos count=%d err=%v want 1", n, err)
	}
	name, ok, err := s.RepoNameByGitHubID(99)
	if err != nil || !ok || name != "acme/new" {
		t.Fatalf("merged name=(%q,%v,%v)", name, ok, err)
	}
	var views int
	if err := s.DB().QueryRow(`SELECT COALESCE(SUM(count),0) FROM views WHERE repo=?`, "acme/new").Scan(&views); err != nil || views != 5 {
		t.Fatalf("merged views=%d err=%v", views, err)
	}
}
