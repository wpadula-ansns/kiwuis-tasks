# kiw-lab-tasks

Laboratory tasks for the containerization and virtualization course.
The `main` branch holds only shared information. Each laboratory lives on its own branch, so switch to it before you start.

## Branches

| Branch | Laboratory |
| --- | --- |
| `lab-01` | L01: first containerised application (Go web server) |
| `lab-02` | L02: creating and managing containers (broken `Dockerfile` skeleton to fix, `.dockerignore`, `compose.yaml` with a commented `environment` key, `vscode-volume` for bind mounts) |
| `lab-03` | L03: container networks and Docker Compose (`compose.yaml` with commented `ports` and `volumes`, `.env.example` and `.env.app.example` templates for Compose and app variables, `compose.tools.yaml` with Adminer and Redis Commander, MySQL/MariaDB and PostgreSQL init scripts in `db/`, cat image fetch from `cataas.com`, slow database query cached in Valkey) |

## Requirements

| Tool | Version | Used for |
| --- | --- | --- |
| `git` | 2.23+ (`git switch`) | cloning and switching branches |
| Docker | Docker Desktop with WSL 2 integration, or Docker Engine 24+ | building and running containers |
| `mise` (optional) | latest | installs the Go version pinned in `mise.toml` (Go 1.27.4) |
| `make` (optional) | GNU Make 4+ | shortcuts from `Makefile` |

Go is needed only to run the app outside a container: `mise install`, then `make run`.

## Getting started

```bash
git clone https://github.com/storm-legacy/kiwuis-labs.git
cd kiwuis-labs
git switch lab-03
```

The `Dockerfile` builds the app, and `compose.yaml` starts it. You extend `compose.yaml` during the laboratory.
The page has two buttons: one downloads a random cat image from `cataas.com` into `pobrane/` (served at `/pobrane/`), the other runs a slow query in the database.
Database and cache errors are shown on the page as a generic message, and the details go to the container logs (`docker compose logs app`).

| Command | Action |
| --- | --- |
| `serve` | default, web server on `PORT` (default `8080`) with `/healthz` |
| `info` | prints the album number, exercise date, base system and port |
| `healthcheck` | exit code 0 when the server answers `/healthz` |
| `get URL` | prints the response to `GET URL`, replaces `curl` missing from the base image |

All connection variables are optional: without `DB_HOST` the query button fails, and without `CACHE_HOST` every query goes to the database.

| Variable | Meaning |
| --- | --- |
| `NUMER_ALBUMU` | album number shown on the page |
| `DATA_WYKONANIA` | exercise date shown on the page |
| `PORT` | server port, default `8080` |
| `DB_DRIVER` | `mysql` (default) or `postgres` |
| `DB_HOST` | database host, e.g. the service name `db` |
| `DB_PORT` | database port, default `3306` for MySQL and `5432` for PostgreSQL |
| `DB_USER`, `DB_PASSWORD`, `DB_NAME` | database credentials and name |
| `CACHE_HOST` | Valkey host, e.g. the service name `cache` |
| `CACHE_PORT` | Valkey port, default `6379` |

| File | Purpose |
| --- | --- |
| `compose.yaml` | the app service, extended during the laboratory |
| `.env.example` | template for `.env`: Compose variables substituted for `${NAME}` in `compose.yaml` (`APP_PORT`), not passed to containers |
| `.env.app.example` | template for `.env.app`: app variables (`NUMER_ALBUMU`, `DATA_WYKONANIA`) passed to the container with `env_file` |
| `compose.tools.yaml` | Adminer (`localhost:8081`) and Redis Commander (`localhost:8082`), run with `docker compose -f compose.yaml -f compose.tools.yaml up -d` |
| `db/mysql/init.sql`, `db/postgres/init.sql` | create the `liczby` table for the slow query, mounted into `/docker-entrypoint-initdb.d` |
| `cmd/app/` | entry point and commands |
| `internal/` | packages: `web` (page, handlers, embedded templates and styles), `cats` (cataas.com fetch), `database` (MySQL and PostgreSQL query), `cache` (Valkey caching, commented in Polish), `config` (environment variables) |

Switching with uncommitted changes:

```bash
git stash push -u   # save changes, including new files
git switch lab-02
git switch lab-01
git stash pop       # restore saved changes
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT, see [LICENSE](LICENSE).
