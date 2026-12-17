# Code Proxy 仓库协作规范

本文件适用于整个仓库。Codex 直接读取本文件，Claude Code 通过 [CLAUDE.md](CLAUDE.md) 导入。共用规则只在这里维护。面向用户的说明见 [中文指南](README.zh-CN.md) 和 [English README](README.md)。

## 工作边界

- 开始前检查 `git status -sb`、当前分支和 `git remote -v`。保留已有改动，推送目标是 `origin`（`fengyuzhe1201/code-proxy`）。`upstream` 用于参考原项目。
- 按用户要求区分修改、提交、推送、发布和部署。**commit & push 只推分支**，由 CI 构建 Dev 产物。只有明确要求发布时才创建并推送版本标签。发布和本机安装、服务重启分别处理。
- 不擅自改写历史、强推、移动或删除已发布标签及 Release。保留原项目署名、MIT 许可证和第三方许可声明。
- 不把密钥、令牌、数据库、日志、构建包或本地配置加入 Git。使用用户授权的现有凭据，不回显密钥。本机测试优先复用 `~/.config/api-keys/code-proxy.key`，不要复制到仓库或临时文件。

## 版本管理

| 渠道 | 版本示例 | 触发与分发 |
| --- | --- | --- |
| Dev | `v1.2.0-dev.20261217.42+abcdef0` | 推送分支，生成保留 14 天的 Actions 产物，不创建 GitHub Release |
| Preview | `v1.2.0-preview.1` | 推送预览标签，创建 Pre-release，保持 Latest 不变 |
| Stable | `v1.1.1` | 推送正式标签，创建 Latest。稳定的 `v1.1.x` 属于 LTS 维护系列 |

- 合并同类改动后再发版。兼容修复递增 PATCH，新增兼容功能递增 MINOR，不兼容变化递增 MAJOR。预览版以目标正式版本为基准，序号从 1 递增。不要为每个提交升级正式版本。
- [scripts/release.py](scripts/release.py) 管理 `NEXT`、版本格式、LTS 判断和构建元数据。Dev 使用 UTC 日期、CI 运行序号（本地使用 UTC 时间）及短 SHA。改变目标版本时同步更新 [版本测试](scripts/test_release.py) 和文档。
- [CI](.github/workflows/ci.yml) 负责分支构建及 PR 验证，[Release](.github/workflows/release.yml) 负责标签发布。渠道变化时一起检查这两个工作流。
- [build.js](frontend/src/build.js) 读取构建信息，[VersionBadge.vue](frontend/src/components/VersionBadge.vue) 显示短版本与徽标，[About.vue](frontend/src/views/About.vue) 展示完整版本、渠道、提交和时间。不要在页面写死当前版本。
- 历史上的同名 `v1.1.0` 已被替换，LTS 基线提交是 `3594c45`。核对旧安装包时同时检查提交号和对应的 SHA-256。此次重整是一次性操作。

## 代码与构建

- [backend/main.go](backend/main.go) 初始化 SQLite、账号管理器、模型提供方和 HTTP 服务。默认端口为 `3456`，Client 在 `127.0.0.1:3458` 转发。配置见 [config.go](backend/modules/config/config.go)，包括 `PORT`、`DATA_DIR`（默认 `~/.code-proxy`）、`WORK_DIR`、`CLAUDE_MODEL` 和 `USE_ACP`。
- 请求从 `POST /v1/chat/completions` 进入 [api](backend/modules/api)，经鉴权、模型前缀与推理强度解析、账号选择和 `Provider.Execute`，返回 Chat 或 SSE 并记录用量。模型格式为 `{prefix}/{model}:{effort}`，按 [registry.go](backend/modules/provider/registry.go) 核对 `cli-cc/`、`cli-codex/`、`cli-gc/` 等路由。
- [provider](backend/modules/provider) 管理 CLI、API、Codex 进程池和会话。[account](backend/modules/account) 管理账号选择与冷却，[auth](backend/modules/auth) 处理 OAuth 和 PKCE，[database](backend/modules/database) 管理 SQLite 和启动迁移。
- [tunnel](backend/modules/tunnel) 管理 ngrok、Tailscale Funnel、Cloudflare Quick 和 Named，以及 Client 线路切换。公网入口必须鉴权，禁止暴露管理接口。续传只读已有记录，不能再次触发模型生成。
- Vue 3、Vite、Tailwind 控制台位于 [frontend/src](frontend/src)。路由在 `main.js`，请求封装在 `api.js`。管理端使用 `X-Dashboard-Token`，与模型 API Key 分开。复用现有组件，同步维护中英文文案。
- 前端构建到 `backend/embed/dist/`，由 Go 嵌入。首次构建先安装前端依赖。可用 `make frontend`、`make dev-frontend`、`make dev`（需 air）进行开发。`make backend` 和 `make build` 会写入根目录的 `code-proxy`，`make clean` 会删除它。若该路径正用于本机部署，测试时使用隔离的输出路径。

