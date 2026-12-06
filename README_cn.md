<div align="center">
<a name="readme-top"></a>

# a2ax

**把已有 agent 服务接入 A2A v1.0 的网关**

一个 `a2ax.yml` 就能把**已有的 HTTP 或命令行 agent** 发布为官方 A2A v1.0 agent。<br/>
凭据在 YAML 中只写变量名，值由 `.env` 提供；文件本身永不存储 token 明文。<br/>
客户端发现 Agent Card、调用 JSON-RPC 或 REST 接口，`a2ax` 再把这一轮对话转发给上游。

[English](./README.md) · **简体中文** · [配置](./a2ax.yml) · [凭据模板](./.env.example)

[![][release-shield]][release-link] [![][go-shield]][go-link] [![][license-shield]][license-link] [![][lastcommit-shield]][lastcommit-link]
<br/>
[![][protocol-shield]][protocol-link] [![][tests-shield]][tests-link] [![][config-shield]][config-link]
</div>

<details>
<summary><kbd>目录</kbd></summary>

#### TOC

**开始使用**

- [✨ 特性](#-特性)
- [🚀 快速开始](#-快速开始)
- [🔌 接入方式](#-接入方式)

**配置与运行**

- [🔧 配置](#-配置)
- [🧰 示例](#-示例)
- [🛳 部署](#-部署)

**内部机制**

- [🔐 安全模型](#-安全模型)
- [📊 错误语义](#-错误语义)
- [🔨 开发](#-开发)

**信任与治理**

- [📚 文档](#-文档)
- [📝 许可证](#-许可证)
- [🤝 工程约定](#-工程约定)

</details>

## ✨ 特性

`a2ax` 是 A2A 网关：一个声明式 `a2ax.yml` 把已有 agent 服务通过 JSON-RPC、HTTP+JSON REST 和流式响应发布为 A2A v1.0 agent。凭据值放在 `.env` 或进程环境变量中，YAML 只通过 `token_env` 引用变量名。协议面由官方 [`a2a-go/v2`](https://github.com/a2aproject/a2a-go) SDK 提供；`a2ax` 只负责上游适配和配置边界。

```
A2A client ──Agent Card / JSON-RPC──┐
           ──HTTP+JSON REST─────────┤ a2ax ──HTTP 或 exec──> 已有 agent
                                    │  ├─ 官方 A2A v1.0 协议面
                                    │  └─ a2ax.yml + .env 配置
```

本项目只支持官方 v1.0 wire 格式。旧版 `message/send`、`/.well-known/agent.json` 和 v0.3 字段刻意不实现。

- 🔌 **官方 A2A v1.0** — `/.well-known/agent-card.json`、`SendMessage`、`SendStreamingMessage`、`GetTask`、`CancelTask`，任务状态由 SDK 管理。
- 🧩 **两类上游** — 用 JSON 调 HTTP 服务，或执行本地命令，把 prompt 放到 stdin 或单个参数中。
- 🛡 **配置即失败边界** — YAML 使用 `KnownFields(true)`；未知字段、非法 URL、错误枚举、缺失 token 值都在启动时失败。
- 🔒 **YAML 不含密钥** — `auth.token_env` 只写环境变量名；值来自 `.env` 或进程环境，不会进入公开 Card 或错误消息。
- 🪶 **很小的 Go 表面** — Go 1.26+，标准库加 `a2a-go/v2`、`godotenv` 与 `yaml.v3`；仓库内没有生成的 wire 代码。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🚀 快速开始

```bash
# 1. 需要 Go 1.26 或更高版本。协议版本由官方 SDK 决定。
go version

# 2. a2ax.yml 已提交，包含所有声明式配置。
#    只需复制凭据模板；.env 已 gitignore。
cp .env.example .env

# 3. 启动一个完全不懂 A2A 的普通 HTTP agent，监听 :9000。
go run ./examples/mock-agent
```

另开一个终端：

```bash
# 4. 先校验。它会检查 YAML 字段、URL、上游类型、命令参数、
#    token_env 名称和对应值，但不打印 token。
go run ./cmd/a2ax validate --config a2ax.yml --env-file .env

# 5. 在 127.0.0.1:8080 启动 A2A 网关，JSON-RPC 路径为 /a2a。
go run ./cmd/a2ax serve --config a2ax.yml --env-file .env
```

验证发现与真实任务：

```bash
curl -sS http://127.0.0.1:8080/.well-known/agent-card.json
go run github.com/a2aproject/a2a-cli@latest card get http://127.0.0.1:8080
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" "hello from a2ax"
```

示例 `a2ax.yml` 启用了 Bearer 鉴权，因此 CLI 需要 `.env` 中的 token。删除 `server.auth` 即可免鉴权运行。`send` 通过时会打印一个 completed 任务，artifact 以 `echo:` 开头。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔌 接入方式

### Agent Card

公开 Card 无需凭据，同时声明两种接口：

```bash
curl -sS http://127.0.0.1:8080/.well-known/agent-card.json
```

第一个接口是 `/a2a` 上的 JSON-RPC，第二个是公开基础 URL 上的 HTTP+JSON REST。两者都声明 `protocolVersion: "1.0"`。

### JSON-RPC

```bash
curl -sS http://127.0.0.1:8080/a2a \
  -H 'Content-Type: application/json' \
  -H 'A2A-Version: 1.0' \
  -H "Authorization: Bearer $A2AX_INBOUND_TOKEN" \
  -d '{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m1","role":"ROLE_USER","parts":[{"text":"hello"}]}}}'
```

没有 `server.auth` 时去掉 `Authorization` 头。

### 官方 A2A CLI

```bash
go run github.com/a2aproject/a2a-cli@latest card get http://127.0.0.1:8080
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" "hello from a2ax"
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" --stream "stream this"
```

### Go 库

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

`AgentCard()` 返回与 HTTP 端点相同的 Card，便于嵌入或测试。env file 传 `""` 表示只读进程环境变量。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔧 配置

配置沿用 `mcpx` 的划分：**`a2ax.yml` 描述网关结构；`.env` 只提供凭据值。** 进程环境变量始终覆盖 `.env`。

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
  # 删除此块即可免鉴权运行。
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
# .env — 上面 token_env 对应的值
A2AX_INBOUND_TOKEN=dev-inbound-token
LEGACY_AGENT_TOKEN=dev-upstream-token
```

### 字段说明

| 字段 | 必填 | 默认值 | 含义 |
| --- | --- | --- | --- |
| `agent.name` | 是 | - | 公开 Agent Card 名称。 |
| `agent.description` | 是 | - | 公开 Agent Card 描述。 |
| `agent.version` | 否 | `dev` | agent 自身版本字符串。 |
| `agent.public_url` | 是 | - | 用于生成 Agent Card 接口的公开基础 URL。 |
| `agent.skills` | 否 | 一个 `chat` skill | 要声明的 skill；每项需要 `id`、`name`、`description`、`tags`。 |
| `server.listen` | 否 | `127.0.0.1:8080` | 网关监听地址。 |
| `server.jsonrpc_path` | 否 | `/a2a` | JSON-RPC 路径；必须是绝对路径且不能是 `/`。 |
| `server.enable_rest` | 否 | `true` | 是否同时挂载 HTTP+JSON REST 路由。 |
| `server.auth` | 否 | none | `scheme: bearer` 加 `token_env` 启用入站鉴权。 |
| `upstream.type` | 是 | - | `http` 或 `exec`。 |
| `upstream.url` | http 必填 | - | 已有 agent 的绝对 `http(s)` URL。 |
| `upstream.command` | exec 必填 | - | 命令参数数组；不使用 shell。 |
| `upstream.prompt_mode` | 否 | `stdin` | `stdin` 写入标准输入；`arg` 作为最后一个参数追加。 |
| `upstream.timeout` | 否 | `30s` | 上游超时，也用于 SDK 的 inactivity 保护。 |
| `upstream.auth` | 否 | none | `scheme: bearer` 加 `token_env` 向上游发送 Bearer token。 |

容器或 secret manager 可保留 YAML，跳过 dotenv：

```bash
go run ./cmd/a2ax serve --config a2ax.yml --env-file=
```

### 上游约定

HTTP 上游收到：

```json
{"prompt": "...", "contextId": "...", "taskId": "...", "metadata": {}}
```

应返回 `{"text": "..."}` 或纯文本；也接受 `parts[].text` 数组。其他形状会被归一化为单个文本 artifact。

exec 上游默认通过 stdin 收到同一个 prompt，或在 `arg` 模式下作为最后一个参数收到。stdout 即答案。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧰 示例

`examples/mock-agent` 是一个可直接运行的 Go 服务，完全不懂 A2A。它接收上面的 JSON body，并返回 `echo: <prompt>`。

```bash
# 1. 上游（终端 1）：:9000 上的普通 HTTP 服务。
go run ./examples/mock-agent

# 2. 网关（终端 2）：A2A 在 :8080，上游在 :9000。
go run ./cmd/a2ax serve --config a2ax.yml --env-file .env

# 3a. 通过网关的 A2A 客户端。
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token" "hello"

# 3b. 或绕过 A2A，直接检查上游适配器。
go run ./cmd/a2ax invoke --config a2ax.yml --env-file .env --text "hello"
```

`invoke` 是排障命令：它先证明配置的上游可用，再判断是否是协议转换的问题。它不会打印 token 值。

修改 `a2ax.yml`（不是 `.env`）可以体验 exec 适配器：

```yaml
upstream:
  type: exec
  command: ["sh", "-c", "cat"]
  prompt_mode: stdin
  timeout: 30s
  auth: {scheme: none}
```

然后重新执行 `validate`、`serve` 和 `send`。命令数组通过 `exec.CommandContext` 传入，prompt 不会被拼进 shell 字符串。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🛳 部署

支持三种方式：Docker Compose（自带演示上游的本地完整栈）、独立二进制、把库嵌入已有 Go 服务。发布 GitHub Release 时，`release.yml` 会构建并发布远端镜像和 release 归档。

### `A` Docker Compose

```bash
cp .env.example .env
# 在 .env 中设置 A2AX_INBOUND_TOKEN，或像下面这样导出。
export A2AX_INBOUND_TOKEN=$(openssl rand -hex 24)
docker compose up -d --build

curl -sS http://127.0.0.1:8080/.well-known/agent-card.json
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 \
  --auth "Bearer $A2AX_INBOUND_TOKEN" "hello from compose"

docker compose down
```

Compose 在本地构建 `a2ax:dev`，并启动两个容器：网关和内置的 mock 上游。
`deploy/a2ax.docker.yml` 以只读方式挂载；它在容器内监听 `0.0.0.0:8080`，并把
`upstream.url` 指向 `http://demo:9000/invoke`。网关使用 `--env-file=`，凭据只来自进程环境；
`A2AX_INBOUND_TOKEN` 为空时启动即失败。Agent Card 是公开的，同时作为容器健康检查端点。

Compose 级变量是部署参数，不是网关配置字段：`A2AX_BIND` / `A2AX_PORT` 控制宿主机发布地址，
`A2AX_PUBLIC_URL` 覆盖 Agent Card 对外 URL，`A2AX_CONFIG_FILE` 指定自定义只读配置，
`A2AX_IMAGE` / `VERSION` 选择镜像名和 tag。受限网络可用 `BUILD_PROXY`、`GOPROXY`、
`ALPINE_MIRROR`、`APK_TIMEOUT` 调整构建。两个容器都以 uid 10001 运行，使用只读根文件系统
和 `cap_drop: ALL`。

发布产生的镜像为 `ariacompute/a2ax:<version>`、`quay.io/ariacompute/a2ax:<version>`
和 `ghcr.io/ariacompute/a2ax:<version>`（另有 `:latest`），均为
`linux/amd64,linux/arm64` 双架构。release 归档包含 `a2ax` 与 `mock-agent` 两个二进制、
配置、凭据模板和许可证。

### `B` 独立二进制

```bash
# 构建到 bin/a2ax（已 gitignore）。
go build -o bin/a2ax ./cmd/a2ax

# 生产环境通常只读取进程环境变量。
export A2AX_INBOUND_TOKEN=$(openssl rand -hex 24)
export LEGACY_AGENT_TOKEN=$(openssl rand -hex 24)
./bin/a2ax serve --config a2ax.yml --env-file= \
  --public-url https://a2ax.example.com --addr 0.0.0.0:8080
```

只有在 TLS 终止代理之后才监听 `0.0.0.0`；网关本身没有内置 TLS。`--public-url` 会把外部可见的基础 URL 写进 Agent Card。

### `C` 嵌入式服务

用 `a2ax.NewGateway` 放进已有 `http.Server`，挂上你自己的中间件，并复用 `gateway.Handler()`。任务状态默认在内存中，进程重启会丢失活动任务。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔐 安全模型

- 上游地址来自 `a2ax.yml`，不来自调用方。跨主机 HTTP 重定向会被拒绝。
- YAML 使用 `KnownFields(true)`；未知字段是启动失败，不会被静默忽略。
- 凭据在 YAML 中只以 `token_env` 名称出现；值从 `.env` 或进程环境读取，永不打印。
- `server.auth` 为 bearer 时，除 Agent Card 外的 A2A 端点都要求 `Authorization: Bearer <token>`；比较使用常量时间算法。
- exec 上游使用参数数组和 `exec.CommandContext`；配置命令与 prompt 都不会被 shell 解析。
- 上游调用有超时，响应体有大小上限，失败会转为 `TASK_STATE_FAILED` 和泛化状态消息。
- 任务存储是进程内的。TLS、限流和审计日志应由前置反向代理承担。

### 明确不覆盖

- 官方 A2A v0.3 / legacy wire 兼容
- 持久化 task store、push notification、多 worker 集群
- 完整 OAuth2/OIDC 授权服务器；只提供静态 Bearer 校验
- 内置 TLS 与服务发现

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📊 错误语义

| 场景 | 响应 |
| --- | --- |
| YAML 非法、未知字段、字段错误、token 值缺失 | 启动失败，并给出字段级消息 |
| JSON-RPC 信封损坏 | SDK JSON-RPC 错误 `-32700` / `-32600` |
| 未知方法或参数错误 | SDK JSON-RPC 错误（`-32601` / `-32602`） |
| 不支持的 `A2A-Version` | `-32009 VERSION_NOT_SUPPORTED` |
| Bearer token 缺失或错误 | HTTP 401，带 `WWW-Authenticate: Bearer` |
| 上游非 2xx、超时或响应过大 | 任务进入 `TASK_STATE_FAILED`，状态消息经过脱敏 |
| 上游调用成功 | artifact update 后进入 `TASK_STATE_COMPLETED` |

即使启用入站鉴权，Agent Card 端点也保持公开，因此客户端始终可以发现声明的安全方案。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔨 开发

```bash
gofmt -l .           # 格式检查；无输出表示通过
go vet ./...         # 静态检查
go build ./...       # 编译所有包
go test ./... -race  # 单元与集成测试，开启 race detector
docker compose config --quiet
docker compose up -d --build
docker compose down
```

目录结构：

```
a2ax.yml            已提交的声明式网关配置
.env.example        已提交的凭据模板；.env 本身被忽略
a2ax.go             公开 Go API：LoadConfig、NewGateway、Handler、AgentCard
cmd/a2ax            CLI：validate / serve / invoke
internal/config     YAML 解码、默认值、严格校验、token_env 解析
internal/upstream   HTTP 与 exec 适配器、限制、错误消息脱敏
internal/gateway    Agent Card、AgentExecutor、鉴权中间件、HTTP mux
examples/mock-agent 本地端到端验证用的普通 HTTP agent
Dockerfile          两阶段非 root 镜像（网关 + mock-agent）
docker-compose.yml  网关 + 演示上游栈
deploy/             容器专用 a2ax.docker.yml
.dockerignore       构建上下文过滤
```

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📚 文档

- [README.md](./README.md) — English
- [a2ax.yml](./a2ax.yml) — 声明式网关配置
- [.env.example](./.env.example) — `token_env` 引用的凭据值
- [docker-compose.yml](./docker-compose.yml) — 网关 + 演示上游栈
- [deploy/a2ax.docker.yml](./deploy/a2ax.docker.yml) — 容器专用声明式配置
- [.github/workflows/ci.yml](./.github/workflows/ci.yml) — PR 与 main 分支门禁
- [.github/workflows/release.yml](./.github/workflows/release.yml) — 镜像、二进制与校验和发布
- [go.mod](./go.mod) — 固定的官方 SDK、dotenv 与 YAML 版本
- [LICENSE](./LICENSE) — MIT 许可证

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📝 许可证

MIT。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🤝 工程约定

本仓库遵循 Harness Engineering：

- [`AGENTS.md`](AGENTS.md)：Agent 工程上下文入口与目录索引
- [`requirements.md`](requirements.md)：需求规格（功能边界 / 异常 / 验收，人审后编码）
- [`task.md`](task.md)：实施清单

<div align="right">

[![][back-to-top]](#readme-top)

</div>

---

<div align="center">

Copyright © 2026 [ariacompute][org]。<br/>
本项目使用 [MIT](./LICENSE) 许可证。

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
[protocol-link]: #-特性
[tests-shield]: https://img.shields.io/badge/tests-go_test_-race-555?style=flat-square&labelColor=black
[tests-link]: #-开发
[config-shield]: https://img.shields.io/badge/config-a2ax.yml%2B.env-555?style=flat-square&labelColor=black
[config-link]: ./a2ax.yml

[back-to-top]: https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square
