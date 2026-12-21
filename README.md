# izen-go

**Izen**, rewritten in Go: a lightweight, module-first core for
Go + SQLite apps. No ORM, no magic — just plain net/http and small building
blocks, mirroring [Izen](https://github.com/adiprnm/izen) (Ruby/Roda).

## Status

Early scaffold. The API is not stable yet.

## Planned pieces

| Piece | Purpose |
|---|---|
| `izengo.Model` | Attribute-based value object |
| `izengo.Contract` | Dependency-free params validation |
| `izengo.Repository` | Thin wrapper over `database/sql` + SQLite, raw SQL |
| `izengo.Controller` | HTTP controller base |
| `izengo.Application` | Base app: routes, rendering, flash, sessions, `/up` health check |
| `cmd/izen` | CLI: project + module scaffolding, migrations, dev server |

## Layout

```
.                    package izengo (module github.com/adiprnm/izen-go)
cmd/izen/            CLI entrypoint (binary: izen)
```

Note: Go package names cannot contain a hyphen, so the module is
`github.com/adiprnm/izen-go` while the package is `izengo`.

```go
import "github.com/adiprnm/izen-go"

app := izengo.New(izengo.DefaultConfig())
```

## Development

```sh
go test ./...
go run ./cmd/izen version
```
