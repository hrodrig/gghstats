package server

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsPageRequiresAPITokenAndIsRedacted(t *testing.T) {
	db := testStore(t)
	h := New(Config{
		Store:          db,
		APIToken:       "api-secret-must-not-render",
		DisableMetrics: true,
		Settings: SettingsSnapshot{
			RuntimeMode:           "Production",
			Host:                  "127.0.0.1",
			Port:                  "8080",
			DatabaseReady:         true,
			GithubTokenConfigured: true,
			APITokenConfigured:    true,
			FilterAll:             false,
			IncludePrivate:        false,
			ReportPrivate:         false,
			SyncInterval:          "1h0m0s",
			SyncOnStartup:         true,
			SyncWorkers:           4,
			BadgePublic:           true,
			MetricsEnabled:        true,
			RateLimitEnabled:      true,
			CompactNumbers:        false,
			DefaultLocale:         "en",
			EnabledLocales:        []string{"en", "es"},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
	authBody := w.Body.String()
	if strings.Contains(authBody, "api-secret-must-not-render") || !strings.Contains(authBody, "Enter admin token") {
		t.Fatal("unauthenticated settings gate should be safe and actionable")
	}
	if n := strings.Count(authBody, "Admin token required"); n != 1 {
		t.Fatalf("auth gate should show Admin token required once, got %d", n)
	}
	if !strings.Contains(authBody, "open the token dialog") {
		t.Fatal("auth gate should explain the CTA opens the token dialog")
	}

	req = httptest.NewRequest(http.MethodGet, "/settings", nil)
	req.Header.Set("x-api-token", "api-secret-must-not-render")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	for _, forbidden := range []string{"api-secret-must-not-render", "ghp_example_secret", `C:\secret\gghstats.db`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("settings page leaked %q", forbidden)
		}
	}
	for _, expected := range []string{"Settings and safety", "Read only", "Custom filter configured", "GitHub access"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("settings page missing %q", expected)
		}
	}
}

func TestSettingsBrowserSessionAllowsPageAndSafeUpdate(t *testing.T) {
	db := testStore(t)
	manager, err := NewSettingsManager("", EditableSettings{
		DefaultLocale: "en",
	}, []string{"en", "de"})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{
		Store:           db,
		APIToken:        "admin-secret",
		SettingsManager: manager,
		DefaultLocale:   "en",
		EnabledLocales:  []string{"en", "de"},
		DisableMetrics:  true,
	})

	sessionReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/session", nil)
	sessionReq.Header.Set("x-api-token", "admin-secret")
	sessionWriter := httptest.NewRecorder()
	h.ServeHTTP(sessionWriter, sessionReq)
	if sessionWriter.Code != http.StatusOK {
		t.Fatalf("session status = %d, want %d", sessionWriter.Code, http.StatusOK)
	}
	cookies := sessionWriter.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != settingsSessionCookieName {
		t.Fatalf("session cookies = %+v, want one settings session cookie", cookies)
	}
	if cookies[0].Value == "" || strings.Contains(cookies[0].Value, "admin-secret") || !cookies[0].HttpOnly {
		t.Fatalf("session cookie should be opaque and HttpOnly: %+v", cookies[0])
	}

	get := httptest.NewRequest(http.MethodGet, "/settings", nil)
	get.AddCookie(cookies[0])
	page := httptest.NewRecorder()
	h.ServeHTTP(page, get)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Settings and safety") {
		t.Fatalf("session-authenticated page status/body = %d/%q", page.Code, page.Body.String()[:min(120, len(page.Body.String()))])
	}

	post := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewBufferString(`{"compact_numbers":true}`))
	post.Header.Set("Content-Type", "application/json")
	post.AddCookie(cookies[0])
	updated := httptest.NewRecorder()
	h.ServeHTTP(updated, post)
	if updated.Code != http.StatusOK || !manager.Snapshot().CompactNumbers {
		t.Fatalf("session-authenticated update status/value = %d/%+v", updated.Code, manager.Snapshot())
	}
}

func TestWriteSettingsFileErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing", "settings.json")
	if err := writeSettingsFile(missing, []byte("{}\n")); err == nil {
		t.Fatal("expected error when the settings directory does not exist")
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "settings.json")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeSettingsFile(target, []byte("{}\n")); err == nil {
		t.Fatal("expected error when the destination is a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".settings-") {
			t.Fatalf("temp file left behind: %s", entry.Name())
		}
	}
}

