package cookieconsent_test

import (
	"encoding/json"
	"html/template"
	"reflect"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	settings "github.com/jeffersongoncalves/laravel-go-settings"

	cookieconsent "github.com/jeffersongoncalves/laravel-go-cookie-consent"
)

func blocking() cookieconsent.Settings {
	s := settings.Defaults[cookieconsent.Settings]()
	s.BlockScripts = true
	return s
}

func contains(t *testing.T, html template.HTML, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(string(html), want) {
			t.Errorf("missing %q in\n%s", want, html)
		}
	}
}

func lacks(t *testing.T, html template.HTML, unwanted ...string) {
	t.Helper()
	for _, unwant := range unwanted {
		if strings.Contains(string(html), unwant) {
			t.Errorf("unexpected %q in\n%s", unwant, html)
		}
	}
}

func TestHoldsScriptsByCategory(t *testing.T) {
	if got := settings.Defaults[cookieconsent.Settings]().ScriptAttributes("gtag"); got != "" {
		t.Fatalf("off: %q", got)
	}
	s := blocking()
	if got := s.ScriptAttributes("pixel"); got != ` type="text/plain" data-category="marketing"` {
		t.Fatalf("pixel: %q", got)
	}
	if got := s.ScriptAttributes("plausible"); got != "" {
		t.Fatalf("plausible: %q", got)
	}
	if got := s.Hold("crisp", `<script src="x.js"></script>`); got != `<script type="text/plain" data-category="functionality" src="x.js"></script>` {
		t.Fatalf("Hold: %q", got)
	}

	s.ConsentMode = true
	if got := s.ScriptAttributes("gtag"); got != "" {
		t.Fatalf("consent mode drives Google tags: %q", got)
	}
	s.ScriptCategories["hotjar"] = "marketing"
	s.ScriptCategories["clarity"] = ""
	if s.Category("hotjar") != "marketing" || s.Category("clarity") != "" {
		t.Fatalf("hotjar = %q, clarity = %q", s.Category("hotjar"), s.Category("clarity"))
	}

	if got := s.CategoriesInUse(nil); !reflect.DeepEqual(got, []string{"analytics", "marketing"}) {
		t.Fatalf("none installed: %v", got)
	}
	if got := s.CategoriesInUse([]string{"crisp", "plausible"}); !reflect.DeepEqual(got, []string{"functionality"}) {
		t.Fatalf("crisp: %v", got)
	}
}

func TestDecodesThePHPRows(t *testing.T) {
	data, err := json.Marshal(settings.Defaults[cookieconsent.Settings]())
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(data, &row); err != nil {
		t.Fatal(err)
	}
	if row["type"] != "info" || row["kind"] != nil {
		t.Fatalf("type = %v, kind = %v", row["type"], row["kind"])
	}
	row["type"], row["content_header"] = "opt-in", "Hi"
	data, _ = json.Marshal(row)
	var s cookieconsent.Settings
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	if s.Kind != "opt-in" || s.ContentHeader == nil || *s.ContentHeader != "Hi" {
		t.Fatalf("Settings = %+v", s)
	}
}

func TestRendersTheBannerMode(t *testing.T) {
	s := blocking()
	href := "/privacy"
	s.ConsentMode, s.ContentHref = true, &href

	head := cookieconsent.Head(s, "n")
	contains(t, head, "cookieconsent.min.css", `<script nonce="n">`, "window.cookieConsentMode('default');", `})("info", "banner", false);`)

	page := cookieconsent.Page{
		Ledgers:   []cookieconsent.Ledger{{URL: "/lgpd-consent", Key: "lgpd_consent_pending", Kind: "consent", Cookie: "lgpd_consent_id"}},
		CSRFToken: "tok",
	}
	html := cookieconsent.Body(s, page, "")
	if !strings.HasPrefix(string(html), `<script src="https://cdn.jsdelivr.net/npm/cookieconsent@3/build/cookieconsent.min.js"`) {
		t.Fatalf("unexpected start:\n%s", html)
	}
	contains(t, html,
		"window.cookieConsentActivate = function",
		`var privacyLedgers = [{"url":"/lgpd-consent","key":"lgpd_consent_pending","kind":"consent","rights":[]}]`,
		`headers['X-CSRF-TOKEN'] = "tok";`,
		`"header":"Cookies used on the website!"`,
		`"showLink":true`,
		"window.cookieConsentMode('update', status);",
		"window.cookieconsent.initialise(cookieConsentConfig);",
	)
	lacks(t, html, "CookieConsent.run")
}

func TestRendersTheCategoriesMode(t *testing.T) {
	s := blocking()
	message := "We <3 cookies"
	s.Mode, s.Kind, s.Position, s.ContentMessage = "categories", "opt-in", "bottom", &message
	page := cookieconsent.Page{Installed: []string{"gtag", "crisp"}}

	contains(t, cookieconsent.Head(s, ""), "vanilla-cookieconsent@3.1.0/dist/cookieconsent.css")
	html := cookieconsent.Body(s, page, "")
	contains(t, html,
		"cookieconsent.umd.js",
		`var categories = ["analytics","functionality"];`,
		`"mode":"opt-in"`,
		`"position":"bottom center"`,
		// escaped for HTML (the modal renders it as markup), then for the script
		"lt;3 cookies",
		`"linkedCategory":"necessary"`,
		"window.CookieConsent.run(config);",
		"if (!window.CookieConsent.validConsent()) window.cookieConsentActivate(initial);",
	)
	lacks(t, html, "We <3", "privacyLedgers")
}

func TestRendersThePolicyTable(t *testing.T) {
	s := settings.Defaults[cookieconsent.Settings]()
	s.Mode = "categories"
	policy := cookieconsent.DefaultPolicy()
	policy.Cookies = []cookieconsent.CookieRow{{Name: "theme", Provider: "Acme", Purpose: "Remembers the theme.", Lifetime: "session", Category: "functionality"}}

	html := cookieconsent.PolicyTable(s, cookieconsent.Page{Installed: []string{"matomo", "plausible"}}, policy)
	contains(t, html,
		"<td><code>laravel_session</code></td>",
		"<td>2 hours</td>",
		"<td><code>cc_cookie</code></td>",
		"<td><code>_pk_id.&lt;site-id&gt;</code></td>",
		"<td>1 year 1 month</td>",
		"<h3>Functionality</h3>",
		"<td>Session</td>",
		`data-cc="show-preferencesModal"`,
	)
	lacks(t, html, "<h3>Marketing</h3>")

	for value, want := range map[string]string{"2 years": "2 years", "1 day": "1 day", "90 minutes": "1 hour 30 minutes", "forever": "forever"} {
		if got := cookieconsent.Humanize(value, "Session"); got != want {
			t.Errorf("Humanize(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestReadsTheStoredSettings(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{settings.New()},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
	ctx := client.Context()

	s := blocking()
	s.ScriptCategories["hotjar"] = "marketing"
	if err := settings.Save(ctx, s); err != nil {
		t.Fatal(err)
	}
	got, err := settings.Get[cookieconsent.Settings](ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("Get = %+v, want %+v", got, s)
	}
}