## 回归测试

从仓库根目录运行。纯文档改动核对命令、文件链接和差异，关注推送后的 CI。代码改动按影响范围运行下列检查，发布前完成全量检查。

```sh
python3 -m unittest discover -s scripts -p 'test_*.py'
(cd frontend && npm ci && npm test && npm run build)
(cd backend && go test ./... && go vet ./...)
(cd backend && go test -race ./...)
```

- 修改并发、切换、去重或续传逻辑时，重复运行关键测试。
  ```sh
  (cd backend && go test -race -count=20 ./modules/api ./modules/tunnel -run 'TestClient|TestConcurrentRequests|TestReplay|TestResume|TestSSE|TestStream')
  ```
- Codex 变更应验证 Stateless 上下文隔离、Session 按密钥隔离、重置与过期、流式增量、取消及进程回收。界面变更检查中英文、明暗主题、窄屏和相关交互。
- 涉及真实公网、模型额度或中断现有服务的测试，按用户授权范围执行。先记录运行状态、线路优先级和请求日志基线，确保备用线路可用。在清理步骤中恢复原配置，即使测试失败也要核实恢复结果。
- 实测故障切换时，分别在主线路健康检查刚通过后及 SSE 输出中途停用主线路。通过 Client 验证首次请求、备用线路接管和主线路恢复后的自动回切。使用同一模型、固定序列（如 `001` 到 `300`），逐项比对内容、顺序、Stream ID、结束标记和模型调度次数。记录首字延迟、续传间隔与回切时间。调用方取消、缓存缺失、实例变化或校验错误时不能重新生成。
- 报告实际运行的测试、结果和遗漏。区分模拟测试、真实公网测试和线上部署验证。

## 提交与推送

1. 核对 `git var GIT_AUTHOR_IDENT` 和 `git var GIT_COMMITTER_IDENT`。本机维护者身份应关联 `fengyuzhe1201`，不要改写其他贡献者身份或全局配置。
2. 按逻辑拆分改动，显式暂存相关文件。检查 `git diff --cached --check`、`git diff --cached`，排查敏感信息、生成文件和无关锁文件变化。
3. 使用英文 Conventional Commits，例如 `fix(client): preserve SSE offsets across reconnects`，按意图选择 `feat`、`fix`、`perf`、`refactor`、`test`、`docs`、`build` 或 `ci`。
4. 推送前检查远端变化，正常推送目标分支。核对本地与远端 SHA、工作区及 Actions 结果。仅提交或推送时到此为止。

## 发布流程

1. 明确目标渠道和版本，检查本地及远端标签、GitHub Releases 与待发布提交。LTS 补丁应基于已验证的维护代码，避免夹带下一功能版本。同步 [CHANGELOG.md](CHANGELOG.md) 和中英文说明。
2. 在干净、已提交的候选版本上执行回归测试。按需用 `python3 scripts/release.py dev` 或将 `dev` 替换为目标标签在本地试打包。脚本只在本地构建，不发布。
3. 分支 CI 通过后，给已验证的 SHA 创建带说明的标签，仅推送该标签。不要使用 `git push --tags`，本地可能含上游标签。
4. 等待 Release 工作流完成。确认 Preview 的预发布标记或 Stable 的 Latest 状态。核对 macOS 和 Linux 的 amd64、arm64 以及 Windows amd64 共五个 ZIP、许可文件和 `SHA256SUMS`。在 `dist/` 内执行 `sha256sum -c SHA256SUMS`，macOS 可用 `LC_ALL=C shasum -a 256 -c SHA256SUMS`。
5. 核对下载包的校验和、可执行文件 `--version` 和构建提交。若用户要求部署，再执行替换、重启和运行验证，检查 Client 自启动、原有配置、版本展示及线路健康状态。
