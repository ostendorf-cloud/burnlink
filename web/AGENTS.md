# web

`web/` is the Vue SPA, consuming govue's Vue package as a pnpm git dependency. There is still no
router dependency: `App.vue` tells a request link's own page (`/r/<id>`, `RequestLinkView.vue`)
and a secret link's page (`/s/<id>`, `RevealSecretView.vue`) apart from the home page
(`ShareSecret.vue` and `CreateRequestLink.vue`) by the URL path alone, and shows
`SecurityView.vue` on `/security`; `cmd/burnlink` answers exactly `/security`, `/r/<id>` and
`/s/<id>` (one path segment) with `index.html`, every other unknown path, `/api/` included,
with 404. The share and reveal pages call `secrets-api.ts` (the five endpoints through govue's
client) and use `crypto.ts` unchanged; `secret-link.ts` builds and reads `/s/<id>#<key>`. The
reveal page checks on load, with `HEAD /api/v1/secrets/{id}`, that the secret is still there,
and a link with no usable key never reaches the server. govue's client has no HEAD method, so
`createHeadClient` in `api-client.ts` wraps `createClient` and only swaps the verb. It opens
the secret only on a click, never on load, so a link preview does not burn it. `/s/<id>` is
served with `Cache-Control: no-store` and `X-Robots-Tag: noindex`, and the reveal page wipes
the key, the payload and the plaintext on unmount and on `pagehide` and `pageshow` (persisted),
so a page from the back/forward cache never shows a secret again.
The app pages stay English only; the legal pages carry German and English.
Every view renders inside `GovuePage`, the `main#main` the skip link points to.
`SecurityView.vue` explains the encryption and marks what is not running yet, so it changes in
the same commit as the format or the store wiring. `web/src/lib/request-link-crypto.ts` is the
request link's own sealed-box crypto, Web Crypto only like `crypto.ts`, which it sits alongside
and never changes; `request-link-keys.ts` is the thin, intentionally untested IndexedDB glue that
stores the owner's non-extractable private key; `request-link.ts` builds and reads the link's
own URL and fragment; `request-link-api.ts` calls `internal/webapp/requestlink`'s endpoints
through govue's own API client.

## Legal pages

The legal pages (`web/src/legal/`: `ImprintText.vue`, `PrivacyText.vue`, `LegalView.vue`) are
the site's own texts in German and English. The two text files only pick the language. The texts
are `ImprintTextDe.vue`, `ImprintTextEn.vue`, `PrivacyTextDe.vue` and `PrivacyTextEn.vue`, and
`operator.ts` reads the operator facts from the `operator` meta tag, which the server fills in
at start (`web/index.html` holds the `<!--operator-->` slot, `site.ts` renders the tag). The
prerender also provides `TOKEN_OPERATOR`, whose values are govue's `__GOVUE_OPERATOR_*__`
tokens, and the server replaces them with `Operator.Fill`, so the text reads without
JavaScript. `OperatorLine` wraps an optional line in its begin and end tokens. Tokens sit in
text only, so in token mode the email and phone are plain text and the editorial section shows
the operator address, not `contentResponsible`. The browser render replaces the prerender
(`createApp`, no hydration) and shows the links and `contentResponsible`. No
fact lives in the sources, and a missing optional value leaves its line out. A page without an
operator (`useOperator()` returns null, never the token operator) shows the
`OperatorUnavailable.vue` status line and names nobody. The texts follow
the ostendorf.tech texts in order and wording and differ where burnlink does something else:
it stores encrypted secrets, can notify a third party and sets no cookie. Retention periods, the
hosting place and the ingress log fields are the owner's promise, the code sets none of them.
Check each statement against the code, not against the template. `privacy.test.ts` pins the
sections and the claims, and
`legal.test.ts` the imprint. `web/src/site.ts` is the SSR entry: `pnpm run
build` runs the client build, the SSR build into `web/.ssr`, `govue-prerender --out-dir` and
`govue-check-legal`, all into `cmd/burnlink/dist`. `cmd/burnlink/legal.go` serves the four
pages and mounts `language.HandleLegal` without `Terms`: the site has no terms, so no
`/terms` and no `/agb`. `main.ts` mounts the legal view when the path is a legal page, else
`App`. A change to what the server stores, logs or counts changes `PrivacyTextDe.vue` and
`PrivacyTextEn.vue` in the same commit.
