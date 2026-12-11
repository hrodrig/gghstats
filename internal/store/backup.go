package store

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// chmodBackup is os.Chmod in production; tests may stub it to exercise cleanup.
var chmodBackup = os.Chmod

// BackupTo writes a consistent SQLite snapshot to dest using VACUUM INTO.
// Dest must not be the live database path; parent directories are created as needed.
func (s *Store) BackupTo(dest string) error {
	if dest == "" {
		return fmt.Errorf("backup destination path is required")
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return fmt.Errorf("resolve backup path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	if _, err := os.Stat(abs); err == nil {
		return fmt.Errorf("backup destination already exists: %s", abs)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat backup destination: %w", err)
	}

	return vacuumIntoFile(s.db, abs)
}

// vacuumIntoFile writes a consistent SQLite snapshot (main + WAL) to abs.
func vacuumIntoFile(db *sql.DB, abs string) error {
	q := "VACUUM INTO " + quoteSQLiteLiteral(abs) // #nosec G202 -- path is quoted as a SQLite string literal
	if _, err := db.Exec(q); err != nil {
		return fmt.Errorf("VACUUM INTO: %w", err)
	}
	// VACUUM INTO inherits umask; tighten so backups are not world-readable.
	if err := chmodBackup(abs, 0o600); err != nil {
		_ = os.Remove(abs)
		return fmt.Errorf("chmod backup: %w", err)
	}
	return nil
}

// RestoreDBFile copies a backup SQLite file onto destPath.
// Stop any process using destPath before calling (single-writer SQLite).
func RestoreDBFile(srcPath, destPath string) error {
	if srcPath == "" || destPath == "" {
		return fmt.Errorf("restore requires --input and --db (or GGHSTATS_DB)")
	}
	srcAbs, err := filepath.Abs(srcPath)
	if err != nil {
		return fmt.Errorf("resolve input path: %w", err)
	}
	destAbs, err := filepath.Abs(destPath)
	if err != nil {
		return fmt.Errorf("resolve db path: %w", err)
	}
	if srcAbs == destAbs {
		return fmt.Errorf("input and db path must differ")
	}
	if _, err := validateSQLiteBackupFile(srcAbs); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(destAbs), 0o700); err != nil {
		return fmt.Errorf("create db directory: %w", err)
	}
	if err := backupLiveDBForRestore(destAbs); err != nil {
		return err
	}

	tmp := destAbs + ".restore-tmp"
	if err := copyFile(srcAbs, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, destAbs); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace database: %w", err)
	}
	_ = os.Remove(destAbs + "-wal")
	_ = os.Remove(destAbs + "-shm")
	return nil
}

func validateSQLiteBackupFile(absPath string) (int, error) {
	db, err := sql.Open("sqlite", "file:"+absPath+"?mode=ro&_pragma=query_only(ON)")
	if err != nil {
		return 0, fmt.Errorf("open backup: %w", err)
	}
	defer db.Close()
	if err := sqliteQuickCheck(db); err != nil {
		return 0, err
	}
	var userVersion int
	if err := db.QueryRow("PRAGMA user_version").Scan(&userVersion); err != nil {
		return 0, fmt.Errorf("read backup user_version: %w", err)
	}
	return userVersion, nil
}

func sqliteQuickCheck(db *sql.DB) error {
	rows, err := db.Query("PRAGMA quick_check")
	if err != nil {
		return fmt.Errorf("sqlite quick_check: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		if err := rows.Scan(&status); err != nil {
			return fmt.Errorf("sqlite quick_check: %w", err)
		}
		if status != "ok" {
			return fmt.Errorf("sqlite quick_check: %s", status)
		}
	}
	return rows.Err()
}

func backupLiveDBForRestore(destAbs string) error {
	if _, err := os.Stat(destAbs); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat live database: %w", err)
	}
	bak := destAbs + ".bak"
	// Overwrite a previous rollback copy (same as the old copyFile path).
	if err := os.Remove(bak); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove previous rollback copy: %w", err)
	}
	// Open without migrate: restore must not rewrite the live schema before
	// replacing the file. VACUUM INTO folds any dirty WAL into .bak.
	db, err := sql.Open("sqlite", sqliteFileURI(destAbs)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return fmt.Errorf("open live database for rollback snapshot: %w", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		return fmt.Errorf("open live database for rollback snapshot: %w", err)
	}
	if err := vacuumIntoFile(db, bak); err != nil {
		return fmt.Errorf("backup live database: %w", err)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) // #nosec G304 -- backup source path comes from the operator CLI
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- backup destination path comes from the operator CLI
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		// #nosec G104 -- close error is not actionable while returning the copy error
		out.Close()
		return fmt.Errorf("copy %s: %w", dst, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close %s: %w", dst, err)
	}
	return nil
}

func quoteSQLiteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
