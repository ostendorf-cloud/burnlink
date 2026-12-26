# burnlink

A one time secret service. The browser encrypts, the Go API stores the ciphertext and hands it out
once, a Nuxt page in `apps/app` is the interface.

## Layout

- `api/openapi.yaml` is the contract. `internal/api/gen` and `packages/api-client/src/schema.d.ts`
  are generated from it: run `task generate`.
- `cmd/server` and `internal/` are the API. The handlers are written by hand: the answers of the
  secret endpoints are fixed to the byte.
- `cmd/burnlink` with `internal/cli` and `internal/client` is the command line program, a client of
  the API. `.goreleaser.yaml` builds its archives.
- `internal/payload` and `apps/app/app/utils/crypto.ts` are the two sides of one format. The
  constants are in `internal/payload/format.json`, the vectors in `testdata/format`. The sealed
  reply of a request link is a second format, with `request-crypto.ts` and
  `internal/payload/request-format.json`. Read `decisions/` before changing either.
- `apps/docs` is the docs site on the duxt layer, built from `docs/` (English) and `docs/de/` (German)
  and from `api/openapi.yaml`. Both languages carry a prefix: `/en-US` and `/de-DE`. Write a page in
  both languages.
- `build/<image>/Containerfile` builds the images (`api`, `app`, `docs`). `compose.yaml` is the local environment.
- `scripts/` holds the Python of the checks and the release, `tests/` its tests.

## Work

- `task dev` runs Valkey from Compose, the API, the web app and the docs, all with reload.
- `task up` runs the four built images. `task check` runs every check, `task fmt` formats.
- Tools come from `mise.toml`. Run Python scripts and tests through `mise exec`.

## Rules

- The skills of `ostendorf-cloud-skills` apply. A decision record in `decisions/` wins over a
  skill in this repository.
- A secret, a key, a passphrase or an id never goes into a log, a metric label or an error text.
- Every answer under `/api/v1/secrets` and `/api/v1/requests` keeps its fixed shape: one `404`
  for everything that is not available, `no-store` and `no-referrer` on all of them.
- Every source file starts with an SPDX line. Text in the interface lives in
  `apps/app/i18n/locales`, in English and German.

## German terms

- secret: das Geheimnis
- ciphertext: "das verschlüsselte Geheimnis" for visitors, "der Geheimtext" in technical docs, never "Chiffrat"
- payload: "die Payload" in the docs, "die gespeicherten Daten" or "das verschlüsselte Geheimnis" in the app, never "Nutzlast"
- id: die ID, never "Id" or "Kennung"; code such as `<id>` stays
- reveal, open: "das Geheimnis öffnen", never "aufdecken" or "verbrennen"; a link is "aufrufen" or "öffnen"
- lifetime: die Gültigkeitsdauer
- button: der Button, with "klicken auf", never "Knopf" or "Schaltfläche"
- recipient, sender: word around them ("wer den Link bekommt"), never both genders side by side
- salt: das Salt
- another channel: "auf einem anderen Weg"
- request link: der Anfrage-Link
- to request a secret: "ein Geheimnis anfordern"
- reply: die Antwort
- private key: der private Schlüssel
