package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSumReportTotalsIgnoreOrphanTraffic(t *testing.T) {
	s := tempDB(t)
	if err := s.UpsertRepoWithVisibility("o/public", "", 0, 0, 0, 0, 0, false, false, "", VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepoWithVisibility("o/private", "", 0, 0, 0, 0, 0, false, false, "", VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	for repo, n := range map[string]int{"o/public": 4, "o/private": 8, "O/Public-dup": 16} {
		if err := s.UpsertView(repo, "2026-08-26", n, 1); err != nil {
			t.Fatal(err)
		}
		if err := s.UpsertClone(repo, "2026-08-26", n, 1); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.SumReportViewsAll(ReportVisibility{})
	if err != nil || got != 4 {
		t.Fatalf("public-only views=%d err=%v, want 4", got, err)
	}
	got, err = s.SumReportClonesAll(ReportVisibility{IncludePrivate: true})
	if err != nil || got != 12 {
		t.Fatalf("with-private clones=%d err=%v, want 12 (orphan excluded)", got, err)
	}
}

func TestUpsertRepoMetadataOverwritesCounts(t *testing.T) {
	s := tempDB(t)
	if err := s.UpsertRepo("o/r", "", 10, 5, 3, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("o/r", "", 7, 2, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	r, err := s.RepoByName("o/r")
	if err != nil || r == nil {
		t.Fatalf("repo=%v err=%v", r, err)
	}
	if r.Stars != 7 || r.Forks != 2 || r.Watchers != 1 {
		t.Fatalf("got stars=%d forks=%d watchers=%d, want 7/2/1", r.Stars, r.Forks, r.Watchers)
	}
}

func TestSetStarOverwrites(t *testing.T) {
	s := tempDB(t)
	_ = s.SetStar("r", "2026-01-01", 10)
	_ = s.SetStar("r", "2026-01-01", 8)
	rows, err := s.StarsByRepo("r")
	if err != nil || len(rows) != 1 || rows[0].Total != 8 {
		t.Fatalf("rows=%v err=%v, want total 8", rows, err)
	}
}

func TestRepoIssuePRCounts(t *testing.T) {
	s := tempDB(t)
	if _, _, found, err := s.RepoIssuePRCounts("o/r"); err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if err := s.UpsertRepo("o/r", "", 0, 0, 0, 3, 2, false, false, ""); err != nil {
		t.Fatal(err)
	}
	i, p, found, err := s.RepoIssuePRCounts("o/r")
	if err != nil || !found || i != 3 || p != 2 {
		t.Fatalf("issues=%d prs=%d found=%v err=%v", i, p, found, err)
	}
}

func TestOpenPermissionsAndQuestionMarkPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub")
	path := filepath.Join(dir, "we?ird#name.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s.UpsertRepo("o/r", "", 1, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("db not created at literal path: %v", err)
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{path, path + "-wal", path + "-shm"} {
			fi, err := os.Stat(p)
			if os.IsNotExist(err) && p != path {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode().Perm() != 0o600 {
				t.Fatalf("%s mode=%v, want 0600", p, fi.Mode().Perm())
			}
		}
		di, err := os.Stat(dir)
		if err != nil || di.Mode().Perm() != 0o700 {
			t.Fatalf("dir mode=%v err=%v, want 0700", di.Mode().Perm(), err)
		}
	}
	s.Close()

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()
	if n, err := ro.RepoCount(); err != nil || n != 1 {
		t.Fatalf("ro repo count=%d err=%v", n, err)
	}
}

func TestResolveRepoAliasChainCaseAndCycle(t *testing.T) {
	s := tempDB(t)
	for _, name := range []string{"o/a", "o/b", "o/c"} {
		if err := s.UpsertRepo(name, "", 0, 0, 0, 0, 0, false, false, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range [][2]string{{"o/a", "o/b"}, {"o/b", "o/c"}} {
		if err := s.RecordRepoAlias(a[0], a[1], 0); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := s.ResolveRepoAlias("O/A")
	if err != nil || !ok || got != "o/c" {
		t.Fatalf("chain/case = (%q,%v,%v), want o/c", got, ok, err)
	}
	// Cycle must terminate.
	if err := s.RecordRepoAlias("o/c", "o/a", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.ResolveRepoAlias("o/a"); err != nil || !ok {
		t.Fatalf("cycle ok=%v err=%v", ok, err)
	}
}

func TestMigrationsV2V3V4RestartSafe(t *testing.T) {
	s := tempDB(t)
	db := s.DB()
	for name, fn := range map[string]func(*sql.DB) error{"v2": migrateV2, "v3": migrateV3, "v4": migrateV4} {
		if err := fn(db); err != nil {
			t.Fatalf("re-run %s: %v", name, err)
		}
	}
}

func TestRecordRepoAliasRejectsMissingTarget(t *testing.T) {
	s := tempDB(t)
	err := s.RecordRepoAlias("old/name", "ghost/repo", 5)
	if !errors.Is(err, ErrAliasTargetMissing) {
		t.Fatalf("err = %v, want ErrAliasTargetMissing", err)
	}
	if _, ok, err := s.ResolveRepoAlias("old/name"); err != nil || ok {
		t.Fatalf("alias must not exist: ok=%v err=%v", ok, err)
	}
	// Empty and self aliases stay no-ops.
	if err := s.RecordRepoAlias("", "ghost/repo", 0); err != nil {
		t.Fatalf("empty old: %v", err)
	}
	if err := s.RecordRepoAlias("a/b", "a/b", 0); err != nil {
		t.Fatalf("self alias: %v", err)
	}
}

func TestUpsertReferrerReplaces(t *testing.T) {
	s := tempDB(t)
	for _, n := range []int{100, 60} {
		if err := s.UpsertReferrer("r", "2026-03-20", "google.com", n, n/5); err != nil {
			t.Fatal(err)
		}
	}
	refs, err := s.ReferrersByRange("r", "2026-03-20", "2026-03-20")
	if err != nil || len(refs) != 1 || refs[0].Count != 60 || refs[0].Uniques != 12 {
		t.Fatalf("referrer = %+v err=%v, want count=60 uniques=12", refs, err)
	}
}

func TestUpsertPathReplaces(t *testing.T) {
	s := tempDB(t)
	if err := s.UpsertPath("r", "2026-03-20", "/p", "P", 50, 9); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPath("r", "2026-03-20", "/p", "P2", 30, 5); err != nil {
		t.Fatal(err)
	}
	paths, err := s.PathsByRange("r", "2026-03-20", "2026-03-20")
	if err != nil || len(paths) != 1 || paths[0].Count != 30 || paths[0].Uniques != 5 || paths[0].Title != "P2" {
		t.Fatalf("path = %+v err=%v, want count=30 uniques=5 title=P2", paths, err)
	}
}

func TestUpsertCloneReplaces(t *testing.T) {
	s := tempDB(t)
	for _, n := range []int{9, 4} {
		if err := s.UpsertClone("r", "2026-03-20", n, n/2); err != nil {
			t.Fatal(err)
		}
	}
	clones, err := s.ClonesByRange("r", "2026-03-20", "2026-03-20")
	if err != nil || len(clones) != 1 || clones[0].Count != 4 || clones[0].Uniques != 2 {
		t.Fatalf("clone = %+v err=%v, want count=4 uniques=2", clones, err)
	}
}
