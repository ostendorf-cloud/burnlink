# internal/depsync

`internal/depsync` checks that `go.mod` and `web/package.json` pin the same govue version, and
that `web/pnpm-lock.yaml` still resolves govue's Vue package to its `/web` subdirectory. Ported
from ostendorf.tech's own package of the same name, which this one is a close copy of: the
check is generic to any repository consuming govue's two halves.
