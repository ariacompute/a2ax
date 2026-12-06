<div align="center">
<a name="readme-top"></a>

# a2ax

**An A2A v1.0 gateway that turns an existing agent service into an A2A agent**

One `a2ax.yml` publishes **an existing HTTP or command-line agent** through the official A2A v1.0 protocol.<br/>
Credentials are named in the YAML and supplied by `.env`; the file itself never stores a token value.<br/>
Clients discover an Agent Card, call JSON-RPC or REST endpoints, and `a2ax` forwards the turn upstream.

**English** · [简体中文](./README_cn.md) · [Config](./a2ax.yml) · [Credentials](./.env.example)

[![][release-shield]][release-link] [![][go-shield]][go-link] [![][license-shield]][license-link] [![][lastcommit-shield]][lastcommit-link]
<br/>
[![][protocol-shield]][protocol-link] [![][tests-shield]][tests-link] [![][config-shield]][config-link]
</div>

<details>
<summary><kbd>Table of contents</kbd></summary>

#### TOC

**Get started**

- [✨ Features](#-features)
- [🚀 Quick start](#-quick-start)
- [🔌 Connecting](#-connecting)

**Configure & serve**

- [🔧 Configuration](#-configuration)
- [🧰 Examples](#-examples)
- [🛳 Deployment](#-deployment)

**Internals**

- [🔐 Security model](#-security-model)
- [📊 Error semantics](#-error-semantics)
- [🔨 Development](#-development)

**Trust & governance**

- [📚 Documentation](#-documentation)
- [📝 License](#-license)
- [🤝 Engineering conventions](#-engineering-conventions)

</details>

## ✨ Features

`a2ax` is an A2A gateway: one declarative `a2ax.yml` exposes an existing agent service as an A2A v1.0 agent through JSON-RPC, HTTP+JSON REST, and streaming. Credential values live in `.env` or the process environment and are referenced only by `token_env`. The protocol surface is provided by the official [`a2a-go/v2`](https://github.com/a2aproject/a2a-go) SDK; `a2ax` owns only the upstream adapter and configuration boundary.

```
A2A client ──Agent Card / JSON-RPC──┐
           ──HTTP+JSON REST─────────┤ a2ax ──HTTP or exec──> your existing agent
                                    │  ├─ official A2A v1.0 protocol surface
                                    │  └─ a2ax.yml + .env configuration
```

Only the official v1.0 wire format is supported. Legacy `message/send`, `/.well-known/agent.json`, and v0.3 field names are intentionally not implemented.

- 🔌 **Official A2A v1.0** — Agent Card at `/.well-known/agent-card.json`, `SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`, and SDK-managed task state.
- 🧩 **Two upstream kinds** — call an HTTP service with JSON, or execute a local command with the prompt on stdin or as one argument.
- 🛡 **Fail closed on config** — YAML uses `KnownFields(true)`; unknown keys, invalid URLs, bad enums, and missing token values are startup failures.
- 🔒 **No secrets in YAML** — `auth.token_env` names an environment variable; values stay in `.env` or process environment and never reach the public card or errors.
- 🪶 **Small Go surface** — Go 1.26+, standard library plus `a2a-go/v2`, `godotenv`, and `yaml.v3`; no generated wire code in this repo.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🚀 Quick start

```bash
# 1. Requires Go 1.26 or newer. The official SDK owns the A2A protocol version.
go version

# 2. a2ax.yml is committed and holds all declarative settings.
#    Copy only the credential template; .env is gitignored.
cp .env.example .env

# 3. Start a plain HTTP agent that knows nothing about A2A. It listens on :9000.
go run ./examples/mock-agent
```

In a second terminal:

```bash
# 4. Validate first. This checks YAML fields, URLs, upstream mode, command
#    arguments, token_env names, and their values without printing tokens.
go run ./cmd/a2ax validate --config a2ax.yml --env-file .env

# 5. Serve the A2A gateway on 127.0.0.1:8080 with JSON-RPC at /a2a.
go run ./cmd/a2ax serve --config a2ax.yml --env-file .env
```

Verify discovery and a real task:

```bash
curl -sS http://127.0.0.1:8080/.well-known/agent-card.json
go run github.com/a2aproject/a2a-cli@latest card get http://127.0.0.1:8080
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" "hello from a2ax"
```

The example `a2ax.yml` enables Bearer auth, so the CLI needs the token from `.env`. Remove `server.auth` to run without it. A passing `send` prints a completed task whose artifact begins with `echo:`.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔌 Connecting

### Agent Card

The public card is always available without credentials and advertises both transports:

```bash
curl -sS http://127.0.0.1:8080/.well-known/agent-card.json
```

The first interface is JSON-RPC at `/a2a`; the second is HTTP+JSON REST at the public base URL. Both declare `protocolVersion: "1.0"`.

### JSON-RPC

```bash
curl -sS http://127.0.0.1:8080/a2a \
  -H 'Content-Type: application/json' \
  -H 'A2A-Version: 1.0' \
  -H "Authorization: Bearer $A2AX_INBOUND_TOKEN" \
  -d '{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m1","role":"ROLE_USER","parts":[{"text":"hello"}]}}}'
```

Remove the `Authorization` header when `server.auth` is absent.

### Official A2A CLI

```bash
go run github.com/a2aproject/a2a-cli@latest card get http://127.0.0.1:8080
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" "hello from a2ax"
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" --stream "stream this"
```

### Go library

```go
cfg, err := a2ax.LoadConfig("a2ax.yml", ".env")
if err != nil {
    return err
}
gateway, err := a2ax.NewGateway(cfg)
if err != nil {
    return err
}

server := &http.Server{Addr: cfg.Server.Addr, Handler: gateway.Handler()}
return server.ListenAndServe()
```

`AgentCard()` returns the same card served over HTTP, which is useful for embedding or tests. Pass `""` as the env file to read only process environment variables.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔧 Configuration

Configuration follows the `mcpx` split: **`a2ax.yml` describes the gateway; `.env` supplies only credential values.** Process environment variables always override `.env`.

```yaml
# a2ax.yml
agent:
  name: legacy-agent
  description: Existing service exposed over A2A v1.0
  version: 1.0.0
  public_url: http://127.0.0.1:8080
  skills:
    - id: chat
      name: Chat
      description: Answer using the existing agent service
      tags: [chat]

server:
  listen: 127.0.0.1:8080
  jsonrpc_path: /a2a
  enable_rest: true
  # Remove this block to run without authentication.
  auth:
    scheme: bearer
    token_env: A2AX_INBOUND_TOKEN

upstream:
  type: http
  url: http://127.0.0.1:9000/invoke
  timeout: 30s
  auth:
    scheme: bearer
    token_env: LEGACY_AGENT_TOKEN
```

```dotenv
# .env — values for the token_env names above
A2AX_INBOUND_TOKEN=dev-inbound-token
LEGACY_AGENT_TOKEN=dev-upstream-token
```

### Field reference

| Field | Required | Default | Meaning |
| --- | --- | --- | --- |
| `agent.name` | yes | - | Public Agent Card name. |
| `agent.description` | yes | - | Public Agent Card description. |
| `agent.version` | no | `dev` | Agent's own version string. |
| `agent.public_url` | yes | - | Public base URL used to build Agent Card interfaces. |
| `agent.skills` | no | one `chat` skill | Advertised skills; each needs `id`, `name`, `description`, and `tags`. |
| `server.listen` | no | `127.0.0.1:8080` | Gateway listen address. |
| `server.jsonrpc_path` | no | `/a2a` | JSON-RPC path; must be absolute and not `/`. |
| `server.enable_rest` | no | `true` | Also mount HTTP+JSON REST routes. |
| `server.auth` | no | none | `scheme: bearer` plus `token_env` enables inbound auth. |
| `upstream.type` | yes | - | `http` or `exec`. |
| `upstream.url` | http only | - | Absolute `http(s)` URL of the existing agent. |
| `upstream.command` | exec only | - | Command argument array; no shell is involved. |
| `upstream.prompt_mode` | no | `stdin` | `stdin` writes the prompt to stdin; `arg` appends it as one argument. |
| `upstream.timeout` | no | `30s` | Upstream deadline, also used for the SDK inactivity guard. |
| `upstream.auth` | no | none | `scheme: bearer` plus `token_env` sends a Bearer token upstream. |

For containers or secret managers, keep the YAML and skip the dotenv file:

```bash
go run ./cmd/a2ax serve --config a2ax.yml --env-file=
```

### Upstream contract

An HTTP upstream receives:

```json
{"prompt": "...", "contextId": "...", "taskId": "...", "metadata": {}}
```

It should return `{"text": "..."}` or plain text. A `parts[].text` array is also accepted. Any other shape is normalized into a single text artifact.

An exec upstream receives the same prompt through stdin by default, or as the final argument in `arg` mode. Its stdout becomes the answer.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧰 Examples

`examples/mock-agent` is a runnable Go service that knows nothing about A2A. It receives the JSON body above and answers with `echo: <prompt>`.

```bash
# 1. Upstream (terminal 1): plain HTTP service on :9000.
go run ./examples/mock-agent

# 2. Gateway (terminal 2): A2A on :8080, upstream on :9000.
go run ./cmd/a2ax serve --config a2ax.yml --env-file .env

# 3a. A2A client over the gateway.
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" "hello"

# 3b. Or bypass A2A and check the upstream adapter itself.
go run ./cmd/a2ax invoke --config a2ax.yml --env-file .env --text "hello"
```

`invoke` is deliberately a troubleshooting command: it proves the configured upstream works before blaming protocol translation. It never prints a token value.

To try the exec adapter, edit `a2ax.yml`, not `.env`:

```yaml
upstream:
  type: exec
  command: ["sh", "-c", "cat"]
  prompt_mode: stdin
  timeout: 30s
  auth: {scheme: none}
```

Then rerun `validate`, `serve`, and `send`. The command array is passed to `exec.CommandContext`; the prompt is never concatenated into a shell string.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🛳 Deployment

Three supported paths: Docker Compose (a self-contained local stack), the standalone binary, and embedding the library. Published images and release archives are produced by `release.yml` when a GitHub release is published.

### `A` Docker Compose

```bash
cp .env.example .env
# Set A2AX_INBOUND_TOKEN in .env, or export it as below.
export A2AX_INBOUND_TOKEN=$(openssl rand -hex 24)
docker compose up -d --build

curl -sS http://127.0.0.1:8080/.well-known/agent-card.json
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 \
  --auth "Bearer $A2AX_INBOUND_TOKEN" "hello from compose"

docker compose down
```

Compose builds `a2ax:dev` locally and starts two containers: the gateway and a bundled
mock upstream. `deploy/a2ax.docker.yml` is mounted read-only; it listens on
`0.0.0.0:8080` inside the container and points `upstream.url` at `http://demo:9000/invoke`.
The gateway runs with `--env-file=`, so credentials come only from the process environment;
an empty `A2AX_INBOUND_TOKEN` fails closed at startup. The Agent Card is public and doubles
as the container healthcheck.

Compose-level variables are deployment settings, not gateway config fields:
`A2AX_BIND` / `A2AX_PORT` control the host publish address, `A2AX_PUBLIC_URL` overrides the
advertised Agent Card base URL, `A2AX_CONFIG_FILE` selects a custom read-only config, and
`A2AX_IMAGE` / `VERSION` select the built image name and tag. Optional build arguments
`BUILD_PROXY`, `GOPROXY`, `ALPINE_MIRROR`, and `APK_TIMEOUT` help in restricted networks.
Both containers run as uid 10001 with a read-only root filesystem and `cap_drop: ALL`.

Published images from a release are `ariacompute/a2ax:<version>`,
`quay.io/ariacompute/a2ax:<version>`, and `ghcr.io/ariacompute/a2ax:<version>`
(plus `:latest`), all built for `linux/amd64,linux/arm64`. Release archives include
both `a2ax` and `mock-agent`, the config, the credential template, and the license.

### `B` Standalone binary

```bash
# Build into bin/a2ax (gitignored).
go build -o bin/a2ax ./cmd/a2ax

# Production normally reads only process environment variables.
export A2AX_INBOUND_TOKEN=$(openssl rand -hex 24)
export LEGACY_AGENT_TOKEN=$(openssl rand -hex 24)
./bin/a2ax serve --config a2ax.yml --env-file= \
  --public-url https://a2ax.example.com --addr 0.0.0.0:8080
```

Listen on `0.0.0.0` only behind a TLS terminator; the gateway has no built-in TLS. `--public-url` writes the externally visible base URL into the Agent Card.

### `C` Embedded service

Use `a2ax.NewGateway` inside an existing `http.Server`, attach your own middlewares, and reuse `gateway.Handler()`. Task state is in-memory by default, so a process restart drops active tasks.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔐 Security model

- The upstream destination comes from `a2ax.yml`, never from a caller. HTTP redirects to a different host are rejected.
- YAML decoding uses `KnownFields(true)`; an unknown key is a startup failure, not a silently ignored typo.
- Credentials appear only as `token_env` names in YAML; values are read from `.env` or process environment and never printed.
- With `server.auth` set to bearer, every A2A endpoint except the Agent Card requires `Authorization: Bearer <token>`; comparison is constant-time.
- Exec upstreams use an argument array and `exec.CommandContext`; no shell parses the configured command or prompt.
- Upstream calls have a deadline, response bodies are bounded, and failures become `TASK_STATE_FAILED` with a generic message.
- Task storage is process-local. Put the gateway behind a reverse proxy for TLS, rate limiting, and audit logging.

### Explicitly out of scope

- Official A2A v0.3 / legacy wire compatibility
- Persistent task store, push notifications, and multi-worker clusters
- Full OAuth2/OIDC authorization server; only static Bearer verification is included
- Built-in TLS and service discovery

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📊 Error semantics

| Situation | Response |
| --- | --- |
| Invalid YAML, unknown key, bad field, missing token value | Startup failure with a field-level message |
| Malformed JSON-RPC envelope | SDK JSON-RPC error `-32700` / `-32600` |
| Unknown method or invalid params | SDK JSON-RPC error (`-32601` / `-32602`) |
| Unsupported `A2A-Version` | `-32009 VERSION_NOT_SUPPORTED` |
| Missing or wrong Bearer token | HTTP 401 with `WWW-Authenticate: Bearer` |
| Upstream non-2xx, timeout, or oversized body | Task ends in `TASK_STATE_FAILED` with a sanitized status message |
| Successful upstream call | Artifact update followed by `TASK_STATE_COMPLETED` |

The Agent Card endpoint stays public even when inbound auth is enabled, so clients can always discover the advertised security scheme.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔨 Development

```bash
gofmt -l .           # formatting check; empty output is success
go vet ./...         # static checks
go build ./...       # compile all packages
go test ./... -race  # unit and integration tests with the race detector
docker compose config --quiet
docker compose up -d --build
docker compose down
```

Layout:

```
a2ax.yml            committed declarative gateway configuration
.env.example        committed credential template; .env itself is ignored
a2ax.go             public Go API: LoadConfig, NewGateway, Handler, AgentCard
cmd/a2ax            CLI: validate / serve / invoke
internal/config     YAML decoding, defaults, strict validation, token_env resolution
internal/upstream   HTTP and exec adapters, limits, redaction-safe errors
internal/gateway    Agent Card, AgentExecutor, auth middleware, HTTP mux
examples/mock-agent plain HTTP agent for local end-to-end verification
Dockerfile          two-stage non-root image (gateway + mock-agent)
docker-compose.yml  gateway + demo upstream stack
deploy/             container-only a2ax.docker.yml
.dockerignore       build context filter
```

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📚 Documentation

- [README_cn.md](./README_cn.md) — 中文说明
- [a2ax.yml](./a2ax.yml) — declarative gateway configuration
- [.env.example](./.env.example) — credential values referenced by `token_env`
- [docker-compose.yml](./docker-compose.yml) — gateway + demo upstream stack
- [deploy/a2ax.docker.yml](./deploy/a2ax.docker.yml) — container-ready declarative config
- [.github/workflows/ci.yml](./.github/workflows/ci.yml) — pull-request and main-branch gate
- [.github/workflows/release.yml](./.github/workflows/release.yml) — images, binaries, checksums
- [go.mod](./go.mod) — pinned official SDK, dotenv, and YAML versions
- [LICENSE](./LICENSE) — MIT license

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📝 License

MIT.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🤝 Engineering conventions

This repository follows Harness Engineering:

- [`AGENTS.md`](AGENTS.md): entry point and directory index for agent engineering context
- [`requirements.md`](requirements.md): requirement spec (scope / errors / acceptance, reviewed by a human before coding)
- [`task.md`](task.md): implementation checklist

<div align="right">

[![][back-to-top]](#readme-top)

</div>

---

<div align="center">

Copyright © 2026 [ariacompute][org]. <br/>
This project is [MIT](./LICENSE) licensed.

</div>

<!-- LINK GROUP -->

[org]: https://github.com/ariacompute

[release-shield]: https://img.shields.io/github/v/release/ariacompute/a2ax?style=flat-square&labelColor=black&color=555
[release-link]: https://github.com/ariacompute/a2ax/releases
[go-shield]: https://img.shields.io/github/go-mod/go-version/ariacompute/a2ax?style=flat-square&labelColor=black&color=555
[go-link]: ./go.mod
[license-shield]: https://img.shields.io/github/license/ariacompute/a2ax?style=flat-square&labelColor=black&color=555
[license-link]: ./LICENSE
[lastcommit-shield]: https://img.shields.io/github/last-commit/ariacompute/a2ax?style=flat-square&labelColor=black&color=555
[lastcommit-link]: https://github.com/ariacompute/a2ax/commits

[protocol-shield]: https://img.shields.io/badge/A2A-v1.0-555?style=flat-square&labelColor=black
[protocol-link]: #-features
[tests-shield]: https://img.shields.io/badge/tests-go_test_-race-555?style=flat-square&labelColor=black
[tests-link]: #-development
[config-shield]: https://img.shields.io/badge/config-a2ax.yml%2B.env-555?style=flat-square&labelColor=black
[config-link]: ./a2ax.yml

[back-to-top]: https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square
