package cookieconsent

// The inline JavaScript of the banner, the same as the PHP package's Blade views.

const stateJS = `    window.cookieConsentState = window.cookieConsentState || (function (type, mode, gpc) {
        // Global Privacy Control: a request to opt out of the sale or sharing of personal information.
        gpc = gpc && typeof navigator !== 'undefined' && navigator.globalPrivacyControl === true;

        return function (status) {
            var state = {}, cookie;
            if (mode === 'categories') {
                if (status === undefined) {
                    cookie = document.cookie.match(/(?:^|;\s*)cc_cookie=([^;]*)/);
                    try { status = cookie ? JSON.parse(decodeURIComponent(cookie[1])).categories : undefined; } catch (e) { status = undefined; }
                }
                __CATEGORIES__.forEach(function (category) {
                    // No choice yet: opt-in waits for one, opt-out runs everything until the visitor refuses.
                    state[category] = status ? status.indexOf(category) !== -1 : type !== 'opt-in';
                });
            } else {
                if (status === undefined) {
                    status = (document.cookie.match(/(?:^|;\s*)cookieconsent_status=(\w+)/) || [])[1];
                }
                // opt-in: refused until 'allow'. opt-out/info: allowed unless 'deny'.
                var allowed = status === 'allow' || (type !== 'opt-in' && status !== 'deny');
                state = {analytics: allowed, marketing: allowed, functionality: allowed};
            }
            if (gpc) state.marketing = false;

            return state;
        };
    })(__ARGS__);
`

const consentModeJS = `    window.cookieConsentMode = function (command, status) {
        // analytics_storage follows the analytics category, the ad signals the marketing one.
        var state = window.cookieConsentState(status);
        var ads = state.marketing ? 'granted' : 'denied', analytics = state.analytics ? 'granted' : 'denied';
        var consent = {ad_storage: ads, ad_user_data: ads, ad_personalization: ads, analytics_storage: analytics};
        if (command === 'default') consent.wait_for_update = 500;
        gtag('consent', command, consent);
    };
    window.cookieConsentMode('default');
`

const activateJS = `    // Scripts held with type='text/plain' data-category='…' run once their category is allowed.
    // A refusal after they ran takes effect on the next page load.
    window.cookieConsentActivate = function (state) {
        var queue = Array.prototype.filter.call(document.querySelectorAll('script[type="text/plain"][data-category]'), function (held) {
            if (held.cookieConsentQueued || !state[held.getAttribute('data-category')]) return false;
            held.cookieConsentQueued = true;

            return true;
        });

        (function next() {
            var held = queue.shift();
            if (!held) return;
            var script = document.createElement('script');
            Array.prototype.forEach.call(held.attributes, function (attribute) {
                if (attribute.name !== 'type' && attribute.name !== 'nonce') script.setAttribute(attribute.name, attribute.value);
            });
            // The nonce attribute reads empty once parsed; the property keeps it.
            if (held.nonce) script.nonce = held.nonce;
            script.text = held.text;
            // Inserted scripts load async: a blocking src one (no async/defer) must load before
            // the scripts after it run, as the page had it (e.g. a library, then its init).
            var blocking = held.hasAttribute('src') && !held.hasAttribute('async') && !held.hasAttribute('defer');
            if (blocking) {
                script.async = false;
                script.onload = script.onerror = next;
            }
            held.parentNode.replaceChild(script, held);
            if (!blocking) next();
        })();
    };
`

const ledgersJS = `    // Record each choice in the privacy ledgers. Per ledger: one pending slot (latest choice wins)
    // kept until the server confirms, one request at a time, so the latest choice is always
    // recorded last and survives failures and reloads. A choice is 'allow'/'deny' (banner mode)
    // or a JSON {category: bool} map.
    var privacyLedgers = __LEDGERS__.map(function (ledger) {
        var memory = null, busy = false;

        function pending() {
            try { return window.localStorage.getItem(ledger.key) || memory; } catch (e) { return memory; }
        }

        function store(status) {
            memory = status;
            try { status === null ? window.localStorage.removeItem(ledger.key) : window.localStorage.setItem(ledger.key, status); } catch (e) {}
        }

        function bodies(status) {
            var state = status === 'allow' || status === 'deny' ? null : JSON.parse(status);
            if (ledger.kind === 'opt_out') {
                // Refusing cookies (or the marketing category) opts out of the sale or sharing of personal
                // information (CCPA) / of the sale and targeted advertising (US state laws).
                var optedOut = state ? !state.marketing : status !== 'allow';

                return ledger.rights.map(function (right) { return {right: right, opted_out: optedOut}; });
            }
            if (!state) return [{purpose: 'cookies', granted: status === 'allow'}];

            return Object.keys(state).map(function (category) { return {purpose: 'cookies_' + category, granted: state[category]}; });
        }

        function post(body) {
            // XSRF-TOKEN cookie first: the embedded token goes stale on cached pages.
            var xsrf = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]*)/);
            var headers = {'Content-Type': 'application/json', 'Accept': 'application/json'};
            if (xsrf) {
                headers['X-XSRF-TOKEN'] = decodeURIComponent(xsrf[1]);
            } else if (__CSRF__) {
                headers['X-CSRF-TOKEN'] = __CSRF__;
            }

            return window.fetch(ledger.url, {
                method: 'POST',
                credentials: 'same-origin',
                keepalive: true,
                headers: headers,
                body: JSON.stringify(body)
            }).then(function (response) {
                // Other 4xx (e.g. 422 unknown purpose) will never succeed: drop them. 419/429 may.
                return response.ok || (response.status >= 400 && response.status < 500 && response.status !== 419 && response.status !== 429);
            }, function () {
                return false;
            });
        }

        function send(status, attempt) {
            if (busy) return;
            busy = true;
            bodies(status).reduce(function (previous, body) {
                return previous.then(function (done) { return done ? post(body) : false; });
            }, Promise.resolve(true)).then(function (done) {
                busy = false;
                var latest = pending();
                if (latest !== status) {
                    if (latest) send(latest, 0);
                } else if (done) {
                    store(null);
                } else if (attempt < 2) {
                    // A newer choice may replace this one before the timer fires: then it is obsolete.
                    setTimeout(function () { if (pending() === status) send(status, attempt + 1); }, 2000 * (attempt + 1));
                }
                // Still failing: stays pending and is retried on the next page load.
            });
        }

        return {
            choose: function (status) { store(status); send(status, 0); },
            resume: function () { var status = pending(); if (status) send(status, 0); }
        };
    });
    privacyLedgers.forEach(function (ledger) { ledger.resume(); });
`
