package store

import "database/sql"

// ReportVisibility configures which inherited GitHub visibility classes may be
// shown on reporting surfaces. Unknown is never inherited: it must be refreshed
// from GitHub or explicitly included by an operator.
type ReportVisibility struct {
	IncludePrivate bool
}

const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
	VisibilityUnknown = "unknown"
	ReportInherit     = "inherit"
	ReportInclude     = "include"
	ReportExclude     = "exclude"
)

// NormalizeGitHubVisibility turns the GitHub REST fields into our persisted
// representation. GitHub's visibility field is preferred; private is retained
// for older API responses.
func NormalizeGitHubVisibility(visibility string, private bool) string {
	switch visibility {
	case VisibilityPublic, VisibilityPrivate:
		return visibility
	}
	if visibility != "" {
		// GitHub Enterprise can return values such as "internal". Treat an
		// unmodelled class as unknown rather than accidentally making it public.
		return VisibilityUnknown
	}
	if private {
		return VisibilityPrivate
	}
	return VisibilityPublic
}

func validReportPolicy(policy string) bool {
	return policy == ReportInherit || policy == ReportInclude || policy == ReportExclude
}

// SetRepoReportPolicy changes only the reporting decision; collection and local
// persistence remain unaffected. It returns false when the repository is absent.
func (s *Store) SetRepoReportPolicy(name, policy string) (bool, error) {
	if !validReportPolicy(policy) {
		return false, ErrInvalidReportPolicy(policy)
	}
	res, err := s.db.Exec(`UPDATE repos SET report_policy=? WHERE name=?`, policy, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RepoReportState is the operator-facing stored decision input.
type RepoReportState struct {
	Name             string `json:"name"`
	GitHubVisibility string `json:"github_visibility"`
	ReportPolicy     string `json:"report_policy"`
}

func (s *Store) ListRepoReportStates() ([]RepoReportState, error) {
	rows, err := s.db.Query(`SELECT name, github_visibility, report_policy FROM repos ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RepoReportState
	for rows.Next() {
		var state RepoReportState
		if err := rows.Scan(&state.Name, &state.GitHubVisibility, &state.ReportPolicy); err != nil {
			return nil, err
		}
		out = append(out, state)
	}
	return out, rows.Err()
}

type invalidReportPolicy string

func (e invalidReportPolicy) Error() string      { return "invalid report policy " + string(e) }
func ErrInvalidReportPolicy(policy string) error { return invalidReportPolicy(policy) }

// UpsertRepoWithVisibility atomically updates repository metadata and its GitHub
// visibility, avoiding a window where a private repository could be reportable.
func (s *Store) UpsertRepoWithVisibility(name, description string, stars, forks, watchers, issues, prs int, fork, archived bool, parentFullName, visibility string) error {
	if visibility != VisibilityPublic && visibility != VisibilityPrivate {
		visibility = VisibilityUnknown
	}
	if !fork {
		parentFullName = ""
	}
	_, err := s.db.Exec(`INSERT INTO repos (name, description, stars, forks, watchers, issues, prs, fork, archived, parent_full_name, github_visibility, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))
		ON CONFLICT (name) DO UPDATE SET
		description=excluded.description, stars=excluded.stars, forks=excluded.forks, watchers=excluded.watchers,
		issues=excluded.issues, prs=excluded.prs, fork=excluded.fork, archived=excluded.archived, parent_full_name=excluded.parent_full_name,
		github_visibility=excluded.github_visibility, hidden=0, updated_at=excluded.updated_at`,
		name, description, stars, forks, watchers, issues, prs, boolToInt(fork), boolToInt(archived), parentFullName, visibility)
	return err
}

// RegisterRepoPreserveVisibility inserts a minimal repo row when name is not yet
// tracked (github_visibility = unknown until the next sync learns the truth).
// When the row already exists it only refreshes description when non-empty and
// never changes github_visibility, hidden, report_policy, or traffic metadata.
// MCP add_tracked_repo uses this so it cannot flip a private repo to public.
func (s *Store) RegisterRepoPreserveVisibility(name, description string) error {
	_, err := s.db.Exec(`INSERT INTO repos (name, description, github_visibility, updated_at)
		VALUES (?, ?, ?, datetime('now'))
		ON CONFLICT (name) DO UPDATE SET
		description=CASE WHEN excluded.description <> '' THEN excluded.description ELSE repos.description END,
		updated_at=excluded.updated_at`,
		name, description, VisibilityUnknown)
	return err
}

func (s *Store) reportVisible(name string, scope ReportVisibility) (bool, error) {
	var visibility, policy string
	err := s.db.QueryRow(`SELECT github_visibility, report_policy FROM repos WHERE name=? AND hidden=0`, name).Scan(&visibility, &policy)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if policy == ReportExclude {
		return false, nil
	}
	if policy == ReportInclude {
		return true, nil
	}
	return visibility == VisibilityPublic || (visibility == VisibilityPrivate && scope.IncludePrivate), nil
}

// ReportRepoByName returns nil for non-reportable repositories, intentionally
// making excluded direct requests indistinguishable from ordinary not-found.
func (s *Store) ReportRepoByName(scope ReportVisibility, name string) (*RepoSummary, error) {
	ok, err := s.reportVisible(name, scope)
	if err != nil || !ok {
		return nil, err
	}
	return s.RepoByName(name)
}

func (s *Store) ListReportRepos(scope ReportVisibility, sort, direction string) ([]RepoSummary, error) {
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
	order := listReposOrderClause(sort, direction)
	// #nosec G202 -- order clause is built from an allow-listed sort and direction
	q := listReposSQLBase + `
		AND (r.report_policy = 'include'
		     OR (r.report_policy <> 'exclude'
		         AND (r.github_visibility = 'public' OR (r.github_visibility = 'private' AND ?))))
` + order
	rows, err := s.db.Query(q, boolToInt(scope.IncludePrivate))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RepoSummary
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
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ReportRepoCount(scope ReportVisibility) (int, error) {
	repos, err := s.ListReportRepos(scope, "name", "asc")
	return len(repos), err
}

// Report-scoped fleet totals join traffic rows to repos and apply the same
// predicate as reportVisible. Traffic rows whose repo has no repos row are
// excluded, so orphan or duplicate identities cannot inflate fleet totals.
const reportScopePredicateSQL = `
	JOIN repos r ON r.name = t.repo
	WHERE r.hidden = 0
	  AND (r.report_policy = 'include'
	       OR (r.report_policy <> 'exclude'
	           AND (r.github_visibility = 'public' OR (r.github_visibility = 'private' AND ?))))`

const (
	sumReportClonesSQL = `SELECT SUM(t.count) FROM clones t` + reportScopePredicateSQL
	sumReportViewsSQL  = `SELECT SUM(t.count) FROM views t` + reportScopePredicateSQL
)

// SumReportClonesAll sums clone counts across report-scoped repositories only.
func (s *Store) SumReportClonesAll(scope ReportVisibility) (int, error) {
	return s.sumInt(sumReportClonesSQL, boolToInt(scope.IncludePrivate))
}

// SumReportViewsAll sums view counts across report-scoped repositories only.
func (s *Store) SumReportViewsAll(scope ReportVisibility) (int, error) {
	return s.sumInt(sumReportViewsSQL, boolToInt(scope.IncludePrivate))
}
