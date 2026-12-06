# requirements.md — a2ax（A2A v1.0 网关）

> 功能边界 / 配置契约 / 协议契约 / 安全模型 / 异常语义 / 验收标准。
> 当前实现对应 **v1.3**（声明式配置 + Compose 部署 + CI/发布工作流）；实施记录见 `task.md`，
> 人读手册见 `README.md` / `README_cn.md`。

## 1. 功能边界

### 1.1 范围内

- **A2A v1.0 网关**：把单个已有 HTTP 或命令行 agent 发布为官方 A2A agent，使用
  `a2a-go/v2` 提供的 Agent Card、JSON-RPC、HTTP+JSON REST 与流式任务事件。
- **声明式配置**：`a2ax.yml` 描述 agent 元数据、server、upstream；`.env` 只保存
  `token_env` 对应的值；进程环境优先于 `.env`。
- **两类上游**：HTTP JSON POST；exec 命令数组 + prompt 走 stdin 或单个参数。
- **可选入站鉴权**：静态 Bearer；Agent Card 保持公开以暴露安全方案。
- **CLI**：`validate`（启动前体检）、`serve`（运行网关）、`invoke`（绕过 A2A 直接调上游排障）。
- **Go 库**：`LoadConfig`、`NewGateway`、`Handler`、`AgentCard`、`CallUpstream`。
- **可运行示例**：`examples/mock-agent` 返回 `echo: <prompt>`，用于本地端到端验证。
- **容器部署**：本地 Dockerfile + `docker-compose.yml` 一键启动网关和内置 demo 上游；
  非 root、只读挂载、回环发布、进程环境凭据、Agent Card 健康检查。
- **CI/发布**：push(main) / PR 只读门禁；release published 触发三仓库双架构镜像、
  跨平台二进制归档、单一 SHA256SUMS 与发布前 A2A 冒烟。
- **双语文档**：README 中英、AGENTS、requirements、task 与实现同步。

### 1.2 范围外

- 官方 A2A v0.3 / legacy `message/send` / `/.well-known/agent.json` 兼容。
- 配置热重载；改配置需重启。
- 持久化 task store、push notification、多 worker 集群。
- 完整 OAuth2/OIDC 授权服务器；只提供静态 Bearer 校验。
- 内置 TLS、服务发现、配置热重载、多租户/配额。
- 多上游编排、工具映射、配额、计费、缓存。
- 在日志、Agent Card 或错误体中返回 token 明文。

## 2. 配置契约

### 2.1 解码与解析规则

| 项 | 约定 |
| --- | --- |
| 文件 | `a2ax.yml`，YAML；同结构 JSON 也由 YAML 解析器接受 |
| 未知字段 | 启动失败（`KnownFields(true)`） |
| 空文件 | 启动失败 |
| 时长 | 字符串如 `30s` / `1m30s`；裸数字报错 |
| 顺序 | `Decode` → `applyDefaults` → `validate` → 解析 `token_env` |
| 凭据来源 | 先 `os.LookupEnv`，再 `--env-file`；`--env-file=` 表示只读进程环境 |
| `.env` 缺失 | 不报错；存在但解析失败则启动失败 |
| 空进程变量 | 仍是有效覆盖，会导致 `token_env ... is empty` 启动失败 |

### 2.2 `agent`

| 字段 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- |
| `name` | 是 | — | Agent Card 名称 |
| `description` | 是 | — | Agent Card 描述 |
| `version` | 否 | `dev` | agent 自身版本字符串 |
| `public_url` | 是 | — | 绝对 http(s) URL；用于构造 Card 接口，不用于监听 |
| `skills[]` | 否 | 一个 `chat` skill | 每项至少需要 `id`、`name`、`description` |
| `skills[].tags` | 否 | `["general"]` | 标签数组 |
| `skills[].examples` / `input_modes` / `output_modes` | 否 | 空 | 原样进入 Card |

### 2.3 `server`

| 字段 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- |
| `listen` | 否 | `127.0.0.1:8080` | 监听地址 |
| `jsonrpc_path` | 否 | `/a2a` | 必须是绝对路径且不能是 `/` |
| `enable_rest` | 否 | `true` | 在根路径挂载 HTTP+JSON REST |
| `auth.scheme` | 否 | `none` | 只允许 `none` 或 `bearer` |
| `auth.token_env` | bearer 必填 | — | 合法环境变量名；对应值非空 |

