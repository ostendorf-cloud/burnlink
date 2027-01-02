# burnlink

Burnlink sends and requests one-time secrets. See [CONCEPT.md](CONCEPT.md).

## Layout

- `api/openapi.yaml` is the contract. `task generate` writes `internal/api/gen` and
  `packages/api-client/src/schema.d.ts` from it.
- `cmd/server` and `internal/` are the API, with hand written handlers: the answers of the secret
  endpoints are fixed to the byte.
- `cmd/burnlink`, `internal/cli`, `internal/client`: the command line client, built by
  `.goreleaser.yaml`.
- `internal/payload` and `apps/app/app/utils/crypto.ts` are the two sides of one format. The
  constants are in `internal/payload/format.json`, the vectors in `testdata/format`. A sealed
  request reply has its own: `request-crypto.ts`, `internal/payload/request-format.json`. Read
  `decisions/` before changing either.
- `apps/docs` builds the docs (duxt) from `docs/` (English), `docs/de/` (German) and the contract,
  below `/en-US` and `/de-DE`. Write every page in both.
- `build/<image>/Containerfile` builds `api`, `app`, `docs`. `compose.yaml` runs them locally.
- `scripts/`: Python for checks and release. `tests/`: its tests.

## Work

- `task dev` runs everything with reload, `task up` the built images, `task check` the local checks,
  `task fmt` formats.
- Tools come from `mise.toml`. Run Python through `mise exec`.

## Rules

- The skills of `ostendorf-cloud-skills` apply. A record in `decisions/` wins over a skill here.
- No secret, key, passphrase, id or notification target goes into a log, metric label or error.
- The API answers below `/v1` on a host of its own (`API_URL`) and below `/api/v1` on the host of the
  app, never below both. Every answer under `secrets` and `requests` keeps its fixed shape: one `404`
  for everything that is not available, `no-store` and `no-referrer` on all of them.
- The own text of the privacy page is `apps/app/app/legal/privacy.ts`. Change it with the data the app or the
  API handles. It is content with all rights reserved (`NOTICE`), so it has no SPDX line.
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
- notification: die Benachrichtigung
- private key: der private Schlüssel
