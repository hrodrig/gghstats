package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupToAndRestoreDBFile(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "live.db")
	bakPath := filepath.Join(dir, "snap.db")
	restoredPath := filepath.Join(dir, "restored.db")

	s, err := Open(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("o/r", "d", 1, 0, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.BackupTo(bakPath); err != nil {
		t.Fatalf("BackupTo: %v", err)
	}
	if err := s.BackupTo(bakPath); err == nil {
		t.Fatal("expected error when destination exists")
	}
	s.Close()

	st, err := os.Stat(bakPath)
	if err != nil || st.Size() == 0 {
		t.Fatalf("backup missing or empty: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode=%o, want 0600", st.Mode().Perm())
	}

	if err := RestoreDBFile(bakPath, restoredPath); err != nil {
		t.Fatalf("RestoreDBFile: %v", err)
	}
	out, err := Open(restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	sum, err := out.RepoByName("o/r")
	if err != nil || sum == nil {
		t.Fatalf("restored repo: sum=%v err=%v", sum, err)
	}
}

func TestBackupToChmodFailureRemovesFile(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "live.db")
	bakPath := filepath.Join(dir, "snap.db")

	s, err := Open(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.UpsertRepo("o/r", "d", 1, 0, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}

	orig := chmodBackup
	chmodBackup = func(string, os.FileMode) error {
		return errors.New("chmod denied")
	}
	t.Cleanup(func() { chmodBackup = orig })

	err = s.BackupTo(bakPath)
	if err == nil || !strings.Contains(err.Error(), "chmod backup") {
		t.Fatalf("err=%v, want chmod backup", err)
	}
	if _, err := os.Stat(bakPath); !os.IsNotExist(err) {
		t.Fatalf("backup file should be removed after chmod failure, stat err=%v", err)
	}
}

func TestQuoteSQLiteLiteral(t *testing.T) {
	if got := quoteSQLiteLiteral(`a'b`); got != `'a''b'` {
		t.Fatalf("got %q", got)
	}
}

func TestRestoreDBFileRejectsNonSQLite(t *testing.T) {
	dir := t.TempDir()
	livePath := filepath.Join(dir, "live.db")
	badInput := filepath.Join(dir, "not-sqlite.bin")

	s, err := Open(livePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("o/r", "marker", 1, 0, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	s.Close()

	if err := os.WriteFile(badInput, []byte("definitely not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RestoreDBFile(badInput, livePath); err == nil {
		t.Fatal("expected error for non-sqlite input")
	}
	after, err := Open(livePath)
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	sum, err := after.RepoByName("o/r")
	if err != nil || sum == nil {
		t.Fatalf("live db should be intact: sum=%v err=%v", sum, err)
	}
}

func TestRestoreDBFileCreatesRollbackBak(t *testing.T) {
	dir := t.TempDir()
	livePath := filepath.Join(dir, "live.db")
	bakPath := filepath.Join(dir, "snapshot.db")

	s, err := Open(livePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("o/live", "before", 1, 0, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.BackupTo(bakPath); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("o/live", "after", 2, 0, 2, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	s.Close()

	if err := RestoreDBFile(bakPath, livePath); err != nil {
		t.Fatalf("RestoreDBFile: %v", err)
	}
	rollback := livePath + ".bak"
	st, err := os.Stat(rollback)
	if err != nil {
		t.Fatalf("rollback copy missing: %v", err)
	}
	if st.Size() == 0 {
		t.Fatal("rollback copy is empty")
	}
	restored, err := Open(livePath)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	sum, err := restored.RepoByName("o/live")
	if err != nil || sum == nil || sum.Description != "before" {
		t.Fatalf("restored=%+v err=%v", sum, err)
	}
}

// crashCopyWithDirtyWAL builds a live.db (+-wal) that still has uncheckpointed rows.
func crashCopyWithDirtyWAL(t *testing.T, dir string) string {
	t.Helper()
	srcPath := filepath.Join(dir, "src.db")
	s, err := Open(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec("PRAGMA wal_autocheckpoint=0"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertRepo("o/r", "in-wal", 1, 0, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	walInfo, err := os.Stat(srcPath + "-wal")
	if err != nil || walInfo.Size() == 0 {
		t.Fatalf("expected non-empty WAL before crash copy: err=%v", err)
	}
	livePath := filepath.Join(dir, "live.db")
	copySidecar(t, srcPath, livePath)
	copySidecar(t, srcPath+"-wal", livePath+"-wal")
	if _, err := os.Stat(srcPath + "-shm"); err == nil {
		copySidecar(t, srcPath+"-shm", livePath+"-shm")
	}
	s.Close()
	return livePath
}

func copySidecar(t *testing.T, src, dst string) {
	t.Helper()
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
}

func assertPlainCopyMissesWAL(t *testing.T, livePath string) {
	t.Helper()
	plainBak := livePath + ".plain"
	copySidecar(t, livePath, plainBak)
	plain, err := Open(plainBak)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	sum, err := plain.RepoByName("o/r")
	if err == nil && sum != nil && sum.Description == "in-wal" {
		t.Fatal("plain main-file copy unexpectedly already has WAL row; test setup invalid")
	}
}

func TestBackupLiveDBForRestoreIncludesWALContents(t *testing.T) {
	dir := t.TempDir()
	livePath := crashCopyWithDirtyWAL(t, dir)
	assertPlainCopyMissesWAL(t, livePath)

	if err := backupLiveDBForRestore(livePath); err != nil {
		t.Fatalf("backupLiveDBForRestore: %v", err)
	}
	out, err := Open(livePath + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	sum, err := out.RepoByName("o/r")
	if err != nil || sum == nil || sum.Description != "in-wal" {
		t.Fatalf("rollback bak missing WAL contents: sum=%+v err=%v", sum, err)
	}
}