### 2.4 `upstream`

| 字段 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- |
| `type` | 是 | — | `http` 或 `exec` |
| `url` | http 必填 | — | 绝对 http(s) URL |
| `command` | exec 必填 | — | 非空参数数组；不使用 shell |
| `prompt_mode` | 否 | `stdin` | `stdin` 或 `arg` |
| `timeout` | 否 | `30s` | 上游超时；SDK inactivity timeout 额外 +5s |
| `auth.scheme` | 否 | `none` | `none` 或 `bearer` |
| `auth.token_env` | bearer 必填 | — | 合法环境变量名；对应值非空 |

### 2.5 校验失败示例（均为启动失败）

| 场景 | 结果 |
| --- | --- |
| 未知 YAML 字段、空配置、裸数字时长 | 拒绝 |
| `agent.name` / `description` 为空，`public_url` 非绝对 http(s) | 拒绝 |
| `jsonrpc_path` 不以 `/` 开头或等于 `/` | 拒绝 |
| `auth.scheme` 非 `none|bearer`，bearer 缺合法 `token_env` | 拒绝 |
| `token_env` 对应值为空（含进程变量被显式设空） | 拒绝 |
| `upstream.type` 非法，http 缺 URL，exec 命令为空或含空元素 | 拒绝 |
| `prompt_mode` 非 `stdin|arg`，`timeout <= 0` | 拒绝 |

## 3. 协议与 API 契约

### 3.1 HTTP 表面

| 路径 | 说明 | 鉴权 |
| --- | --- | --- |
| `/.well-known/agent-card.json` | 官方 SDK 提供的静态 Agent Card | 始终公开 |
| `server.jsonrpc_path`（默认 `/a2a`） | A2A JSON-RPC | bearer 启用时需要 |
| `/`（`enable_rest: true`） | HTTP+JSON REST | bearer 启用时需要 |

`agent.public_url` + `jsonrpc_path` 组成 Card 的第一个接口（JSONRPC），
`agent.public_url` 组成第二个接口（HTTP+JSON）；两者都声明 `protocolVersion: "1.0"`。

### 3.2 任务执行链

1. 首次执行 yield `submitted`（已有 StoredTask 时跳过）。
2. yield `working`。
3. 把消息中的文本 part 拼成 prompt；data part 序列化为 JSON；合并 message metadata
   与 executor metadata。
4. 调用上游；成功则 yield 一个文本 artifact，状态变为 `completed`。
5. 失败则 yield `upstream agent invocation failed`，状态变为 `failed`。
6. 上游返回空文本时 artifact 使用 `(no output from upstream agent)`。

任务状态与事件对象由官方 SDK 管理；`a2ax` 不落盘、不自建协议帧。

### 3.3 官方 CLI 兼容

`a2a-cli card get <base-url>` 能读出名称、描述、版本、两个 v1.0 接口、streaming 与 skills；
`a2a-cli send -a <base-url> --auth "Bearer <token>" <text>` 能完成一次真实任务，
artifact 前缀为 `echo:`（示例上游）。

### 3.4 Go 库

- `LoadConfig(configPath, envFile)`：加载并解析配置；`envFile == ""` 表示只用进程环境。
- `NewGateway(cfg)`：构建官方 handler 与 Agent Card。
- `Handler()`：可嵌入任意 `http.Server`。
- `AgentCard()`：返回与 HTTP 端点一致的 Card。
- `CallUpstream(ctx, adapter, req)`：直接调用上游，供 `invoke` 与诊断使用。

## 4. 上游契约

### 4.1 HTTP 上游

- 请求：`POST <upstream.url>`，`Content-Type: application/json`。
- Body：`{"prompt":"...","contextId":"...","taskId":"...","metadata":{}}`；
  空字段按 `omitempty` 省略。
- 鉴权：配置 bearer 时发送 `Authorization: Bearer <token>`。
- 响应：`{"text":"..."}` 或 `{"parts":[{"text":"..."}]}` 或纯文本；
  JSON 中的 `metadata` 会回传到 `Response.Metadata`。
