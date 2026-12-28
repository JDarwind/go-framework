# go-framework

Core logic used by [go-skeleton-starter](https://github.com/JDarwind/go-skeleton-starter): configuration, HTTP helpers and database drivers.

```bash
go get github.com/JDarwind/go-framework
```

## Important

This project is not affiliated with the Go authors or maintainers. It contains opinionated code meant to speed up bootstrapping and must not be considered production-ready by design: use it at your own risk.

## Configuration

Pass a function returning your `*types.Config` as `config.ConfigOptions.Config`: it overrides the server settings and carries your own values in `ApplicationConfigs`. Use `config.GetEnv(name, default)` to read environment variables. Empty server fields default to port `APP_PORT` (or `8081`) and prefix `/`.

## Features

The application only switches features on or off; each one takes its settings from your `types.Config`.

```go
err := feature.Start(configurations, feature.Flags{feature.Database: true})
```

| Feature | What it does | Configuration | Environment |
|---|---|---|---|
| `feature.Database` | Connects every declared database at startup and registers it in `database.GetDatabaseManager()` | `Databases`: `postgres.FromEnv`, `postgres.StdlibFromEnv` or `mysql.FromEnv` | see below |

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
- **Example router:** `internals/routes.NewRouter()` in the starter is a simple example using `network/httpkit` and middlewares in `internals/middlewares`.
- **Init mux:** pass your router to `server.InitMuxWithRoutes(router)` to get a `*http.ServeMux` that respects the configured prefix.
- **Start server:** read the port from `config.GetConfigManager().GetConfig().ProjectConfig.Server.Port` and call `http.ListenAndServe`.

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

**Requests and Validation**
- Use `network/httpkit.ValidateRequest[T]` to bind and validate incoming requests. For non-GET methods it decodes the JSON body into the provided struct; it also binds query params when struct fields contain `query` tags.
- `ValidateRequest` returns the parsed value (as `any`) and a `map[string][]string` of validation errors (or `nil`).
- To provide custom validation messages implement the `httpkit.ValidationMessages` interface on your request struct (define `Messages() map[string]map[string]string`).

Example request struct (see `internals/requests/hello_request.go`):

```go
type HelloRequest struct {
	Name string `json:"name" query:"name" validate:"omitempty,min=3"`
}
```

Typical usage in a handler:

```go
data, errors := httpkit.ValidateRequest(r, &HelloRequest{})
if errors != nil {
	httpkit.NewResponse(w, r).
		Status(http.StatusUnprocessableEntity).
		Error(errors)
	return
}

req := data.(HelloRequest)
```

**Responses**
- Use `httpkit.NewResponse(w, r)` to build JSON (or other content-type) responses.
- Response chain methods: `.Status(code)`, `.ContentType(ct)`, `.Header(key, value)`, `.RemoveHeader(key)`, `.Success(data)`, `.Error(err, status...)`.
- `Success` wraps the data in a standard payload `{result: true, data: ...}`. `Error` returns `{result: false, errors: ...}` and accepts an optional status code.

Example success response:

```go
httpkit.NewResponse(w, r).Status(http.StatusOK).Success(map[string]string{"message": "ok"})
```

Example error response:

```go
httpkit.NewResponse(w, r).Status(http.StatusBadRequest).Error("invalid request")
```

**Middlewares and chaining**
- Use `httpkit.Chain(handler, middlewares...)` to apply middleware functions of type `func(http.Handler) http.Handler` (see `network/httpkit/middleware.go`).
- Example middleware: `internals/middlewares.Logging` logs requests and execution time.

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
For concrete examples, see `internals/routes/routes.go`, `internals/middlewares/logger.go` and `internals/requests/hello_request.go`.
