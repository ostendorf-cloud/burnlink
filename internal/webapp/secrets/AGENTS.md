# internal/webapp/secrets

`internal/webapp/secrets` serves the five endpoints of a one time secret link under
`/api/v1` (store, check, open, config, version), written against `store.Secrets`. Every link it
will not serve gets one fixed 404, see "API surface" in `docs/concepts/burnlink.md`. It uses
govue's `ratelimit`, `clientip`, `csrf` and `api`, and `internal/buildinfo` for the version.