- 限制：2xx 才接受；响应超过 1 MiB 失败；重定向必须同 host 且有上限。

### 4.2 exec 上游

- `command[0]` 为可执行文件，其余为固定参数；不使用 shell。
- `stdin` 模式把 prompt 写入 stdin；`arg` 模式把 prompt 作为最后一个参数追加。
- stdout 作为 answer，超过 1 MiB 失败；stderr 最多保留 4096 字节用于错误构造。
- 超时或取消返回泛化错误；不把命令输出原样回给 A2A 客户端。

## 5. 安全模型

- **凭据**：YAML 只写变量名；值来自 `.env` 或进程环境；日志、Card、错误体不打印 token。
- **入站边界**：bearer 比较使用常量时间算法；401 带 `WWW-Authenticate: Bearer`。
- **上游边界**：目标只能来自 YAML；调用方不能改 URL；跨主机重定向拒绝。
- **执行边界**：exec 不用 shell；prompt 不参与命令构造。
- **资源边界**：HTTP/exec 均有超时与响应上限；上游失败归一为泛化消息。
- **进程边界**：任务状态在进程内；生产部署需前置 TLS 终止、限流与审计。

## 6. 容器部署契约

| 项 | 约定 |
| --- | --- |
| 镜像 | 两阶段构建；编译 `a2ax` 与 `mock-agent` 两个静态二进制；运行时 uid 10001 |
| 配置 | `deploy/a2ax.docker.yml` 只读挂载到 `/etc/a2ax/a2ax.yml`；`A2AX_CONFIG_FILE` 可覆盖源路径 |
| 监听 | 容器内 `0.0.0.0:8080`；compose 默认发布到宿主机 `127.0.0.1:8080` |
| 凭据 | `serve --env-file=`；只从进程环境读取 `A2AX_INBOUND_TOKEN` 等变量；缺 token 启动失败 |
| 上游 | `demo` 服务复用同一镜像运行 `/app/mock-agent`，网关指向 `http://demo:9000/invoke` |
| 对外 URL | `A2AX_PUBLIC_URL` 只覆盖 Agent Card 接口 URL，不改变监听地址 |
| 健康检查 | 网关探测公开 Agent Card；demo 探测 `/healthz` |
| 运行边界 | `read_only: true`、`tmpfs /tmp`、`cap_drop: ALL`、`no-new-privileges:true` |
| 构建参数 | `BUILD_PROXY`、`GOPROXY`、`ALPINE_MIRROR`、`APK_TIMEOUT` 均可由 compose 环境覆盖 |

compose 级变量是部署参数，不进入网关 YAML；`.env` 仍只承载凭据值。

## 7. CI 与发布契约

### 7.1 CI

| 项 | 约定 |
| --- | --- |
| 触发 | push(main)、pull_request、workflow_dispatch |
| 并发 | `ci-${{ github.ref }}`，新运行取代旧运行 |
| 权限 | `contents: read`，不使用 secrets |
| 门禁 | `gofmt -l .`、`go vet ./...`、`go build ./...`、`go test -race ./...`、`docker compose config --quiet` |
| 环境 | `GOPROXY=https://proxy.golang.org,direct`；CI 不做镜像构建或端口发布 |

### 7.2 发布

| 项 | 约定 |
| --- | --- |
| 触发 | `release: published`；tag 必须匹配 `vMAJOR.MINOR.PATCH` 可选后缀 |
| 并发 | `group: release`，`cancel-in-progress: true`，`:latest` 只能来自最新发布 |
| 版本 | tag 去 `v` 得裸版本；镜像 tag、归档名与 image labels 使用它；无二进制版本戳 |
| 作业 | `verify` → 并行 `image` / `binaries` → `checksums` |
| 镜像 | DockerHub `ariacompute/a2ax`、Quay.io `quay.io/ariacompute/a2ax`、GHCR `ghcr.io/ariacompute/a2ax`；`linux/amd64,linux/arm64`；`<version>` + `latest` |
| 发布前冒烟 | 先 `--load` 构建 amd64 镜像；挂载临时 exec 配置；校验 Agent Card 与官方 A2A CLI `send` |
| 二进制 | linux/darwin amd64+arm64、windows/amd64；包含 `a2ax`、`mock-agent`、配置、凭据模板、README、LICENSE |
| 校验和 | 所有归档下载到同一目录后生成**单个** `SHA256SUMS.txt`，避免矩阵格互相覆盖 |
| 失败边界 | 校验或冒烟失败时不得推送镜像，也不得上传发布资产 |
| secrets | `DOCKERHUB_USERNAME` / `DOCKERHUB_TOKEN`、`QUAY_USERNAME` / `QUAY_TOKEN`、`ARIACOMPUTE_TOKEN`（packages:write） |

