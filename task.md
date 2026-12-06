# task.md — a2ax 实施记录

> 对应 `requirements.md` **v1.3**。按阶段记录做了什么、怎么验证、与计划的偏差。
> 提交哈希以 `git log` 为准；本文件不固定引用历史提交。

## 阶段 0 — 仓库骨架

- `go.mod`：module `github.com/ariacompute/a2ax`，Go 1.26.0。
- 依赖：`github.com/a2aproject/a2a-go/v2 v2.9.0`（官方协议面）、
  `github.com/joho/godotenv v1.5.1`（`.env` 读取）、`gopkg.in/yaml.v3 v3.0.1`（YAML）。
- `.gitignore`：`.env`、`bin/`、`artifacts/` 等本地状态。
- 验收：`go build ./...` 通过。

## 阶段 1 — 配置层

- `internal/config/config.go`：公共 `Config / AgentConfig / SkillConfig / ServerConfig /
  UpstreamConfig`；私有 `fileConfig` 与 YAML 标签结构。
- 默认值：agent version `dev`、单个 `chat` skill、server `127.0.0.1:8080` + `/a2a` +
  REST 开启、upstream timeout `30s`、prompt mode `stdin`、auth `none`。
- `Decode`：`yaml.NewDecoder` + `KnownFields(true)`；空文件、裸数字时长、未知字段均报错。
- `applyDefaults` / `validate` / `resolve`：启动期一次性完成默认值、字段校验与凭据解析。
- 凭据：`token_env` 只存变量名；先 `os.LookupEnv`，再 `.env`；缺失或空值启动失败。

## 阶段 2 — 上游适配层

- `internal/upstream/upstream.go`：`Request`（prompt/contextId/taskId/metadata）、
  `Response`（text/metadata）、`Adapter` 接口，响应上限 1 MiB。
- `internal/upstream/http.go`：绝对 http(s) URL 校验、JSON POST、可选 Bearer、
  非 2xx 拒绝、同 host 重定向与跳数上限、JSON/纯文本响应归一。
- `internal/upstream/exec.go`：`exec.CommandContext` + 参数数组；`stdin` / `arg` 两种
  prompt 传递方式；stdout/stderr 分别限长；超时与取消归一为泛化错误。
- `internal/upstream/registry.go`：按 `upstream.type` 选择 HTTP 或 exec 适配器。

## 阶段 3 — A2A 网关层

- `internal/gateway/card.go`：由配置构造官方 Agent Card；JSONRPC + HTTP+JSON 双接口；
  streaming=true、pushNotifications=false；bearer 启用时声明安全方案。
- `internal/gateway/executor.go`：官方 `AgentExecutor` 实现；消息文本与 data part 归一为
  prompt；artifact 后进入 completed；失败进入 failed，错误文案不泄漏上游细节。
- `internal/gateway/auth.go`：Agent Card 免鉴权；其余路径 Bearer 校验；
  `subtle.ConstantTimeCompare`；401 + `WWW-Authenticate`。
- `internal/gateway/server.go`：官方 SDK handler + mux；inactivity timeout =
  `upstream.timeout + 5s`；REST 可按配置关闭。

## 阶段 4 — 公共 API 与 CLI

- `a2ax.go`：导出 `LoadConfig`、`NewUpstream`、`NewGateway`、`Handler`、`AgentCard`、
  `CallUpstream` 与配置/请求/响应类型别名。
- `cmd/a2ax/main.go`：
  - `validate`：加载配置并构造上游，输出 `configuration OK / agent / upstream`。
  - `serve`：加载配置，支持 `--addr` / `--public-url` 覆盖，打印 Card 与 RPC URL；
    SIGINT/SIGTERM 触发 10s 优雅退出。
  - `invoke`：用 `--text` 直呼上游，输出纯文本，便于区分协议问题与上游问题。
  - 通用参数：`--config` 默认 `a2ax.yml`，`--env-file` 默认 `.env`，空值表示只读进程环境。
- `examples/mock-agent/main.go`：普通 HTTP 服务，返回 `echo: <prompt>`。

## 阶段 5 — 测试与文档

- 测试覆盖：配置默认值与严格校验、token_env 解析顺序、HTTP 适配器、exec 适配器、
  Agent Card、鉴权、官方 SDK 端到端任务、CLI 分发与公共 API。
- 规模：26 个 `Test...` 函数，分布在 `a2ax_test.go`、`cmd/a2ax/main_test.go`、
  `internal/config/load_test.go`、`internal/upstream/http_test.go`、
  `internal/upstream/exec_test.go`、`internal/gateway/server_test.go`、
  `internal/gateway/executor_test.go`。
