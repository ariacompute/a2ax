# AGENTS.md

面向 AI Agent 的工程上下文入口，渐进式披露：本文件只给骨架与硬性约束；配置细节看
`a2ax.yml` 与 `README.md`，行为契约看 `requirements.md`，实施记录看 `task.md`。

## 项目概述

`a2ax` 是一个 **A2A v1.0 网关**：用一份声明式 `a2ax.yml` 把已有的 HTTP 或命令行 agent
发布为官方 A2A agent。对外由官方 `a2a-go/v2` SDK 提供 Agent Card、JSON-RPC、HTTP+JSON
REST 与流式任务事件；`a2ax` 自己只负责配置边界和上游适配。

- 语言/运行时：Go 1.26.0（`go.mod` 声明），标准库 + `a2a-go/v2 v2.9.0` +
  `godotenv v1.5.1` + `yaml.v3 v3.0.1`。
- 配置模型：`a2ax.yml` 保存所有非密设置；`.env` 只保存凭据值；`.env.example` 是模板。
- 无数据库、无前端、无持久化、无框架；单二进制 + 本地 Docker Compose 部署，启动即编译配置。
- 上游只有两种：`http`（JSON POST）和 `exec`（参数数组 + stdin/arg 传 prompt）。
- 与本机其它仓库（`loop` / `mcpx`）无 import 关系，是独立 Go module。

## 分层与目录

```
a2ax.go              公共 API：LoadConfig / NewGateway / Handler / AgentCard / CallUpstream
cmd/a2ax             CLI：validate / serve / invoke
internal/config      YAML 解码、默认值、严格校验、token_env 解析
internal/upstream    HTTP 与 exec 适配器、超时、限长、错误归一
internal/gateway     Agent Card、AgentExecutor、鉴权中间件、HTTP mux
examples/mock-agent  普通 HTTP agent，用于本地端到端验证
Dockerfile           两阶段镜像：静态二进制 + 非 root 运行时
docker-compose.yml   网关 + 内置 demo 上游栈
deploy/              容器专用 a2ax.docker.yml
.dockerignore        构建上下文过滤
a2ax.yml             已提交的声明式配置；非密设置唯一来源
.env.example         已提交的凭据模板；.env 本身被 gitignore
README.md / README_cn.md  人读手册
requirements.md      行为契约与验收标准
task.md              实施记录与验证证据
```

依赖方向（单向）：

```
config ← config.LoadConfig / 所有层只读
upstream ← gateway / 公共 API / CLI
gateway ← 公共 API / CLI
官方 a2a-go SDK ← gateway（协议表面由 SDK 拥有）
```

`internal/gateway` 不自行实现 A2A 协议帧；`internal/upstream` 不读取入站凭据；
`internal/config` 的 YAML 标签结构不保存 token 明文，已解析的 `Config` 只在运行时持有。

## 硬性约定

### 配置

- `a2ax.yml` 是唯一的声明式配置；新增设置先改 `internal/config`，再同步 `a2ax.yml`、
  README 中英、本文件、`requirements.md` 和 `task.md`。
- YAML 解码使用 `yaml.NewDecoder` + `KnownFields(true)`；未知字段、拼写错误、空文件、
  裸数字时长一律启动失败。
- 凭据在 YAML 中只能写成 `token_env: NAME`，`NAME` 匹配 `^[A-Za-z_][A-Za-z0-9_]*$`；
  YAML、Agent Card、日志、错误消息禁止出现 token 明文。
- 解析顺序：先 `Decode` + `applyDefaults` + `validate`，再解析凭据。凭据先查进程环境，
  再查 `--env-file`；进程变量即使被显式设为空也算覆盖，会导致启动失败。
- `--env-file=` 表示只读进程环境；`.env` 不存在不算错误，存在但解析失败则启动失败。
- `agent.public_url` 只用于构造对外 Agent Card 接口；`server.listen` 才是监听地址。
- `upstream.type` 只能是 `http` 或 `exec`；`http` 必须有绝对 http(s) URL，`exec`
  必须有非空命令数组；`prompt_mode` 只能是 `stdin` 或 `arg`。

### 协议

