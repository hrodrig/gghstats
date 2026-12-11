package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSameAPIOrigin(t *testing.T) {
	tests := []struct {
		base, target string
		want         bool
	}{
		{"https://api.github.com", "https://api.github.com/user/repos?page=2", true},
		{"https://ghe.example/api/v3", "https://ghe.example/api/v3/user/repos?page=2", true},
		{"https://api.github.com", "https://evil.example/user/repos?page=2", false},
		{"https://api.github.com", "http://api.github.com/user/repos?page=2", false},
		{"https://API.GitHub.com", "https://api.github.com/x", true},
		{"not-a-url", "https://api.github.com/x", false},
		{"https://api.github.com", "://bad", false},
		{"https://api.github.com", "/relative-only", false},
		{"https://api.github.com", "", false},
		{"https://api.github.com", "https://api.github.com:443/user/repos?page=2", true},
		{"https://api.github.com:443", "https://api.github.com/user/repos?page=2", true},
		{"http://ghe.example", "http://ghe.example:80/api/v3/user/repos", true},
		{"https://api.github.com", "https://api.github.com:8443/user/repos", false},
		{"http://ghe.example", "http://ghe.example:8080/x", false},
		{"ftp://files.example:21", "ftp://files.example:21", true},
	}
	for _, tt := range tests {
		if got := sameAPIOrigin(tt.base, tt.target); got != tt.want {
			t.Errorf("sameAPIOrigin(%q, %q) = %v, want %v", tt.base, tt.target, got, tt.want)
		}
	}
}

func TestNextPageURLRejectsCrossOrigin(t *testing.T) {
	c := NewClient("tok")
	c.BaseURL = "https://api.github.com"

	next, err := c.nextPageURL(`<https://api.github.com/user/repos?page=2>; rel="next"`)
	if err != nil {
		t.Fatalf("same-origin: %v", err)
	}
	if next != "https://api.github.com/user/repos?page=2" {
		t.Fatalf("next = %q", next)
	}

	_, err = c.nextPageURL(`<https://evil.example/user/repos?page=2>; rel="next"`)
	if err == nil {
		t.Fatal("expected error for cross-origin Link")
	}

	rel, err := c.nextPageURL(`</user/repos?page=2>; rel="next"`)
	if err != nil {
		t.Fatalf("relative: %v", err)
	}
	if rel != "/user/repos?page=2" {
		t.Fatalf("relative next = %q", rel)
	}

	empty, err := c.nextPageURL("")
	if err != nil || empty != "" {
		t.Fatalf("empty Link: next=%q err=%v", empty, err)
	}
}

func TestShouldAuthorize(t *testing.T) {
	c := NewClient("")
	c.BaseURL = "https://api.github.com"
	if c.shouldAuthorize("/user/repos") {
		t.Fatal("empty token must not authorize")
	}
	c.Token = "tok"
	if !c.shouldAuthorize("/user/repos") {
		t.Fatal("relative path should authorize against BaseURL")
	}
	if !c.shouldAuthorize("https://api.github.com/user/repos") {
		t.Fatal("same-origin absolute should authorize")
	}
	if !c.shouldAuthorize("https://api.github.com:443/user/repos") {
		t.Fatal("same-origin absolute with default HTTPS port should authorize")
	}
	if c.shouldAuthorize("https://evil.example/x") {
		t.Fatal("off-origin absolute must not authorize")
	}
}

func TestJoinAPIPath(t *testing.T) {
	tests := []struct {
		base, path, want string
	}{
		{"https://ghe.example/api/v3", "/user/repos?page=2", "https://ghe.example/api/v3/user/repos?page=2"},
		{"https://ghe.example/api/v3", "/api/v3/user/repos?page=2", "https://ghe.example/api/v3/user/repos?page=2"},
		{"https://ghe.example/api/v3/", "/api/v3/user/repos?page=2", "https://ghe.example/api/v3/user/repos?page=2"},
		{"https://api.github.com", "/user/repos?page=2", "https://api.github.com/user/repos?page=2"},
		{"https://api.github.com", "user/repos", "https://api.github.comuser/repos"},
		{"not-a-url", "/user/repos", "not-a-url/user/repos"},
		{"https://ghe.example/api/v3", "/api/v3", "https://ghe.example/api/v3"},
	}
	for _, tt := range tests {
		if got := joinAPIPath(tt.base, tt.path); got != tt.want {
			t.Errorf("joinAPIPath(%q, %q) = %q, want %q", tt.base, tt.path, got, tt.want)
		}
	}
}

