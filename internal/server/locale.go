package server

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/hrodrig/gghstats/internal/i18n"
)

const localeCookieMaxAge = 365 * 24 * 3600

type localeBinder struct {
	Locale string
	Lang   string
	T      func(string) string
	Tfmt   func(string, map[string]string) string
	Num    func(int) string
	// CSPNonce is the per-request CSP nonce for inline <script> tags.
	CSPNonce string
}

func newLocaleBinder(locale string, bundle *i18n.Bundle, compact bool) localeBinder {
	locale = i18n.NormalizeLocale(locale)
	return localeBinder{
		Locale: locale,
		Lang:   i18n.LangAttr(locale),
		T:      func(key string) string { return bundle.T(locale, key) },
		Tfmt:   func(key string, vars map[string]string) string { return bundle.Tfmt(locale, key, vars) },
		Num:    func(n int) string { return i18n.FormatCount(n, locale, compact) },
	}
}

type localeLink struct {
	Code   string
	Label  string
	URL    string
	Active bool
}

func localeFromRequest(r *http.Request, cfg Config) string {
	defaultLocale, _ := effectiveEditableSettings(cfg)
	return i18n.ResolveLocale(r, defaultLocale.DefaultLocale, cfg.EnabledLocales)
}

func maybeSetLocaleCookie(w http.ResponseWriter, r *http.Request, cfg Config) {
	if r.URL.Query().Get("lang") == "" {
		return
	}
	defaultSettings, _ := effectiveEditableSettings(cfg)
	loc := i18n.ResolveLocale(r, defaultSettings.DefaultLocale, cfg.EnabledLocales)
	// HttpOnly intentionally omitted: settings UI writes this cookie from JS
	// (web/static/app.js) after saving default_locale. Locale preference is not secret.
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- client must set cookie; see comment above
		Name:     i18n.CookieName,
		Value:    loc,
		Path:     "/",
		MaxAge:   localeCookieMaxAge,
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
	})
}

func buildLocaleLinks(r *http.Request, cfg Config, current string) []localeLink {
	labels := map[string]string{
		"en":    "English",
		"es":    "Español",
		"de":    "Deutsch",
		"fr":    "Français",
		"pt-br": "Português (Brasil)",
		"bg":    "Български",
		"ru":    "Русский",
	}
	var links []localeLink
	for _, code := range cfg.EnabledLocales {
		code = i18n.NormalizeLocale(code)
		label := labels[code]
		if label == "" {
			label = strings.ToUpper(code)
		}
		links = append(links, localeLink{
			Code:   code,
			Label:  label,
			URL:    localeSwitchURL(r, code),
			Active: code == current,
		})
	}
	return links
}

func localeSwitchURL(r *http.Request, lang string) string {
	q := r.URL.Query()
	q.Set("lang", lang)
	u := url.URL{Path: r.URL.Path, RawQuery: q.Encode()}
	return u.String()
}

func marshalJSI18n(bundle *i18n.Bundle, locale string) template.JS {
	raw, err := json.Marshal(jsI18nPayload(bundle, locale))
	if err != nil {
		return template.JS("{}")
	}
	return template.JS(raw) // #nosec G203 -- json.Marshal output embedded in a script context
}

func mergeLayoutLocale(r *http.Request, cfg Config, data layoutData) layoutData {
	loc := localeFromRequest(r, cfg)
	bundle := i18n.MustLoad()
	editable, _ := effectiveEditableSettings(cfg)
	lb := newLocaleBinder(loc, bundle, editable.CompactNumbers)
	lb.CSPNonce = cspNonceFromContext(r.Context())
	data.localeBinder = lb
	data.LocaleLinks = buildLocaleLinks(r, cfg, loc)
	data.JSI18n = marshalJSI18n(bundle, loc)
	data.JSNumberFormat = marshalJSNumberFormat(loc, editable.CompactNumbers)
	if data.PageID == "" && len(data.Breadcrumbs) == 0 {
		data.PageID = "index"
	}
	return data
}

func marshalJSNumberFormat(locale string, compact bool) template.JS {
	raw, err := json.Marshal(map[string]any{
		"locale":  i18n.NormalizeLocale(locale),
		"compact": compact,
	})
	if err != nil {
		return template.JS(`{"locale":"en","compact":false}`)
	}
	return template.JS(raw) // #nosec G203 -- json.Marshal output embedded in a script context
}

func bindPageLocale(r *http.Request, cfg Config) localeBinder {
	loc := localeFromRequest(r, cfg)
	editable, _ := effectiveEditableSettings(cfg)
	lb := newLocaleBinder(loc, i18n.MustLoad(), editable.CompactNumbers)
	lb.CSPNonce = cspNonceFromContext(r.Context())
	return lb
}

func jsI18nPayload(bundle *i18n.Bundle, locale string) map[string]string {
	keys := []string{
		"js.syncing_all",
		"js.syncing_repo",
		"js.sync_none_yet",
		"js.sync_last_failed",
		"js.sync_last_repo",
		"js.sync_last",
		"js.sync_failed",
		"js.sync_start_failed",
		"js.sync_already_running",
		"js.sync_ip_not_whitelisted",
		"js.sync_rate_limited",
		"js.sync_done",
		"js.token_required",
		"js.token_save_sync",
		"js.token_continue",
		"js.settings_saved",
		"js.settings_save_failed",
		"js.settings_invalid_token",
		"common.cancel",
		"common.close_modal",
		"common.theme_light",
		"common.theme_dark",
		"common.theme_midnight",
		"nav.collapse_nav",
		"nav.expand_nav",
		"chart.legend_unique",
		"chart.legend_count",
		"chart.legend_clones_count",
		"repo.embed_copied",
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		out[k] = bundle.T(locale, k)
	}
	return out
}