- 只支持官方 A2A v1.0。禁止实现 `message/send`、`/.well-known/agent.json` 或 v0.3 兼容层。
- Agent Card 路径由官方 SDK 提供：`/.well-known/agent-card.json`；JSON-RPC 默认 `/a2a`；
  `server.enable_rest: true` 时在根路径挂载 HTTP+JSON REST。
- Agent Card 声明 streaming=true、pushNotifications=false；输入模式 text/plain + application/json，
  输出模式 text/plain。
- 任务状态、事件序列与协议错误由 `a2a-go/v2` 管理；`a2ax` 的 executor 只做
  `submitted → working → artifact → completed/failed` 这一条链。
- 上游失败只产生 `TASK_STATE_FAILED` 与泛化消息 `upstream agent invocation failed`，
  不回显上游响应体、凭据或命令细节。

### 安全

- `server.auth.scheme` 仅 `none|bearer`；启用 bearer 时，除 Agent Card 外所有端点都要求
  `Authorization: Bearer <token>`，比较使用 `crypto/subtle.ConstantTimeCompare`。
- 401 返回 `WWW-Authenticate: Bearer` 与固定 JSON 错误体；Agent Card 始终公开，便于发现。
- HTTP 上游地址来自配置，不来自调用方；重定向必须同 host 且有跳数上限，跨主机直接拒绝。
- HTTP 上游响应上限 1 MiB；非 2xx 至多 drain 4096 字节；exec stdout 上限 1 MiB、stderr 4096 字节。
- exec 使用 `exec.CommandContext` 与参数数组；prompt 只经 stdin 或作为最后一个参数传入，
  绝不拼接进 shell 字符串。
- 上游超时来自 `upstream.timeout`；SDK inactivity timeout 为 `upstream.timeout + 5s`。

### 公共 API 与 CLI

- 公共入口是 `LoadConfig(configPath, envFile)`；传空 `envFile` 表示只用进程环境。
- `validate` 只加载并校验配置/上游，不发网络请求，不打印 token。
- `serve` 的 `--addr` 与 `--public-url` 在配置加载后覆盖；它们是部署参数，不是新的配置来源。
- `invoke` 是排障命令，绕过 A2A 直接调用上游；`--text` 必填。

### 容器

- `Dockerfile` 两阶段构建：Alpine 编译静态 `a2ax` 与 `mock-agent`；运行时复制两者，
  以 uid 10001 的 `a2ax` 用户运行，不写入任何应用状态。
- 容器内配置只读挂载到 `/etc/a2ax/a2ax.yml`；容器版监听 `0.0.0.0:8080`，上游指向同栈
  `demo:9000`；compose 用 `--public-url` 覆盖对外 Agent Card URL。
- 网关用 `--env-file=`，凭据只来自进程环境；`A2AX_INBOUND_TOKEN` 为空即启动失败。
- compose 只把端口发布到宿主机 `127.0.0.1:8080`（可用 `A2AX_BIND` / `A2AX_PORT` 覆盖）；
  两个服务都使用 `read_only: true`、`cap_drop: ALL`、`no-new-privileges`。
- 健康检查使用公开的 Agent Card 路径；demo 上游使用其 `/healthz`。
- 本地开发用 `docker compose` 构建；远端镜像由 `release.yml` 在 release 发布时构建推送。

### CI 与发布

- `.github/workflows/ci.yml`：push(main) / pull_request / workflow_dispatch 触发；只读执行
  gofmt、vet、build、`test -race`、`docker compose config --quiet`；不使用 secrets。
- `.github/workflows/release.yml`：由 `release: published` 触发；`concurrency: release`
  保证 `:latest` 只来自最新一次发布。
- 发布作业顺序：`verify` → 并行 `image` / `binaries` → `checksums`；任一冒烟失败不得推送
  或上传资产。
- 镜像推送 DockerHub `ariacompute/a2ax`、Quay.io `quay.io/ariacompute/a2ax` 与
  GHCR `ghcr.io/ariacompute/a2ax`，平台 `linux/amd64,linux/arm64`，tag 为裸版本与 `latest`。
- 二进制矩阵覆盖 linux/darwin amd64+arm64 与 windows/amd64；归档含 `a2ax`、
  `mock-agent`、`a2ax.yml`、`.env.example`、`LICENSE`、`README.md`。
