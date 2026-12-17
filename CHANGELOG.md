# Changelog

## v1.1.0 LTS

This is the consolidated stable release of the fengyuzhe1201 fork. It includes all 16 fork commits through `782bfd0` on top of upstream `v1.0.2`. No feature rollback is required to move from the former v1.10.0 build.

**Upgrade note.** An older release used the same v1.1.0 label. Download the new archive and SHA256SUMS together, verify the checksum and check the commit in About. Clients comparing version numbers may require a manual upgrade. Keep your data directory and API keys. Upgrade both the Client and server to use SSE resumption.

- **Codex** — Discover installed CLI models, stream app-server deltas, pool isolated Stateless processes and manage Session conversations per API key.
- **Connectivity** — Run ngrok, Tailscale Funnel, Cloudflare Quick and Named tunnels independently. Inspect public health, per-IP diagnostics and recovery logs.
- **Client** — Manage route priority, startup, configuration transfer and circuit recovery. Deduplicate requests and resume interrupted SSE streams across compatible routes to the same server.
- **Dashboard** — Use Quick Start, shared searchable controls, English and Simplified Chinese, and build details in About.
- **Distribution** — Stable v1.1.x builds carry the LTS badge. Preview releases stay separate from Latest. Dev packages are available in Actions for 14 days.

### 中文说明

本次整合保留此分支在上游 v1.0.2 之后的全部 16 次功能提交，包含此前 v1.10.0 的所有功能。旧版同名 v1.1.0 安装包已替换。请重新下载安装包与 SHA256SUMS，校验后在「关于」中核对提交号。版本比较工具可能需要手动指定新版本。原数据目录和密钥可继续使用，SSE 续传需要同时更新 Client 和服务端。

- Codex 支持模型发现、增量流式输出、无状态进程池及按密钥管理的会话。
- 四种隧道可并行运行，支持公网健康检查、节点诊断、自动恢复与日志。
- Client 支持优先级调整、自启动、配置迁移、熔断回切、请求去重与 SSE 断点续传。
- 中英文控制台提供快速开始、可搜索选择框及构建信息。
