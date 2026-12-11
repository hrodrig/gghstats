package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store wraps a SQLite database for traffic data persistence.
type Store struct {
	db *sql.DB
}

// Open creates or opens the SQLite database at path, creating parent dirs
// if needed, and runs schema migrations.
func Open(path string) (*Store, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", sqliteFileURI(path)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// Cap the connection pool: WAL allows concurrent readers + a single writer
	// without blocking; 4 open connections is enough for the dashboard under
	// normal load and prevents unbounded growth under HTTP bursts.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(5 * time.Minute)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close() // #nosec G104 -- close error is not actionable while returning the migrate error
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := chmodDBFiles(path); err != nil {
		// #nosec G104 -- close error is not actionable while returning the chmod error
		db.Close()
		return nil, err
	}
	return s, nil
}

// sqliteFileURI returns a file: URI for path with reserved characters (such as
// '?' and '#') percent-escaped so they are not parsed as query/fragment.
func sqliteFileURI(path string) string {
	return "file:" + (&url.URL{Path: path}).EscapedPath()
}

// chmodDBFiles restricts the database and its WAL/SHM sidecars to the owner.
// Sidecars that do not exist yet are skipped.
func chmodDBFiles(path string) error {
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod database: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Chmod(path+suffix, 0o600); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("chmod database %s: %w", suffix, err)
		}
	}
	return nil
}