func TestWriteSettingsFileOperationErrors(t *testing.T) {
	want := errors.New("settings write failed")
	tests := []struct {
		name string
		stub func()
	}{
		{
			name: "chmod failure",
			stub: func() {
				chmodSettingsFile = func(*os.File, os.FileMode) error { return want }
			},
		},
		{
			name: "write failure",
			stub: func() {
				writeSettingsBytes = func(*os.File, []byte) (int, error) { return 0, want }
			},
		},
		{
			name: "sync failure",
			stub: func() {
				syncSettingsFile = func(*os.File) error { return want }
			},
		},
		{
			name: "close failure",
			stub: func() {
				closeSettingsFile = func(f *os.File) error {
					_ = f.Close()
					return want
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origChmod := chmodSettingsFile
			origWrite := writeSettingsBytes
			origSync := syncSettingsFile
			origClose := closeSettingsFile
			t.Cleanup(func() {
				chmodSettingsFile = origChmod
				writeSettingsBytes = origWrite
				syncSettingsFile = origSync
				closeSettingsFile = origClose
			})
			tt.stub()

			dir := t.TempDir()
			target := filepath.Join(dir, "settings.json")
			if err := writeSettingsFile(target, []byte("{}\n")); !errors.Is(err, want) {
				t.Fatalf("err = %v, want %v", err, want)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatalf("destination should stay absent after %s, stat err=%v", tt.name, err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".settings-") {
					t.Fatalf("temp file left behind after %s: %s", tt.name, entry.Name())
				}
			}
		})
	}
}

func TestSettingsSaveIsAtomicAndPrivate(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	manager, err := NewSettingsManager(settingsPath, EditableSettings{DefaultLocale: "en"}, []string{"en", "de"})
	if err != nil {
		t.Fatal(err)
	}
	compact := true
	locale := "de"
	if _, err := manager.Update(SettingsUpdate{DefaultLocale: &locale, CompactNumbers: &compact}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 0600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".settings-") {
			t.Fatalf("temp file left behind: %s", entry.Name())
		}
	}
	reloaded, err := NewSettingsManager(settingsPath, EditableSettings{DefaultLocale: "en"}, []string{"en", "de"})
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Snapshot()
	if got.DefaultLocale != "de" || !got.CompactNumbers {
		t.Fatalf("reloaded = %+v", got)
	}
}

func TestSettingsUpdateRequiresAPITokenAndPersistsAllowlistedValues(t *testing.T) {
	db := testStore(t)
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	manager, err := NewSettingsManager(settingsPath, EditableSettings{
		DefaultLocale:  "en",
		CompactNumbers: false,
	}, []string{"en", "de"})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{
		Store:           db,
		APIToken:        "admin-secret",
		SettingsManager: manager,
		DefaultLocale:   "en",
		EnabledLocales:  []string{"en", "de"},
		DisableMetrics:  true,
	})

	post := func(token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("x-api-token", token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	if got := post("", `{"compact_numbers":true}`).Code; got != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want %d", got, http.StatusUnauthorized)
	}
	if got := post("admin-secret", `{"compact_numbers":true,"default_locale":"de"}`).Code; got != http.StatusOK {
		t.Fatalf("valid update status = %d, want %d", got, http.StatusOK)
	}
	values := manager.Snapshot()
	if !values.CompactNumbers || values.DefaultLocale != "de" {
		t.Fatalf("updated values = %+v", values)
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "admin-secret") || strings.Contains(string(raw), settingsPath) {
		t.Fatalf("settings file contains protected data: %s", raw)
	}
	if got := post("admin-secret", `{"database":"/secret/path"}`).Code; got != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want %d", got, http.StatusBadRequest)
	}
	if got := post("admin-secret", `{"default_locale":"bg"}`).Code; got != http.StatusBadRequest {
		t.Fatalf("disabled locale status = %d, want %d", got, http.StatusBadRequest)
	}
}

func TestSettingsUpdateAllowsSafePreferencesOnLoopbackWithoutToken(t *testing.T) {
	db := testStore(t)
	manager, err := NewSettingsManager(filepath.Join(t.TempDir(), "settings.json"), EditableSettings{
		DefaultLocale: "en",
	}, []string{"en", "de"})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{
		Store:             db,
		SettingsManager:   manager,
		LocalOnlySettings: true,
		DefaultLocale:     "en",
		EnabledLocales:    []string{"en", "de"},
		DisableMetrics:    true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewBufferString(`{"compact_numbers":true,"default_locale":"de"}`))
	req.Host = "localhost"
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("local update status = %d, want %d", w.Code, http.StatusOK)
	}
	values := manager.Snapshot()
	if !values.CompactNumbers || values.DefaultLocale != "de" {
		t.Fatalf("updated values = %+v", values)
	}
	get := httptest.NewRequest(http.MethodGet, "/settings?lang=en", nil)
	get.Host = "localhost"
	get.RemoteAddr = "[::1]:12345"
	page := httptest.NewRecorder()
	h.ServeHTTP(page, get)
	if page.Code != http.StatusOK {
		t.Fatalf("local settings page status = %d, want %d", page.Code, http.StatusOK)
	}
	body := page.Body.String()
	if !strings.Contains(body, "Local-only controls") || !strings.Contains(body, `data-local-only="true"`) {
		t.Fatal("local settings page should expose token-free safe controls")
	}
}

