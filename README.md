# go-framework

Core logic used by [go-skeleton-starter](https://github.com/JDarwind/go-skeleton-starter): configuration, HTTP helpers and database drivers.

```bash
go get github.com/JDarwind/go-framework
```

## Important

This project is not affiliated with the Go authors or maintainers. It contains opinionated code meant to speed up bootstrapping and must not be considered production-ready by design: use it at your own risk.

## Start an application

`framework` loads the configuration, starts the features, serves the router and shuts everything down on SIGINT or SIGTERM:

```go
f := framework.New(project.Config, features.All()) // features.All includes feature.WebAPI: true
f.Routes(func() (http.Handler, error) { return routes.NewRouter(), nil })
if err := f.Run(); err != nil {
	log.Fatal(err)
}
```

Add your own startup and shutdown code with `Use`, and change the web server with `ConfigureServer`:

```go
f.Use(framework.Component{
	Name:  "worker",
	Start: func(ctx context.Context, cfg *types.Config) error { return worker.Start(ctx) },
	Stop:  func(ctx context.Context) error { return worker.Wait(ctx) },
})
f.ConfigureServer(func(s *http.Server) { s.WriteTimeout = 2 * time.Minute })
```

Order: features, then components as added, then the router and the server. Shutdown is the reverse and closes the databases; it also runs when the startup fails halfway. `Stop` is called only for components whose `Start` succeeded.

Server defaults: read header 5s, read 15s, write 30s (raise it for long downloads or streaming), idle 1m, shutdown 10s.

## Configuration

Pass a function returning your `*types.Config` as `config.ConfigOptions.Config`: it overrides the server settings and carries your own values in `ApplicationConfigs`. Use `config.GetEnv(name, default)` to read environment variables. Empty server fields default to host `APP_HOST` (all interfaces), port `APP_PORT` (or `8081`) and prefix `/`.

## Features

The application only switches features on or off; each one takes its settings from your `types.Config`.

```go
err := feature.Start(configurations, feature.Flags{feature.Database: true})
```

| Feature | What it does | Configuration | Environment |
|---|---|---|---|
| `feature.Database` | Connects every declared database at startup and registers it in `database.GetDatabaseManager()` | `Databases`: `postgres.FromEnv`, `postgres.StdlibFromEnv` or `mysql.FromEnv` | see below |
| `feature.Migration` | Creates the database of one connection if missing and applies the pending [golang-migrate](https://github.com/golang-migrate/migrate) files. Runs only with `feature.Database` | `Migrations`: `Source` (required `fs.FS`), `Connection` (`default`) | same as the connection |
| `feature.WebAPI` | Serves your router (see Start an application) | `ProjectConfig.Server` | `APP_HOST`, `APP_PORT` |

```go
Databases: map[string]database.Connector{"default": postgres.FromEnv},
```

| Variable | Default |
|---|---|
| `DB_HOST` | `localhost` |
| `DB_PORT` | `5432` (Postgres), `3306` (MySQL) |
| `DB_DATABASE` | required |
| `DB_USERNAME` | required |
| `DB_PASSWORD` | empty |
| `DB_SCHEMA` (Postgres) | `public` |
| `DB_SSLMODE` (Postgres) | `disable` |

Connections other than `default` add their name: `analytics` reads `DB_ANALYTICS_HOST` and so on.

### Migrations

```go
//go:embed *.sql
var files embed.FS

Migrations: migration.Config{Source: files}, // Connection: "legacy" to migrate another one
```

Startup order: create the database (and the Postgres `DB_SCHEMA`) if missing, connect, `up`. A failure, dirty state included, stops the startup. Creating needs the matching privilege; an existing database needs none. For rollback or recovery:

```go
migrator, err := migration.GetMigrationManager().Get("default")
err = migrator.Steps(-1) // also Up, Version, Force
```

A custom driver supports migrations by implementing `migration.Migratable`.

## Versioning

Every push to `master` creates the next patch tag (first one: `v0.0.1`). To raise minor or major, tag by hand in the same push; numbering continues from there:

```bash
git tag v1.0.0 && git push origin master v1.0.0
```

From `v2.0.0` on, Go also requires the `/v2` suffix in the module path.

## Tests

```bash
cp tests/.env.test.example tests/.env.test
docker compose up -d
go test ./...
```

# Documentation: HTTP Server, Requests, Responses, and Databases

**HTTP Server**
- **Config:** use `config.NewConfigManager` to initialize configuration (optionally pass `ConfigOptions`).
- **Example router:** `internals/routes.NewRouter()` in the starter is a simple example using `network/httpkit`.
- **Init mux:** pass your router to `server.InitMuxWithRoutes(router)` to get a `*http.ServeMux` that respects the configured prefix.
- **Start server:** `framework` does all of this; by hand, read the port from `config.GetConfigManager().GetConfig().ProjectConfig.Server.Port` and call `http.ListenAndServe`.

Minimal example:

```go
package main

import (
	"net/http"
	"log"

	"github.com/JDarwind/go-framework/config"
	"github.com/JDarwind/go-framework/server"
	"example.com/yourapp/internals/routes"
)

func main() {
	// Initialize configuration (optional ConfigOptions)
	config.NewConfigManager(nil)

	// Build example router
	router := routes.NewRouter()

	// Wrap router with mux that applies the configured prefix
	srv := server.InitMuxWithRoutes(router)

	cfg := config.GetConfigManager().GetConfig()
	addr := ":" + cfg.ProjectConfig.Server.Port

	log.Printf("starting server on %s", addr)
	log.Fatal(http.ListenAndServe(addr, srv))
}
```

**Response envelope**

Every JSON response, success or failure, has exactly these fields:

```json
{"status": true, "response": {}, "request_id": "0199c1a2-7b3e-7c4a-9f10-2d5e8a1b6c3f"}
```

`status` is `true` exactly for 2xx. On failure `response` is `{"code": "...", "message": "...", "details": []}`: clients branch on `code`, never on `message`. `details` items are `{"field": "body.name", "code": "required", "message": "This field is required"}`.

**Responses** (`httpkit.NewResponse(w, r)`)

| Method | Result |
|---|---|
| `.Success(data)` | 200 (or `.Status(code)`), `data` as `response` |
| `.Created(data)` | 201 |
| `.Accepted()` | 202, `null` |
| `.NoContent()` | 200, `null` (204 cannot carry the envelope) |
| `.Items(list)` | `{"items": [...]}`, for closed lists |
| `.Paginated(list, page, total)` | `items` plus `pagination` |
| `.Error(err, status...)` | failure |

`.Header`, `.RemoveHeader`, `.ContentType` and `.Raw` are also available; `Raw` and non JSON content types have no envelope.

`Error` accepts an `*httpkit.Error` (or an error wrapping one), a string (generic code of the status, with that message below 500) or any other error, which is only logged.

Predefined errors are in `network/httpkit/errors_catalog.go` (`httpkit.ErrNotFound`, ...). Use a specific one when it exists and declare your own with `httpkit.NewError`:

```go
var ErrOutOfStock = httpkit.NewError(http.StatusConflict, "out_of_stock", "No items left")

httpkit.NewResponse(w, r).Error(ErrOutOfStock)
```

**Pagination**

```go
page, problem := httpkit.ParsePage(r) // ?page=1&page_size=10
if problem != nil {
	httpkit.NewResponse(w, r).Error(problem)
	return
}
page = page.Clamp(total) // a page past the end is the last one
users := list(page.Size, page.Offset())
httpkit.NewResponse(w, r).Paginated(users, page, total)
```

**Requests and validation**

`httpkit.ValidateRequest` decodes the JSON body (not for GET and HEAD), binds `query` tags and validates the `validate` tags:

```go
type HelloRequest struct {
	Name string `json:"name" query:"name" validate:"omitempty,min=3"`
}

data, problem := httpkit.ValidateRequest(r, &HelloRequest{})
if problem != nil {
	httpkit.NewResponse(w, r).Error(problem)
	return
}
req := data.(HelloRequest)
```

It answers `malformed_json` (400), `payload_too_large` (413, over `httpkit.MaxBodyBytes`, 1 MiB), `unsupported_media_type` (415) or `validation_failed` (422). Custom messages: implement `httpkit.ValidationMessages`.

**Data conventions**: `snake_case` field names, integer IDs, ISO 8601 UTC dates (`t.UTC().Truncate(time.Second)`), `null` for absent values, `[]` for empty lists.

**Request ID and logs**

`server.InitMuxWithRoutes` applies `httpkit.Instrument`, so every request gets a UUIDv7 (`request_id` and `X-Request-ID`; an ID sent by the client is ignored), panics answer `internal_error`, unknown routes and methods use the envelope, and one JSON line is logged per request.

- Log with `slog.InfoContext(ctx, ...)` to carry `request_id`; background work uses `context.WithoutCancel(r.Context())`.
- `httpkit.SetIdentity(ctx, userID, workspaceID)` fills `user_id` and `workspace_id`.
- Never log passwords, tokens, cookies, `Authorization` headers or bodies. Error texts are cleaned of quoted values, which is not a guarantee.
- If you add CORS, expose `X-Request-ID`. Preflight requests are yours to answer, without envelope.

**Middlewares and chaining**
- Use `httpkit.Chain(handler, middlewares...)` to apply middleware functions of type `func(http.Handler) http.Handler` (see `network/httpkit/middleware.go`).
- Request logging is already done by `httpkit.Instrument`.

**Database**
- **Manager:** `database.GetDatabaseManager()` holds registered connections by name.
- **Drivers:** Postgres and MySQL drivers are provided under `database_drivers/postgres` and `database_drivers/mysql`.
- **Registration:** after a successful `Connect()`, drivers register themselves with the `DatabaseManager` (via `AddDatabaseToList`).

Postgres (pgx native) example:

```go
import (
	"log"
	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/database_drivers/postgres"
)

cfg := postgres.PostgresConfig{
	Username:       "user",
	Password:       "pass",
	Host:           "localhost",
	Port:           "5432",
	Database:       "db",
	ConnectionName: "default",
}

pg := postgres.NewPostgresPGXNative(cfg)
if err := pg.Connect(); err != nil {
	log.Fatalf("postgres connect: %v", err)
}
defer pg.Close()

dbConn, err := database.GetDatabaseManager().GetDatabaseConnection("default")
if err != nil {
	log.Fatal(err)
}

pgDriver := dbConn.(*postgres.PostgresPGXNativeDriver)
pool := pgDriver.GetDriver() // *pgxpool.Pool
_ = pool
```

MySQL example:

```go
import (
	"log"
	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/database_drivers/mysql"
)

cfg := mysql.MysqlConfig{
	Username:       "user",
	Password:       "pass",
	Host:           "localhost",
	Port:           3306,
	Database:       "db",
	ConnectionName: "default",
}

m := mysql.NewMysqlDriver(cfg)
if err := m.Connect(); err != nil {
	log.Fatalf("mysql connect: %v", err)
}
defer m.Close()

dbConn, err := database.GetDatabaseManager().GetDatabaseConnection("default")
if err != nil {
	log.Fatal(err)
}

mysqlDriver := dbConn.(*mysql.MysqlDriver)
sqlDB := mysqlDriver.GetDriver() // *sql.DB
_ = sqlDB
```

Notes:
- Connection names default to `default` when empty.
- Drivers perform a `Ping` during `Connect()` and only register on successful connection.

---
For concrete examples, see `internals/routes/routes.go` and `internals/requests/hello_request.go` in the starter.
