# AGENTS.md

Guidance for AI coding agents working in **izen-go** — the Go rewrite of
[Izen](https://github.com/adiprnm/izen), a lightweight, module-first core for
Go + SQLite apps (no ORM, no framework magic).

## Commands

~~~sh
go test ./...                 # full suite (includes compiling a generated project + module)
go test -short ./...          # skips the generated-project compile test
go vet ./...
golangci-lint run ./...
go run ./cmd/izen --help      # CLI
~~~

## Layout

| Path | Purpose |
|---|---|
| root `*.go` | Public package `izengo`: config, database, migrations, model, contract, repository, controller, session, application, storage, scheduler, job, batcher, mailer, backup, sanitizer, rate limit, client IP, slug, HTTP client, encryptor, dotenv, health |
| `cmd/izen/main.go` | CLI binary entrypoint (delegates to `internal/cli.Run`) |
| `internal/cli/cli.go` | CLI dispatch: `new`, `dev`, `migration`, `module`, `native` |
| `internal/cli/project_generator.go` | `izen new` scaffold |
| `internal/cli/module_generator.go` | `izen module new` scaffold |
| `internal/cli/templates/project/` | Embedded templates for new projects |
| `internal/cli/templates/module/` | Embedded templates for generated modules |
| `*_test.go` | Framework parity, migrations, storage/S3 mock, scheduler, batcher, mailer, CLI scaffolding tests |

Module path is `github.com/adiprnm/izen-go`; Go package name is `izengo`
(Go package identifiers cannot contain a hyphen).

## Generated project conventions

`izen new NAME` scaffolds a standard Go layout:

~~~
cmd/<name>/main.go        # flags, SetRoot, DotenvLoad, SchedulerStart, ListenAndServe
internal/app/app.go       # New() *izengo.Application, app.Views = <root>/internal, routes
internal/app/app_test.go  # smoke test (skipped with --no-test)
internal/layout.html      # shared html/template layout with {{template "content" .}}
internal/<module>/         # model, contract, repository, controller, views, tests
config/database.yaml      # SQLite path per APP_ENV
config/storage.yml        # storage service per APP_ENV (default local)
migrations/               # NNNNNN_name.up.sql / .down.sql
storage/                  # SQLite databases, session secret, uploads
Dockerfile, .dockerignore, .gitignore, .env.example, README.md, AGENTS.md
~~~

`izen module new NAME field:type ...` writes `internal/<name>/...`, a migration,
and inserts the import + ServeMux routes just above `// cli:module-imports` and
`// cli:module-routes` in `internal/app/app.go`. Module names are singular;
tables/routes are plural. Supported field types: `string`, `text`, `integer`,
`float`, `boolean`, `date`, `datetime`, `time`.

Do **not** scaffold Kamal/deploy config (`config/deploy.yml`, `.kamal/`) or
Kamal CLI commands. Deploy setup is left to the user (e.g. `kamal init`).

## Behaviour parity rules

- The Ruby framework at `~/Projects/izen` is the reference. Keep user-facing
  messages identical where ported: contract errors (`wajib diisi`,
  `tidak valid`, `tidak termasuk dalam daftar`, min/max length strings),
  storage image validation strings, scheduler logs `[izen] scheduler ...`,
  access log `[izen] METHOD PATH STATUS Nms`, `[Job]`/`[Encryptor]` warnings.
- Intentional differences: no Spinel lowering (Go builds native directly);
  views are Go `html/template` `.html` files; request cache is context-scoped;
  package is `izengo`.
- SQLite is pure-Go `modernc.org/sqlite` (no cgo), configured with WAL,
  foreign keys and busy timeout. Only other dependency is `gopkg.in/yaml.v3`.
- S3 support uses standard-library AWS SigV4 signing (no AWS SDK).
- Signed-cookie session format is `base64url(json) . base64url(hmac_sha256)`.
- Storage keys are date-sharded `YYYY/MM/<32 hex><safe ext>` and reject
  traversal (`..`, empty segments).

## Rules

- Keep new framework behavior covered by tests; the CLI test suite also
  compiles and runs a generated project/module unless `-short`.
- When changing templates, update both the templates and `internal/cli/cli_test.go`
  expectations (including generated layout/file list).
- Keep CLI stdout/stderr writes going through the `outln`/`outf`/`errln`
  helpers so `errcheck` stays clean.
- Run `gofmt`, `go vet ./...`, `golangci-lint run ./...` and `go test ./...`
  before committing.
- Never commit `.env`, databases, `storage/session_secret`, uploads, or
  `/tmp` artifacts.