// OpenReadOnly opens an existing SQLite database in read-only mode without
// running migrations, safe for concurrent queries alongside a writer.
func OpenReadOnly(path string) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("stat database: %w", err)
	}
	db, err := sql.Open("sqlite", sqliteFileURI(path)+"?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(ON)")
	if err != nil {
		return nil, fmt.Errorf("open read-only database: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(5 * time.Minute)
	return &Store{db: db}, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// DB returns the underlying *sql.DB (for tests or advanced queries).
func (s *Store) DB() *sql.DB {
	return s.db
}

// --- Versioned migrations using PRAGMA user_version ---

type migrationFunc func(db *sql.DB) error

func (s *Store) migrate() error {
	migrations := []migrationFunc{
		migrateV1,
		migrateV2,
		migrateV3,
		migrateV4,
		migrateV5,
		migrateV6,
		migrateV7,
		migrateV8,
		migrateV9,
	}

	var current int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}

	for i, mig := range migrations {
		ver := i + 1
		if current >= ver {
			continue
		}
		if err := mig(s.db); err != nil {
			return fmt.Errorf("migration v%d: %w", ver, err)
		}
		if _, err := s.db.Exec(fmt.Sprintf("PRAGMA user_version = %d", ver)); err != nil {
			return fmt.Errorf("set user_version %d: %w", ver, err)
		}
	}
	return nil
}

func migrateV1(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS views (
			repo    TEXT NOT NULL,
			date    TEXT NOT NULL,
			count   INTEGER NOT NULL,
			uniques INTEGER NOT NULL,
			PRIMARY KEY (repo, date)
		)`,
		`CREATE TABLE IF NOT EXISTS clones (
			repo    TEXT NOT NULL,
			date    TEXT NOT NULL,
			count   INTEGER NOT NULL,
			uniques INTEGER NOT NULL,
			PRIMARY KEY (repo, date)
		)`,
		`CREATE TABLE IF NOT EXISTS referrers (
			repo     TEXT NOT NULL,
			date     TEXT NOT NULL,
			referrer TEXT NOT NULL,
			count    INTEGER NOT NULL,
			uniques  INTEGER NOT NULL,
			PRIMARY KEY (repo, date, referrer)
		)`,
		`CREATE TABLE IF NOT EXISTS paths (
			repo    TEXT NOT NULL,
			date    TEXT NOT NULL,
			path    TEXT NOT NULL,
			title   TEXT NOT NULL,
			count   INTEGER NOT NULL,
			uniques INTEGER NOT NULL,
			PRIMARY KEY (repo, date, path)
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// addColumnIfMissing adds a column only when absent (restart-safe migrations).
func addColumnIfMissing(db *sql.DB, table, column, definition string) error {
	var exists int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('`+table+`') WHERE name=?`, column).Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + definition)
	return err
}

func migrateV2(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS repos (
			name        TEXT PRIMARY KEY,
			description TEXT DEFAULT '',
			stars       INTEGER NOT NULL DEFAULT 0,
			forks       INTEGER NOT NULL DEFAULT 0,
			watchers    INTEGER NOT NULL DEFAULT 0,
			issues      INTEGER NOT NULL DEFAULT 0,
			prs         INTEGER NOT NULL DEFAULT 0,
			fork        INTEGER NOT NULL DEFAULT 0,
			archived    INTEGER NOT NULL DEFAULT 0,
			hidden      INTEGER NOT NULL DEFAULT 0,
			updated_at  TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS stars (
			repo  TEXT NOT NULL,
			date  TEXT NOT NULL,
			total INTEGER NOT NULL,
			PRIMARY KEY (repo, date)
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	for _, c := range []struct{ table, name string }{
		{"referrers", "count_delta"},
		{"referrers", "uniques_delta"},
		{"paths", "count_delta"},
		{"paths", "uniques_delta"},
	} {
		if err := addColumnIfMissing(db, c.table, c.name, "INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	return nil
}

func migrateV3(db *sql.DB) error {
	return addColumnIfMissing(db, "repos", "parent_full_name", "TEXT NOT NULL DEFAULT ''")
}

// migrateV4 adds star-history sync cursor columns for incremental stargazer fetches.
// last_seen_star_count = -1 means star history has never been fully synced for this repo.
func migrateV4(db *sql.DB) error {
	if err := addColumnIfMissing(db, "repos", "last_seen_star_count", "INTEGER NOT NULL DEFAULT -1"); err != nil {
		return err
	}
	return addColumnIfMissing(db, "repos", "last_starred_at", "TEXT NOT NULL DEFAULT ''")
}

// migrateV5 adds alert debounce state for once / once_per_utc_day (SPEC §8).
func migrateV5(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS alert_debounce (
			rule_key TEXT NOT NULL PRIMARY KEY,
			stamp    TEXT NOT NULL
		)`)
	return err
}

// migrateV6 adds the operator catalog: dashboard pins and the Featured showcase
// (v1.1.0, SPEC "repo pins CLI + Featured showcase").
func migrateV6(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS pins (
			name       TEXT PRIMARY KEY,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS featured (
			name                 TEXT PRIMARY KEY,
			created_at           TEXT NOT NULL,
			sort                 INTEGER NOT NULL DEFAULT 0,
			parent_full_name     TEXT NOT NULL DEFAULT '',
			upstream_full_name   TEXT NOT NULL DEFAULT '',
			upstream_description TEXT NOT NULL DEFAULT '',
			upstream_stars       INTEGER NOT NULL DEFAULT 0,
			fork                 INTEGER NOT NULL DEFAULT 0,
			meta_updated_at      TEXT NOT NULL DEFAULT ''
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// migrateV7 records the provenance of each successful GitHub traffic response.
// Traffic data tables intentionally remain append-only history; coverage says which
// dates were explicitly present in the latest successful response, including zeroes.
func migrateV7(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS traffic_metric_state (
			repo TEXT NOT NULL,
			metric TEXT NOT NULL,
			last_success_at TEXT NOT NULL DEFAULT '',
			latest_observed_date TEXT NOT NULL DEFAULT '',
			coverage_from TEXT NOT NULL DEFAULT '',
			coverage_to TEXT NOT NULL DEFAULT '',
			last_status TEXT NOT NULL DEFAULT 'never',
			last_error TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (repo, metric)
		)`,
		`CREATE TABLE IF NOT EXISTS traffic_metric_coverage (
			repo TEXT NOT NULL,
			metric TEXT NOT NULL,
			date TEXT NOT NULL,
			seen_at TEXT NOT NULL,
			PRIMARY KEY (repo, metric, date)
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// migrateV8 separates locally collected repository data from data that may be
// used in reports. Existing rows are deliberately unknown until GitHub metadata
// is refreshed or an operator explicitly includes them.
func migrateV8(db *sql.DB) error {
	// Migrations are advanced only after this function succeeds. Make each
	// column addition restart-safe so an interrupted v8 upgrade can resume.
	for _, column := range []struct{ name, definition string }{
		{"github_visibility", "TEXT NOT NULL DEFAULT 'unknown'"},
		{"report_policy", "TEXT NOT NULL DEFAULT 'inherit'"},
	} {
		var exists int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('repos') WHERE name=?`, column.name).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			if _, err := db.Exec(`ALTER TABLE repos ADD COLUMN ` + column.name + ` ` + column.definition); err != nil {
				return err
			}
		}
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS repos_report_visibility_idx ON repos(github_visibility, report_policy)`); err != nil {
		return err
	}
	return nil
}

// migrateV9 adds stable numeric GitHub repository_id tracking and an alias
// table for rename/transfer continuity (#86). Restart-safe and additive-only.
func migrateV9(db *sql.DB) error {
	var exists int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('repos') WHERE name='github_id'`).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		if _, err := db.Exec(`ALTER TABLE repos ADD COLUMN github_id INTEGER`); err != nil {
			return err
		}
	}
	if _, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS repos_github_id_idx ON repos(github_id) WHERE github_id IS NOT NULL`); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS repo_aliases (
		alias TEXT PRIMARY KEY,
		repo TEXT NOT NULL,
		github_id INTEGER,
		created_at TEXT NOT NULL
	)`)
	return err
}

// SetRepoGitHubID records the stable numeric GitHub repository ID for a repo.
// If another row already owns that ID under a different name, the old row is
// renamed onto repo (merge) so UNIQUE(github_id) cannot leave a split identity.
func (s *Store) SetRepoGitHubID(repo string, githubID int64) error {
	if githubID <= 0 {
		return nil
	}
	existing, found, err := s.RepoNameByGitHubID(githubID)
	if err != nil {
		return err
	}
	if found && existing != repo {
		if err := s.RenameRepo(existing, repo, githubID); err != nil {
			return err
		}
	}
	_, err = s.db.Exec(`UPDATE repos SET github_id = ? WHERE name = ?`, githubID, repo)
	return err
}

// ErrAliasTargetMissing is returned by RecordRepoAlias when the target repo is
// not present in the repos table.
var ErrAliasTargetMissing = errors.New("alias target repo not found")

// RecordRepoAlias records an old owner/name -> current owner/name mapping.
// The target must already exist in repos; otherwise ErrAliasTargetMissing is
// returned and no alias is written. Empty or self aliases are a no-op.
func (s *Store) RecordRepoAlias(oldName, newName string, githubID int64) error {
	if oldName == "" || newName == "" || oldName == newName {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM repos WHERE name = ?`, newName).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("%w: %s", ErrAliasTargetMissing, newName)
	}
	if _, err := tx.Exec(
		`INSERT INTO repo_aliases (alias, repo, github_id, created_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(alias) DO UPDATE SET repo = excluded.repo, github_id = excluded.github_id`,
		oldName, newName, githubID, time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		return err
	}
	return tx.Commit()
}

// maxAliasChain bounds alias traversal so a corrupted cycle cannot loop forever.
const maxAliasChain = 32

// ResolveRepoAlias returns the current canonical repo name for a known alias.
// Alias chains (a -> b -> c) are followed iteratively with a visited set so
// cycles terminate; lookup is case-insensitive (GitHub names are).
func (s *Store) ResolveRepoAlias(name string) (string, bool, error) {
	current := name
	visited := map[string]bool{strings.ToLower(name): true}
	resolved := false
	for i := 0; i < maxAliasChain; i++ {
		var next string
		err := s.db.QueryRow(`SELECT repo FROM repo_aliases WHERE alias = ? COLLATE NOCASE`, current).Scan(&next)
		if err == sql.ErrNoRows {
			break
		}
		if err != nil {
			return "", false, err
		}
		resolved = true
		current = next
		key := strings.ToLower(next)
		if visited[key] {
			break
		}
		visited[key] = true
	}
	if !resolved {
		return "", false, nil
	}
	return current, true, nil
}

// RepoNameByGitHubID returns the stored repo name for a numeric GitHub ID.
func (s *Store) RepoNameByGitHubID(githubID int64) (string, bool, error) {
	if githubID <= 0 {
		return "", false, nil
	}
	var name string
	err := s.db.QueryRow(`SELECT name FROM repos WHERE github_id = ?`, githubID).Scan(&name)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return name, true, nil
}

// RenameRepo atomically renames a tracked repository across all tables and
// records the old name in repo_aliases so historical traffic survives renames.
// If newName already exists (split identity), traffic is merged onto newName and
// the old repos row is removed.
func (s *Store) RenameRepo(oldName, newName string, githubID int64) error {
	if oldName == "" || newName == "" || oldName == newName {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var destExists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM repos WHERE name = ?`, newName).Scan(&destExists); err != nil {
		return err
	}
	if err := renameRepoMergeTraffic(tx, oldName, newName); err != nil {
		return err
	}
	if err := renameRepoCatalog(tx, oldName, newName); err != nil {
		return err
	}
	if err := renameRepoRow(tx, oldName, newName, destExists > 0); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO repo_aliases (alias, repo, github_id, created_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(alias) DO UPDATE SET repo = excluded.repo, github_id = excluded.github_id`,
		oldName, newName, githubID, time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		return err
	}
	return tx.Commit()
}

func renameRepoMergeTraffic(tx *sql.Tx, oldName, newName string) error {
	pairs := []struct{ insert, delete string }{
		{
			`INSERT INTO views (repo, date, count, uniques)
			 SELECT ?, date, count, uniques FROM views WHERE repo = ?
			 ON CONFLICT(repo, date) DO UPDATE SET
			   count=MAX(views.count, excluded.count),
			   uniques=MAX(views.uniques, excluded.uniques)`,
			`DELETE FROM views WHERE repo = ?`,
		},
		{
			`INSERT INTO clones (repo, date, count, uniques)
			 SELECT ?, date, count, uniques FROM clones WHERE repo = ?
			 ON CONFLICT(repo, date) DO UPDATE SET
			   count=MAX(clones.count, excluded.count),
			   uniques=MAX(clones.uniques, excluded.uniques)`,
			`DELETE FROM clones WHERE repo = ?`,
		},
		{
			`INSERT INTO referrers (repo, date, referrer, count, uniques)
			 SELECT ?, date, referrer, count, uniques FROM referrers WHERE repo = ?
			 ON CONFLICT(repo, date, referrer) DO UPDATE SET
			   count=MAX(referrers.count, excluded.count),
			   uniques=MAX(referrers.uniques, excluded.uniques)`,
			`DELETE FROM referrers WHERE repo = ?`,
		},
		{
			`INSERT INTO paths (repo, date, path, title, count, uniques)
			 SELECT ?, date, path, title, count, uniques FROM paths WHERE repo = ?
			 ON CONFLICT(repo, date, path) DO UPDATE SET
			   title=excluded.title,
			   count=MAX(paths.count, excluded.count),
			   uniques=MAX(paths.uniques, excluded.uniques)`,
			`DELETE FROM paths WHERE repo = ?`,
		},
		{
			`INSERT INTO stars (repo, date, total)
			 SELECT ?, date, total FROM stars WHERE repo = ?
			 ON CONFLICT(repo, date) DO UPDATE SET total=MAX(stars.total, excluded.total)`,
			`DELETE FROM stars WHERE repo = ?`,
		},
		{
			`INSERT INTO traffic_metric_state (repo, metric, last_success_at, latest_observed_date, coverage_from, coverage_to, last_status, last_error)
			 SELECT ?, metric, last_success_at, latest_observed_date, coverage_from, coverage_to, last_status, last_error
			 FROM traffic_metric_state WHERE repo = ?
			 ON CONFLICT(repo, metric) DO UPDATE SET
			   last_success_at=excluded.last_success_at,
			   latest_observed_date=excluded.latest_observed_date,
			   coverage_from=excluded.coverage_from,
			   coverage_to=excluded.coverage_to,
			   last_status=excluded.last_status,
			   last_error=excluded.last_error`,
			`DELETE FROM traffic_metric_state WHERE repo = ?`,
		},
		{
			`INSERT INTO traffic_metric_coverage (repo, metric, date, seen_at)
			 SELECT ?, metric, date, seen_at FROM traffic_metric_coverage WHERE repo = ?
			 ON CONFLICT(repo, metric, date) DO UPDATE SET seen_at=excluded.seen_at`,
			`DELETE FROM traffic_metric_coverage WHERE repo = ?`,
		},
	}
	for _, q := range pairs {
		if _, err := tx.Exec(q.insert, newName, oldName); err != nil {
			return err
		}
		if _, err := tx.Exec(q.delete, oldName); err != nil {
			return err
		}
	}
	return nil
}

func renameRepoCatalog(tx *sql.Tx, oldName, newName string) error {
	stmts := []struct {
		sql  string
		args []any
	}{
		{`INSERT OR IGNORE INTO pins (name, created_at) SELECT ?, created_at FROM pins WHERE name = ?`, []any{newName, oldName}},
		{`DELETE FROM pins WHERE name = ?`, []any{oldName}},
		{`INSERT OR IGNORE INTO featured (name, created_at, sort, parent_full_name, upstream_full_name, upstream_description, upstream_stars, fork, meta_updated_at)
		 SELECT ?, created_at, sort, parent_full_name, upstream_full_name, upstream_description, upstream_stars, fork, meta_updated_at FROM featured WHERE name = ?`, []any{newName, oldName}},
		{`DELETE FROM featured WHERE name = ?`, []any{oldName}},
		{`UPDATE repo_aliases SET repo = ? WHERE repo = ?`, []any{newName, oldName}},
	}
	for _, s := range stmts {
		if _, err := tx.Exec(s.sql, s.args...); err != nil {
			return err
		}
	}
	return nil
}

func renameRepoRow(tx *sql.Tx, oldName, newName string, destExists bool) error {
	if destExists {
		_, err := tx.Exec(`DELETE FROM repos WHERE name = ?`, oldName)
		return err
	}
	_, err := tx.Exec(`UPDATE repos SET name = ? WHERE name = ?`, newName, oldName)
	return err
}

// --- Upsert methods ---

// UpsertView inserts or overwrites a single day of view data (replace
// semantics, same as RecordTrafficMetricSuccess; GitHub revisions are authoritative).
func (s *Store) UpsertView(repo, date string, count, uniques int) error {
	_, err := s.db.Exec(
		`INSERT INTO views (repo, date, count, uniques)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT (repo, date) DO UPDATE SET
		   count=excluded.count,
		   uniques=excluded.uniques`,
		repo, date, count, uniques,
	)
	return err
}

// UpsertClone inserts or replaces a single day of clone data.
func (s *Store) UpsertClone(repo, date string, count, uniques int) error {
	_, err := s.db.Exec(
		`INSERT INTO clones (repo, date, count, uniques)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT (repo, date) DO UPDATE SET
		   count=excluded.count,
		   uniques=excluded.uniques`,
		repo, date, count, uniques,
	)
	return err
}

// TrafficMetricState is persisted freshness and coverage metadata for one GitHub
// traffic endpoint. A missing coverage row is deliberately unknown, never zero.
type TrafficMetricState struct {
	Repo               string `json:"repo"`
	Metric             string `json:"metric"`
	LastSuccessAt      string `json:"last_success_at,omitempty"`
	LatestObservedDate string `json:"latest_observed_day,omitempty"`
	CoverageFrom       string `json:"coverage_from,omitempty"`
	CoverageTo         string `json:"coverage_to,omitempty"`
	LastStatus         string `json:"last_status"`
	LastError          string `json:"last_error,omitempty"`
}

func validTrafficMetric(metric string) bool { return metric == "views" || metric == "clones" }

// RecordTrafficMetricSuccess persists returned daily rows and their response
// coverage atomically. coverageFrom/To describe GitHub's rolling response window.
func (s *Store) RecordTrafficMetricSuccess(repo, metric string, rows []DayRow, fetchedAt time.Time, coverageFrom, coverageTo string) error {
	if !validTrafficMetric(metric) {
		return fmt.Errorf("unsupported traffic metric %q", metric)
	}
	fetched := fetchedAt.UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Coverage represents exactly the latest successful GitHub response, not a
	// union of prior responses that happen to share a timestamp resolution.
	if _, err := tx.Exec(`DELETE FROM traffic_metric_coverage WHERE repo=? AND metric=?`, repo, metric); err != nil {
		return err
	}
	latest := ""
	for _, r := range rows {
		if r.Date > latest {
			latest = r.Date
		}
		var q string
		if metric == "views" {
			q = `INSERT INTO views (repo, date, count, uniques) VALUES (?, ?, ?, ?) ON CONFLICT (repo, date) DO UPDATE SET count=excluded.count, uniques=excluded.uniques`
		} else {
			q = `INSERT INTO clones (repo, date, count, uniques) VALUES (?, ?, ?, ?) ON CONFLICT (repo, date) DO UPDATE SET count=excluded.count, uniques=excluded.uniques`
		}
		if _, err := tx.Exec(q, repo, r.Date, r.Count, r.Uniques); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO traffic_metric_coverage (repo, metric, date, seen_at) VALUES (?, ?, ?, ?) ON CONFLICT (repo, metric, date) DO UPDATE SET seen_at=excluded.seen_at`, repo, metric, r.Date, fetched); err != nil {
			return err
		}
	}
	// Empty GitHub windows must not wipe LatestObservedDate (freeze watermark).
	_, err = tx.Exec(`INSERT INTO traffic_metric_state (repo, metric, last_success_at, latest_observed_date, coverage_from, coverage_to, last_status, last_error)
		VALUES (?, ?, ?, ?, ?, ?, 'success', '')
		ON CONFLICT (repo, metric) DO UPDATE SET
			last_success_at=excluded.last_success_at,
			latest_observed_date=CASE
				WHEN excluded.latest_observed_date = '' THEN traffic_metric_state.latest_observed_date
				ELSE excluded.latest_observed_date
			END,
			coverage_from=excluded.coverage_from,
			coverage_to=excluded.coverage_to,
			last_status='success',
			last_error=''`,
		repo, metric, fetched, latest, coverageFrom, coverageTo)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// RecordTrafficMetricFailure preserves the last good coverage but exposes a failed
// current fetch, so a successful clone response cannot hide a failed views response.
func (s *Store) RecordTrafficMetricFailure(repo, metric string, err error) error {
	if !validTrafficMetric(metric) {
		return fmt.Errorf("unsupported traffic metric %q", metric)
	}
	if err == nil {
		return nil
	}
	_, e := s.db.Exec(`INSERT INTO traffic_metric_state (repo, metric, last_status, last_error) VALUES (?, ?, 'failed', ?)
		ON CONFLICT (repo, metric) DO UPDATE SET last_status='failed', last_error=excluded.last_error`, repo, metric, err.Error())
	return e
}

// UpsertTrafficMetricStateSuccess sets last_status=success and latest_observed_date
// without rewriting daily traffic rows. Used for dogfood freeze simulation.
func (s *Store) UpsertTrafficMetricStateSuccess(repo, metric, latestObserved string, fetchedAt time.Time) error {
	if !validTrafficMetric(metric) {
		return fmt.Errorf("unsupported traffic metric %q", metric)
	}
	fetched := fetchedAt.UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`INSERT INTO traffic_metric_state (repo, metric, last_success_at, latest_observed_date, coverage_from, coverage_to, last_status, last_error)
		VALUES (?, ?, ?, ?, ?, ?, 'success', '')
		ON CONFLICT (repo, metric) DO UPDATE SET last_success_at=excluded.last_success_at, latest_observed_date=excluded.latest_observed_date, coverage_from=excluded.coverage_from, coverage_to=excluded.coverage_to, last_status='success', last_error=''`,
		repo, metric, fetched, latestObserved, latestObserved, latestObserved)
	return err
}

func (s *Store) TrafficMetricState(repo, metric string) (TrafficMetricState, error) {
	if !validTrafficMetric(metric) {
		return TrafficMetricState{}, fmt.Errorf("unsupported traffic metric %q", metric)
	}
	st := TrafficMetricState{Repo: repo, Metric: metric, LastStatus: "never"}
	err := s.db.QueryRow(`SELECT last_success_at, latest_observed_date, coverage_from, coverage_to, last_status, last_error FROM traffic_metric_state WHERE repo=? AND metric=?`, repo, metric).
		Scan(&st.LastSuccessAt, &st.LatestObservedDate, &st.CoverageFrom, &st.CoverageTo, &st.LastStatus, &st.LastError)
	if err == sql.ErrNoRows {
		return st, nil
	}
	return st, err
}

// TrafficCoverageDates returns dates explicitly supplied by the current successful
// response. It does not manufacture rows for absent dates.
func (s *Store) TrafficCoverageDates(repo, metric, seenAt string) (map[string]bool, error) {
	if !validTrafficMetric(metric) {
		return nil, fmt.Errorf("unsupported traffic metric %q", metric)
	}
	rows, err := s.db.Query(`SELECT date FROM traffic_metric_coverage WHERE repo=? AND metric=? AND seen_at=?`, repo, metric, seenAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out[d] = true
	}
	return out, rows.Err()
}

// TrafficCoverageBounds returns the first and last UTC dates explicitly present
// in one GitHub traffic response. Empty responses have no observed span.
func TrafficCoverageBounds(rows []DayRow) (from, to string) {
	for _, row := range rows {
		if from == "" || row.Date < from {
			from = row.Date
		}
		if row.Date > to {
			to = row.Date
		}
	}
	return from, to
}

// UpsertReferrer inserts or replaces a referrer entry for a given date.
func (s *Store) UpsertReferrer(repo, date, referrer string, count, uniques int) error {
	_, err := s.db.Exec(
		`INSERT INTO referrers (repo, date, referrer, count, uniques)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (repo, date, referrer) DO UPDATE SET
		   count=excluded.count,
		   uniques=excluded.uniques`,
		repo, date, referrer, count, uniques,
	)
	return err
}

// UpsertPath inserts or replaces a popular path entry for a given date.
func (s *Store) UpsertPath(repo, date, path, title string, count, uniques int) error {
	_, err := s.db.Exec(
		`INSERT INTO paths (repo, date, path, title, count, uniques)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (repo, date, path) DO UPDATE SET
		   title=excluded.title,
		   count=excluded.count,
		   uniques=excluded.uniques`,
		repo, date, path, title, count, uniques,
	)
	return err
}

// UpsertRepo inserts or updates repo metadata.
// parentFullName is the immediate upstream (e.g. "rust-lang/book"); empty if not a fork.
func (s *Store) UpsertRepo(name, description string, stars, forks, watchers, issues, prs int, fork, archived bool, parentFullName string) error {
	// Kept for tests, demo data, and callers which construct only public
	// repository metadata. GitHub collection always calls the visibility-aware
	// variant below.
	return s.UpsertRepoWithVisibility(name, description, stars, forks, watchers, issues, prs, fork, archived, parentFullName, VisibilityPublic)
}

// RepoIssuePRCounts returns the stored open issues and PR counts for a repo.
// found is false when the repo has no row.
func (s *Store) RepoIssuePRCounts(name string) (issues, prs int, found bool, err error) {
	err = s.db.QueryRow(`SELECT issues, prs FROM repos WHERE name = ?`, name).Scan(&issues, &prs)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return issues, prs, true, nil
}

// SetStar inserts or overwrites the cumulative star count for a repo on a date.
// Used when rebuilding history or snapshotting live metadata, where a lower
// value (unstar) is authoritative.
func (s *Store) SetStar(repo, date string, total int) error {
	_, err := s.db.Exec(
		`INSERT INTO stars (repo, date, total)
		 VALUES (?, ?, ?)
		 ON CONFLICT (repo, date) DO UPDATE SET total=excluded.total`,
		repo, date, total,
	)
	return err
}

// UpsertStar inserts or updates the cumulative star count for a repo on a date,
// keeping the higher value (monotone series). Prefer SetStar when rebuilding.
func (s *Store) UpsertStar(repo, date string, total int) error {
	_, err := s.db.Exec(
		`INSERT INTO stars (repo, date, total)
		 VALUES (?, ?, ?)
		 ON CONFLICT (repo, date) DO UPDATE SET total=MAX(stars.total, excluded.total)`,
		repo, date, total,
	)
	return err
}

// StarSyncCursor is the persisted checkpoint for incremental stargazer sync.
// Synced is false when last_seen_star_count is -1 (never completed a star-history sync).
type StarSyncCursor struct {
	LastSeenStarCount int
	LastStarredAt     time.Time // zero if unknown
	Synced            bool
}

// GetStarSyncCursor reads the star-history cursor for a repo.
func (s *Store) GetStarSyncCursor(repo string) (StarSyncCursor, error) {
	var count int
	var lastAt string
	err := s.db.QueryRow(
		`SELECT last_seen_star_count, last_starred_at FROM repos WHERE name=?`,
		repo,
	).Scan(&count, &lastAt)
	if err == sql.ErrNoRows {
		return StarSyncCursor{LastSeenStarCount: -1}, nil
	}
	if err != nil {
		return StarSyncCursor{}, err
	}
	cur := StarSyncCursor{LastSeenStarCount: count, Synced: count >= 0}
	if lastAt != "" {
		if t, parseErr := time.Parse(time.RFC3339, lastAt); parseErr == nil {
			cur.LastStarredAt = t
		}
	}
	return cur, nil
}

// SetStarSyncCursor stores the star-history checkpoint after a successful sync.
func (s *Store) SetStarSyncCursor(repo string, count int, lastStarredAt time.Time) error {
	lastAt := ""
	if !lastStarredAt.IsZero() {
		lastAt = lastStarredAt.UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(
		`UPDATE repos SET last_seen_star_count=?, last_starred_at=? WHERE name=?`,
		count, lastAt, repo,
	)
	return err
}

// UpdateDeltas recalculates count_delta and uniques_delta for all referrers and paths rows.
func (s *Store) UpdateDeltas() error {
	return s.updateDeltasSince("")
}

// UpdateDeltasSince recalculates deltas for rows with date >= sinceDate (YYYY-MM-DD).
// The window includes one calendar day of lookback so LAG sees the previous day.
// Empty sinceDate rebuilds all rows (same as UpdateDeltas).
func (s *Store) UpdateDeltasSince(sinceDate string) error {
	return s.updateDeltasSince(sinceDate)
}

func (s *Store) updateDeltasSince(sinceDate string) error {
	lookback := ""
	if sinceDate != "" {
		d, err := time.Parse("2006-01-02", sinceDate)
		if err != nil {
			return fmt.Errorf("update deltas since: %w", err)
		}
		lookback = d.AddDate(0, 0, -1).Format("2006-01-02")
	}

	tables := []struct {
		table, col string
	}{
		{"referrers", "referrer"},
		{"paths", "path"},
	}
	for _, t := range tables {
		var query string
		var args []interface{}
		if sinceDate == "" {
			query = fmt.Sprintf(`
			WITH cte AS (
				SELECT repo, date, %[2]s, uniques, count,
					LAG(uniques) OVER (PARTITION BY repo, %[2]s ORDER BY date) AS prev_uniques,
					LAG(count) OVER (PARTITION BY repo, %[2]s ORDER BY date) AS prev_count
				FROM %[1]s
			)
			UPDATE %[1]s SET
				uniques_delta = MAX(0, cte.uniques - COALESCE(cte.prev_uniques, 0)),
				count_delta = MAX(0, cte.count - COALESCE(cte.prev_count, 0))
			FROM cte
			WHERE %[1]s.repo = cte.repo AND %[1]s.date = cte.date AND %[1]s.%[2]s = cte.%[2]s`,
				t.table, t.col)
		} else {
			query = fmt.Sprintf(`
			WITH cte AS (
				SELECT repo, date, %[2]s, uniques, count,
					LAG(uniques) OVER (PARTITION BY repo, %[2]s ORDER BY date) AS prev_uniques,
					LAG(count) OVER (PARTITION BY repo, %[2]s ORDER BY date) AS prev_count
				FROM %[1]s
				WHERE date >= ?
			)
			UPDATE %[1]s SET
				uniques_delta = MAX(0, cte.uniques - COALESCE(cte.prev_uniques, 0)),
				count_delta = MAX(0, cte.count - COALESCE(cte.prev_count, 0))
			FROM cte
			WHERE %[1]s.repo = cte.repo AND %[1]s.date = cte.date AND %[1]s.%[2]s = cte.%[2]s
			  AND %[1]s.date >= ?`,
				t.table, t.col)
			args = []interface{}{lookback, sinceDate}
		}
		if _, err := s.db.Exec(query, args...); err != nil {
			return fmt.Errorf("update deltas for %s: %w", t.table, err)
		}
	}
	return nil
}

// --- Query methods ---

// DayRow represents a single day's aggregated count.
type DayRow struct {
	Date    string `json:"date"`
	Count   int    `json:"count"`
	Uniques int    `json:"uniques"`
}

// ViewsByRange returns view rows for a repo between two dates (inclusive).
func (s *Store) ViewsByRange(repo, from, to string) ([]DayRow, error) {
	return s.queryDayRows(
		`SELECT date, count, uniques FROM views WHERE repo=? AND date>=? AND date<=? ORDER BY date`,
		repo, from, to,
	)
}

// ClonesByRange returns clone rows for a repo between two dates (inclusive).
func (s *Store) ClonesByRange(repo, from, to string) ([]DayRow, error) {
	return s.queryDayRows(
		`SELECT date, count, uniques FROM clones WHERE repo=? AND date>=? AND date<=? ORDER BY date`,
		repo, from, to,
	)
}

// CloneDateExtentForRepos returns the min and max clone dates (YYYY-MM-DD) across the given repos.
// ok is false when repos is empty or no clone rows exist for those repos.
func (s *Store) CloneDateExtentForRepos(repos []string) (minDate, maxDate string, ok bool, err error) {
	if len(repos) == 0 {
		return "", "", false, nil
	}
	ph := placeholders(len(repos))
	args := make([]interface{}, len(repos))
	for i, n := range repos {
		args[i] = n
	}
	q := fmt.Sprintf(`SELECT MIN(date), MAX(date) FROM clones WHERE repo IN (%s)`, ph) // #nosec G201 -- placeholders are generated question marks; values stay bound
	var minNS, maxNS sql.NullString
	if err := s.db.QueryRow(q, args...).Scan(&minNS, &maxNS); err != nil {
		return "", "", false, err
	}
	if !minNS.Valid || !maxNS.Valid || minNS.String == "" || maxNS.String == "" {
		return "", "", false, nil
	}
	return minNS.String, maxNS.String, true, nil
}

// TrafficDateExtentForRepo returns the min and max date (YYYY-MM-DD) across views and clones for one repo.
// ok is false when no traffic rows exist for the repo.
func (s *Store) TrafficDateExtentForRepo(repo string) (minDate, maxDate string, ok bool, err error) {
	var minNS, maxNS sql.NullString
	err = s.db.QueryRow(`
		SELECT MIN(d), MAX(d) FROM (
			SELECT date AS d FROM views WHERE repo = ?
			UNION ALL
			SELECT date FROM clones WHERE repo = ?
		)`,
		repo, repo,
	).Scan(&minNS, &maxNS)
	if err != nil {
		return "", "", false, err
	}
	if !minNS.Valid || !maxNS.Valid || minNS.String == "" || maxNS.String == "" {
		return "", "", false, nil
	}
	return minNS.String, maxNS.String, true, nil
}

// AggregatedClonesByDayForRepos returns per-day sums of count and uniques across repos (inclusive dates).
// repos must be non-empty; callers should use CloneDateExtentForRepos first when choosing the window.
func (s *Store) AggregatedClonesByDayForRepos(repos []string, from, to string) ([]DayRow, error) {
	if len(repos) == 0 {
		return nil, nil
	}
	ph := placeholders(len(repos))
	q := fmt.Sprintf( // #nosec G201 -- placeholders are generated question marks; values stay bound
		`SELECT date, SUM(count), SUM(uniques) FROM clones WHERE repo IN (%s) AND date >= ? AND date <= ? GROUP BY date ORDER BY date`,
		ph,
	)
	args := make([]interface{}, 0, len(repos)+2)
	for _, n := range repos {
		args = append(args, n)
	}
	args = append(args, from, to)

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DayRow
	for rows.Next() {
		var r DayRow
		if err := rows.Scan(&r.Date, &r.Count, &r.Uniques); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	b := strings.Builder{}
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('?')
	}
	return b.String()
}

// ReferrerRow holds a referrer entry with its date.
type ReferrerRow struct {
	Date     string `json:"date"`
	Referrer string `json:"referrer"`
	Count    int    `json:"count"`
	Uniques  int    `json:"uniques"`
}

// ReferrersByRange returns referrer rows for a repo between two dates.
func (s *Store) ReferrersByRange(repo, from, to string) ([]ReferrerRow, error) {
	rows, err := s.db.Query(
		`SELECT date, referrer, count, uniques FROM referrers
		 WHERE repo=? AND date>=? AND date<=? ORDER BY date, count DESC`,
		repo, from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []ReferrerRow
	for rows.Next() {
		var r ReferrerRow
		if err := rows.Scan(&r.Date, &r.Referrer, &r.Count, &r.Uniques); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// PathRow holds a popular path entry with its date.
type PathRow struct {
	Date    string `json:"date"`
	Path    string `json:"path"`
	Title   string `json:"title"`
	Count   int    `json:"count"`
	Uniques int    `json:"uniques"`
}

// PathsByRange returns path rows for a repo between two dates.
func (s *Store) PathsByRange(repo, from, to string) ([]PathRow, error) {
	rows, err := s.db.Query(
		`SELECT date, path, title, count, uniques FROM paths
		 WHERE repo=? AND date>=? AND date<=? ORDER BY date, count DESC`,
		repo, from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []PathRow
	for rows.Next() {
		var r PathRow
		if err := rows.Scan(&r.Date, &r.Path, &r.Title, &r.Count, &r.Uniques); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// StarRow holds a star count for a date.
type StarRow struct {
	Date  string `json:"date"`
	Total int    `json:"total"`
}

// StarsByRepo returns the star history for a repo.
func (s *Store) StarsByRepo(repo string) ([]StarRow, error) {
	rows, err := s.db.Query(
		`SELECT date, total FROM stars WHERE repo=? ORDER BY date`, repo,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []StarRow
	for rows.Next() {
		var r StarRow
		if err := rows.Scan(&r.Date, &r.Total); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// MaxStarTotal returns MAX(total) for a repo's star history, or 0 if no rows.
func (s *Store) MaxStarTotal(repo string) (int, error) {
	var max sql.NullInt64
	err := s.db.QueryRow(`SELECT MAX(total) FROM stars WHERE repo=?`, repo).Scan(&max)
	if err != nil {
		return 0, err
	}
	if !max.Valid {
		return 0, nil
	}
	return int(max.Int64), nil
}

// RepoSummary holds aggregated metrics for a single repo.
type RepoSummary struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	Stars          int    `json:"stars"`
	Forks          int    `json:"forks"`
	Watchers       int    `json:"watchers"`
	Issues         int    `json:"issues"`
	PRs            int    `json:"prs"`
	Fork           bool   `json:"fork"`
	ParentFullName string `json:"parent_full_name,omitempty"`
	Archived       bool   `json:"archived"`
	TotalViews     int    `json:"total_views"`
	TotalUniques   int    `json:"total_uniques"`
	TotalClones    int    `json:"total_clones"`
	CloneUniques   int    `json:"clone_uniques"`
	// Clones1d: clone count for the latest UTC day with data among today and yesterday (GitHub often lags today's bucket).
	// Clones7d, Clones30d: sum of daily clone counts in rolling UTC calendar windows (missing days = 0).
	Clones1d  int `json:"clones_1d"`
	Clones7d  int `json:"clones_7d"`
	Clones30d int `json:"clones_30d"`
}

// repoSummaryCloneWindowJoins aggregates clone traffic for 1d (today UTC), 7d, and 30d windows.
const repoSummaryCloneWindowJoins = `
		LEFT JOIN (
			SELECT c.repo, SUM(c.count) AS clones_1d
			FROM clones c
			INNER JOIN (
				SELECT repo, MAX(date) AS latest
				FROM clones
				WHERE date >= date('now', '-1 day') AND date <= date('now')
				GROUP BY repo
			) latest ON latest.repo = c.repo AND c.date = latest.latest
			GROUP BY c.repo
		) c1 ON c1.repo = r.name
		LEFT JOIN (
			SELECT repo, SUM(count) AS clones_7d
			FROM clones
			WHERE date >= date('now', '-6 days') AND date <= date('now')
			GROUP BY repo
		) c7 ON c7.repo = r.name
		LEFT JOIN (
			SELECT repo, SUM(count) AS clones_30d
			FROM clones
			WHERE date >= date('now', '-29 days') AND date <= date('now')
			GROUP BY repo
		) c30 ON c30.repo = r.name
`

// Fixed SQL fragments for ListRepos: no dynamic string building from sort/direction reaches the DB (CodeQL-safe).
const listReposSQLBase = `
		SELECT
			r.name, r.description, r.stars, r.forks, r.watchers, r.issues, r.prs,
			r.fork, r.parent_full_name, r.archived,
			COALESCE(v.total_views, 0), COALESCE(v.total_uniques, 0),
			COALESCE(c.total_clones, 0), COALESCE(c.clone_uniques, 0),
			COALESCE(c1.clones_1d, 0), COALESCE(c7.clones_7d, 0), COALESCE(c30.clones_30d, 0)
		FROM repos r
		LEFT JOIN (
			SELECT repo, SUM(count) AS total_views, SUM(uniques) AS total_uniques
			FROM views GROUP BY repo
		) v ON v.repo = r.name
		LEFT JOIN (
			SELECT repo, SUM(count) AS total_clones, SUM(uniques) AS clone_uniques
			FROM clones GROUP BY repo
		) c ON c.repo = r.name
` + repoSummaryCloneWindowJoins + `
		WHERE r.hidden = 0
`

const (
	listReposOrderNameAsc         = `ORDER BY r.name ASC`
	listReposOrderNameDesc        = `ORDER BY r.name DESC`
	listReposOrderStarsAsc        = `ORDER BY r.stars ASC`
	listReposOrderStarsDesc       = `ORDER BY r.stars DESC`
	listReposOrderForksAsc        = `ORDER BY r.forks ASC`
	listReposOrderForksDesc       = `ORDER BY r.forks DESC`
	listReposOrderTotalViewsAsc   = `ORDER BY COALESCE(v.total_views, 0) ASC`
	listReposOrderTotalViewsDesc  = `ORDER BY COALESCE(v.total_views, 0) DESC`
	listReposOrderTotalClonesAsc  = `ORDER BY COALESCE(c.total_clones, 0) ASC, r.name ASC`
	listReposOrderTotalClonesDesc = `ORDER BY COALESCE(c.total_clones, 0) DESC, r.name ASC`
	listReposOrderClones1dAsc     = `ORDER BY COALESCE(c1.clones_1d, 0) ASC`
	listReposOrderClones1dDesc    = `ORDER BY COALESCE(c1.clones_1d, 0) DESC`
	listReposOrderClones7dAsc     = `ORDER BY COALESCE(c7.clones_7d, 0) ASC`
	listReposOrderClones7dDesc    = `ORDER BY COALESCE(c7.clones_7d, 0) DESC`
	listReposOrderClones30dAsc    = `ORDER BY COALESCE(c30.clones_30d, 0) ASC`
	listReposOrderClones30dDesc   = `ORDER BY COALESCE(c30.clones_30d, 0) DESC`
)

// Each queryListRepos* method passes only compile-time constant SQL to db.Query (no query string
// built from request parameters). The dispatcher below selects a method by whitelisted sort keys.
func (s *Store) queryListReposNameAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderNameAsc)
}
func (s *Store) queryListReposNameDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderNameDesc)
}
func (s *Store) queryListReposStarsAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderStarsAsc)
}
func (s *Store) queryListReposStarsDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderStarsDesc)
}
func (s *Store) queryListReposForksAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderForksAsc)
}
func (s *Store) queryListReposForksDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderForksDesc)
}
func (s *Store) queryListReposTotalViewsAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderTotalViewsAsc)
}
func (s *Store) queryListReposTotalViewsDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderTotalViewsDesc)
}
func (s *Store) queryListReposTotalClonesAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderTotalClonesAsc)
}
func (s *Store) queryListReposTotalClonesDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderTotalClonesDesc)
}
func (s *Store) queryListReposClones1dAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderClones1dAsc)
}
func (s *Store) queryListReposClones1dDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderClones1dDesc)
}
func (s *Store) queryListReposClones7dAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderClones7dAsc)
}
func (s *Store) queryListReposClones7dDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderClones7dDesc)
}
func (s *Store) queryListReposClones30dAsc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderClones30dAsc)
}
func (s *Store) queryListReposClones30dDesc() (*sql.Rows, error) {
	return s.db.Query(listReposSQLBase + listReposOrderClones30dDesc)
}

type listReposQueryPair [2]func(*Store) (*sql.Rows, error)

// listReposQueryBySort maps whitelisted sort keys to asc/desc query methods (CodeQL-safe dispatch).
var listReposQueryBySort = map[string]listReposQueryPair{
	"name":         {(*Store).queryListReposNameAsc, (*Store).queryListReposNameDesc},
	"stars":        {(*Store).queryListReposStarsAsc, (*Store).queryListReposStarsDesc},
	"forks":        {(*Store).queryListReposForksAsc, (*Store).queryListReposForksDesc},
	"total_views":  {(*Store).queryListReposTotalViewsAsc, (*Store).queryListReposTotalViewsDesc},
	"total_clones": {(*Store).queryListReposTotalClonesAsc, (*Store).queryListReposTotalClonesDesc},
	"clones_1d":    {(*Store).queryListReposClones1dAsc, (*Store).queryListReposClones1dDesc},
	"clones_7d":    {(*Store).queryListReposClones7dAsc, (*Store).queryListReposClones7dDesc},
	"clones_30d":   {(*Store).queryListReposClones30dAsc, (*Store).queryListReposClones30dDesc},
}

// listReposOrderByKey maps whitelisted sort:direction pairs to ORDER BY clauses
// for ListReportRepos (visibility filter + order in one SQL).
var listReposOrderByKey = map[string]string{
	"name:asc":          listReposOrderNameAsc,
	"name:desc":         listReposOrderNameDesc,
	"stars:asc":         listReposOrderStarsAsc,
	"stars:desc":        listReposOrderStarsDesc,
	"forks:asc":         listReposOrderForksAsc,
	"forks:desc":        listReposOrderForksDesc,
	"total_views:asc":   listReposOrderTotalViewsAsc,
	"total_views:desc":  listReposOrderTotalViewsDesc,
	"total_clones:asc":  listReposOrderTotalClonesAsc,
	"total_clones:desc": listReposOrderTotalClonesDesc,
	"clones_1d:asc":     listReposOrderClones1dAsc,
	"clones_1d:desc":    listReposOrderClones1dDesc,
	"clones_7d:asc":     listReposOrderClones7dAsc,
	"clones_7d:desc":    listReposOrderClones7dDesc,
	"clones_30d:asc":    listReposOrderClones30dAsc,
	"clones_30d:desc":   listReposOrderClones30dDesc,
}

func (s *Store) queryListReposRows(sort, direction string) (*sql.Rows, error) {
	pair, ok := listReposQueryBySort[sort]
	if !ok {
		return s.queryListReposTotalViewsDesc()
	}
	if direction == "asc" {
		return pair[0](s)
	}
	return pair[1](s)
}

// ListRepos returns all non-hidden repos with their aggregated traffic totals.
func listReposOrderClause(sort, direction string) string {
	if direction != "asc" {
		direction = "desc"
	}
	if c, ok := listReposOrderByKey[sort+":"+direction]; ok {
		return c
	}
	return listReposOrderTotalViewsDesc
}

func (s *Store) ListRepos(sort, direction string) ([]RepoSummary, error) {
	allowed := map[string]bool{
		"name": true, "stars": true, "forks": true,
		"total_views": true, "total_clones": true,
		"clones_1d": true, "clones_7d": true, "clones_30d": true,
	}
	if !allowed[sort] {
		sort = "total_views"
	}
	if direction != "asc" {
		direction = "desc"
	}

	rows, err := s.queryListReposRows(sort, direction)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []RepoSummary
	for rows.Next() {
		var r RepoSummary
		if err := rows.Scan(
			&r.Name, &r.Description, &r.Stars, &r.Forks, &r.Watchers,
			&r.Issues, &r.PRs, &r.Fork, &r.ParentFullName, &r.Archived,
			&r.TotalViews, &r.TotalUniques, &r.TotalClones, &r.CloneUniques,
			&r.Clones1d, &r.Clones7d, &r.Clones30d,
		); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

const repoByNameSQL = `
		SELECT
			r.name, r.description, r.stars, r.forks, r.watchers, r.issues, r.prs,
			r.fork, r.parent_full_name, r.archived,
			COALESCE(v.total_views, 0), COALESCE(v.total_uniques, 0),
			COALESCE(c.total_clones, 0), COALESCE(c.clone_uniques, 0),
			COALESCE(c1.clones_1d, 0), COALESCE(c7.clones_7d, 0), COALESCE(c30.clones_30d, 0)
		FROM repos r
		LEFT JOIN (
			SELECT repo, SUM(count) AS total_views, SUM(uniques) AS total_uniques
			FROM views GROUP BY repo
		) v ON v.repo = r.name
		LEFT JOIN (
			SELECT repo, SUM(count) AS total_clones, SUM(uniques) AS clone_uniques
			FROM clones GROUP BY repo
		) c ON c.repo = r.name
` + repoSummaryCloneWindowJoins + `
		WHERE r.name = ? AND r.hidden = 0`

// RepoByName returns the summary for a single repo, or nil if not found.
func (s *Store) RepoByName(name string) (*RepoSummary, error) {
	var r RepoSummary
	err := s.db.QueryRow(repoByNameSQL, name).Scan(
		&r.Name, &r.Description, &r.Stars, &r.Forks, &r.Watchers,
		&r.Issues, &r.PRs, &r.Fork, &r.ParentFullName, &r.Archived,
		&r.TotalViews, &r.TotalUniques, &r.TotalClones, &r.CloneUniques,
		&r.Clones1d, &r.Clones7d, &r.Clones30d,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// HasRepos returns true if there is at least one non-hidden repo in the database.
func (s *Store) HasRepos() (bool, error) {
	n, err := s.RepoCount()
	return n > 0, err
}

// RepoCount returns the number of non-hidden repositories in the database.
func (s *Store) RepoCount() (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM repos WHERE hidden = 0").Scan(&count)
	return count, err
}

// DateRange returns the earliest and latest dates in the views table for a repo.
func (s *Store) DateRange(repo string) (earliest, latest string, err error) {
	err = s.db.QueryRow(
		`SELECT COALESCE(MIN(date),''), COALESCE(MAX(date),'') FROM views WHERE repo=?`, repo,
	).Scan(&earliest, &latest)
	return
}

// PopularItem holds an aggregated referrer or path entry.
type PopularItem struct {
	Name    string `json:"name"`
	Count   int64  `json:"count"`
	Uniques int64  `json:"uniques"`
}

// PopularReferrers returns aggregated referrers for a repo within a day range.
func (s *Store) PopularReferrers(repo string, days int) ([]PopularItem, error) {
	return s.queryPopular("referrers", "referrer", repo, days)
}

// PopularPaths returns aggregated paths for a repo within a day range.
func (s *Store) PopularPaths(repo string, days int) ([]PopularItem, error) {
	return s.queryPopular("paths", "path", repo, days)
}

func (s *Store) queryPopular(table, col, repo string, days int) ([]PopularItem, error) {
	dateFilter := "1=1"
	if days > 0 {
		dateFilter = fmt.Sprintf("date >= date('now', '-%d day')", days)
	}
	query := fmt.Sprintf( // #nosec G201 -- table and column are fixed caller identifiers; day count is an integer
		`SELECT %[1]s, SUM(count_delta), SUM(uniques_delta) FROM %[2]s
		 WHERE repo=? AND %[3]s
		 GROUP BY %[1]s
		 ORDER BY SUM(uniques_delta) DESC`,
		col, table, dateFilter)

	rows, err := s.db.Query(query, repo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []PopularItem
	for rows.Next() {
		var r PopularItem
		if err := rows.Scan(&r.Name, &r.Count, &r.Uniques); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (s *Store) queryDayRows(query, repo, from, to string) ([]DayRow, error) {
	rows, err := s.db.Query(query, repo, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []DayRow
	for rows.Next() {
		var r DayRow
		if err := rows.Scan(&r.Date, &r.Count, &r.Uniques); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// AlertDebounceGet returns the stamp for a rule key (empty if unset).
func (s *Store) AlertDebounceGet(ruleKey string) (string, error) {
	var stamp string
	err := s.db.QueryRow(`SELECT stamp FROM alert_debounce WHERE rule_key=?`, ruleKey).Scan(&stamp)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return stamp, err
}

// AlertDebounceSet upserts the debounce stamp for a rule key.
func (s *Store) AlertDebounceSet(ruleKey, stamp string) error {
	_, err := s.db.Exec(
		`INSERT INTO alert_debounce (rule_key, stamp) VALUES (?, ?)
		 ON CONFLICT(rule_key) DO UPDATE SET stamp=excluded.stamp`,
		ruleKey, stamp,
	)
	return err
}

// AlertDebounceDelete removes the debounce stamp for a rule key.
// Missing keys are a no-op success (idempotent).
func (s *Store) AlertDebounceDelete(ruleKey string) error {
	_, err := s.db.Exec(`DELETE FROM alert_debounce WHERE rule_key=?`, ruleKey)
	return err
}

// SumClonesAll returns SUM(count) across all clones rows (fleet lifetime).
// It is unscoped; reporting surfaces must use SumReportClonesAll.
func (s *Store) SumClonesAll() (int, error) {
	return s.sumInt(`SELECT SUM(count) FROM clones`)
}

// SumViewsAll returns SUM(count) across all views rows (fleet lifetime).
// It is unscoped; reporting surfaces must use SumReportViewsAll.
func (s *Store) SumViewsAll() (int, error) {
	return s.sumInt(`SELECT SUM(count) FROM views`)
}

func (s *Store) sumInt(query string, args ...any) (int, error) {
	var n sql.NullInt64
	if err := s.db.QueryRow(query, args...).Scan(&n); err != nil {
		return 0, err
	}
	if !n.Valid {
		return 0, nil
	}
	return int(n.Int64), nil
}

// DayCount returns count for one repo/date from clones or views (0 if missing).
func (s *Store) DayCount(table, repo, date string) (int, error) {
	if table != "clones" && table != "views" {
		return 0, fmt.Errorf("unsupported table %q", table)
	}
	var n sql.NullInt64
	q := fmt.Sprintf(`SELECT count FROM %s WHERE repo=? AND date=?`, table) // #nosec G201 -- table is allow-listed to clones or views
	err := s.db.QueryRow(q, repo, date).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !n.Valid {
		return 0, nil
	}
	return int(n.Int64), nil
}