func TestPaginationRelativeLinkKeepsGHEPrefix(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", `</api/v3/user/repos?visibility=all&per_page=100&page=2>; rel="next"`)
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "full_name": "o/r1"}})
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 2, "full_name": "o/r2"}})
	}))
	t.Cleanup(srv.Close)

	c := NewClient("tok")
	c.BaseURL = srv.URL + "/api/v3"
	c.SetRetry(RetryConfig{})

	repos, err := c.ListRepos(true)
	if err != nil {
		t.Fatalf("ListRepos: %v paths=%v", err, paths)
	}
	if len(repos) != 2 {
		t.Fatalf("len(repos) = %d, want 2; paths=%v", len(repos), paths)
	}
	for _, p := range paths {
		if strings.Contains(p, "/api/v3/api/v3") {
			t.Fatalf("doubled GHE prefix in %q (all paths %v)", p, paths)
		}
		if !strings.HasPrefix(p, "/api/v3/") {
			t.Fatalf("path %q missing /api/v3 prefix; all=%v", p, paths)
		}
	}
}

func TestPaginationRelativeLinkWithoutPrefixKeepsGHEBase(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", `</user/repos?visibility=all&per_page=100&page=2>; rel="next"`)
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "full_name": "o/r1"}})
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 2, "full_name": "o/r2"}})
	}))
	t.Cleanup(srv.Close)

	c := NewClient("tok")
	c.BaseURL = srv.URL + "/api/v3"
	c.SetRetry(RetryConfig{})

	repos, err := c.ListRepos(true)
	if err != nil {
		t.Fatalf("ListRepos: %v paths=%v", err, paths)
	}
	if len(repos) != 2 {
		t.Fatalf("len(repos) = %d, want 2; paths=%v", len(repos), paths)
	}
	if len(paths) != 2 || paths[0] != "/api/v3/user/repos" || paths[1] != "/api/v3/user/repos" {
		t.Fatalf("paths = %v, want both /api/v3/user/repos", paths)
	}
}

func TestCheckRedirectAllowsSameOriginAndCapsHops(t *testing.T) {
	c := NewClient("tok")
	c.BaseURL = "https://api.github.com"

	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/user/repos?page=2", nil)
	if err != nil {
		t.Fatal(err)
	}
	via := []*http.Request{req}
	if err := c.checkRedirect(req, via); err != nil {
		t.Fatalf("same-origin redirect: %v", err)
	}

	c.BaseURL = ""
	if err := c.checkRedirect(req, via); err != nil {
		t.Fatalf("empty BaseURL should allow: %v", err)
	}

	c.BaseURL = "https://api.github.com"
	via10 := make([]*http.Request, 10)
	for i := range via10 {
		via10[i] = req
	}
	if err := c.checkRedirect(req, via10); err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Fatalf("hop cap error = %v", err)
	}
}

