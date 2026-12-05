package store

import (
	"database/sql"
	"fmt"
	"time"
)

// FleetUpstreamStale is the fleet-level GitHub traffic freeze signal.
// Distinct from per-repo per-metric freshness (delayed/missing/failed).
type FleetUpstreamStale struct {
	Active        bool   `json:"active"`
	Since         string `json:"since,omitempty"`
	DaysStuck     int    `json:"days_stuck,omitempty"`
	StuckRepos    int    `json:"stuck_repos"`
	EligibleRepos int    `json:"eligible_repos"`
}

// DetectFleetUpstreamStale classifies report-scoped repos and applies fleet
// thresholds (K days, N>=3, stuck*2>=eligible). K=0 disables detection.
// lastSyncOK must be true (successful traffic sync); otherwise Active is false.
func DetectFleetUpstreamStale(db *Store, scope ReportVisibility, k int, now time.Time, lastSyncOK bool) (FleetUpstreamStale, error) {
	out := FleetUpstreamStale{}
	if db == nil {
		return out, fmt.Errorf("nil store")
	}
	if k <= 0 || !lastSyncOK {
		return out, nil
	}

	nowUTC := now.UTC()
	completed := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	staleCutoff := completed.AddDate(0, 0, -k).Format("2006-01-02")

	repos, err := db.ListReportRepos(scope, "name", "asc")
	if err != nil {
		return out, err
	}

	stuckCount, eligibleCount, sinceMax, err := tallyFleetUpstreamStale(db, repos, staleCutoff)
	if err != nil {
		return out, err
	}

	out.StuckRepos = stuckCount
	out.EligibleRepos = eligibleCount
	if stuckCount < 3 || stuckCount*2 < eligibleCount {
		return out, nil
	}

	out.Active = true
	out.Since = sinceMax
	out.DaysStuck = daysStuckFromSince(completed, sinceMax)
	return out, nil
}

func tallyFleetUpstreamStale(db *Store, repos []RepoSummary, staleCutoff string) (stuck, eligible int, sinceMax string, err error) {
	for _, repo := range repos {
		ok, err := repoEligibleForUpstreamStale(db, repo.Name)
		if err != nil {
			return 0, 0, "", err
		}
		if !ok {
			continue
		}
		eligible++

		repoStuck, obs, err := repoUpstreamStaleObs(db, repo.Name, staleCutoff)
		if err != nil {
			return 0, 0, "", err
		}
		if !repoStuck {
			continue
		}
		stuck++
		if obs != "" && obs > sinceMax {
			sinceMax = obs
		}
	}
	return stuck, eligible, sinceMax, nil
}

func repoUpstreamStaleObs(db *Store, repo, staleCutoff string) (stuck bool, sinceObs string, err error) {
	clonesStale, clonesObs, err := metricIsUpstreamStale(db, repo, "clones", staleCutoff)
	if err != nil {
		return false, "", err
	}
	viewsStale, viewsObs, err := metricIsUpstreamStale(db, repo, "views", staleCutoff)
	if err != nil {
		return false, "", err
	}
	if !clonesStale && !viewsStale {
		return false, "", nil
	}
	if clonesStale && clonesObs != "" {
		sinceObs = clonesObs
	}
	if viewsStale && viewsObs != "" && viewsObs > sinceObs {
		sinceObs = viewsObs
	}
	return true, sinceObs, nil
}

func daysStuckFromSince(completed time.Time, sinceMax string) int {
	if sinceMax == "" {
		return 0
	}
	sinceDay, err := time.ParseInLocation("2006-01-02", sinceMax, time.UTC)
	if err != nil {
		return 0
	}
	days := int(completed.Sub(sinceDay).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

func metricIsUpstreamStale(db *Store, repo, metric, staleCutoff string) (stale bool, latestObserved string, err error) {
	st, err := db.TrafficMetricState(repo, metric)
	if err != nil {
		return false, "", err
	}
	if st.LastStatus != "success" || st.LatestObservedDate == "" {
		return false, "", nil
	}
	if st.LatestObservedDate <= staleCutoff {
		return true, st.LatestObservedDate, nil
	}
	return false, st.LatestObservedDate, nil
}

// repoEligibleForUpstreamStale reports repos that ever recorded non-zero traffic.
// Eligibility is not tied to a trailing calendar window so long upstream freezes
// do not drop active repos from the fleet stuck signal.
func repoEligibleForUpstreamStale(db *Store, repo string) (bool, error) {
	var marker int
	err := db.db.QueryRow(
		`SELECT 1 FROM clones WHERE repo = ? AND count > 0 LIMIT 1`,
		repo,
	).Scan(&marker)
	if err == nil {
		return true, nil
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	err = db.db.QueryRow(
		`SELECT 1 FROM views WHERE repo = ? AND count > 0 LIMIT 1`,
		repo,
	).Scan(&marker)
	if err == nil {
		return true, nil
	}
	if err == sql.ErrNoRows {
		return false, nil
	}
	return false, err
}
