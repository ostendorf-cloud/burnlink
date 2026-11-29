# internal/payload

`internal/payload` is the Go side of the payload format, `internal/client` the HTTP client and
link parser, `internal/cli` the `send` and `open` commands, `cmd/burnlink-cli` the binary.
`internal/payload/format.json` is the one source of the format constants: `web/src/lib/crypto.ts`
imports it, Go embeds it, the Dockerfile copies it into the frontend stage. The golden vectors in
`testdata/format` run in `go test` and in vitest, so a format change fails both until
`go test ./internal/payload -run TestVectors -update` and a version bump. The CLI never takes a
passphrase as a flag. `.goreleaser.yaml` builds its archives for `publish.yaml`'s `cli` job.
