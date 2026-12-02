# ResumeTitan

![Coverage](https://shields.io/endpoint?url=https://gist.githubusercontent.com/haym23-dev/2e53ba20dfe5742fa7beec7509976488/raw/coverage.json)

A fast, self-hosted resume builder. Write a resume once, sharpen it with AI, and tailor it to any job posting — then export a clean, ATS-friendly PDF.

ResumeTitan ships as **one Go binary** that serves an embedded plain HTML/CSS/JS frontend and a small JSON API, backed by a single **SQLite** file.

## Design principles

- Standard library first (`net/http`, `log/slog`, `embed`, `html/template`); add a dependency only when it removes real work.
- Every user-owned row is read and written with an ownership check, and sessions are handled server-side.
- External services sit behind small interfaces so they can be swapped.
- One process, one database file, one deploy.

## Stack

| Concern  | Choice                                       |
| -------- | -------------------------------------------- |
| Language | Go 1.27+ (static binary)                     |
| Routing  | `net/http` `ServeMux` (method + path patterns) |
| Database | SQLite (`modernc.org/sqlite`, pure Go, WAL)  |
| Frontend | Plain HTML5, CSS3 and ES modules — embedded with `embed.FS`, hashed and cached immutably at runtime |
| LLM      | OpenRouter, behind a swappable interface     |
| Logging  | `log/slog` (JSON)                            |

## Requirements

- **Go 1.27+** (`go version`)
- `make` (optional — every target maps to a plain `go` command)

## Getting started

```sh
git clone https://github.com/haym23-dev/ResumeTitan.git
cd ResumeTitan

cp .env.example .env   # fill in the values you need
```

The app reads configuration from the process environment. Defaults are provided for `HOST` and `PORT`, so it runs out of the box:

```sh
make run               # builds ./bin/server and starts it
# or, without make:
go run ./cmd/server
```

Then open <http://localhost:8080>.

### Make targets

| Target              | What it does                                        |
| ------------------- | --------------------------------------------------- |
| `make build`        | Compile the binary to `./bin/server`                |
| `make run`          | Build, then run                                     |
| `make test`         | Run all unit tests with `-race`                     |
| `make test-cover`   | Run tests and write `coverage.html`                 |
| `make lint`         | `go fmt`, `go vet`, and `golangci-lint`             |
| `make generate`     | Run code generation directives                      |
| `make secrets`      | Push `.env` values to Fly secrets (staged)          |
| `make secrets-plan` | Show which keys `make secrets` would send           |
| `make secrets-list` | List secret names set on Fly                        |
| `make deploy`       | Deploy the app to Fly                               |
| `make clean`        | Remove build artifacts and coverage reports         |
| `make help`         | List every target                                   |

### Environment

| Variable             | Purpose                                            | Default   |
| -------------------- | -------------------------------------------------- | --------- |
| `HOST`               | Interface to bind                                   | `0.0.0.0` |
| `PORT`               | Port to listen on                                   | `8080`    |
| `SESSION_SECRET`     | Signs session cookies                               | —         |
| `OPENROUTER_BASE_URL`| Base URL for the LLM API                            | —         |
| `OPENROUTER_API_KEY` | API key for the LLM                                 | —         |

Locally, `.env` is **not** loaded automatically — export it before running
(`set -a; source .env; set +a; make run`). For a Fly deploy, `make secrets`
imports `.env` as encrypted secrets (excluding `HOST`/`PORT`) with
`fly secrets import --stage`; apply them with `fly secrets deploy` or the next
`fly deploy`. Never put secrets in `fly.toml`.

## Project layout

```
cmd/server/main.go     wiring, config, HTTP server
internal/
  config/              environment parsing and validation
  httpx/               static file serving, JSON helpers, API handlers
  webassets/           asset manifest and reference rewriting (content hashing)
web/                   embedded frontend (HTML, CSS, JS, partials, mock data)
Makefile               build, test, lint and run targets
```

Additional packages (`db`, `auth`, `resume`, `coverletter`, `interview`, `llm`, `jobfetch`, `mail`, `speech`) are added as their features land.

## Frontend assets

The frontend lives in [`web/`](./web) and is embedded into the binary with
`//go:embed` (`web/embed.go`). There is **no asset build or bundling step**.

At startup the server builds an asset manifest (`internal/webassets`):

- **Pages** — the root-level `web/*.html` files (`index.html`, `editor.html`,
  `dashboard.html`, `404.html`) — are served with `Cache-Control: no-cache` and
  a content `ETag`, so browsers always revalidate and pick up current asset
  URLs.
- **Assets** — everything under `web/css/`, `web/js/`, `web/assets/`,
  `web/partials/` and `web/mock/` — are served at a content-hashed URL such as
  `/css/base.c6d8572ba4.css` with
  `Cache-Control: public, max-age=31536000, immutable`.

The hash is a single build hash over the whole asset set, inserted before the
file extension. Any asset change produces a new URL, so old URLs can be cached
forever without going stale; HTML is not cached and always points at the
current names.

References are rewritten while the files are served, so source keeps plain
paths: `href="/css/base.css"` in HTML, and `import "./state.js"` or
`fetch("/partials/header.html")` in JS. Nothing in `web/` is renamed or
rewritten on disk.

### Adding an asset

1. Put the file under `web/` (for example `web/css/theme.css` or
   `web/js/charts.js`). The directories listed in `web/embed.go` are embedded
   automatically; a new top-level directory needs that directive updated.
2. Reference it by its **plain path** — `/css/theme.css` in HTML, or
   `./charts.js` from a sibling module. Do not hard-code hashed names; the
   server inserts them at serve time.
3. Rebuild (`make run` or `make build`). `go:embed` is compile-time, so
   restarting an old binary will not pick up new or changed files.

Relative JS imports are resolved against the importing file, so `./` and `../`
specifiers keep working after hashing.

## API

The frontend is served at `/` (with a custom `404.html`). The JSON API lives under `/api`.

### Implemented

| Method | Route         | Response              |
| ------ | ------------- | --------------------- |
| `GET`  | `/api/health` | `{"ok": true}`        |

### Planned

| Area          | Routes                                                                                       |
| ------------- | -------------------------------------------------------------------------------------------- |
| Auth          | `POST /api/auth/{signup,login,logout,reset/request,reset/confirm,verify}`; `GET/DELETE /api/auth/me` |
| Resumes       | `GET/POST /api/resumes`; `GET/PUT/DELETE /api/resumes/{id}`; `POST /api/resumes/import`; `GET /api/resumes/{id}/pdf` |
| AI            | `POST /api/ai/{section}` with `{mode, data, instructions}`                                    |
| Interviews    | `GET/POST /api/interviews`; `GET/PUT/DELETE /api/interviews/{id}`; `POST /api/interviews/{id}/questions/{n}/feedback` |
| Cover letters | `GET/POST /api/cover-letters`; `GET/PUT/DELETE /api/cover-letters/{id}`                       |
| Other         | `POST /api/speech`, `POST /api/chat`, `GET /api/stats`                                        |

## Status

The Go server, project layout and Makefile are in place. Config validation, graceful shutdown, request middleware, the JSON and error helpers, and the embedded asset pipeline (content hashing with immutable caching) are done, and `GET /api/health` responds.

Next up: the Dockerfile and Fly deploy, then CI — followed by the SQLite layer and authentication.

## License

[MIT](./LICENSE) © 2026 Mitchell Hay.
