// Package cookieconsent renders a cookie consent banner for Laravel for Go, configured from the
// database: a simple allow/deny banner (cookieconsent) or per-category preferences
// (vanilla-cookieconsent), Google Consent Mode v2, script blocking per category, Global Privacy
// Control, privacy ledger recording and a cookie policy table.
package cookieconsent

import (
	"encoding/json"
	"fmt"
	"html/template"
	"slices"
	"strconv"
	"strings"
)

// Categories are the cookie categories a script can wait for.
var Categories = []string{"analytics", "marketing", "functionality"}

// Google tags already follow the banner through Consent Mode when it is on.
var consentModeAware = []string{"gtag", "gtm"}

// Cookie is a cookie a script sets.
type Cookie struct {
	Name string
	// Lifetime is like "2 years", "30 minutes" or "session".
	Lifetime string
	// Purpose is a key of Texts.Purposes.
	Purpose string
}

// Script is a script of the jeffersongoncalves analytics/chat modules.
type Script struct {
	ID       string
	Provider string
	// Category is "" when the script sets no cookies: never blocked by default.
	Category string
	Cookies  []Cookie
}

// Catalog lists the scripts of the analytics and chat modules, with their category and cookies.
var Catalog = []Script{
	{"gtag", "Google Analytics", "analytics", []Cookie{{"_ga", "2 years", "visitors"}, {"_ga_<container-id>", "2 years", "visitors"}}},
	{"gtm", "Google Tag Manager", "marketing", nil},
	{"pixel", "Meta Pixel", "marketing", []Cookie{{"_fbp", "3 months", "ads"}}},
	{"clarity", "Microsoft Clarity", "analytics", []Cookie{{"_clck", "1 year", "recordings"}, {"_clsk", "1 day", "recordings"}, {"CLID", "1 year", "recordings"}}},
	{"hotjar", "Hotjar", "analytics", []Cookie{{"_hjSessionUser_<site-id>", "1 year", "recordings"}, {"_hjSession_<site-id>", "30 minutes", "recordings"}}},
	{"mixpanel", "Mixpanel", "analytics", []Cookie{{"mp_<token>_mixpanel", "1 year", "product"}}},
	{"amplitude", "Amplitude", "analytics", []Cookie{{"AMP_<api-key>", "1 year", "product"}}},
	{"matomo", "Matomo", "analytics", []Cookie{{"_pk_id.<site-id>", "13 months", "visitors"}, {"_pk_ses.<site-id>", "30 minutes", "visitors"}}},
	{"crisp", "Crisp", "functionality", []Cookie{{"crisp-client/session/<website-id>", "6 months", "chat"}}},
	{"tawk-to", "Tawk.to", "functionality", []Cookie{{"__tawkuuid", "6 months", "chat"}, {"TawkConnectionTime", "session", "chat"}}},
	{"plausible", "Plausible", "", nil},
	{"fathom", "Fathom", "", nil},
	{"simple-analytics", "Simple Analytics", "", nil},
	{"pirsch", "Pirsch", "", nil},
	{"cloudflare-web-analytics", "Cloudflare Web Analytics", "", nil},
	{"goatcounter", "GoatCounter", "", nil},
	{"umami", "Umami", "", nil},
}

