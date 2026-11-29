# kiw-lab-tasks

Laboratory tasks for the containerization and virtualization course.
The `main` branch holds only shared information. Each laboratory lives on its own branch, so switch to it before you start.

## Branches

| Branch | Laboratory |
| --- | --- |
| `lab-01` | L01: first containerised application (Go web server) |
| `lab-02` | L02: creating and managing containers (broken `Dockerfile` skeleton to fix, `.dockerignore`, `compose.yaml` with a commented `environment` key, `vscode-volume` for bind mounts) |
| `lab-03` | L03: container networks and Docker Compose (working `Dockerfile`, app instances connected by name through `API_URL`) |

## Requirements

| Tool | Version | Used for |
| --- | --- | --- |
| `git` | 2.23+ (`git switch`) | cloning and switching branches |
| Docker | Docker Desktop with WSL 2 integration, or Docker Engine 24+ | building and running containers |
| `mise` (optional) | latest | installs the Go version pinned in `mise.toml` (Go 1.25.11) |
| `make` (optional) | GNU Make 4+ | shortcuts from `Makefile` |

Go is needed only to run the app outside a container: `mise install`, then `make run`.

## Getting started

```bash
git clone https://github.com/storm-legacy/kiwuis-labs.git
cd kiwuis-labs
git switch lab-03
```

The `Dockerfile` builds the app, and you write `compose.yaml` yourself during the laboratory.

| Command | Action |
| --- | --- |
| `serve` | default, web server on `PORT` (default `8080`), with JSON at `/api/info` and `/healthz` |
| `info` | prints the album number, base system and port |
| `healthcheck` | exit code 0 when the server answers `/healthz` |
| `get URL` | prints the response to `GET URL`, replaces `curl` missing from the base image |

| Variable | Meaning |
| --- | --- |
| `NUMER_ALBUMU` | album number shown on the page |
| `PORT` | server port, default `8080` |
| `API_URL` | optional address of another app instance, e.g. `http://api:8080`; the page then shows its data and resolved addresses, or the DNS or connection error |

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