func TestSettingsUpdateIsUnavailableWithoutTokenOnNonLoopback(t *testing.T) {
	db := testStore(t)
	manager, err := NewSettingsManager("", EditableSettings{DefaultLocale: "en"}, []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{Store: db, SettingsManager: manager, DisableMetrics: true})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewBufferString(`{"compact_numbers":true}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unprotected remote update status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestSettingsUpdateDeniesLoopbackWhenForwardedHeadersPresent(t *testing.T) {
	db := testStore(t)
	manager, err := NewSettingsManager(filepath.Join(t.TempDir(), "settings.json"), EditableSettings{
		DefaultLocale: "en",
	}, []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{
		Store:             db,
		SettingsManager:   manager,
		LocalOnlySettings: true,
		DisableMetrics:    true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewBufferString(`{"compact_numbers":true}`))
	req.Host = "localhost"
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("loopback+XFF status = %d, want %d (local-only denied)", w.Code, http.StatusNotFound)
	}
}

func TestCompactNumbersUseLiveSettingsSnapshot(t *testing.T) {
	db := testStore(t)
	if err := db.UpsertRepo("a/b", "", 1500, 0, 0, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertClone("a/b", "2026-03-18", 1500, 1200); err != nil {
		t.Fatal(err)
	}
	manager, err := NewSettingsManager("", EditableSettings{
		DefaultLocale:  "en",
		CompactNumbers: false,
	}, []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{
		Store:           db,
		SettingsManager: manager,
		DisableMetrics:  true,
	})

	render := func() string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("index status = %d, want %d", w.Code, http.StatusOK)
		}
		return w.Body.String()
	}

	body := render()
	if !strings.Contains(body, `window.gghstatsNumberFormat = {"compact":false,"locale":"en"}`) {
		t.Fatal("initial page should use non-compact number formatting")
	}
	if !strings.Contains(body, ">1,500<") {
		t.Fatal("initial clone chart statistics should use grouped numbers")
	}

	compact := true
	if _, err := manager.Update(SettingsUpdate{CompactNumbers: &compact}); err != nil {
		t.Fatal(err)
	}
	body = render()
	if !strings.Contains(body, `window.gghstatsNumberFormat = {"compact":true,"locale":"en"}`) {
		t.Fatal("page should use the updated compact number setting without restart")
	}
	if !strings.Contains(body, ">1.5k<") {
		t.Fatal("updated clone chart statistics should use compact numbers")
	}
}

func TestSettingsRejectsNonLoopbackRequestsWhenLocalOnly(t *testing.T) {
	db := testStore(t)
	manager, err := NewSettingsManager("", EditableSettings{DefaultLocale: "en"}, []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{Store: db, SettingsManager: manager, LocalOnlySettings: true, DisableMetrics: true})

	get := httptest.NewRequest(http.MethodGet, "/settings", nil)
	get.Host = "localhost"
	get.RemoteAddr = "192.0.2.10:12345"
	getWriter := httptest.NewRecorder()
	h.ServeHTTP(getWriter, get)
	if getWriter.Code != http.StatusNotFound {
		t.Fatalf("non-loopback GET status = %d, want %d", getWriter.Code, http.StatusNotFound)
	}

	post := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewBufferString(`{"compact_numbers":true}`))
	post.Host = "localhost"
	post.RemoteAddr = "192.0.2.10:12345"
	post.Header.Set("Content-Type", "application/json")
	postWriter := httptest.NewRecorder()
	h.ServeHTTP(postWriter, post)
	if postWriter.Code != http.StatusNotFound {
		t.Fatalf("non-loopback POST status = %d, want %d", postWriter.Code, http.StatusNotFound)
	}
}

func TestSettingsMutationGuards(t *testing.T) {
	post := httptest.NewRequest(http.MethodPost, "/api/v1/settings", nil)
	if settingsMutationContentTypeOK(post) {
		t.Fatal("empty Content-Type should fail")
	}
	post.Header.Set("Content-Type", "application/json; charset=utf-8")
	if !settingsMutationContentTypeOK(post) {
		t.Fatal("json Content-Type should pass")
	}
	get := httptest.NewRequest(http.MethodGet, "/settings", nil)
	if !settingsMutationContentTypeOK(get) {
		t.Fatal("GET should skip Content-Type check")
	}

	cfg := Config{}
	post.Host = "localhost:8080"
	post.Header.Set("Origin", "https://evil.example")
	if settingsMutationOriginOK(cfg, post) {
		t.Fatal("mismatched Origin should fail")
	}
	post.Header.Set("Origin", "http://localhost:8080")
	if !settingsMutationOriginOK(cfg, post) {
		t.Fatal("matching Origin should pass")
	}
	post.Header.Del("Origin")
	if !settingsMutationOriginOK(cfg, post) {
		t.Fatal("empty Origin should pass")
	}
	post.Header.Set("Origin", ":::bad")
	if settingsMutationOriginOK(cfg, post) {
		t.Fatal("invalid Origin should fail")
	}
}

func TestLoopbackHostGuard(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := loopbackHostGuard(inner)
	okReq := httptest.NewRequest(http.MethodGet, "/", nil)
	okReq.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, okReq)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("loopback host status=%d", rec.Code)
	}
	bad := httptest.NewRequest(http.MethodGet, "/", nil)
	bad.Host = "evil.example"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, bad)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("evil host status=%d want 403", rec.Code)
	}
}
