# izen-go

**Izen**, rewritten in Go: a lightweight, module-first core for Go + SQLite
apps. No ORM, no framework magic — plain `net/http`, `database/sql` (pure-Go
SQLite via `modernc.org/sqlite`) and small building blocks.

The original Ruby framework lives at
[github.com/adiprnm/izen](https://github.com/adiprnm/izen). This module is the
Go port with feature parity, minus the Spinel lowering pipeline (Go already
compiles to a native binary).

```go
import izengo "github.com/adiprnm/izen-go"

app := izengo.New(izengo.Config{Name: "app"})
app.Handle("GET /health", app.HealthHandler)
app.Handle("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
    _, _ = w.Write([]byte("hello"))
})
http.ListenAndServe(":3000", app)
```

Note: Go package names cannot contain a hyphen, so the module is
`github.com/adiprnm/izen-go` while the package is `izengo`.

## Parity map

| Ruby (Izen) | Go (izen-go) |
|---|---|
| `Izen.root` / `Izen.configure` | `izengo.Root` / `izengo.SetRoot` |
| `Izen::Config.load_yaml` | `izengo.LoadYAML` (YAML + `ENV[...]` / `ENV.fetch` interpolation) |
| `Izen::Dotenv` | `izengo.DotenvLoad`, `izengo.ParseDotenvLine` |
| `Izen::Database` | `izengo.DB`, `OpenDB`, `Disconnect`, `DBPath`, `DBEnv` (WAL, foreign keys, busy timeout) |
| `Izen::Health` | `izengo.Health`, `HealthOK` |
| `Izen::RequestCache` | `izengo.RequestCacheBegin/Fetch/Clear` (context-scoped) |
| `Izen::Encryptor` | `izengo.Encrypt/Decrypt` (AES-256-GCM, PBKDF2-HMAC-SHA256, legacy no-salt) |
| `Izen::HTTP` | `izengo.HTTP` / `HTTPGet`, `HTTPPost`, ... (all verbs, JSON, params) |
| `Izen::Slug` | `izengo.SlugGenerate`, `SlugUnique` |
| `Izen::ClientIP` | `izengo.ClientIP` (Cloudflare + Forwarded/XFF + trusted proxies) |
| `Izen::RateLimit` | `izengo.RateLimitAllow/EnsureTable/Count/Clear/Sweep` (DB-backed fixed window) |
| `Izen::Sanitizer` | `izengo.Sanitize` (allow-list; exported tag/attr/scheme lists) |
| `Izen::Storage` (local, s3, validation) | `izengo.Storage*`, `LocalStorage`, `S3Storage`, `StorageImageError` |
| `Izen::Backup` | `izengo.BackupRun`, `BackupDefaultDir` (VACUUM INTO + uploads tar.gz) |
| `Izen::Base::Types` / `Format` | `izengo.Coerce`, `FormatNumber/Money/Datetime/Age` |
| `Izen::Base::Model` | `izengo.NewModel`, `Attribute`, `Model` |
| `Izen::Base::Contract` | `izengo.NewContract`, `ContractField`, `Contract.Call` |
| `Izen::Base::Repository` | `izengo.NewRepository`, `Query/FindOne/Exec/Transaction/Savepoint` |
| `Izen::Base::Controller` | `izengo.Controller` + `PathInt`, `FormMap`, `FlashSet` |
| `Izen::Base::Session` | `izengo.SessionEncode/Decode`, `SessionSecret` (signed cookie) |
| `Izen::Application` | `izengo.New`, `Application` (security headers, sessions, flash, method override, error pages, access log, `HealthHandler`, `RateLimit`, `RotateSession`, static storage) |
| `Izen::Base::Job` | `izengo.JobRun`, `PerformNow/Later`, `Job` |
| `Izen::Scheduler` | `izengo.Scheduler`, `SchedulerEvery/Cron/In/Start/Tick/RunOnce` (5-field cron, UTC) |
| `Izen::Base::Batcher` | `izengo.NewBatcher`, `Push/Flush`, `FlushAll` |
| `Izen::Base::Mailer` | `izengo.BuildEmail/Message`, `DeliverNow/Later`, SMTP + test mode |
| `Izen::Config` YAML | `izengo.LoadYAML` |
| CLI (`new`, `dev`, `migration`, `module`, `native`) | `cmd/izen` / `internal/cli` (`izen-go` binary `izen`) |

### Intentional differences

- **No Spinel native lowering**: Go builds a native binary with `go build`;
  `izen native build/run/clean` wrap `go build`, `go run` and binary cleanup.
- **Views** are Go `html/template` files under the configured views dir
  (generated projects use `internal/<module>/<view>.html` with shared
  `internal/layout.html` and `{{template "content" .}}`), not ERB.
- **Request cache** is carried by `context.Context` instead of thread-local
  state.
- **Session secret / database connection** are process-level Go values rather
  than Ruby thread-locals; SQLite pragmas are set per pooled connection via DSN.

## CLI

```sh
izen new blog                              # scaffold a Go project in ./blog
cd blog && go mod tidy
izen dev                                   # go run . on :3000
izen dev --port 4000 --host 0.0.0.0
izen dev --env production

izen migration generate create_users       # empty up/down migration pair
izen migration migrate                     # run pending up migrations
izen migration rollback [STEP]             # roll back the last STEP migrations
izen migration status                      # show applied/pending

izen module new post title:string body:text
izen module new post title:string --no-test --no-views --no-migration --no-routes

izen native build                          # go build -o <project> .
izen native run                            # go run .
izen native clean                          # remove built binary
```

`izen new NAME` scaffolds a Go-convention layout: `cmd/<name>/main.go`,
`internal/app/app.go`, `internal/app/app_test.go`, `internal/layout.html`,
`config/database.yaml`, `config/storage.yml`,
`migrations/000001_create_rate_limits.*`, `Dockerfile`, `.dockerignore`,
`.gitignore`, `.env.example`, `README.md` and `AGENTS.md`. Add domain code
under `internal/` (private to the module), keeping `cmd/` as thin entrypoints.
Deploy config is intentionally not scaffolded (use your own setup, e.g.
`kamal init`, when ready). If a sibling `../izen-go` module (or
`IZEN_GO_LOCAL_PATH`) is present, the generated `go.mod` includes a local
`replace` directive. Pass `--force` to scaffold into a non-empty directory or
`--no-test` to skip test files.

`izen module new NAME field:type ...` creates `internal/<name>/{model,contract,repository,controller}.go`,
colocated tests and `html/template` views, a migration and inserts the module
import + routes above the `// cli:module-imports` / `// cli:module-routes`
markers in `internal/app/app.go`. Module names are singular; tables/routes are
plural.
Field types: `string` (default), `text`, `integer`, `float`, `boolean`, `date`,
`datetime`, `time`.

CLI output is colorized on a TTY (`FORCE_COLOR=1`, `NO_COLOR=1` supported).

## Application defaults

`izengo.New(izengo.Config{Name: "app"})` installs:

- security headers on every response (`X-Content-Type-Options: nosniff`,
  `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`);
- signed-cookie sessions named from `Config.Name` (`App` -> `app_session`),
  with flash (`FlashSet`/`FlashNow`/`FlashGet`) and `RotateSession`;
- POST `_method` / `X-HTTP-Method-Override` for PUT/PATCH/DELETE;
- friendly 404/500 pages when `errors/not_found.html` /
  `errors/error.html` exist under the app's views dir (generated projects:
  `internal/errors/`; 500s are logged with a stack);
