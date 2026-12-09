![Laravel Go Cookie Consent](banners/laravel-go-cookie-consent.png)

# Laravel Go Cookie Consent

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-cookie-consent?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-cookie-consent/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-cookie-consent/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-cookie-consent/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-cookie-consent?style=flat-square)](LICENSE.md)

Cookie consent banner for [Laravel for Go](https://go.laravel.com), configured from the database: a simple allow/deny banner ([cookieconsent](https://github.com/osano/cookieconsent)) or per-category preferences ([vanilla-cookieconsent](https://github.com/orestbida/cookieconsent)), Google Consent Mode v2, script blocking per category, Global Privacy Control, privacy ledger recording and a cookie policy table.

The settings are stored with [laravel-go-settings](https://github.com/jeffersongoncalves/laravel-go-settings), in the same rows as the PHP package (group `cookie_consent`).

Go port of [jeffersongoncalves/laravel-cookie-consent](https://github.com/jeffersongoncalves/laravel-cookie-consent).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-cookie-consent
```

Install the settings package (it creates the `settings` table):

```go
import settings "github.com/jeffersongoncalves/laravel-go-settings"

laravel.Options{
	Packages: []laravel.Package{settings.New()},
}
```

## Usage

```go
import cookieconsent "github.com/jeffersongoncalves/laravel-go-cookie-consent"

s, err := settings.Get[cookieconsent.Settings](r)
if err != nil {
	return web.Fail(err)
}
nonce := vite.CSPNonce(r)
page := cookieconsent.Page{Installed: []string{"gtag", "crisp"}}

inHead := cookieconsent.Head(s, nonce)          // stylesheet + Consent Mode defaults
endOfBody := cookieconsent.Body(s, page, nonce) // banner library + configuration
```

Both are `template.HTML`. Put `Head` before any Google tag, `Body` at the end of `<body>`.

## Settings

| Setting | Default | |
|---|---|---|
| `mode` | `banner` | `banner` (allow/deny) or `categories` (analytics, marketing, functionality) |
| `Kind` (`type` column) | `info` | `info`, `opt-in` or `opt-out` |
| `consent_mode` | `false` | Google Consent Mode v2 `default` + `update` signals |
| `block_scripts` | `false` | Hold the analytics/chat scripts until their category is allowed |
| `script_categories` | `{}` | Category override per script id; `""` never blocks it |
| `honor_gpc` | `false` | A Global Privacy Control signal refuses the marketing category |
| `content_*` | `nil` | Banner text; `nil` uses `Texts` |
| `content_href` | `nil` | "Learn more" link; `nil` hides it |
| colors, `position`, `theme`, CDN URLs | as in the PHP package | |

Missing rows read as the defaults above (`settings.Defaults[cookieconsent.Settings]()`, the PHP settings migration's values).

## Blocking scripts

The tag modules (laravel-go-crisp, laravel-go-tawk-to, ...) don't depend on this module. Wrap their HTML with `Hold` to keep it as `type="text/plain" data-category="…"` until the visitor allows its category:

```go
chat, err := crisp.Render(r, visitor)
chat = s.Hold("crisp", chat)
```

`Catalog` lists every script id with its category and cookies. With `consent_mode` on, `gtag` and `gtm` are never held (Consent Mode drives them).

## Privacy ledgers

Pass the ledgers your app has (laravel-lgpd-consent style endpoints) and each choice is posted to them, retried until the server confirms:

```go
page := cookieconsent.Page{
	Ledgers: []cookieconsent.Ledger{{
		URL:    "/lgpd-consent",
		Key:    "lgpd_consent_pending",
		Kind:   "consent", // or "opt_out" with Rights
		Cookie: "lgpd_consent_id",
	}},
	CSRFToken: token,
}
```

## Cookie policy

```go
table := cookieconsent.PolicyTable(s, page, cookieconsent.DefaultPolicy()) // session cookie, consent cookie, ledgers, installed scripts
```

`Policy` takes the session cookie name and lifetime plus your own `CookieRow`s. `Humanize("13 months", "Session")` gives `1 year 1 month`.

## Translations

`DefaultTexts()` is English (the default when `Page.Texts` is nil). The PHP package ships 30 locales; build a `Texts` with your own strings for other languages and pass it in `Page`.

## Errors

Rendering never fails; reading the settings with `settings.Get` returns an `error` when the query fails.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