- 发布冒烟使用 Agent Card + 官方 A2A CLI `send`，临时配置用 `/bin/cat` 作 exec 上游；
  不依赖版本戳命令或 compose 专用主机名。
- 必需 secrets：`DOCKERHUB_USERNAME` / `DOCKERHUB_TOKEN`、
  `QUAY_USERNAME` / `QUAY_TOKEN`、`ARIACOMPUTE_TOKEN`（packages:write）。

## 常用命令

```bash
gofmt -l .                                        # 格式检查；无输出为通过
go vet ./...                                      # 静态检查
go build ./...                                    # 编译全部包
go test ./... -race                               # 单元与集成测试
go run ./cmd/a2ax validate --config a2ax.yml --env-file .env
go run ./cmd/a2ax serve --config a2ax.yml --env-file .env
go run ./cmd/a2ax invoke --config a2ax.yml --env-file .env --text "hello"
go run ./examples/mock-agent                      # 演示上游，:9000
```

Compose 部署：

```bash
export A2AX_INBOUND_TOKEN=$(openssl rand -hex 24)
docker compose config --quiet
docker compose up -d --build
docker compose ps
docker compose logs a2ax
docker compose down
```

官方 CLI 冒烟（需先起 mock-agent 与 gateway，或先起 compose）：

```bash
go run github.com/a2aproject/a2a-cli@latest card get http://127.0.0.1:8080
go run github.com/a2aproject/a2a-cli@latest send -a http://127.0.0.1:8080 \
  --auth "Bearer dev-inbound-token" "hello from a2ax"
```

## 测试要求

- 全离线：上游用 `httptest.Server` 或本地进程；不要依赖公网、DNS 或真实凭据。
- 当前共 26 个 `Test...` 函数，覆盖 config、upstream、gateway、CLI 与公共 API；
  `go test ./... -race` 全绿。仓库暂未设置覆盖率门禁，不声称 100% 覆盖。
- 新增行为必须同时覆盖正常与异常路径；安全类至少覆盖：未知 YAML 字段、凭据缺失、
  非法 token_env、跨主机重定向、非 2xx、响应超限、exec 失败与超时。
- 改配置字段必须同步：实现、单测、`a2ax.yml`（如适用）、README 中英、
  `requirements.md`、`task.md` 与本文件；只改代码不改文档视为未完成。

## 注意事项

- 不支持配置热重载；改 YAML 或 `.env` 后重启进程。
- 任务状态在 SDK 进程内存中；重启即失效，这不是缺陷。
- 不提供内置 TLS、OAuth2/OIDC 授权服务器、持久化任务存储、push notification 或
  多 worker 集群；对外暴露请前置 TLS 终止代理与访问控制。CI/发布工作流已接入，
  但二进制没有版本戳命令，版本追溯依赖 release tag、镜像 label 和归档名。
- `.env` 已 gitignore；不要提交真实 token，也不要把 `dev-inbound-token` 之类的示例值
  当作生产凭据。
- `go.sum` 是依赖事实来源；依赖变更必须同时更新 `go.mod` 与 `go.sum`。
- 命名空间只使用 `token_env` 变量名；`A2AX_INBOUND_TOKEN` 与 `LEGACY_AGENT_TOKEN`
  只是示例配置里的名字，不是保留环境变量。

## 需求状态

| 版本 | 内容 | 状态 |
| --- | --- | --- |
| v1 | A2A v1.0 网关：官方 SDK、Agent Card、JSON-RPC/REST、HTTP 与 exec 上游、CLI、示例、双语文档、单测 | 已实现 |
| v1.1 | `mcpx` 风格配置：`a2ax.yml` 持有非密设置，`.env` / `.env.example` 只放凭据；严格 YAML、进程环境优先、`--config` / `--env-file`、中英文档与契约同步 | 已实现 |
| v1.2 | 参考 `mcpx` 的 Docker Compose 部署：两阶段非 root 镜像、只读配置挂载、回环发布、内置 demo 上游、Agent Card 健康检查 | 已实现 |
| v1.3 | 参考 `mcpx` 的 CI/发布工作流：CI 门禁、release 触发、三仓库双架构镜像、跨平台归档、单一 SHA256SUMS、Agent Card + A2A CLI 冒烟 | 已实现 |
| 后续 | 可选持久化 task store、指标与审计端点 | 未开始 |
