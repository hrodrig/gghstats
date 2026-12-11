package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hrodrig/gghstats/internal/github"
	"github.com/hrodrig/gghstats/internal/store"
	"github.com/hrodrig/gghstats/internal/sync"
)

func TestRunServeBuildsHandlerBeforeListenFailure(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer api.Close()

	t.Setenv("GGHSTATS_GITHUB_TOKEN", "tok")
	t.Setenv("GGHSTATS_GITHUB_API_BASE_URL", api.URL)
	t.Setenv("GGHSTATS_DB", filepath.Join(t.TempDir(), "serve.db"))
	t.Setenv("GGHSTATS_HOST", "127.0.0.1")
	t.Setenv("GGHSTATS_PORT", port)
	t.Setenv("GGHSTATS_HEAD_HTML", "<meta name=\"gghstats-test\" content=\"1\">")
	t.Setenv("GGHSTATS_OPEN_BROWSER", "false")
	t.Setenv("GGHSTATS_SYNC_ON_STARTUP", "false")
	t.Setenv("GGHSTATS_ENABLE_COLLECTOR", "false")

	err = runServe([]string{"--port", port})
	if err == nil {
		t.Fatal("expected listen failure on an occupied port")
	}
}

func TestRunServeDemoListenFailureDoesNotPanic(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)

	t.Setenv("GGHSTATS_GITHUB_TOKEN", "")
	t.Setenv("GGHSTATS_DB", filepath.Join(t.TempDir(), "serve.db"))
	t.Setenv("GGHSTATS_HOST", "127.0.0.1")
	t.Setenv("GGHSTATS_PORT", port)
	t.Setenv("GGHSTATS_OPEN_BROWSER", "false")
	t.Setenv("GGHSTATS_ENABLE_COLLECTOR", "false")

	err = runServe([]string{"--demo", "--port", port})
	if err == nil {
		t.Fatal("expected listen failure on an occupied port")
	}
}

func TestWaitSyncCoordinatorNilAndIdle(t *testing.T) {
	waitSyncCoordinator(nil)
	waitSyncCoordinator(sync.NewCoordinator(nil, nil, sync.Options{}))
}

func TestWaitSyncCoordinatorWarnsWhenSyncStaysRunning(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		if r.URL.Path == "/user/repos" {
			_ = json.NewEncoder(w).Encode([]github.Repo{})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	defer close(release)

	db, err := store.Open(filepath.Join(t.TempDir(), "wait.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	client := github.NewClient("tok")
	client.BaseURL = srv.URL
	coord := sync.NewCoordinator(client, db, sync.Options{Filter: "*"})
	if err := coord.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !coord.Status().Running {
		time.Sleep(10 * time.Millisecond)
	}
	if !coord.Status().Running {
		t.Fatal("expected sync to stay running while the GitHub stub is blocked")
	}
	waitSyncCoordinator(coord)
}

func TestRunServeLogsConfiguredAlerts(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer api.Close()
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	t.Setenv("GGHSTATS_GITHUB_TOKEN", "tok")
	t.Setenv("GGHSTATS_GITHUB_API_BASE_URL", api.URL)
	t.Setenv("GGHSTATS_DB", filepath.Join(t.TempDir(), "serve-alerts.db"))
	t.Setenv("GGHSTATS_HOST", "127.0.0.1")
	t.Setenv("GGHSTATS_PORT", port)
	t.Setenv("GGHSTATS_OPEN_BROWSER", "false")
	t.Setenv("GGHSTATS_SYNC_ON_STARTUP", "false")
	t.Setenv("GGHSTATS_ENABLE_COLLECTOR", "false")
	t.Setenv("GGHSTATS_ALERTS_ENABLED", "true")
	t.Setenv("GGHSTATS_ALERT_SINKS", `[{"type":"webhook","url":"`+hook.URL+`"}]`)
	t.Setenv("GGHSTATS_ALERT_RULES", `[{"repo":"a/b","metric":"views","window":"7d","op":"gte","value":1}]`)

	err = runServe([]string{"--port", port})
	if err == nil {
		t.Fatal("expected listen failure on an occupied port")
	}
}

func TestRunServeMissingToken(t *testing.T) {
	t.Setenv("GGHSTATS_GITHUB_TOKEN", "")
	if err := runServe(nil); err == nil {
		t.Fatal("expected error when GGHSTATS_GITHUB_TOKEN is empty")
	}
}

func TestRunServeHelp(t *testing.T) {
	t.Setenv("GGHSTATS_GITHUB_TOKEN", "")
	if err := runServe([]string{"-h"}); err != nil {
		t.Fatalf("help: %v", err)
	}
	if err := runServe([]string{"--help"}); err != nil {
		t.Fatalf("--help: %v", err)
	}
}

func TestRunServeUnknownFlag(t *testing.T) {
	t.Setenv("GGHSTATS_GITHUB_TOKEN", "tok")
	err := runServe([]string{"-undefined"})
	if err == nil {
		t.Fatal("expected flag parse error")
	}
}

func TestRunServeOpenDatabaseFails(t *testing.T) {
	root := t.TempDir()
	dbDir := filepath.Join(root, "dbdir")
	if err := os.Mkdir(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GGHSTATS_GITHUB_TOKEN", "tok")
	t.Setenv("GGHSTATS_DB", dbDir)
	err := runServe(nil)
	if err == nil {
		t.Fatal("expected database open error")
	}
	if !strings.Contains(err.Error(), "database") {
		t.Fatalf("unexpected error: %v", err)
	}
}
