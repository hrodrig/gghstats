package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hrodrig/gghstats/internal/github"
)

func TestValidateGitHubAPIBaseURL(t *testing.T) {
	t.Parallel()
	ok := []string{
		"https://api.github.com",
		"https://ghe.example.com/api/v3",
		"http://127.0.0.1:9",
		"http://localhost:8080",
		"http://[::1]:8080",
		"HTTP://127.0.0.1",
	}
	for _, raw := range ok {
		if err := validateGitHubAPIBaseURL(raw); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	bad := []string{
		"http://example.com",
		"http://192.0.2.1",
		"ftp://api.github.com",
		"api.github.com",
		"https://",
		"://missing-scheme",
	}
	for _, raw := range bad {
		if err := validateGitHubAPIBaseURL(raw); err == nil {
			t.Errorf("%s: expected error", raw)
		}
	}
}

func TestApplyOptionalGitHubBaseURL(t *testing.T) {
	c := github.NewClient("tok")
	t.Setenv("GGHSTATS_GITHUB_API_BASE_URL", "")
	if err := applyOptionalGitHubBaseURL(c); err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "https://api.github.com" {
		t.Fatalf("default BaseURL = %q", c.BaseURL)
	}

	t.Setenv("GGHSTATS_GITHUB_API_BASE_URL", " https://ghe.example.com/api/v3/ ")
	if err := applyOptionalGitHubBaseURL(c); err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "https://ghe.example.com/api/v3" {
		t.Fatalf("trimmed BaseURL = %q", c.BaseURL)
	}

	t.Setenv("GGHSTATS_GITHUB_API_BASE_URL", "http://example.com")
	if err := applyOptionalGitHubBaseURL(c); err == nil {
		t.Fatal("expected remote http base URL to be rejected")
	}
}

func TestRunFetchRejectsRemoteHTTPBaseURL(t *testing.T) {
	t.Setenv("GGHSTATS_GITHUB_API_BASE_URL", "http://example.com")
	err := runFetch([]string{"-repo", "o/r", "-token", "tok", "-db", filepath.Join(t.TempDir(), "fetch.db")})
	if err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("runFetch error = %v", err)
	}
}

func TestRunServeRejectsRemoteHTTPBaseURL(t *testing.T) {
	t.Setenv("GGHSTATS_GITHUB_TOKEN", "tok")
	t.Setenv("GGHSTATS_DB", filepath.Join(t.TempDir(), "serve.db"))
	t.Setenv("GGHSTATS_HOST", "127.0.0.1")
	t.Setenv("GGHSTATS_PORT", "0")
	t.Setenv("GGHSTATS_OPEN_BROWSER", "false")
	t.Setenv("GGHSTATS_SYNC_ON_STARTUP", "false")
	t.Setenv("GGHSTATS_ENABLE_COLLECTOR", "false")
	t.Setenv("GGHSTATS_GITHUB_API_BASE_URL", "http://example.com")
	err := runServe(nil)
	if err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("runServe error = %v", err)
	}
}