// Settings is the cookie_consent settings group, in the same rows as the PHP package.
type Settings struct {
	CSSURL string `json:"css_url"`
	JSURL  string `json:"js_url"`
	// The text fields are nil by default: nil renders the [Texts] value.
	ContentHeader  *string `json:"content_header"`
	ContentMessage *string `json:"content_message"`
	ContentDismiss *string `json:"content_dismiss"`
	ContentAllow   *string `json:"content_allow"`
	ContentDeny    *string `json:"content_deny"`
	ContentLink    *string `json:"content_link"`
	// ContentHref nil hides the "learn more" link.
	ContentHref         *string `json:"content_href"`
	ContentClose        string  `json:"content_close"`
	ContentTarget       string  `json:"content_target"`
	ContentPolicy       *string `json:"content_policy"`
	PopupBackground     string  `json:"popup_background"`
	PopupText           string  `json:"popup_text"`
	PopupLink           string  `json:"popup_link"`
	ButtonBackground    string  `json:"button_background"`
	ButtonBorder        string  `json:"button_border"`
	ButtonText          string  `json:"button_text"`
	HighlightBackground string  `json:"highlight_background"`
	HighlightBorder     string  `json:"highlight_border"`
	HighlightText       string  `json:"highlight_text"`
	Position            string  `json:"position"`
	Theme               string  `json:"theme"`
	// Kind is the cookieconsent compliance type (the type column): info, opt-in or opt-out.
	Kind string `json:"type"`
	// ConsentMode pushes Google Consent Mode v2 signals (default + update) to the dataLayer.
	ConsentMode bool `json:"consent_mode"`
	// Mode is banner (one allow/deny choice) or categories (a choice per cookie category).
	Mode string `json:"mode"`
	// BlockScripts holds the analytics/chat scripts until their category is allowed.
	BlockScripts bool `json:"block_scripts"`
	// ScriptCategories overrides the category per script id: analytics, marketing,
	// functionality, or "" to never block it.
	ScriptCategories map[string]string `json:"script_categories"`
	// HonorGPC treats a Global Privacy Control signal as a refusal of the marketing category.
	HonorGPC          bool   `json:"honor_gpc"`
	PreferencesCSSURL string `json:"preferences_css_url"`
	PreferencesJSURL  string `json:"preferences_js_url"`
}

// Group is the settings group, shared with the PHP package.
func (Settings) Group() string { return "cookie_consent" }

// Defaults are the PHP settings migration's values.
func (Settings) Defaults() Settings {
	return Settings{
		CSSURL:              "https://cdn.jsdelivr.net/npm/cookieconsent@3/build/cookieconsent.min.css",
		JSURL:               "https://cdn.jsdelivr.net/npm/cookieconsent@3/build/cookieconsent.min.js",
		ContentClose:        "&#x274c;",
		ContentTarget:       "_blank",
		PopupBackground:     "#696969",
		PopupText:           "#FFFFFF",
		PopupLink:           "#FFFFFF",
		ButtonBackground:    "transparent",
		ButtonBorder:        "#f8e71c",
		ButtonText:          "#f8e71c",
		HighlightBackground: "#f8e71c",
		HighlightBorder:     "#f8e71c",
		HighlightText:       "#000000",
		Position:            "bottom-left",
		Theme:               "block",
		Kind:                "info",
		Mode:                "banner",
		ScriptCategories:    map[string]string{},
		PreferencesCSSURL:   "https://cdn.jsdelivr.net/npm/vanilla-cookieconsent@3.1.0/dist/cookieconsent.css",
		PreferencesJSURL:    "https://cdn.jsdelivr.net/npm/vanilla-cookieconsent@3.1.0/dist/cookieconsent.umd.js",
	}
}

func (s Settings) categoriesMode() bool { return s.Mode == "categories" }

// Assigned returns the category of a script regardless of blocking: the override first, then
// the catalog. "" = none.
func (s Settings) Assigned(id string) string {
	if category, ok := s.ScriptCategories[id]; ok {
		if slices.Contains(Categories, category) {
			return category
		}
		return ""
	}
	for _, script := range Catalog {
		if script.ID == id {
			return script.Category
		}
	}
	return ""
}

// Category returns the category a script waits for, or "" when it runs right away.
func (s Settings) Category(id string) string {
	if !s.BlockScripts || (s.ConsentMode && slices.Contains(consentModeAware, id)) {
		return ""
	}
	return s.Assigned(id)
}

// ScriptAttributes returns ` type="text/plain" data-category="…"` for a held script, "" otherwise.
func (s Settings) ScriptAttributes(id string) string {
	category := s.Category(id)
	if category == "" {
		return ""
	}
	return ` type="text/plain" data-category="` + e(category) + `"`
}

