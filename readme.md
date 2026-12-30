# go-pawcore

The main pawcore backend: password and OAuth sign-in, JWT with rotating refresh tokens, users, roles,
permissions, audit log, site settings, menus, contact form, pages and articles, languages and
translations, file uploads and the plugin system. Go, `chi`, PostgreSQL, Redis.

- API specification: [swagger.yaml](swagger.yaml), or `http://localhost:8080/swagger/` while running
- All environment variables: [.env.example](.env.example)
- Writing plugins: README of `pawcore-plugins`
- File storage: repository `pawcore-file-service`

## Requirements
- Go as in `go.mod`, Docker (PostgreSQL 16, Redis 7)
- Shared helpers come from the public module `github.com/dwi-mahardika05/go-paw-kit`
- `pawcore-file-service` for uploads

## Run

```bash
cp .env.example .env                 # set JWT_SECRET: openssl rand -base64 48
CERT_DIR=./certs docker compose up -d db redis
go mod download
make migrate-up                      # or AUTO_MIGRATE=true
make run
```

`CERT_DIR` must be set because `docker-compose.yml` validates it, although `db` and `redis` do not use it.

**First administrator.** The seed creates `admin@example.com` / `admin`. On a server, set
`BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD` and `DISABLE_DEFAULT_ADMIN=true`.

**Health.** `/hc` and `/livez` (process is up), `/readyz` (dependencies are ready).

## Important settings
- `PUBLIC_BASE_URL`: the address browsers see, used for OAuth callbacks. `https` turns on Secure cookies.
- `DATABASE_URL`, `REDIS_ADDR`, `JWT_SECRET`: must be correct in production.
- `TRUST_PROXY_HEADERS`: `false` when clients can reach the service without a proxy.
- `PLUGIN_DIR`: must be a persistent volume. `PLUGIN_RUN_DIR`: a short path for unix sockets.
- `FILE_SERVICE_URL`, `FILE_SERVICE_PROJECT`, `FILE_SERVICE_SECRET`, `FILE_PUBLIC_BUCKET`: locally use
  `http://localhost:8081` and follow the `pawcore-file-service` README. The bucket must already exist.

## Plugins
A plugin is a separate program that core runs from `PLUGIN_DIR` (default `./data/plugins`):
`<name>/<version>/` holds the program, `_data/<name>/` holds its data.

- Install: `POST /api/v1/plugin-manager/install` (zip), then `enable`. Needs `plugin:manage`.
- Access: `/api/v1/plugins/<name>/...`
- Public routes are off until an administrator enables them.
- Uninstall keeps the tables and the data folder.
- A plugin receives core's `DATABASE_URL`. Install trusted plugins only.

## Permissions
Permissions are checked in `core/`, not in middleware, for example `user:list`, `role:manage`,
`setting:manage`, `message:manage`, `page:manage`, `plugin:manage`. Full list: `GET /api/v1/permissions`.
Errors look like `{"code": "...", "message": "..."}`.

## Layout and flow

```
main.go            load config, run the server
config/            environment variables
server/            wiring (the only place that knows every layer)
db/                connections, migrations, Executor (query + transaction helpers)
external/          adapters to the outside world: oauthclient (OAuth providers), redis (cache)
repository/<module>/   implements that module's core Store on db.Executor (user, site, page)
core/<module>/         business logic; owns the ports it needs (Store, OAuthGateway, Auditor)
core/acl/              the one permission check (acl.Require) every core service calls
core/validate/         input checks shared by modules (safe links, emails, lengths)
model/<module>/        plain domain types shared by the layers; model/paging is the shared paging
handler/               routes (+ dto/ request and response shapes, middleware/ auth and logging)
handler/<module>/      the HTTP handlers of a module
constants/         shared errors and constants
```

Startup wires bottom-up, because each constructor needs the layer below it:

```
db, redis -> external (OAuth gateway) -> repository -> core (+ bootstrap, janitor) -> handler -> router
```

A request flows the other way: `handler -> core -> repository -> db`.

Dependencies point inward: `core` defines interfaces (`Store`, `OAuthGateway`) and never imports
`repository`, `external` or `handler`. `repository` and `external/oauthclient` implement those
interfaces. `db` knows nothing about the domain.

## CORS

Browsers only let a page call the API from another address when the API says so. Set
`CORS_ALLOWED_ORIGINS` to the exact origins of your front ends (comma separated, scheme + host +
optional port, no path):

```
CORS_ALLOWED_ORIGINS=https://admin.example.com,https://www.example.com
```

Empty (the default) turns CORS off, which is right when the admin panel and the API share one
domain or a reverse proxy forwards `/api`. A preflight (`OPTIONS`) from a listed origin is answered
with `204` before any route runs (`handler/middleware/cors.go`); other origins get no CORS headers.
Allowed methods are `GET, POST, PUT, PATCH, DELETE, OPTIONS` and allowed headers are
`Authorization, Content-Type`. Credentials are never allowed: the API uses bearer tokens, not
cookies. `*` allows any origin; list the origins instead unless the API is fully public. A value
that is not a plain origin (a path, no scheme) stops the service at startup.

## Paging

Every list that can grow is paged with `?page=1&limit=20` (limit 1..100, default 20) and answers

```json
{"items": [], "page": 1, "limit": 20, "total": 134, "total_pages": 7, "has_next": true, "has_prev": false}
```

`dto.PagingRequest` / `dto.PagingResponse` / `dto.ListResponse` (`handler/dto/common.go`) are the
HTTP shapes; `model/paging` is what core and the repositories use. To page a new list: take a
`paging.Query` in core, call `q.Normalize()`, pass `q.Limit` and `q.Offset()` to a store method
that also returns the total, return `paging.NewResult(items, q, total)`, and in the handler
`handler.PagingFrom(r)` then `dto.NewListResponse(result, dto.NewXResponse)`.

Middleware (`handler/middleware`) only authenticates: it checks the bearer token and puts the
`Principal` in the request context. Permission checks stay in `core`, so every transport gets
them. Routes behind `Guards.Ready` also refuse a caller who still has to change the initial
password (`password_change_required`); `/me`, `/me/password` and logout stay open for that.

## Adding a module

From the project root (or any folder inside it):

```bash
go-create-service -m order_item
```

The name uses lowercase letters, digits and `_` only. It adds model, core and repository files
named after the module, a REST handler and a migration for its table. Nothing existing is
overwritten. Wire it in `server/wire.go` (`registerCore` and `registerHandlers`).

By hand: implement `InitializeRoute` on a handler, build it in `registerHandlers`. Repositories
take a `*db.Executor`; business logic stays in `core` and is shared by every transport.

## Reliability

`lifecycle` starts resources and servers in order and shuts them down gracefully on SIGTERM/SIGINT
(not ready -> `SHUTDOWN_DRAIN` -> stop servers within `SHUTDOWN_TIMEOUT` -> close resources in reverse order).
Panics are recovered in every transport. `breaker` is a circuit breaker; the Redis client and the
OAuth HTTP client use it.

Database access goes through `db.ReaderWriter` (`DATABASE_READ_URL` points reads at a replica).
Schema and seed data are in `db/migrations`; deletes are soft (`deleted_at`). The janitor deletes
old refresh tokens (and audit entries when `AUDIT_RETENTION` is set).