- 文档：`README.md` / `README_cn.md`、`AGENTS.md`、`requirements.md`、`task.md` 同步。
- 仓库未设 Makefile 或覆盖率门禁；不声称 100% 覆盖。CI/发布工作流见阶段 8。

## 阶段 6 — 配置模型迁移到 `a2ax.yml` + `.env`（v1.1）

- 背景：参考 `mcpx/mcpx.yaml`，把最初偏 env-only 的配置改为声明式 YAML + 凭据文件组合。
- 变更：
  - 新增已提交 `a2ax.yml`，包含 `agent` / `server` / `upstream` 全部非密设置。
  - 重写 `.env.example`，只保留 `A2AX_INBOUND_TOKEN` 与 `LEGACY_AGENT_TOKEN` 两个示例值。
  - `internal/config` 改用私有 `fileConfig` 结构 + `KnownFields(true)`；
    进程环境优先于 `.env`，空 `--env-file` 支持纯进程环境部署。
  - 公共 API 从旧入口调整为 `LoadConfig(configPath, envFile)`。
  - CLI 三个子命令统一增加 `--config` / `--env-file`。
  - 中英 README 改为 `mcpx` 风格，明确凭据只以变量名进入 YAML。
- 验证：
  - `go -C /home/lemonjia/my-tmp/ariacompute/a2ax fmt ./...` 与
    `gofmt -l /home/lemonjia/my-tmp/ariacompute/a2ax` 干净。
  - `go vet ./...`、`go build ./...`、`go test ./... -race` 全绿。
  - `go run ./cmd/a2ax validate --config a2ax.yml --env-file .env.example` 输出
    `configuration OK / agent: legacy-agent / upstream: http`。
  - 本地起 `examples/mock-agent` 与 `cmd/a2ax serve` 后，`curl` 与官方
    `a2a-cli card get` 均读到 A2A v1.0 双接口；`a2a-cli send --auth "Bearer
    dev-inbound-token" "hello from a2ax"` 返回 `TASK_STATE_COMPLETED`，artifact 为
    `echo: hello from a2ax`。
  - 临时服务已停止，`:8080` 与 `:9000` 无残留监听；本地 `.env` 未被覆盖。

## 阶段 7 — Docker Compose 部署（v1.2）

- 背景：参考 `mcpx` 的容器化形态，先在 `a2ax` 中补齐本地一键部署；远端镜像发布在阶段 8 接入。
- 新增文件：
  - `Dockerfile`：两阶段构建。`golang:1.27.3-alpine` 编译静态 `a2ax` 与 `mock-agent`；
    `alpine:3.21` 运行时仅装 `ca-certificates` / `tzdata`，创建 uid 10001 的 `a2ax` 用户。
  - `docker-compose.yml`：网关 + `demo` 两个服务；本地构建 `a2ax:dev`，默认只发布到
    `127.0.0.1:8080`；只读配置挂载、只读根文件系统、`tmpfs /tmp`、`cap_drop: ALL`。
  - `deploy/a2ax.docker.yml`：容器内 `0.0.0.0:8080`，上游 `http://demo:9000/invoke`，
    bearer `token_env: A2AX_INBOUND_TOKEN`。
  - `.dockerignore`：只放行 Go module、公共 API、`cmd`、`internal`、`examples`、
    `deploy` 与构建所需文件。
- 关键取舍：
  - `a2ax` 没有 `/healthz` 或版本戳命令；健康检查直接用公开的 Agent Card 路径，
    `VERSION` 只影响 compose 镜像 tag。
  - 网关用 `--env-file=`，容器里不读 `.env`；凭据只由 compose 从进程环境注入。
  - `--public-url` 把 `A2AX_PUBLIC_URL` 写进 Agent Card，不改变容器内监听地址。
  - BusyBox 自带 `wget`，无需额外安装；默认 `ALPINE_MIRROR=https://mirrors.aliyun.com`，
    可用构建参数改回官方 CDN。
- 验证（本机 Docker 29.1.3 / Compose 2.40.3）：
  - `docker compose config --quiet` 通过。
  - `docker build --network=host -t a2ax:dev .` 成功。
  - `docker compose up -d --build` 后 `a2ax` 与 `a2ax-demo` 均为 healthy。
  - Agent Card 声明 `a2ax-demo` 与两个 A2A v1.0 接口；官方 `a2a-cli card get` 成功。
  - 官方 `a2a-cli send -a http://127.0.0.1:8080 --auth "Bearer dev-inbound-token"
    "hello from compose"` 返回 `TASK_STATE_COMPLETED`，artifact 为 `echo: hello from compose`。

## 阶段 8 — CI 与发布工作流（v1.3）