// Hold keeps the <script> tags of a tag module's HTML until its category is allowed
// (s.Hold("crisp", chat)).
func (s Settings) Hold(id string, html template.HTML) template.HTML {
	attributes := s.ScriptAttributes(id)
	if attributes == "" {
		return html
	}
	return template.HTML(strings.ReplaceAll(string(html), "<script", "<script"+attributes))
}

// CategoriesInUse returns the categories offered in the preferences modal: those of the
// installed scripts, or analytics and marketing when none is installed.
func (s Settings) CategoriesInUse(installed []string) []string {
	var used []string
	for _, id := range installed {
		if category := s.Assigned(id); category != "" {
			used = append(used, category)
		}
	}
	out := []string{}
	for _, category := range Categories {
		if (len(used) == 0 && category != "functionality") || slices.Contains(used, category) {
			out = append(out, category)
		}
	}
	return out
}

// CategoryText is the title and description of a cookie category.
type CategoryText struct {
	Title, Description string
}

// Texts is the interface text. [DefaultTexts] is English; build your own for other locales.
type Texts struct {
	Header, Message, Dismiss, Allow, Deny, Link, Policy, Manage string
	PreferencesTitle, Save, Close                               string
	// Categories has one entry per category, necessary included.
	Categories map[string]CategoryText
	Columns    [4]string
	Session    string
	ThisSite   string
	Change     string
	// Purposes are keyed as in [Cookie.Purpose], plus session, xsrf, consent and ledger.
	Purposes map[string]string
}

// DefaultTexts returns the English texts.
func DefaultTexts() Texts {
	return Texts{
		Header:           "Cookies used on the website!",
		Message:          "This website uses cookies to ensure you get the best experience on our website.",
		Dismiss:          "Got it!",
		Allow:            "Allow cookies",
		Deny:             "Decline",
		Link:             "Learn more",
		Policy:           "Cookie Policy",
		Manage:           "Manage preferences",
		PreferencesTitle: "Cookie preferences",
		Save:             "Save preferences",
		Close:            "Close",
		Categories: map[string]CategoryText{
			"necessary":     {"Strictly necessary", "These cookies keep the site working (sign-in, security, your cookie choices) and can't be turned off."},
			"analytics":     {"Analytics", "These cookies measure how visitors use the site so we can improve it."},
			"marketing":     {"Marketing", "These cookies measure ads and build advertising audiences, sometimes shared with ad partners."},
			"functionality": {"Functionality", "These cookies enable extra features, such as the live chat."},
		},
		Columns:  [4]string{"Cookie", "Provider", "Purpose", "Lifetime"},
		Session:  "Session",
		ThisSite: "This website",
		Change:   "Change cookie preferences",
		Purposes: map[string]string{
			"session":    "Keeps your session, such as staying signed in.",
			"xsrf":       "Protects forms against cross-site request forgery.",
			"consent":    "Remembers your cookie choices.",
			"ledger":     "Links your privacy choices to this browser.",
			"visitors":   "Tells visitors apart to measure how the site is used.",
			"ads":        "Measures ad conversions and builds advertising audiences.",
			"recordings": "Records how visitors use pages (heatmaps and session replays).",
			"product":    "Measures how each visitor uses the product.",
			"chat":       "Keeps your chat conversation.",
		},
	}
}

func (t Texts) category(category string) CategoryText {
	if text, ok := t.Categories[category]; ok {
		return text
	}
	return CategoryText{Title: category}
}

func (t Texts) purpose(key string) string {
	if purpose, ok := t.Purposes[key]; ok {
		return purpose
	}
	return key
}

