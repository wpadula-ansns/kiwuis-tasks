# kiw-lab-tasks

Laboratory tasks for the containerization and virtualization course.
The `main` branch holds only shared information. Each laboratory lives on its own branch, so switch to it before you start.

## Branches

| Branch | Laboratory |
| --- | --- |
| `lab-01` | L01: first containerised application (Go web server) |
| `lab-02` | L02: creating and managing containers (broken `Dockerfile` skeleton to fix, `.dockerignore`, `compose.yaml` with a commented `environment` key, `vscode-volume` for bind mounts) |
| `lab-03` | L03: container networks and Docker Compose (`compose.yaml` with commented `ports` and `volumes`, `.env.example` and `.env.app.example` templates for Compose and app variables, `compose.tools.yaml` with Adminer and Redis Commander, MySQL/MariaDB and PostgreSQL init scripts in `db/`, cat image fetch from `cataas.com`, slow database query cached in Valkey) |
| `lab-04` | L04: container orchestration in Kubernetes. Studentownia v0.1, a single list of posts with text and images saved in PostgreSQL (`k8s/` manifests: `pod.yaml`, `deployment.yaml` without selector and labels, with env, probes and resources commented out, `service.yaml` with a deliberately wrong selector, `configmap.yaml`, `secret.yaml`, `baza.yaml` with a PostgreSQL StatefulSet and PersistentVolumeClaim) |
| `lab-04-v0.2-update` | L04 update merged in the rolling update task: Studentownia v0.2 with a new colour and a chat |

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
git clone https://github.com/wpadula-ansns/kiwuis-tasks.git
cd kiwuis-tasks
git switch lab-04
```

The `Dockerfile` builds the app, and the Kubernetes manifests in `k8s/` run it.

- `app` is Studentownia: you choose a nick and write posts with text and an image (JPEG, PNG or GIF up to 1 MB). The button „Losowy post z xkcd” posts a random comic from `xkcd.com` (CC BY-NC 2.5, every post links to the source); without internet access the rest of the app works. Posts and images are saved in PostgreSQL; without `DB_HOST` the page works, but saves nothing. The footer shows the album number, the Pod name and the version.

| Command | Action |
| --- | --- |
| `serve` | default, web server on `PORT` (default `8080`) with `/healthz` |
| `info` | prints the version, album number, base system and port |
| `healthcheck` | exit code 0 when the server answers `/healthz` |
| `get URL` | prints the response to `GET URL`, for base images without `curl` |

| Variable | Meaning |
| --- | --- |
| `NUMER_ALBUMU` | album number shown in the footer |
| `PORT` | server port, default `8080` |
| `DB_HOST` | PostgreSQL host, in Kubernetes the service name `baza`; empty disables saving |
| `DB_PORT` | PostgreSQL port, default `5432` |
| `DB_USER`, `DB_PASSWORD`, `DB_NAME` | database credentials and name, default user and database `studentownia` |
| `ADRES_SERWERA_SALI` | from v0.2: classroom server address from the board, e.g. `192.168.1.10:8000`; empty shows only local entries |

| File | Purpose |
| --- | --- |
| `k8s/*.yaml` | Kubernetes manifests used in L04; every container has a fixed tag and `imagePullPolicy: IfNotPresent` |
| `cmd/app/` | entry point of the app |
| `internal/` | packages: `web` (Studentownia pages and handlers), `store` (posts in PostgreSQL), `post` (nick, text and image limits), `xkcd` (random xkcd.com comic), `version` (version number and colour), `assets` (embedded Bulma 1.0.4, MIT License), `config` (environment variables) |

Switching with uncommitted changes:

```bash
git stash push -u   # save changes, including new files
git switch lab-03
git switch lab-04
git stash pop       # restore saved changes
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT, see [LICENSE](LICENSE).
