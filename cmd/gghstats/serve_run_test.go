package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