// Ledger is a privacy ledger endpoint each choice is recorded to (laravel-lgpd-consent and friends).
type Ledger struct {
	// URL is the POST URL, e.g. /lgpd-consent.
	URL string `json:"url"`
	// Key is the localStorage key of the pending choice, e.g. lgpd_consent_pending.
	Key string `json:"key"`
	// Kind is consent or opt_out.
	Kind string `json:"kind"`
	// Rights are the opt-out rights, e.g. sale_sharing.
	Rights []string `json:"rights"`
	// Cookie is the ledger's own cookie, listed in the policy (e.g. lgpd_consent_id).
	Cookie string `json:"-"`
}

// Page is what the page renders with.
type Page struct {
	// Installed are the ids of the [Catalog] scripts the app uses.
	Installed []string
	Ledgers   []Ledger
	// CSRFToken is the fallback token when there is no XSRF-TOKEN cookie. "" = none.
	CSRFToken string
	// Texts nil = [DefaultTexts].
	Texts *Texts
}

func (p Page) texts() Texts {
	if p.Texts != nil {
		return *p.Texts
	}
	return DefaultTexts()
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;")

func e(text string) string { return escaper.Replace(text) }

// js returns value as JSON safe inside a <script>, like Laravel's Js::from.
func js(value any) string {
	var b strings.Builder
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	var out strings.Builder
	for _, r := range strings.TrimSuffix(b.String(), "\n") {
		if strings.ContainsRune("<>&'", r) {
			fmt.Fprintf(&out, `\u%04X`, r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func nonceAttribute(nonce string) string {
	if nonce == "" {
		return ""
	}
	return ` nonce="` + e(nonce) + `"`
}

func state(s Settings) string {
	return strings.NewReplacer(
		"__CATEGORIES__", js(Categories),
		"__ARGS__", js(s.Kind)+", "+js(s.Mode)+", "+js(s.HonorGPC),
	).Replace(stateJS)
}

func or(value *string, fallback string) string {
	if value != nil {
		return *value
	}
	return fallback
}

// Head returns the <head> part: the stylesheet, and the Consent Mode v2 defaults (before any
// Google tag). nonce "" = no nonce.
func Head(s Settings, nonce string) template.HTML {
	css := s.CSSURL
	if s.categoriesMode() {
		css = s.PreferencesCSSURL
	}
	html := `<link rel="stylesheet" type="text/css" href="` + e(css) + `"/>` + "\n"
	if s.ConsentMode {
		html += "<script" + nonceAttribute(nonce) + ">\n    window.dataLayer = window.dataLayer || [];\n    function gtag(){dataLayer.push(arguments);}\n" +
			state(s) + consentModeJS + "</script>\n"
	}
	return template.HTML(html)
}

// Body returns the end-of-<body> part: the banner library and its configuration.
func Body(s Settings, page Page, nonce string) template.HTML {
	categoriesMode := s.categoriesMode()
	ledgers := len(page.Ledgers) > 0
	texts := page.texts()
	header := or(s.ContentHeader, texts.Header)
	message := or(s.ContentMessage, texts.Message)
	allow := or(s.ContentAllow, texts.Allow)
	deny := or(s.ContentDeny, texts.Deny)
	link := or(s.ContentLink, texts.Link)

	attribute := nonceAttribute(nonce)
	src := s.JSURL
	if categoriesMode {
		src = s.PreferencesJSURL
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<script%s src=\"%s\"\n        data-cfasync=\"false\"></script>\n<script%s>\n", attribute, e(src), attribute)
	if s.BlockScripts || categoriesMode || ledgers {
		out.WriteString(state(s))
	}
	if s.BlockScripts {
		out.WriteString(activateJS)
	}
	if ledgers {
		list := make([]Ledger, len(page.Ledgers))
		for i, ledger := range page.Ledgers {
			if ledger.Rights == nil {
				ledger.Rights = []string{}
			}
			list[i] = ledger
		}
		var csrf any // null without a token
		if page.CSRFToken != "" {
			csrf = page.CSRFToken
		}
		out.WriteString(strings.NewReplacer("__LEDGERS__", js(list), "__CSRF__", js(csrf)).Replace(ledgersJS))
	}

	if categoriesMode {
		categories := s.CategoriesInUse(page.Installed)
		position := strings.ReplaceAll(s.Position, "-", " ")
		switch s.Position {
		case "top":
			position = "top center"
		case "bottom":
			position = "bottom center"
		}
		description := e(message)
		if s.ContentHref != nil {
			description += fmt.Sprintf(` <a href="%s" target="%s" rel="noopener noreferrer nofollow">%s</a>`, e(*s.ContentHref), e(s.ContentTarget), e(link))
		}
		var sections []map[string]string
		for _, category := range append([]string{"necessary"}, categories...) {
			text := texts.category(category)
			sections = append(sections, map[string]string{"title": text.Title, "description": text.Description, "linkedCategory": category})
		}
		mode := "opt-out"
		if s.Kind == "opt-in" {
			mode = "opt-in"
		}
		config := map[string]any{
			"mode":             mode,
			"manageScriptTags": false,
			"guiOptions": map[string]any{
				"consentModal":     map[string]any{"layout": "box", "position": position},
				"preferencesModal": map[string]any{"layout": "box"},
			},
			"language": map[string]any{
				"default": "app",
				"translations": map[string]any{"app": map[string]any{
					"consentModal": map[string]any{
						"title":              header,
						"description":        description,
						"acceptAllBtn":       allow,
						"acceptNecessaryBtn": deny,
						"showPreferencesBtn": texts.Manage,
					},
					"preferencesModal": map[string]any{
						"title":              texts.PreferencesTitle,
						"acceptAllBtn":       allow,
						"acceptNecessaryBtn": deny,
						"savePreferencesBtn": texts.Save,
						"closeIconLabel":     texts.Close,
						"sections":           sections,
					},
				}},
			},
		}
		out.WriteString("    (function () {\n")
		fmt.Fprintf(&out, "        var categories = %s;\n\n", js(categories))
		out.WriteString("        function apply(accepted, record) {\n            var state = window.cookieConsentState(accepted);\n")
		if s.BlockScripts {
			out.WriteString("            window.cookieConsentActivate(state);\n")
		}
		if s.ConsentMode {
			out.WriteString("            window.cookieConsentMode('update', accepted);\n")
		}
		if ledgers {
			out.WriteString("            if (record) {\n                var choice = {};\n                categories.forEach(function (category) { choice[category] = state[category]; });\n                privacyLedgers.forEach(function (ledger) { ledger.choose(JSON.stringify(choice)); });\n            }\n")
		}
		out.WriteString("        }\n\n")
		fmt.Fprintf(&out, "        var optIn = %s === 'opt-in', initial = window.cookieConsentState(optIn ? [] : undefined);\n", js(s.Kind))
		fmt.Fprintf(&out, "        var config = %s;\n", js(config))
		out.WriteString("        config.categories = {necessary: {enabled: true, readOnly: true}};\n" +
			"        categories.forEach(function (category) { config.categories[category] = {enabled: initial[category]}; });\n" +
			"        // Every page load with a saved choice, and the first choice.\n" +
			"        config.onConsent = function (event) { apply(event.cookie.categories, false); };\n" +
			"        config.onFirstConsent = function (event) { apply(event.cookie.categories, true); };\n" +
			"        config.onChange = function (event) { apply(event.cookie.categories, true); };\n\n" +
			"        window.CookieConsent.run(config);\n")
		if s.BlockScripts {
			out.WriteString("        // No choice yet: opt-out runs the allowed categories right away.\n        if (!window.CookieConsent.validConsent()) window.cookieConsentActivate(initial);\n")
		}
		out.WriteString("    })();\n")
	} else {
		config := map[string]any{
			"type": s.Kind,
			"palette": map[string]any{
				"popup":     map[string]string{"background": s.PopupBackground, "link": s.PopupLink, "text": s.PopupText},
				"button":    map[string]string{"background": s.ButtonBackground, "border": s.ButtonBorder, "text": s.ButtonText},
				"highlight": map[string]string{"background": s.HighlightBackground, "border": s.HighlightBorder, "text": s.HighlightText},
			},
			"position": s.Position,
			"theme":    s.Theme,
			"showLink": s.ContentHref != nil,
			// cookieconsent's defaults minus their English aria-labels, so the translated visible text is the accessible name.
			"elements": map[string]string{
				"messagelink": `<span id="cookieconsent:desc" class="cc-message">{{message}} <a role=button tabindex="0" class="cc-link" href="{{href}}" rel="noopener noreferrer nofollow" target="{{target}}">{{link}}</a></span>`,
				"dismiss":     `<a role=button tabindex="0" class="cc-btn cc-dismiss">{{dismiss}}</a>`,
				"allow":       `<a role=button tabindex="0" class="cc-btn cc-allow">{{allow}}</a>`,
				"deny":        `<a role=button tabindex="0" class="cc-btn cc-deny">{{deny}}</a>`,
				"link":        `<a role=button tabindex="0" class="cc-link" href="{{href}}" rel="noopener noreferrer nofollow" target="{{target}}">{{link}}</a>`,
			},
			"content": map[string]any{
				"header":  header,
				"message": message,
				"dismiss": or(s.ContentDismiss, texts.Dismiss),
				"allow":   allow,
				"deny":    deny,
				"link":    link,
				"href":    s.ContentHref,
				"close":   s.ContentClose,
				"target":  s.ContentTarget,
				"policy":  or(s.ContentPolicy, texts.Policy),
			},
		}
		fmt.Fprintf(&out, "    var cookieConsentConfig = %s;\n", js(config))
		if s.BlockScripts {
			out.WriteString("    window.cookieConsentActivate(window.cookieConsentState());\n")
		}
		if s.ConsentMode || s.BlockScripts || ledgers {
			out.WriteString("    cookieConsentConfig.onStatusChange = function (status) {\n")
			if s.ConsentMode {
				out.WriteString("        window.cookieConsentMode('update', status);\n")
			}
			if s.BlockScripts {
				out.WriteString("        window.cookieConsentActivate(window.cookieConsentState(status));\n")
			}
			if ledgers {
				out.WriteString("        // 'dismiss' is not a choice.\n        if (status === 'allow' || status === 'deny') {\n            privacyLedgers.forEach(function (ledger) { ledger.choose(status); });\n        }\n")
			}
			out.WriteString("    };\n")
		}
		out.WriteString("    window.cookieconsent.initialise(cookieConsentConfig);\n")
	}
	out.WriteString("</script>\n")
	return template.HTML(out.String())
}

// CookieRow is a row of the cookie policy table.
type CookieRow struct {
	Name, Provider, Purpose string
	// Lifetime is "1 year", "30 minutes" or "session".
	Lifetime string
	// Category is necessary, analytics, marketing or functionality.
	Category string
}

// Policy is the app's own cookies for the policy table.
type Policy struct {
	// SessionCookie is the session cookie name.
	SessionCookie string
	// SessionLifetime is e.g. "120 minutes" or "session".
	SessionLifetime string
	// Cookies are extra rows of your own.
	Cookies []CookieRow
}

// DefaultPolicy returns Laravel's session cookie, laravel_session for 120 minutes.
func DefaultPolicy() Policy {
	return Policy{SessionCookie: "laravel_session", SessionLifetime: "120 minutes"}
}

// Humanize turns "13 months" into "1 year 1 month" and "120 minutes" into "2 hours" (the two
// largest parts); "session" is the session text.
func Humanize(value, session string) string {
	if value == "session" {
		return session
	}
	words := strings.Fields(value)
	if len(words) < 2 {
		return value
	}
	count, err := strconv.ParseUint(words[0], 10, 64)
	if err != nil {
		return value
	}
	type part struct {
		n    uint64
		name string
	}
	var parts []part
	switch unit := strings.TrimRight(words[1], "s"); unit {
	case "year", "month":
		months := count
		if unit == "year" {
			months *= 12
		}
		parts = []part{{months / 12, "year"}, {months % 12, "month"}}
	case "week", "day", "hour", "minute", "second":
		seconds := count * map[string]uint64{"week": 604_800, "day": 86_400, "hour": 3_600, "minute": 60, "second": 1}[unit]
		for _, size := range []part{{86_400, "day"}, {3_600, "hour"}, {60, "minute"}, {1, "second"}} {
			parts = append(parts, part{seconds / size.n, size.name})
			seconds %= size.n
		}
	default:
		return value
	}
	var out []string
	for _, p := range parts {
		if p.n == 0 || len(out) == 2 {
			continue
		}
		plural := "s"
		if p.n == 1 {
			plural = ""
		}
		out = append(out, fmt.Sprintf("%d %s%s", p.n, p.name, plural))
	}
	return strings.Join(out, " ")
}

// PolicyTable returns the cookie table of your cookie policy: the app's cookies, the ledgers'
// and those of the installed scripts, grouped by category.
func PolicyTable(s Settings, page Page, policy Policy) template.HTML {
	texts := page.texts()
	site := texts.ThisSite
	consent := CookieRow{"cookieconsent_status", site, texts.purpose("consent"), "1 year", "necessary"}
	if s.categoriesMode() {
		consent = CookieRow{"cc_cookie", site, texts.purpose("consent"), "6 months", "necessary"}
	}
	rows := []CookieRow{
		{policy.SessionCookie, site, texts.purpose("session"), policy.SessionLifetime, "necessary"},
		{"XSRF-TOKEN", site, texts.purpose("xsrf"), policy.SessionLifetime, "necessary"},
		consent,
	}
	for _, ledger := range page.Ledgers {
		if ledger.Cookie != "" {
			rows = append(rows, CookieRow{ledger.Cookie, site, texts.purpose("ledger"), "13 months", "necessary"})
		}
	}
	for _, script := range Catalog {
		if !slices.Contains(page.Installed, script.ID) {
			continue
		}
		category := s.Assigned(script.ID)
		if category == "" {
			category = "necessary"
		}
		for _, cookie := range script.Cookies {
			rows = append(rows, CookieRow{cookie.Name, script.Provider, texts.purpose(cookie.Purpose), cookie.Lifetime, category})
		}
	}
	rows = append(rows, policy.Cookies...)

	var html strings.Builder
	html.WriteString("<div class=\"cookie-policy\">\n")
	for _, category := range append([]string{"necessary"}, Categories...) {
		var group []CookieRow
		for _, row := range rows {
			if row.Category == category {
				group = append(group, row)
			}
		}
		if len(group) == 0 {
			continue
		}
		text := texts.category(category)
		fmt.Fprintf(&html, "    <section class=\"cookie-policy-category\">\n        <h3>%s</h3>\n        <p>%s</p>\n        <table>\n            <thead>\n            <tr>\n", e(text.Title), e(text.Description))
		for _, column := range texts.Columns {
			fmt.Fprintf(&html, "                <th scope=\"col\">%s</th>\n", e(column))
		}
		html.WriteString("            </tr>\n            </thead>\n            <tbody>\n")
		for _, row := range group {
			fmt.Fprintf(&html, "            <tr>\n                <td><code>%s</code></td>\n                <td>%s</td>\n                <td>%s</td>\n                <td>%s</td>\n            </tr>\n",
				e(row.Name), e(row.Provider), e(row.Purpose), e(Humanize(row.Lifetime, texts.Session)))
		}
		html.WriteString("            </tbody>\n        </table>\n    </section>\n")
	}
	if s.categoriesMode() {
		fmt.Fprintf(&html, "    <p><button type=\"button\" data-cc=\"show-preferencesModal\">%s</button></p>\n", e(texts.Change))
	}
	html.WriteString("</div>\n")
	return template.HTML(html.String())
}
