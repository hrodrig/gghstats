package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	defaultBaseURL    = "https://api.github.com"
	maxErrorBodyBytes = 4 << 10
)

var githubSecretInErrRe = regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}`)

// redactGitHubSecrets masks GitHub token shapes in error text.
func redactGitHubSecrets(s string) string {
	return githubSecretInErrRe.ReplaceAllString(s, "gh***_REDACTED")
}

func readHTTPErrBody(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, maxErrorBodyBytes))
	return redactGitHubSecrets(string(b))
}

// Client talks to the GitHub REST API for traffic endpoints.
type Client struct {
	BaseURL     string
	Token       string
	HTTPClient  *http.Client
	retryConfig RetryConfig
	metrics     MetricsRecorder

	rateMu        sync.Mutex
	lastRateLimit int // -1 = never observed
}

// NewClient returns a Client configured with the given token.
func NewClient(token string) *Client {
	c := &Client{
		BaseURL:       defaultBaseURL,
		Token:         token,
		retryConfig:   DefaultRetry,
		lastRateLimit: -1,
	}
	c.HTTPClient = &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     90 * time.Second,
		},
		// Replaces the default redirect policy: keep the 10-hop cap and refuse
		// leaving the configured API origin (defense in depth for PAT scope).
		CheckRedirect: c.checkRedirect,
	}
	return c
}

// checkRedirect stops after 10 hops and refuses cross-origin redirects relative
// to Client.BaseURL (read at redirect time so post-NewClient BaseURL changes apply).
func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if c.BaseURL == "" || req.URL == nil {
		return nil
	}
	if !sameAPIOrigin(c.BaseURL, req.URL.String()) {
		return fmt.Errorf("refusing redirect outside API origin to %s", req.URL.Redacted())
	}
	return nil
}

// sameAPIOrigin reports whether target shares scheme+host with base.
// Default ports are normalized so https://host and https://host:443 match (#233).
func sameAPIOrigin(baseRaw, targetRaw string) bool {
	base, err := url.Parse(baseRaw)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return false
	}
	target, err := url.Parse(targetRaw)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return false
	}
	if !strings.EqualFold(base.Scheme, target.Scheme) {
		return false
	}
	return originHost(base) == originHost(target)
}

func originHost(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" || isDefaultPort(u.Scheme, port) {
		return host
	}
	return host + ":" + port
}

func isDefaultPort(scheme, port string) bool {
	switch strings.ToLower(scheme) {
	case "https":
		return port == "443"
	case "http":
		return port == "80"
	default:
		return false
	}
}

// SetRetry overrides the retry policy for this client. Pass RetryConfig{}
// to disable retries (MaxAttempts <= 1).
func (c *Client) SetRetry(cfg RetryConfig) {
	c.retryConfig = cfg
}

// ListRepos returns all repositories accessible to the authenticated user.
// If includePrivate is true, private repos are included.
func (c *Client) ListRepos(includePrivate bool) ([]Repo, error) {
	return c.ListReposCtx(context.Background(), includePrivate)
}

// ListReposCtx is ListRepos with cancellation.
func (c *Client) ListReposCtx(ctx context.Context, includePrivate bool) ([]Repo, error) {
	visibility := "public"
	if includePrivate {
		visibility = "all"
	}
	var all []Repo
	if err := c.getPaginatedCtx(ctx, fmt.Sprintf("/user/repos?visibility=%s&per_page=100", visibility), "application/vnd.github+json", &all); err != nil {
		return nil, fmt.Errorf("list repos: %w", err)
	}
	return all, nil
}

// Repo returns repository metadata from GET /repos/{owner}/{repo}, including parent for forks.
func (c *Client) Repo(fullName string) (*Repo, error) {
	return c.RepoCtx(context.Background(), fullName)
}

// RepoCtx is Repo with cancellation.
func (c *Client) RepoCtx(ctx context.Context, fullName string) (*Repo, error) {
	var out Repo
	if err := c.getCtx(ctx, fmt.Sprintf("/repos/%s", fullName), "application/vnd.github+json", &out); err != nil {
		return nil, fmt.Errorf("repo: %w", err)
	}
	return &out, nil
}

// OpenPullRequests returns open PRs for a repo (used to separate issues from PRs).
func (c *Client) OpenPullRequests(repo string) ([]PullRequest, error) {
	return c.OpenPullRequestsCtx(context.Background(), repo)
}

// OpenPullRequestsCtx is OpenPullRequests with cancellation.
func (c *Client) OpenPullRequestsCtx(ctx context.Context, repo string) ([]PullRequest, error) {
	var all []PullRequest
	if err := c.getPaginatedCtx(ctx, fmt.Sprintf("/repos/%s/pulls?state=open&per_page=100", repo), "application/vnd.github+json", &all); err != nil {
		return nil, fmt.Errorf("pull requests: %w", err)
	}
	return all, nil
}

// Views fetches /repos/{owner}/{repo}/traffic/views (last 14 days).
func (c *Client) Views(repo string) (*TrafficViews, error) {
	return c.ViewsCtx(context.Background(), repo)
}

// ViewsCtx is Views with cancellation.
func (c *Client) ViewsCtx(ctx context.Context, repo string) (*TrafficViews, error) {
	var out TrafficViews
	if err := c.getCtx(ctx, fmt.Sprintf("/repos/%s/traffic/views", repo), "application/vnd.github+json", &out); err != nil {
		return nil, fmt.Errorf("views: %w", err)
	}
	return &out, nil
}

// Clones fetches /repos/{owner}/{repo}/traffic/clones (last 14 days).
func (c *Client) Clones(repo string) (*TrafficClones, error) {
	return c.ClonesCtx(context.Background(), repo)
}

// ClonesCtx is Clones with cancellation.
func (c *Client) ClonesCtx(ctx context.Context, repo string) (*TrafficClones, error) {
	var out TrafficClones
	if err := c.getCtx(ctx, fmt.Sprintf("/repos/%s/traffic/clones", repo), "application/vnd.github+json", &out); err != nil {
		return nil, fmt.Errorf("clones: %w", err)
	}
	return &out, nil
}

// Referrers fetches /repos/{owner}/{repo}/traffic/popular/referrers.
func (c *Client) Referrers(repo string) ([]Referrer, error) {
	return c.ReferrersCtx(context.Background(), repo)
}

// ReferrersCtx is Referrers with cancellation.
func (c *Client) ReferrersCtx(ctx context.Context, repo string) ([]Referrer, error) {
	var out []Referrer
	if err := c.getCtx(ctx, fmt.Sprintf("/repos/%s/traffic/popular/referrers", repo), "application/vnd.github+json", &out); err != nil {
		return nil, fmt.Errorf("referrers: %w", err)
	}
	return out, nil
}

// PopularPaths fetches /repos/{owner}/{repo}/traffic/popular/paths.
func (c *Client) PopularPaths(repo string) ([]PopularPath, error) {
	return c.PopularPathsCtx(context.Background(), repo)
}

// PopularPathsCtx is PopularPaths with cancellation.
func (c *Client) PopularPathsCtx(ctx context.Context, repo string) ([]PopularPath, error) {
	var out []PopularPath
	if err := c.getCtx(ctx, fmt.Sprintf("/repos/%s/traffic/popular/paths", repo), "application/vnd.github+json", &out); err != nil {
		return nil, fmt.Errorf("paths: %w", err)
	}
	return out, nil
}

// Stargazers fetches the full list of stargazers with timestamps.
// Requires the special Accept header for starred_at field.
// GitHub returns pages newest-first; callers that build cumulative totals should sort by StarredAt ascending.
func (c *Client) Stargazers(repo string) ([]Star, error) {
	return c.StargazersCtx(context.Background(), repo)
}

// StargazersCtx is Stargazers with cancellation.
func (c *Client) StargazersCtx(ctx context.Context, repo string) ([]Star, error) {
	var all []Star
	path := fmt.Sprintf("/repos/%s/stargazers?per_page=100", repo)
	if err := c.getPaginatedCtx(ctx, path, "application/vnd.github.v3.star+json", &all); err != nil {
		return nil, fmt.Errorf("stargazers: %w", err)
	}
	return all, nil
}

// StargazersRecent fetches newest stargazer pages until maxNew stars are collected
// or a star at-or-before stopAt is seen (when stopAt is non-zero).
// maxNew <= 0 means "no limit by count" (still may stop on stopAt).
// Result order matches GitHub: newest first.
func (c *Client) StargazersRecent(repo string, maxNew int, stopAt time.Time) ([]Star, error) {
	return c.StargazersRecentCtx(context.Background(), repo, maxNew, stopAt)
}

// StargazersRecentCtx is StargazersRecent with cancellation.
func (c *Client) StargazersRecentCtx(ctx context.Context, repo string, maxNew int, stopAt time.Time) ([]Star, error) {
	path := fmt.Sprintf("/repos/%s/stargazers?per_page=100", repo)
	accept := "application/vnd.github.v3.star+json"

	var out []Star
	currentPath := path
	for currentPath != "" {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resp, err := c.doGetWithRetry(ctx, currentPath, accept)
		if err != nil {
			return nil, fmt.Errorf("stargazers: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			msg := readHTTPErrBody(resp.Body)
			resp.Body.Close()
			return nil, fmt.Errorf("stargazers: HTTP %d: %s", resp.StatusCode, msg)
		}
		var page []Star
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("stargazers: %w", err)
		}
		link := resp.Header.Get("Link")
		resp.Body.Close()

		stop := false
		for _, s := range page {
			if !stopAt.IsZero() && !s.StarredAt.After(stopAt) {
				stop = true
				break
			}
			out = append(out, s)
			if maxNew > 0 && len(out) >= maxNew {
				stop = true
				break
			}
		}
		if stop {
			break
		}
		currentPath, err = c.nextPageURL(link)
		if err != nil {
			return nil, fmt.Errorf("stargazers: %w", err)
		}
	}
	return out, nil
}

// --- HTTP helpers ---

func (c *Client) get(path string, dest interface{}) error {
	return c.getCtx(context.Background(), path, "application/vnd.github+json", dest)
}

// getWithAccept is retained for test compatibility; defaults to background ctx.
func (c *Client) getWithAccept(path, accept string, dest interface{}) error {
	return c.getCtx(context.Background(), path, accept, dest)
}

// getCtx is the canonical helper: get + JSON decode with retry.
func (c *Client) getCtx(ctx context.Context, path, accept string, dest interface{}) error {
	resp, err := c.doGetWithRetry(ctx, path, accept)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, readHTTPErrBody(resp.Body))
	}

	return json.NewDecoder(resp.Body).Decode(dest)
}

func (c *Client) doGet(ctx context.Context, path, accept string) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	reqURL := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		reqURL = joinAPIPath(c.BaseURL, path)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	// Attach the PAT only for the configured API origin (absolute Link / SSRF defense).
	if c.Token != "" && c.shouldAuthorize(reqURL) {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}

	resp, err := c.HTTPClient.Do(req)
	c.recordResponse(path, resp, err)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// shouldAuthorize is true for relative paths (resolved against BaseURL) or absolute
// URLs whose scheme+host match BaseURL.
func (c *Client) shouldAuthorize(reqURL string) bool {
	if c.Token == "" {
		return false
	}
	if !strings.HasPrefix(reqURL, "http://") && !strings.HasPrefix(reqURL, "https://") {
		return true
	}
	return sameAPIOrigin(c.BaseURL, reqURL)
}

// getPaginated follows Link headers to collect all pages into a single slice.
func (c *Client) getPaginated(path string, dest interface{}) error {
	return c.getPaginatedCtx(context.Background(), path, "application/vnd.github+json", dest)
}

func (c *Client) getPaginatedWithAccept(path, accept string, dest interface{}) error {
	return c.getPaginatedCtx(context.Background(), path, accept, dest)
}

// getPaginatedCtx is the canonical paginated helper: respects retry policy.
func (c *Client) getPaginatedCtx(ctx context.Context, path, accept string, dest interface{}) error {
	var allRaw []json.RawMessage
	currentPath := path

	for currentPath != "" {
		if err := ctx.Err(); err != nil {
			return err
		}
		resp, err := c.doGetWithRetry(ctx, currentPath, accept)
		if err != nil {
			return err
		}

		if resp.StatusCode != http.StatusOK {
			msg := readHTTPErrBody(resp.Body)
			resp.Body.Close()
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}

		var page []json.RawMessage
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			resp.Body.Close()
			return err
		}
		resp.Body.Close()

		allRaw = append(allRaw, page...)

		currentPath, err = c.nextPageURL(resp.Header.Get("Link"))
		if err != nil {
			return err
		}
	}

	combined, err := json.Marshal(allRaw)
	if err != nil {
		return err
	}
	return json.Unmarshal(combined, dest)
}

var linkNextRe = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func nextPagePath(linkHeader string) string {
	if linkHeader == "" {
		return ""
	}
	matches := linkNextRe.FindStringSubmatch(linkHeader)
	if len(matches) < 2 {
		return ""
	}
	// Prefer the absolute Link URL so GHE bases with /api/v3 are not doubled.
	return matches[1]
}

// nextPageURL extracts rel="next" and refuses absolute URLs outside Client.BaseURL's origin.
func (c *Client) nextPageURL(linkHeader string) (string, error) {
	next := nextPagePath(linkHeader)
	if next == "" {
		return "", nil
	}
	if !strings.HasPrefix(next, "http://") && !strings.HasPrefix(next, "https://") {
		return next, nil
	}
	if !sameAPIOrigin(c.BaseURL, next) {
		return "", fmt.Errorf("refusing pagination Link outside API origin %q", next)
	}
	return next, nil
}

// joinAPIPath resolves a relative API path against BaseURL without doubling a
// GHE prefix such as /api/v3 when the Link already includes that prefix (#232).
func joinAPIPath(baseRaw, path string) string {
	if !strings.HasPrefix(path, "/") {
		return baseRaw + path
	}
	base, err := url.Parse(baseRaw)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return baseRaw + path
	}
	prefix := strings.TrimRight(base.EscapedPath(), "/")
	pathOnly, _, _ := strings.Cut(path, "?")
	if prefix != "" && prefix != "/" && (pathOnly == prefix || strings.HasPrefix(pathOnly, prefix+"/")) {
		return base.Scheme + "://" + base.Host + path
	}
	return strings.TrimRight(baseRaw, "/") + path
}