- `.github/workflows/ci.yml`：push(main) / pull_request / workflow_dispatch；`contents: read`；
  gofmt、vet、build、`go test -race`、`docker compose config --quiet`；无 secrets。
- `.github/workflows/release.yml`：release published 触发；`concurrency: release`；
  `verify` → 并行 `image` / `binaries` → `checksums`。
- 镜像作业：先 `--load` 构建 amd64 `a2ax:smoke`，挂载临时 exec-upstream 配置，检查
  Agent Card 与官方 A2A CLI `send`；通过后推送 DockerHub / Quay.io / GHCR 的
  `<version>` 与 `latest`，平台 `linux/amd64,linux/arm64`。
- 二进制作业：五个平台交叉编译 `a2ax` 与 `mock-agent`；归档包含配置、`.env.example`、
  README、LICENSE；linux/amd64 额外做一次本地二进制冒烟；`checksums` 生成单一
  `SHA256SUMS.txt`。
- 关键取舍：
  - a2ax 没有版本戳命令或 `/healthz`，发布冒烟用 Agent Card + 官方 CLI `send`，
    版本追溯靠 release tag、image labels 和归档名。
  - tag 必须是 `vMAJOR.MINOR.PATCH`（可选后缀），裸版本用于镜像 tag 与归档名；
    不允许静默退回 `dev`。
  - heredoc 中的 YAML 由 GitHub Actions block scalar 去掉公共缩进后再交给 shell；
    已断言终止符 `YAML` 位于行首。
- 验证：
  - Python `yaml.safe_load` 解析两个 workflow 成功；CI jobs = `[verify]`，
    release jobs = `[verify, image, binaries, checksums]`；heredoc 终止符检查通过。
  - 本地构建 `a2ax` 二进制并用发布冒烟配置校验：缺 token 时按预期失败；加 token 后
    `configuration OK / agent: a2ax-release-smoke / upstream: exec`。
  - 本地启动该二进制后，Agent Card 含 `a2ax-release-smoke` 与 `protocolVersion: "1.0"`；
    官方 `a2a-cli send` 返回 `TASK_STATE_COMPLETED`，artifact 为 `release binary smoke`。
  - 真实 GitHub Actions 运行、三仓库推送和 release 资产上传待首次发布验证；
    本地环境没有相应 secrets 与 runner。

## 测试期发现并修复的问题

1. **YAML 严格解码测试夹具冲突**：`TestDecodeRejectsUnknownFields` 曾追加第二个顶层
   `agent:` 块，触发 `mapping key "agent" already defined`。改为在已有 `agent` 块内插入
   `extra: nope` 后通过；该夹具现在明确验证未知字段拒绝。
2. **旧 `.env` 与新配置模型不匹配**：本地 `.env` 仍是旧 env-only 模板。验证时改用
   `.env.example` 与显式进程环境，避免覆盖用户本机凭据。
3. **文档与代码口径风险**：README 示例曾易被误读为配置字段直接提供 token；
   已统一改为 `token_env` 变量名 + `.env` 值。
4. **Alpine 官方 CDN 拉包超时**：首次构建在 `apk add` 阶段两次 180s 超时；实测阿里云镜像
   1 秒内完成，且 BusyBox `wget` 已支持 `-qO-`。改为默认阿里云镜像、去掉多余的 `wget`
   包，并新增 `APK_TIMEOUT` 构建参数。

## 偏差与说明

- 配置分两层：YAML 私有 `fileConfig` 负责解码/校验，公共 `Config` 是已解析结果；
  这是为了把 token 明文限制在运行时结构，不让它进入 YAML 标签结构。
- 进程环境显式设空仍覆盖 `.env`：这是有意的 fail-closed 行为，避免部署环境残留空变量
  悄悄回退到文件里的旧值。
- `--addr` / `--public-url` 只在 `serve` 覆盖，不写回配置对象；它们解决部署差异，
  不引入第二个配置来源。
- SDK 的 inactivity timeout 比上游 timeout 多 5s，避免边缘超时时两条计时器相互抢先。
- 上游跨主机重定向按 host 字符串比较；不解析 IP、不跟随到不同 host，保持规则简单可审计。
- exec 的 `command` 是数组，`sh -c` 只有用户显式配置时才会出现；prompt 永远不参与
  shell 字符串拼接。
- 本地 Docker Compose 与远端发布镜像并存；CI/发布工作流已在阶段 8 接入。仍不提供
  持久化 task store，文档不描述该能力。

## 后续待办

- [x] 本地 Docker Compose 镜像与非 root 运行时配置。
- [x] CI：gofmt / vet / build / `go test -race` / compose config。
- [ ] 可选持久化 task store 与多 worker 支持。
- [ ] 可选指标、审计与请求限长端点。