- optional access log (`IZEN_ACCESS_LOG=1`, quiet paths `/assets/`, `/vendor/`,
  `/uploads/`, `/favicon`);
- per-request cache, storage static serving at the configured local URL, and
  `GET /up` -> `ok`.

Helpers: `app.HealthHandler`, `app.RateLimit`, `app.ClientIP`,
`app.RotateSession`, `app.Render`.

```go
app.Handle("POST /login", func(w http.ResponseWriter, r *http.Request) {
    if !app.RateLimit(w, r, "login", izengo.RateLimitOptions{Limit: 10, Window: 5 * time.Minute}) {
        return
    }
    // ...
})
```

## Streaming and SSE

Responses are buffered by default so sessions and error pages finalize cleanly.
Handlers can stream by flushing via `http.Flusher` or
`http.ResponseController`; the first flush commits headers (including the
session cookie), turns the response into pass-through streaming, and sends any
buffered bytes immediately.

For Server-Sent Events, `izengo.NewSSEWriter(w)` sets the SSE headers, flushes
them, and returns a writer with `WriteEvent`, `WriteData`, `WriteComment`,
and `Flush`; every write is followed by a flush:

```go
app.Handle("GET /events", func(w http.ResponseWriter, r *http.Request) {
    sse, err := izengo.NewSSEWriter(w)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    for _, update := range updates {
        if err := sse.WriteEvent("progress", update); err != nil {
            return
        }
    }
})
```

## Configuration

`config/database.yaml` and `config/storage.yml` support the same environment
interpolation subset as Izen:

```yaml
production:
  service: s3
  bucket: "<%= ENV["S3_BUCKET"] %>"
  secret_access_key: "<%= ENV.fetch("S3_SECRET_ACCESS_KEY", "") %>"
```

Both files select a section by `APP_ENV` (default `development`). Storage
defaults to `local` (`storage/uploads` served at `/uploads`) when
`config/storage.yml` is absent; `s3` / `s3_compatible` signs requests with AWS
Signature V4 using only the standard library and supports `S3_*` env fallbacks,
`prefix`, `public_url`, presigned URLs and `list` pagination.

## Recurring jobs, batches, mail

```go
izengo.SchedulerEvery(300, "expiry", func() { /* ... */ })
izengo.SchedulerCron("0 2 * * *", "backup", func() { _, _ = izengo.BackupRun("") })
izengo.SchedulerStart() // runs only when SCHEDULER=1 and APP_ENV != test

writer := izengo.NewBatcher(func(batch []any) error { /* persist batch */ })
writer.Push(row)

izengo.MailSMTPOptions = izengo.SMTPConfig{Host: "smtp.example.com", Port: 587}
_ = izengo.DeliverNow(izengo.BuildEmail(tmpl, to, replacements, nil, ""))
_ = izengo.DeliverLater(msg) // via the background job worker
```

## Development

```sh
go test ./...
go vet ./...
go run ./cmd/izen version
```

The test suite covers the ported framework pieces, CLI scaffolding, migrations,
and (unless `-short`) compiles and runs a generated project and module.