## 8. 错误语义

| 场景 | 表现 |
| --- | --- |
| 配置错误 / 凭据缺失 / 上游构造失败 | CLI 启动失败，退出码 1，消息不含 token |
| 缺参数、未知命令、`invoke --text` 为空 | CLI 退出码 2 |
| Bearer token 缺失或错误 | HTTP 401 + `WWW-Authenticate: Bearer` |
| JSON-RPC 信封或方法错误 | 由官方 SDK 返回 v1.0 错误 |
| 上游非 2xx、超时、超限、exec 失败 | 任务进入 `TASK_STATE_FAILED` |
| 上游成功 | 文本 artifact 后进入 `TASK_STATE_COMPLETED` |

## 9. 验收标准

- [x] `gofmt -l .` 无输出；`go vet ./...` 与 `go build ./...` 通过。
- [x] `go test ./... -race` 全绿；当前 26 个 `Test...` 函数覆盖 config、upstream、
      gateway、CLI 与公共 API。
- [x] `validate --config a2ax.yml --env-file .env.example` 输出
      `configuration OK / agent: legacy-agent / upstream: http`。
- [x] Agent Card 可通过 curl 与官方 `a2a-cli card get` 读取，接口声明 A2A v1.0。
- [x] 官方 `a2a-cli send` 示例中启用 Bearer，任务完成且 artifact 为
      `echo: hello from a2ax`。
- [x] YAML 未知字段、非法 token_env、凭据缺失、exec 参数数组、跨主机重定向、
      上游非 2xx 与响应超限均有测试覆盖。
- [x] `docker compose config --quiet` 通过；`docker build --network=host -t a2ax:dev .`
      成功；`docker compose up -d --build` 后两个服务均为 healthy。
- [x] Compose 栈中 Agent Card 可读；官方 `a2a-cli send` 返回 completed，artifact 为
      `echo: hello from compose`。
- [x] `.github/workflows/ci.yml` 与 `.github/workflows/release.yml` YAML 可解析，
      heredoc 缩进后的 shell 脚本结构正确；CI 门禁与 release 作业依赖完整。
- [x] 本地复现发布冒烟：exec 上游 `/bin/cat` + Bearer；Agent Card 校验通过，官方
      `a2a-cli send` 返回 completed，artifact 为 `release binary smoke`。
- [x] `a2ax.yml`、`.env.example`、`Dockerfile`、`docker-compose.yml`、
      `deploy/a2ax.docker.yml`、`.dockerignore`、两 workflow、README 中英、`AGENTS.md`、
      `requirements.md`、`task.md` 与实现一致。

## 10. 变更记录

| 版本 | 内容 |
| --- | --- |
| v1 | 首个实现：官方 A2A v1.0 协议面、Agent Card、JSON-RPC/REST、HTTP 与 exec 上游、CLI、示例、双语文档、单测 |
| v1.1 | 参考 `mcpx` 改为 `a2ax.yml` + `.env`：声明式配置与凭据分离；严格 YAML；进程环境优先；`--config` / `--env-file`；`LoadConfig(configPath, envFile)`；文档与测试同步 |
| v1.2 | 参考 `mcpx` 增加 Docker Compose 部署：两阶段非 root 镜像、只读配置挂载、回环发布、内置 demo 上游、Agent Card 健康检查、镜像源/超时构建参数 |
| v1.3 | 参考 `mcpx` 增加 CI/发布工作流：CI 只读门禁、release 触发、三仓库双架构镜像、跨平台归档、单一 SHA256SUMS、Agent Card + A2A CLI 发布冒烟 |
