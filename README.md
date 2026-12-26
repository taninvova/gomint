# gomint

`gomint` scaffolds a Go web service. It asks which web framework, database,
data layer and extras you want, then writes a project that is wired together
and ready for `just dev`.

    gomint new myapp

The tool is one Go file (`cmd/gomint/main.go`) with no dependencies outside the standard library.

- [Install](#install)
- [Quick start](#quick-start)
- [Command reference](#command-reference)
- [Choices](#choices)
- [What gets generated](#what-gets-generated)
- [Working in a generated project](#working-in-a-generated-project)
- [How the tool runs](#how-the-tool-runs)
- [Developing gomint](#developing-gomint)
- [CI and releases](#ci-and-releases)
- [Troubleshooting](#troubleshooting)

## Install

Pick one. All of them give you a `gomint` command.

**Linux and macOS** (no Go needed):

```sh
curl -fsSL https://raw.githubusercontent.com/taninvova/gomint/main/install.sh | sh
```

This downloads the latest released binary for your system (amd64 or arm64),
checks it against the release's SHA-256 checksums and puts it in
`~/.local/bin`. Run it again to update. The checksum check is skipped, with a
warning, on a system that has neither `sha256sum` nor `shasum`.

**With Go** (any system, Go 1.22+):

```sh
go install github.com/taninvova/gomint/cmd/gomint@latest
```

The binary lands in `$(go env GOPATH)/bin`.

**Windows**: use `go install` as above, or download
`gomint-windows-amd64.exe` from the
[Releases page](https://github.com/taninvova/gomint/releases/latest).

**From a clone**: `go install ./cmd/gomint`.

The install script takes its options as environment variables, set on the
`sh` side of the pipe:

| Variable | Default | Meaning |
| --- | --- | --- |
| `GOMINT_VERSION` | `latest` | release tag to install, e.g. `v0.1.0` |
| `GOMINT_BIN_DIR` | `~/.local/bin` | where the binary goes |
| `GOMINT_REPO` | `https://github.com/taninvova/gomint` | repository to download from, for a fork or mirror |

```sh
curl -fsSL https://raw.githubusercontent.com/taninvova/gomint/main/install.sh | GOMINT_VERSION=v0.1.0 GOMINT_BIN_DIR=/usr/local/bin sh
```

### Uninstall

```sh
curl -fsSL https://raw.githubusercontent.com/taninvova/gomint/main/uninstall.sh | sh
```

This removes `gomint` from `~/.local/bin`. If you installed with
`GOMINT_BIN_DIR`, pass the same value:

```sh
curl -fsSL https://raw.githubusercontent.com/taninvova/gomint/main/uninstall.sh | GOMINT_BIN_DIR=/usr/local/bin sh
```

The script only removes the binary in that folder. If another `gomint` is
still on your PATH, such as one from `go install` in `$(go env GOPATH)/bin`,
it prints the path so you can delete that file yourself. Projects you
generated are not touched.

### What a generated project needs

| Tool | Used for | Required |
| --- | --- | --- |
| Go | building and running | yes |
| [just](https://github.com/casey/just) | the task runner (`just dev`, `just migrate`, ...) | yes, or run the commands in the `justfile` by hand |
| Docker with Compose | `just up` (local database and other services), `just docker-build` | only for those recipes |
| air, golangci-lint, govulncheck, goose, sqlc, buf | live reload, lint, vulnerability check, migrations, query code, gRPC code | installed for you by `just setup` |
| [Atlas CLI](https://atlasgo.io/docs) | migrations in an ent project | only with `-orm ent` and migrations; install it yourself (`brew install ariga/tap/atlas`) |

## Quick start

Interactive:

    $ gomint new myapp
    Go module path (e.g. github.com/you/myapp) [myapp]: github.com/you/myapp

    Web framework:
      1) net/http (standard library)
      2) chi
      3) Gin
      4) Echo v4
      5) Echo v5
      6) Fiber
    Choose [1]: 2
    ...

Each prompt accepts a number or the option's key (`chi`), and Enter takes the
value in brackets.

Then:

    cd myapp
    just setup      # installs air and golangci-lint (and goose, sqlc), downloads modules, turns on the pre-commit hook
    just up         # starts the local services in Docker
    just migrate    # applies migrations/
    just dev        # live reload; open http://localhost:8080/health

Non-interactive:

    gomint new myapp -framework chi -db postgres -orm sqlx \
        -rabbitmq yes -migrations yes -module github.com/you/myapp

    gomint new myapp -db mongodb -redis yes -opensearch yes -y

    gomint new myapp -orm pgx -sqlc yes -y

    gomint new myapp -y      # every default, no questions

## Command reference

    gomint new <name> [flags]
    gomint version

`<name>` becomes the folder, the binary name and the default module path. It
must start with a letter or digit and may then contain letters, digits, `.`,
`_` and `-`. The command stops if a folder
with that name already exists. Flags can go before or after the name.

| Flag | Values | Default with `-y` | Notes |
| --- | --- | --- | --- |
| `-module` | any Go module path | the project name | e.g. `github.com/you/myapp` |
| `-framework` | `nethttp`, `chi`, `gin`, `echo`, `echo5`, `fiber` | `nethttp` | |
| `-db` | `postgres`, `mysql`, `sqlite`, `mongodb`, `none` | `postgres` | |
| `-orm` | `sql`, `pgx`, `sqlx`, `gorm`, `bun`, `ent` | `sql` | SQL databases only; ignored with `-db mongodb` or `-db none`. `pgx` needs `-db postgres` |
| `-sqlc` | `yes`, `no` | `no` | only with `-orm sql` or `-orm pgx` |
| `-openapi` | `yes`, `no` | `no` | typed routes and an OpenAPI 3.1 document, with huma |
| `-grpc` | `yes`, `no` | `no` | a gRPC service, with buf and ConnectRPC |
| `-rabbitmq` | `yes`, `no` | `yes` | |
| `-redis` | `yes`, `no` | `no` | |
| `-opensearch` | `yes`, `no` | `no` | |
| `-kafka` | `yes`, `no` | `no` | franz-go client |
| `-cron` | `yes`, `no` | `no` | scheduled jobs that run inside the app |
| `-flags` | `yes`, `no` | `no` | feature flags through OpenFeature |
| `-otel` | `yes`, `no` | `no` | OpenTelemetry traces and metrics over OTLP |
| `-migrations` | `yes`, `no` | `yes` | SQL databases only; goose, or Atlas with `-orm ent` |
| `-tests` | `yes`, `no` | `yes` | handler tests in `internal/server` |
| `-testcontainers` | `yes`, `no` | `no` | only with `-tests yes` and `-db postgres`, `mysql` or `mongodb` |
| `-ci` | `none`, `github`, `gitlab` | `none` | pipeline and update-bot files for that system |
| `-y` | | | accept the default for everything not set by a flag |
| `-no-tidy` | | | skip `go mod tidy` and code generation (ent, sqlc, buf); works offline |
| `-no-git` | | | skip `git init` |

Any prompt whose flag is set is not asked, so you can pin some answers and be
asked for the rest.

## Choices

### Web framework

| Key | Library | Notes |
| --- | --- | --- |
| `nethttp` | standard library `net/http` | uses the Go 1.22 method patterns (`GET /health`) |
| `chi` | `github.com/go-chi/chi/v5` | |
| `gin` | `github.com/gin-gonic/gin` | release mode, own recovery and request log |
| `echo` | `github.com/labstack/echo/v4` | |
| `echo5` | `github.com/labstack/echo/v5` | handlers take `*echo.Context`; served through a plain `http.Server` |
| `fiber` | `github.com/gofiber/fiber/v2` | |

Every choice produces the same `server` package API (`New`, `Start`,
`Shutdown`), the same four routes (`GET /health`, `/health/live`, `/ready`, `/version`)
and the same request handling, described under
[Requests and errors](#requests-and-errors).

### Database

| Key | Driver | Default `DATABASE_URL` |
| --- | --- | --- |
| `postgres` | `github.com/jackc/pgx/v5/stdlib` | `postgres://postgres:postgres@localhost:5432/<name>?sslmode=disable` |
| `mysql` | `github.com/go-sql-driver/mysql` | `root:root@tcp(localhost:3306)/<name>?parseTime=true` |
| `sqlite` | `modernc.org/sqlite` (pure Go, no cgo) | `file:<name>.db` |
| `mongodb` | `go.mongodb.org/mongo-driver/v2` | `mongodb://127.0.0.1:27017/<name>` |
| `none` | | |

The Postgres, MySQL and MongoDB defaults match the containers in the
generated `docker-compose.yml`.

With `mongodb` there is no data layer or migrations prompt (see
[Migrations](#migrations) for what to use instead). `database.Open`
returns a `*mongo.Database` for the database named in the URL path, and stops
with an error if the URL names none. The default URL uses `127.0.0.1` because
`mongod` listens on IPv4 only, and `localhost` can resolve to `::1`, which
some Docker runtimes (OrbStack, for one) forward over IPv6.

### Data layer

For the SQL databases (`postgres`, `mysql`, `sqlite`):

| Key | Library | `database.Open` returns |
| --- | --- | --- |
| `sql` | `database/sql` | `*sql.DB` |
| `pgx` | `github.com/jackc/pgx/v5/pgxpool` (Postgres only) | `*pgxpool.Pool` |
| `sqlx` | `github.com/jmoiron/sqlx` | `*sqlx.DB` |
| `gorm` | `gorm.io/gorm` with the matching `gorm.io/driver/*` (SQLite uses `github.com/glebarez/sqlite`, which needs no cgo) | `*gorm.DB` |
| `bun` | `github.com/uptrace/bun` with the matching dialect | `*bun.DB` |
| `ent` | `entgo.io/ent` | the generated `*ent.Client` |

With `ent`, the tool writes an example schema to `ent/schema/user.go`, runs
ent's code generator, and adds `just generate`. Edit or add schemas, then run
`just generate` again. With SQLite the default URL adds
`?_pragma=foreign_keys(1)`, which ent's schema migration requires.

`sql` with Postgres also runs on pgx, but through its `database/sql` adapter.
Pick `pgx` to use pgx directly: Postgres types without conversion, batches,
`COPY`, `LISTEN/NOTIFY`, and rows mapped into structs with
`pgx.CollectRows`. It is offered only when the database is Postgres.

### sqlc

[sqlc](https://sqlc.dev) generates typed Go from SQL queries. It is offered
with the `sql` and `pgx` data layers and is off by default. With it, the
project gets:

| File | Purpose |
| --- | --- |
| `sqlc.yaml` | sqlc settings: the database engine, where the schema and queries are, and for `pgx` the `pgx/v5` output |
| `db/queries/users.sql` | example queries for the `users` table |
| `db/schema.sql` | the table definitions, written only when the project has no migrations |
| `internal/store/` | the generated package, written by `just generate` |

With goose migrations, sqlc reads the table definitions from `migrations/`,
so the schema lives in one place. `just setup` installs sqlc and
`just generate` runs it. If sqlc is already on your PATH when you run
`gomint new`, the tool generates `internal/store/` straight away.

### RabbitMQ

Uses CloudAMQP's client, `github.com/cloudamqp/amqp-client.go`. The generated
`internal/queue` package exposes `Connect`, `Publish`, `Subscribe` and
`Close`. The client reconnects by itself and re-declares queues and consumers,
so a handler can receive the same message twice after a dropped connection.
Write handlers to be idempotent.

### Redis

Uses `github.com/redis/go-redis/v9`. The generated `internal/cache` package
has one function, `Connect`, which parses `REDIS_URL`, pings the server and
returns the `*redis.Client`. Off by default.

### OpenSearch

Uses `github.com/opensearch-project/opensearch-go/v4`. The generated
`internal/search` package has one function, `Connect`, which pings the
cluster and returns the `*opensearchapi.Client`. Off by default. The local
container takes about 1 GB of memory.

### Kafka

Uses [franz-go](https://github.com/twmb/franz-go), which is pure Go, so the
static Docker image still works. The generated `internal/kafka` package has
`Connect`, `Produce`, which waits for the broker's acknowledgement, and
`Consume`, which joins a consumer group and commits offsets after each batch.
`KAFKA_BROKERS` is a comma-separated list; empty disables Kafka. Locally,
`just up` starts one `apache/kafka` broker in KRaft mode. Off by default.

### OpenAPI

Uses [huma](https://huma.rocks). Routes are functions with typed input and
output structs, registered in `internal/server/api.go`. huma validates
requests against the structs and derives an OpenAPI 3.1 document from them,
served at `/openapi.json` and `/openapi.yaml` with a docs page at `/docs`.
There is no spec file to keep in step. It works with all six frameworks; the
plain routes (`/health` and the rest) stay as they are. Off by default.

### gRPC

Uses [buf](https://buf.build) and [ConnectRPC](https://connectrpc.com).

- `proto/<name>/v1/greet.proto` defines an example service. `<name>` is the
  project name reduced to lower-case letters and digits.
- `buf generate` writes the Go code to `gen/`. `buf.gen.yaml` pins the two
  code generators and runs them with `go run`, so buf is the only tool to
  install.
- `internal/rpc` implements the service, and the server mounts it on the
  same port as the other routes, behind the same middleware.

One handler answers Connect, gRPC and gRPC-Web clients. gRPC needs HTTP/2, so
the server accepts it without TLS (h2c). Fiber has no HTTP/2, so a fiber
project answers Connect and gRPC-Web clients only.

`gomint new` runs the generation itself, with buf from your PATH or, without
it, by building the pinned buf with `go run`, which takes a minute or two the
first time. Off by default.

### Scheduled jobs

Uses `github.com/robfig/cron/v3`, inside the app. Jobs are registered in
`internal/jobs/jobs.go` with a cron expression or an interval, and each run
gets a deadline, a logger naming the job, and panic recovery.

With more than one replica, a lock keeps each run to one of them:

| Project has | Lock |
| --- | --- |
| Postgres | a Postgres advisory lock, which the database drops if the holder dies |
| Redis | a Redis key that expires, used when `REDIS_URL` is set |
| both | the Redis key when `REDIS_URL` is set, otherwise the advisory lock |
| neither | none: every replica runs every job, and the app logs a warning at startup |

The lock is released when the job ends. Replicas whose clocks differ by more
than a job's run time can still each run it once, so keep jobs safe to repeat.
Off by default.

### Feature flags through OpenFeature

`-flags yes` replaces the `Features` struct in the config with an
`internal/flags` package built on [OpenFeature](https://openfeature.dev).
Code asks `flags.Enabled(ctx, "new-checkout")`. The values still come from
`FEATURE_*` variables (`FEATURE_NEW_CHECKOUT=true`), through OpenFeature's
in-memory provider, until you swap in the provider of a flag service; call
sites do not change. Off by default.

### OpenTelemetry

`-otel yes` adds `internal/telemetry`, which exports traces and metrics over
OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and does nothing when it
is empty.

| Traced | With |
| --- | --- |
| every HTTP request, with the HTTP server metrics | `otelhttp`, or `otelfiber` for fiber |
| database queries with `-orm sql`, `sqlx`, `bun` or `ent` | `otelsql` |
| database queries with `-orm pgx` | `otelpgx` |
| database queries with `-orm gorm`, and MongoDB | not traced |

A request continues the caller's trace when it sends a `traceparent` header,
and its log lines carry the `trace_id` next to the request ID. No collector
is added to `docker-compose.yml`. Off by default.

### Migrations

Which tool you get depends on the database and data layer:

| Project | Tool | How a migration is written |
| --- | --- | --- |
| SQL database, any data layer but ent | [goose](https://github.com/pressly/goose) | by hand, as a SQL file |
| SQL database with ent | [Atlas](https://atlasgo.io/docs) | generated by comparing `ent/schema` with the migrations so far |
| MongoDB | none set up; golang-migrate recommended | by hand, as JSON files of database commands |

**goose.** Plain SQL files in `migrations/`. A starter migration creates a
`users` table in the dialect of the chosen database. goose takes the same
`DATABASE_URL` as the app.

**Atlas, with ent.** No starter file is written. `just migrate-new init`
writes the first migration from the example schema, and you run it again
after each schema change. You install the Atlas CLI yourself; the recipes
work without an Atlas account. Two things differ from goose:

- Atlas takes its own URL form, so `.env` gets an `ATLAS_URL` next to
  `DATABASE_URL`. Both point at the same database.
- To work out a migration, Atlas replays the existing ones on a scratch
  database. For Postgres and MySQL it starts a throwaway Docker container for
  that; for SQLite it uses an in-memory database.

**MongoDB.** MongoDB has no schema to migrate, so gomint sets nothing up. For
versioned index, validator or data changes, use
[golang-migrate](https://github.com/golang-migrate/migrate): of the common Go
migration tools it is the one that supports MongoDB, and it takes the same
`DATABASE_URL`. The generated project's `README.md` has the install command
and an example migration.

## What gets generated

    myapp/
      cmd/myapp/main.go              entry point
      internal/config/config.go      settings
      internal/logger/logger.go      zerolog setup
      internal/server/server.go      HTTP server, routes and middleware
      internal/server/common.go      health checks, error format, request IDs
      internal/server/server_test.go handler tests (with tests)
      internal/version/version.go    version and commit, set at build time
      internal/database/database_integration_test.go   database test in Docker (with testcontainers)
      .golangci.yml                  golangci-lint settings
      .githooks/pre-commit           runs the linter before each commit
      .github/workflows/ci.yml       pipeline                   (with -ci github)
      .github/dependabot.yml         weekly update pull requests (with -ci github)
      .gitlab-ci.yml                 pipeline                   (with -ci gitlab)
      renovate.json                  Renovate settings          (with -ci gitlab)
      internal/database/database.go  database connection        (with a database)
      internal/queue/rabbitmq.go     RabbitMQ client            (with RabbitMQ)
      internal/cache/redis.go        Redis client               (with Redis)
      internal/search/opensearch.go  OpenSearch client          (with OpenSearch)
      internal/kafka/kafka.go        Kafka client               (with Kafka)
      internal/jobs/jobs.go          scheduled jobs             (with cron)
      internal/cache/lock.go         Redis lock for jobs        (with cron and Redis)
      internal/database/lock.go      Postgres lock for jobs     (with cron and Postgres)
      internal/flags/flags.go        OpenFeature flags          (with flags)
      internal/telemetry/telemetry.go OpenTelemetry setup       (with otel)
      internal/server/otel.go        request tracing            (with otel)
      internal/server/api.go         typed routes               (with openapi)
      buf.yaml  buf.gen.yaml         buf settings               (with grpc)
      proto/<name>/v1/greet.proto    example service            (with grpc)
      gen/                           generated gRPC code        (with grpc)
      internal/rpc/greet.go          service implementation     (with grpc)
      ent/schema/user.go             example schema             (with ent)
      ent/generate.go                go:generate directive      (with ent)
      sqlc.yaml                      sqlc settings              (with sqlc)
      db/queries/users.sql           example queries            (with sqlc)
      db/schema.sql                  table definitions          (with sqlc, no migrations)
      internal/store/                generated query code       (with sqlc, after `just generate`)
      migrations/00001_init.sql      starter migration          (with goose migrations)
      docker-compose.yml             local database and other services
      Dockerfile  .dockerignore
      .air.toml
      justfile
      .env  .env.example
      .gitignore
      README.md
      go.mod  go.sum

`docker-compose.yml` is left out when nothing needs a container (SQLite or no
database, and no RabbitMQ, Redis, OpenSearch or Kafka).

### `cmd/<name>/main.go`

Runs in this order:

1. Load and validate config. On error it prints the problem and exits.
2. Create the logger and log the version and commit.
3. Start telemetry and load feature flags, in projects that have them.
4. Open the database and ping it. A failure is fatal.
5. Connect to RabbitMQ if `CLOUDAMQP_URL` is set; otherwise log a warning and carry on.
6. Connect to Redis (`REDIS_URL`), OpenSearch (`OPENSEARCH_URL`) and Kafka (`KAFKA_BROKERS`) the same way.
7. Start the scheduled jobs.
8. Start the HTTP server, handing it one health check per dependency that connected.
9. On Ctrl-C or SIGTERM, shut the server down with a 10 second grace period, then wait for running jobs and send any buffered telemetry.

### Configuration

`.env` is loaded with `github.com/joho/godotenv`, then
`github.com/caarlos0/env/v11` parses the environment into a typed struct.
Real environment variables win over `.env`, so containers can simply pass
variables in.

| Variable | Default | Meaning |
| --- | --- | --- |
| `APP_ENV` | `development` | `development` gives pretty console logs; anything else gives JSON |
| `PORT` | `8080` | HTTP port |
| `LOG_LEVEL` | `info` (`debug` in the generated `.env`) | zerolog level |
| `DATABASE_URL` | none | required when a database was chosen; the app will not start without it |
| `CLOUDAMQP_URL` | empty | empty disables RabbitMQ; the generated `.env` points at the local container |
| `REDIS_URL` | empty | empty disables Redis; the generated `.env` points at the local container |
| `OPENSEARCH_URL` | empty | empty disables OpenSearch; the generated `.env` points at the local container |
| `KAFKA_BROKERS` | empty | comma-separated `host:port` list; empty disables Kafka |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | OTLP/HTTP address of a collector; empty disables telemetry |
| `REQUEST_TIMEOUT` | `30s` | deadline set on every request's context |
| `FEATURE_EXAMPLE` | `false` | example feature flag |

`.env` is git-ignored. `.env.example` is the committed copy with the same keys.

To add a setting, add a field with an `env` tag to `Config`:

```go
SMTPHost string        `env:"SMTP_HOST,required"`
Timeout  time.Duration `env:"TIMEOUT" envDefault:"5s"`
```

### Feature flags

Flags are booleans in the `Features` struct, read from `FEATURE_<NAME>`:

```go
type Features struct {
    Example     bool `env:"EXAMPLE" envDefault:"false"`
    NewCheckout bool `env:"NEW_CHECKOUT" envDefault:"false"`
}
```

Set `FEATURE_NEW_CHECKOUT=true` and check `cfg.Features.NewCheckout`. Changing
a flag needs a restart. There is no per-user targeting. With `-flags yes`
this struct is replaced by the `internal/flags` package, described under
[Feature flags through OpenFeature](#feature-flags-through-openfeature).

### Logging

`logger.New` returns a `zerolog.Logger` with timestamps. Use it as
`log.Info().Str("key", value).Msg("message")`. Each HTTP request is logged
with its request ID, method, path, status and duration.

### Requests and errors

Every framework gets the same four things on every request:

| What | How |
| --- | --- |
| Request ID | taken from the `X-Request-ID` header or generated, and sent back in the response |
| Logger | carries the request ID; get it with `zerolog.Ctx(ctx)` from the request's context |
| Deadline | `REQUEST_TIMEOUT` (default `30s`) is set on the request's context. It does not cut the response off: code that passes the context to database and HTTP calls stops when it expires |
| Panic recovery | the panic is logged and answered with a 500 |

Errors use RFC 9457 problem JSON, sent as `application/problem+json`:

    {"type":"about:blank","title":"Not Found","status":404}

That covers recovered panics and unknown routes, and in echo and fiber every
error a handler returns, so there a handler returns
`echo.NewHTTPError(status, detail)` or `fiber.NewError(status, detail)`. In
the other frameworks, call `server.WriteProblem(w, status, detail)`.

echo, echo v5 and fiber recover panics with their own middleware, and gin
with its own recovery hook. The request ID, logger and deadline are a small
hand-written middleware in every framework, so they behave the same.

### Health and version

| Route | Answers |
| --- | --- |
| `GET /health` | 200 when every connected dependency answers a ping within 2 seconds, otherwise 503. The body names each check as `ok` or `fail`; the error itself goes to the log |
| `GET /ready` | the same checks and the same answer as `/health` |
| `GET /health/live` | 200 while the process is up; checks no dependency |
| `GET /version` | the version and commit the binary was built from |

`/health` and `/ready` check the database, RabbitMQ, Redis, OpenSearch and
Kafka, whichever the project has. The checks run at the same time, so the
slowest one sets the response time. A service that is switched off by an
empty URL is not checked. With no dependencies, both routes answer 200.

For Kubernetes, point the liveness probe at `/health/live` and the readiness
and startup probes at `/ready` or `/health`. A liveness probe on a route that
checks dependencies restarts the pod when one of them stops answering.

A dependency that hangs takes the full 2 seconds to be reported, so set
`timeoutSeconds` to 3 or more on the probes that use `/ready` or `/health`;
the Kubernetes default is 1.

`just build` and `just docker-build` stamp the version from
`git describe --tags --always --dirty` and the short commit hash into
`internal/version`. A plain `go run` or `just dev` reports `dev` and `none`.

### Lint and the pre-commit hook

`.golangci.yml` configures golangci-lint v2 with `errcheck`, `gosec`,
`govet`, `ineffassign`, `revive`, `staticcheck` and `unused`, and the
formatters `gofumpt` and `goimports`. Generated code (ent, sqlc) is skipped.

`.githooks/pre-commit` runs `golangci-lint run` on the whole project before
each commit. `just setup` turns it on with
`git config core.hooksPath .githooks`, so each clone needs `just setup` once.
`git commit --no-verify` skips it for one commit.

### CI

`-ci github` and `-ci gitlab` write the same pipeline for either system:

| Job | Does | When |
| --- | --- | --- |
| `lint` | golangci-lint with the project's `.golangci.yml` | every push and pull request |
| `test` | `go build ./...` and `go test ./...` | every push and pull request |
| `integration` | `go test -tags integration ./...`, with Docker | the same, in projects with testcontainers |
| `vuln` | govulncheck, failing on a vulnerability in code the project calls | every push and pull request |
| `docker-build` | builds the image without pushing it | every push and pull request |
| `release` | builds the image with the tag stamped in and pushes it as `<tag>` and `latest` | a tag starting with `v` |

| | GitHub | GitLab |
| --- | --- | --- |
| Pipeline file | `.github/workflows/ci.yml` | `.gitlab-ci.yml` |
| Image goes to | `ghcr.io/<owner>/<repository>` | the project's container registry |
| Registry login | the workflow's own token | the credentials GitLab gives each job |
| Go version | the latest stable release | the `golang:<version>` image, where the version is the Go on the machine that ran `gomint` |
| Update bot | `.github/dependabot.yml`: weekly, for Go modules, actions and Docker base images | `renovate.json`: used only if Renovate runs against the GitLab instance |

Neither needs a secret set up. On GitLab, the `docker-build`, `release` and
`integration` jobs run Docker inside the job, so the runner must allow
docker-in-docker (privileged mode).

### Tests

With `-tests yes`, `internal/server/server_test.go` checks `/health`
and `/ready` with a passing and a failing check, `/health/live`, and the request ID. It calls
the router directly, without opening a port, and uses the standard library
only.

With `-testcontainers yes`, `internal/database/database_integration_test.go`
starts the project's database in Docker, using the same image as
`docker-compose.yml`, and opens it with `database.Open`:

| Project | What the test does |
| --- | --- |
| goose migrations | applies `migrations/`, then counts the rows in `users` |
| ent | creates the tables from `ent/schema`, then counts users |
| SQL database without migrations | opens and pings |
| MongoDB | opens, pings, and counts the documents in `users` |

The file has the `integration` build tag, so `just test` skips it and
`just test-integration` runs it. It needs Docker running.

### Database

`database.Open(url)` connects, pings and sets a small connection pool (10
open, 5 idle, 30 minute lifetime). `database.Close` closes it. The return type
depends on the data layer (see [Data layer](#data-layer)).

With MongoDB, `database.Open(url)` returns a `*mongo.Database` with a pool of
at most 10 connections:

```go
users := db.Collection("users")
_, err := users.InsertOne(ctx, bson.M{"email": "a@example.com"})
```

With `pgx`, `database.Open(url)` returns a `*pgxpool.Pool` with at most 10
connections and the same 30 minute lifetime:

```go
rows, _ := pool.Query(ctx, "SELECT id, email FROM users")
users, err := pgx.CollectRows(rows, pgx.RowToStructByName[User])
```

### Queries with sqlc

```go
q := store.New(db) // the *sql.DB or *pgxpool.Pool from database.Open

user, err := q.CreateUser(ctx, "a@example.com")
user, err = q.GetUser(ctx, user.ID)
users, err := q.ListUsers(ctx)
```

Each `-- name: GetUser :one` comment in `db/queries/` becomes a method. On
MySQL, which has no `RETURNING`, `CreateUser` returns a `sql.Result`.

### RabbitMQ client

```go
mq, err := queue.Connect(ctx, cfg.CloudAMQPURL)

err = mq.Publish(ctx, "jobs", []byte(`{"id":1}`))

sub, err := mq.Subscribe(ctx, "jobs", func(ctx context.Context, body []byte) error {
    return nil // nil acks; an error rejects and requeues
})
defer sub.Cancel(ctx)
```

Queues are declared durable on first use. `Publish` returns after the broker
confirms the message. To use the hosted broker, copy the URL from the
CloudAMQP console (`amqps://user:pass@host/vhost`) into `CLOUDAMQP_URL`.

### Redis client

```go
rdb, err := cache.Connect(ctx, cfg.RedisURL)

err = rdb.Set(ctx, "key", "value", time.Hour).Err()
val, err := rdb.Get(ctx, "key").Result() // err is redis.Nil when the key is missing
```

`REDIS_URL` takes `redis://user:pass@host:6379/0`, or `rediss://` for TLS.

### OpenSearch client

```go
osc, err := search.Connect(ctx, cfg.OpenSearchURL)

_, err = osc.Index(ctx, opensearchapi.IndexReq{
    Index: "users", DocumentID: "1", Body: strings.NewReader(`{"email":"a@example.com"}`),
})
resp, err := osc.Search(ctx, &opensearchapi.SearchReq{
    Indices: []string{"users"}, Body: strings.NewReader(`{"query":{"match_all":{}}}`),
})
```

A user and password in `OPENSEARCH_URL` (`https://user:pass@host:9200`) are
sent as basic auth.

### `docker-compose.yml`

| Service | Image | Ports | Credentials |
| --- | --- | --- | --- |
| `postgres` | `postgres:17-alpine` | 5432 | `postgres` / `postgres`, database `<name>` |
| `mysql` | `mysql:8.4` | 3306 | `root` / `root`, database `<name>` |
| `mongo` | `mongo:8` | 27017 | none |
| `rabbitmq` | `rabbitmq:4-management-alpine` | 5672, 15672 (management UI) | `guest` / `guest` |
| `redis` | `redis:8-alpine` | 6379 | none |
| `opensearch` | `opensearchproject/opensearch:3` | 9200 | none; the security plugin is disabled |
| `kafka` | `apache/kafka:4.4.0` | 9092 | none; one broker in KRaft mode |

Only the services the project uses are written. Each has a health check, and
`just up` waits until they pass. Database and OpenSearch data are kept in
named volumes.

The OpenSearch container runs as a single node over plain HTTP with security
off, and MongoDB, Redis and Kafka have no password. That is for local development
only.

### `justfile`

| Recipe | Does | Present when |
| --- | --- | --- |
| `just` | lists recipes | always |
| `just setup` | installs air, golangci-lint and govulncheck (and goose, sqlc, buf) at fixed versions, downloads modules, turns on the pre-commit hook; with ent migrations, says so if the Atlas CLI is missing | always |
| `just dev` | runs with live reload (air) | always |
| `just run` | runs once | always |
| `just build` | compiles to `bin/<name>`, with the version and commit from git stamped in | always |
| `just test` | `go test ./...` | always |
| `just test-integration` | `go test -tags integration ./...`, which also starts the database in Docker | testcontainers |
| `just lint` | `golangci-lint run` | always |
| `just fmt` | `golangci-lint fmt` (gofumpt, goimports) | always |
| `just vuln` | `govulncheck ./...`: known vulnerabilities in code the project calls | always |
| `just tidy` | `go mod tidy` | always |
| `just docker-build` | builds the image, tagged with the version and `latest` | always |
| `just docker-run` | builds, then runs the image with `.env` on port 8080 | always |
| `just up` / `just down` | start / stop local services | compose file exists |
| `just migrate` | applies pending migrations | migrations |
| `just migrate-down` | rolls back the last migration | migrations |
| `just migrate-status` | shows applied and pending migrations | migrations |
| `just migrate-new <name>` | goose: creates the next numbered, empty SQL migration. Atlas: writes a migration from the ent schema | migrations |
| `just generate` | regenerates what the project has: the ent client, `internal/store/` with sqlc, `gen/` with buf | ent, sqlc or grpc |
| `just proto-lint` | `buf lint`, and `buf breaking` against the `main` branch | grpc |

The justfile loads `.env`, so recipes see `DATABASE_URL` and the rest.

### `.air.toml`

Rebuilds `./cmd/<name>` into `tmp/main` and restarts it when a `.go` or
`.env` file changes. `tmp/` is git-ignored.

### `Dockerfile`

Two stages. The build stage uses `golang:<version>-alpine`, where the version
is the Go version on the machine that ran `gomint`, and produces a static
binary (`CGO_ENABLED=0`). The final stage is
`gcr.io/distroless/static-debian12:nonroot` with only the binary, running as a
non-root user with `APP_ENV=production` and port 8080 exposed. Pass settings
as environment variables; `.env` is not copied into the image. The `VERSION`
and `COMMIT` build arguments are stamped into the binary; `just docker-build`
passes them.

## Working in a generated project

**Add a route.** Routes are registered in `internal/server/server.go`, next
to `/health`.

**Use the database in a handler.** `main.go` opens the database but does not
pass it to the server yet. Add a parameter to `server.New` and pass `db` from
`main.go`.

**Add a table (goose).**

    just migrate-new add_orders     # creates migrations/0000N_add_orders.sql
    # edit the file: SQL under "-- +goose Up" and "-- +goose Down"
    just migrate

**Add a query (sqlc).** Add it to a file in `db/queries/` with a
`-- name: ListOrders :many` comment, then run `just generate`. After a new
migration, run `just generate` too, so the generated structs match the tables.

**Add an entity (ent).** Add a schema file in `ent/schema/`, then:

    just generate
    just migrate-new add_orders     # writes migrations/<timestamp>_add_orders.sql
    # review the file
    just migrate

In a project without migrations, create tables in development with
`client.Schema.Create(ctx)`.

**Add an index (MongoDB).** Create it at startup with
`db.Collection("users").Indexes().CreateOne(...)`, or add golang-migrate as
the generated `README.md` describes.

**Use Redis or OpenSearch in a handler.** As with the database, `main.go`
connects but does not pass the client on. Add a parameter to `server.New`.

**Switch to the hosted RabbitMQ.** Replace `CLOUDAMQP_URL` in `.env` with the
CloudAMQP instance URL. The local container is then unused.

**Run in Docker.** `just docker-run` builds and runs the image with `.env`.
Inside the container `localhost` is the container itself, so point
`DATABASE_URL`, `CLOUDAMQP_URL`, `REDIS_URL` and `OPENSEARCH_URL` at
reachable hosts.

## How the tool runs

`gomint new` does these steps in order:

1. Checks that `go` is on the PATH and that the target folder does not exist.
2. Collects answers from flags and prompts.
3. Writes every file.
4. Runs `go mod init <module>`.
5. Runs `gofmt -w .` on the new project.
6. With ent: runs `go run -mod=mod entgo.io/ent/cmd/ent generate ./ent/schema`.
   With sqlc: runs `sqlc generate`, if sqlc is on the PATH.
   With gRPC: runs `buf generate`, with buf from the PATH or built with `go run`.
7. Runs `go mod tidy`, which downloads the libraries the generated code imports and writes `go.sum`.
8. Runs `git init`, if git is installed.
9. Prints the next commands.

Steps 6 and 7 need network access. If either fails, the project is still
written and the tool prints the command to run later (`just generate`,
`go mod tidy`). An ent or gRPC project does not compile until its code has
been generated, because the app imports it. Library versions are whatever `go mod tidy` resolves on the
day you run it; they are not pinned by gomint.

## Developing gomint

Everything is in `cmd/gomint/main.go`:

| Part | Where |
| --- | --- |
| Option lists (`frameworks`, `databases`, `orms`) | top of the file |
| Flag parsing and the run sequence | `main` |
| Prompts | `ask`, `confirm`, `pick` |
| Which files a project gets | `project.files` |
| Templates that vary by choice | `mainGo`, `configGo`, `databaseGo`, `compose`, `envFile`, `readme` |
| Static templates | `tpl*` constants (`tplMongo`, `tplQueue`, `tplCache`, `tplSearch`, ...), `servers`, `migrations` |
| Migration recipes | `tplJustMigrate` (goose), `tplJustAtlas` and `atlasURLs` (ent) |
| sqlc | `tplSqlcYAML`, `sqlcQueries`, `tplJustSqlc` |
| Compose services | `compose*` constants |

Templates are Go strings. `__APP__`, `__MODULE__` and `__GOVERSION__` are
replaced in every file. Templates that need backticks (struct tags) use `§`
and swap it afterwards, because a Go raw string cannot contain a backtick.

**Add a framework.** Add an entry to `frameworks` and a template to the
`servers` map under the same key. The template must define `Server`,
`New(log zerolog.Logger, opts Options) *Server`, `Start(addr string) error` and
`Shutdown(ctx context.Context) error`.

**Add a SQL database.** Add an entry to `databases`, a row to the driver table in
`databaseGo`, a default URL in `envFile`, a service in `compose` if it needs a
container, a starter migration in `migrations`, example queries in
`sqlcQueries`, and for ent an entry in `atlasURLs`. A database that is not
SQL also needs its own template, as `tplMongo` has, and an exclusion in
`project.sqlDB`.

**Add an optional service.** Follow Redis: a flag and a `yesNo` call in
`main`, a field on `project`, a template, and a line each in `files`,
`mainGo`, `configGo`, `envFile`, `compose` and `readme`.

**Change a server template.** The OpenAPI, gRPC and OpenTelemetry options
edit the chosen framework's server template with `mustReplace`, which stops
the tool if the text it looks for is no longer there exactly once. After
changing a template in `servers`, run the smoke script: its `api` projects
cover those three options on every framework.

**Add a data layer.** Add an entry to `orms` and a `case` in `databaseGo`
that defines `Open(url string)` and `Close(...)`.

Build and test:

    go build -o bin/gomint ./cmd/gomint
    scripts/smoke.sh quick     # 47 representative projects
    scripts/smoke.sh           # every framework x database x data layer, plus Redis, OpenSearch and sqlc

`smoke.sh` generates each project with real `go mod tidy`, then builds it,
vets it (including the integration test files, which are compiled but not
run) and runs its tests. With golangci-lint on your PATH it also lints each
project, which is the only check that the templates pass the generated lint
settings, and with actionlint it checks each generated GitHub workflow. Output goes to `.smoke/`, with one log per project. It needs network access and takes a while on a cold module
cache. Run it after changing any template: the templates are only strings
here, so nothing else compiles them. The sqlc projects only compile their
generated code when sqlc is on your PATH; without it they pass on the
hand-written files alone.

## CI and releases

GitHub Actions, in `.github/workflows/`.

| Workflow | When | Does |
| --- | --- | --- |
| `ci.yml` | pull requests, pushes to `main` | `gofmt` check, `go vet`, builds the tool, checks `install.sh` and `uninstall.sh` syntax, generates seven projects offline and checks their Go files parse, cross-compiles for every release target |
| `release.yml` | tags `v*` | runs the CI checks, builds `gomint` for linux and darwin (amd64, arm64) and windows (amd64), writes `checksums.txt`, and publishes a GitHub release with the binaries attached |

To cut a release:

    git tag v0.1.0
    git push origin v0.1.0

The tag becomes the version the binary reports:

    $ gomint version
    gomint v0.1.0

A `go install ...@v0.1.0` build reports the same tag. A build from a working
tree reports what Go derives from git, such as `v0.1.0+dirty` or a
pseudo-version, or `dev` when there is no version information. The workflows do not run
`scripts/smoke.sh`, because that needs to download every library; run it
locally before tagging.

## Troubleshooting

| Symptom | Cause and fix |
| --- | --- |
| `error: "myapp" already exists` | The tool never writes into an existing folder. Remove it or pick another name. |
| `go mod tidy failed` | No network, or a private module proxy. The project is complete; run `go mod tidy` inside it later. |
| `ent code generation failed` | Same cause. Run `just generate`, then `go mod tidy`. |
| App exits with `config: ... DATABASE_URL` | `.env` is missing or the variable is empty. Copy `.env.example` to `.env`. |
| App exits with `connect database` | The database is not running. Run `just up`. |
| App exits with `connect rabbitmq` | The broker in `CLOUDAMQP_URL` is unreachable. Run `just up`, fix the URL, or empty it to disable RabbitMQ. |
| `just: command not found` | Install just, or run the commands from the `justfile` directly. |
| `internal/store` does not exist, or its structs are out of date | It is generated. Run `just generate` after `just setup`, and again after changing a query or the schema. |
| `-orm pgx needs -db postgres` | pgx talks to Postgres only. Pick another data layer for MySQL or SQLite. |
| `atlas: command not found` | An ent project's migrations need the Atlas CLI: `brew install ariga/tap/atlas`, or see the [Atlas docs](https://atlasgo.io/docs). |
| `just migrate-new` fails in an ent project | Atlas could not start its scratch database. For Postgres and MySQL, Docker must be running. |
| `air`, `golangci-lint`, `govulncheck`, `goose` or `sqlc`: `command not found` | Run `just setup`, and make sure `$(go env GOPATH)/bin` is on your PATH. |
| App exits with `connect redis` or `connect opensearch` | The server in `REDIS_URL` or `OPENSEARCH_URL` is unreachable. Run `just up`, fix the URL, or empty it to disable that client. |
| MongoDB: `connect database` with `connection reset by peer` on `[::1]` | The URL uses `localhost`, which resolved to IPv6. Use `127.0.0.1`. |
| `just up` fails on a port | Something already listens on one of 5432, 3306, 27017, 5672, 15672, 6379 or 9200. Stop it or change the port mapping in `docker-compose.yml` and the matching URL in `.env`. |
| The `opensearch` container exits or never becomes healthy | It needs about 1 GB of memory. Give Docker more, or on Linux raise `vm.max_map_count` to 262144. |
| A generated project does not compile | A library changed its API since the template was written. Run `scripts/smoke.sh` to find which combination, and fix the template in `cmd/gomint/main.go`. |

## Licence

gomint is released under the [MIT licence](LICENSE). The licence covers the
tool itself; the projects it generates are yours, with no licence file added.