func TestStargazersRecentRejectsCrossOriginLink(t *testing.T) {
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("evil host must not be contacted")
	}))
	t.Cleanup(evil.Close)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/stargazers?page=2>; rel="next"`, evil.URL))
		_ = json.NewEncoder(w).Encode([]Star{{StarredAt: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}})
	}))
	t.Cleanup(srv.Close)

	c := NewClient("tok")
	c.BaseURL = srv.URL
	c.SetRetry(RetryConfig{})

	_, err := c.StargazersRecent("o/r", 0, time.Time{})
	if err == nil || !strings.Contains(err.Error(), "refusing pagination Link") {
		t.Fatalf("error = %v", err)
	}
}

func TestPaginationCrossOriginLinkDoesNotSendAuthorization(t *testing.T) {
	var mu sync.Mutex
	var evilHits int
	var evilAuth string

	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		evilHits++
		evilAuth = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 2, "full_name": "o/r2"}})
	}))
	t.Cleanup(evil.Close)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=2>; rel="next"`, evil.URL))
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "full_name": "o/r1"}})
	}))
	t.Cleanup(api.Close)

	token := "ghp_REPRO_DUMMY_TOKEN_NOT_REAL_0001"
	c := NewClient(token)
	c.BaseURL = api.URL
	c.SetRetry(RetryConfig{})

	_, err := c.ListRepos(false)
	if err == nil {
		t.Fatal("expected error refusing cross-origin pagination Link")
	}
	if !strings.Contains(err.Error(), "refusing pagination Link") {
		t.Fatalf("error = %v, want refusing pagination Link", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if evilHits != 0 {
		t.Fatalf("evil host was contacted %d times (auth=%q); Link must be rejected before doGet", evilHits, evilAuth)
	}
}

func TestPaginationSameOriginAbsoluteLinkKeepsAuth(t *testing.T) {
	var pages int
	var sawBearer bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages++
		if r.Header.Get("Authorization") == "Bearer tok" {
			sawBearer = true
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			next := fmt.Sprintf(`<%s/user/repos?page=2>; rel="next"`, "http://"+r.Host)
			w.Header().Set("Link", next)
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "full_name": "o/r1"}})
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 2, "full_name": "o/r2"}})
	}))
	t.Cleanup(srv.Close)

	c := NewClient("tok")
	c.BaseURL = srv.URL
	c.SetRetry(RetryConfig{})

	repos, err := c.ListRepos(false)
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("len(repos) = %d, want 2", len(repos))
	}
	if pages != 2 {
		t.Fatalf("pages = %d, want 2", pages)
	}
	if !sawBearer {
		t.Fatal("expected Authorization on same-origin absolute Link requests")
	}
}

func TestDoGetOmitsAuthorizationOffOrigin(t *testing.T) {
	var gotAuth string
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	t.Cleanup(evil.Close)

	c := NewClient("secret-token")
	c.BaseURL = "https://api.github.com"
	c.SetRetry(RetryConfig{})

	var dest map[string]any
	if err := c.getCtx(context.Background(), evil.URL+"/x", "application/vnd.github+json", &dest); err != nil {
		t.Fatalf("getCtx: %v", err)
	}
	if gotAuth != "" {
		t.Fatalf("Authorization = %q, want empty for off-origin absolute URL", gotAuth)
	}
}

func TestCheckRedirectRefusesCrossOrigin(t *testing.T) {
	var mu sync.Mutex
	var evilSeen bool
	var evilAuth string

	evilLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = evilLn.Close() })
	apiLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = apiLn.Close() })

	evilPort := evilLn.Addr().(*net.TCPAddr).Port
	apiPort := apiLn.Addr().(*net.TCPAddr).Port
	evilURL := fmt.Sprintf("http://evil.test.invalid:%d", evilPort)
	apiURL := fmt.Sprintf("http://api.test.invalid:%d", apiPort)

	go func() {
		_ = http.Serve(evilLn, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			evilSeen = true
			evilAuth = r.Header.Get("Authorization")
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		}))
	}()
	go func() {
		_ = http.Serve(apiLn, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, evilURL+"/stolen", http.StatusFound)
		}))
	}()

	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		switch host {
		case "api.test.invalid", "evil.test.invalid":
			addr = net.JoinHostPort("127.0.0.1", port)
		}
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	}

	c := NewClient("tok")
	c.BaseURL = apiURL
	c.HTTPClient.Transport = &http.Transport{DialContext: dial}

	req, err := http.NewRequest(http.MethodGet, apiURL+"/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := c.HTTPClient.Do(req)
	if err == nil {
		resp.Body.Close()
		t.Fatal("expected redirect refusal error")
	}
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		t.Fatalf("error type %T: %v", err, err)
	}
	if !strings.Contains(err.Error(), "refusing redirect outside API origin") {
		t.Fatalf("error = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if evilSeen {
		t.Fatalf("evil host was reached (auth=%q); CheckRedirect must block first", evilAuth)
	}
}
