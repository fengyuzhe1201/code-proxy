# Code Proxy

[English](README.md) · 简体中文

Code Proxy 将本机的 Claude Code、OpenAI Codex、Gemini CLI 和云端模型接入同一个 OpenAI 兼容接口。你可以在 Cursor、Cline 或自己的程序中调用模型，在本地控制台管理账号、访问密钥和用量。

本项目由 [fengyuzhe1201](https://github.com/fengyuzhe1201) 独立维护，基于 [Rodrigo Rodrigues 的原项目](https://github.com/rodrigorodriguescosta/code-proxy)。此分支重点维护 [Codex CLI 兼容性](https://github.com/rodrigorodriguescosta/code-proxy/issues/1)、多种公网隧道和中英文控制台。

## Codex 多轮对话

默认 **Stateless**，每次请求独立，需要客户端传入历史。代理按需启动最多 4 个 app-server 进程，每个进程一次处理一个请求，超出时排队。每次请求都新建临时只读线程。进程空闲 30 分钟、处理满 64 个线程、请求失败或线程清理失败时会被回收。Session 使用独立进程。线程隔离仅针对对话上下文，底层 CLI 账号和工作目录仍然共享。

如需 **Session**，使用有效的 API Key 和明确的 Codex CLI 模型 ID，在 **API 密钥 → 编辑模式** 中选择 Session，设置空闲超时（1–1440 分钟，默认 30 分钟）。OpenAI 兼容客户端调用 `/v1/chat/completions` 无需额外请求头。如需单次覆盖密钥设置，可使用 `X-Code-Proxy-Mode: stateless` 或以下请求头。

```http
X-Code-Proxy-Mode: session
```

同一把 Key 和同一个模型默认复用一个临时只读线程。需要分开多个聊天窗口时，每个窗口指定不同的 `X-Session-ID`，可用 1–96 位英文字母、数字、点、下划线和连字符。请为不同用户分配独立密钥。共用密钥的人可以访问同一会话，不能把会话 ID 当作权限控制。

- 每轮只发送新消息即可。也可发送完整历史和本轮新消息，匹配的历史会跳过，历史分叉时按传入内容重建线程。
- 开启新对话时，单次添加 `X-Session-Reset: true`，并仅发送新提示。
- Session 的普通请求和 SSE 共用本地 Codex app-server 线程。达到空闲超时、服务重启或本轮中断后释放，不会恢复历史。
- 最多同时保留 8 个会话。HTTP 409 表示同一会话正在处理请求，429 表示会话已满。
- 「快速开始」中的模式选择只更新 Python 和 cURL 示例。「重置会话」会清除该密钥下所有模型和会话 ID 的线程，正在处理的请求结束后释放。请同时在客户端新建聊天，避免再次发送旧历史。

## 安装与启动

从 [Releases](https://github.com/fengyuzhe1201/code-proxy/releases/latest) 下载与你的系统匹配的 ZIP 和 `SHA256SUMS`。Apple 芯片选 `darwin-arm64`，Intel Mac 选 `darwin-amd64`。Linux 提供 amd64 和 arm64，Windows 提供 amd64。二进制文件未签名，解压前请核对 SHA-256。开发分支的新功能可能尚未包含在已发布的版本中。

在 macOS 或 Linux 运行 `./code-proxy`，在 Windows PowerShell 运行 `.\code-proxy.exe`。服务默认监听所有网络接口，请通过防火墙限制对 3456 端口的访问。远程使用时只公开专用 API 入口。

### 从源码构建

需要 Node.js 22、npm 以及 [backend/go.mod](backend/go.mod) 指定的 Go 工具链。前端构建产物会嵌入 Go 程序。

```sh
git clone https://github.com/fengyuzhe1201/code-proxy.git
cd code-proxy
(cd frontend && npm ci && npm test && npm run build)
(cd backend && go test ./... && go build -o ../code-proxy .)
./code-proxy
```

## 第一次调用模型

打开[快速开始](http://127.0.0.1:3456/)。控制台首次打开时跟随浏览器语言，中文环境显示简体中文，其他语言默认显示英文。在侧栏底部或登录表单下方选择 **简体中文** 或 **English** 即可切换，选择保存在当前浏览器中。

1. **选择模型**。先在「服务商」连接账号，或在本机安装并登录对应 CLI。返回「快速开始」刷新，复制完整模型 ID。
2. **选择 API Key**。为客户端创建专用的 Code Proxy 密钥。服务商凭据和隧道 Token 请单独保管。
3. **选择访问方式**。本机应用可以使用 `http://127.0.0.1:3456/v1`。如果请求由 Cursor 的服务器发起，请先在「隧道」页面连接公网隧道。
4. **连接客户端**。在 Cursor 的 Settings → Models → API Keys 中填写 Code Proxy 密钥，开启 Override OpenAI Base URL，粘贴包含一次 `/v1` 的完整地址，并添加所选模型 ID。请选择支持 Chat Completions 的客户端。

先点击「测试连接」获取模型列表。「测试对话」和「测试 SSE」各会发起一次模型请求，可能消耗额度。对话应返回 `PONG`，SSE 还应收到 `[DONE]`。

## 三种模型接入方式

| 方式 | 使用场景 |
| --- | --- |
| CLI | 由本机命令行工具执行任务。请先登录，再选择带有 `cli-cc/`、`cli-codex/` 等前缀的模型。 |
| OAuth | 在控制台授权支持的订阅账号，由客户端负责对话和工具调用。 |
| API Key | 在服务商页面填写上游密钥及必要的 Base URL，按上游规则计费。 |

Codex CLI 使用临时只读会话，优先从 `$CODEX_HOME/models_cache.json` 读取可见模型，默认目录为 `~/.codex`。缓存不可用时会回退到内置列表。普通和流式请求都通过本机 `codex app-server` 的标准输入输出通信。确认线程为临时只读后，流式请求会将最终回答的正文增量逐段转发为 SSE。若版本仅提供完整消息，可能只收到一个正文块。这些临时会话通常不会出现在 Codex 的对话历史中，Code Proxy 仍会记录请求和用量信息。实际模型以「服务商」页面为准。

可以在「模型组合」配置备用模型，在「服务商」设置账号优先级，在「用量」「账号用量」和「日志」查看请求、Token 和费用估算。实际费用以上游账单为准。

## 公网隧道

四种隧道可同时运行。选择服务商卡片后可独立启停、复制地址和诊断网络。每条线路独立检查健康状态、重连和恢复启动。升级时仅继承原先启用的线路。快速开始可选择任一在线入口。

将连接器安装到 Code Proxy 可用的 PATH，选择服务商后按页面中的「使用指南」操作。

| 方式 | 配置要点 |
| --- | --- |
| ngrok（默认） | 安装 ngrok v3，保存 [Authtoken](https://dashboard.ngrok.com/get-started/your-authtoken)，使用账号分配的 HTTPS 域名。 |
| Cloudflare Quick | 安装 cloudflared，无需自有域名。重启后地址会变化，不支持 SSE。遇到 1015 限流后需稍后手动重启。 |
| Cloudflare Named | 创建专用隧道，配置自有主机名，路由到 `http://127.0.0.1:3457`，填写主机名和 Token。 |
| Tailscale Funnel | 本机登录 [Tailscale](https://tailscale.com/docs/features/tailscale-funnel)，启用 MagicDNS、HTTPS 和 Funnel，确保没有其他 Serve 或 Funnel 路由占用 443。 |

隧道仅转发经过认证的 `GET /v1/models`、`POST /v1/chat/completions` 及 Client 的重试和续传请求。连接后自动验证各自的公网路由。隧道页的连接测试使用本机 `~/.config/api-keys/code-proxy.key`，通过隧道发送一次性令牌。密钥目录权限应为 700，文件权限应为 600。

ngrok 和 Cloudflare Named 优先使用环境变量 `NGROK_AUTHTOKEN` 和 `TUNNEL_TOKEN`，其次读取上述目录中的 `ngrok.key` 和 `cloudflare-tunnel.key`。Tailscale 使用本机登录状态。

### 隧道监控与 macOS 自动启动

公网探测优先通过 HTTPS 查询 Cloudflare 和 Google，必要时回退到 1.1.1.1 普通 DNS。系统解析结果仅供对照。对可达的公网 IP 逐个使用原域名校验 TLS，再用一次性凭证确认请求回到对应隧道。解析失败或无公网路由时标为未验证，不触发重启。节点异常时每 2 分钟复查。最近 24 小时的健康样本保存在内存中，进程重启后清空。结果仅反映本机网络。

在本机「日志 → 隧道日志」查看最近 200 条事件，保存在 `~/.code-proxy/tunnel-events.json`。连接器异常退出后从 5 秒开始重试，间隔翻倍，最长 5 分钟。已知凭据和账号配置错误以及 Cloudflare 1015 限流会停止重试。连接后及之后每 5 分钟检查本地网关和公网地址，使用一次性凭证，不调用模型，不发送真实密钥，会计入隧道请求量。失败后每 15 秒复查，连续失败 3 次尝试重启，健康检查触发的重启每 15 分钟最多一次。Quick Tunnel 重连后地址可能变化。

在 macOS 解压目录或源码目录中，先停止手动启动的实例，再以当前 macOS 用户执行 `python3 scripts/launchd.py install`。登录时自动启动，异常退出后由 launchd 重启。执行 `python3 scripts/launchd.py status` 查看状态，执行 `python3 scripts/launchd.py remove` 停止并卸载守护任务。使用默认端口和数据目录，从文件读取密钥，不复制终端环境变量，请保留程序路径。

### 客户端管理

在运行 IDE 的电脑上打开「客户端」，可添加线路、从本机隧道导入，也可在服务端「隧道 → 导出客户端线路」下载 JSON，再在调用端导入。核对所有地址，拖动或使用上下箭头排列最多 4 条线路，保存后点击「启动客户端」。将应用的 Base URL 设为 `http://127.0.0.1:3458/v1`，使用远程 Code Proxy 的 API Key。独立命令行客户端与页面管理的客户端共用此端口，请勿同时启动。

「当前线路」表示下一次请求优先使用的地址，「最近成功线路」显示上次实际响应的线路。可点击「检查全部」进行无密钥探测，查看探测耗时、熔断原因、恢复进度和复查倒计时。调整顺序不会中断已有请求，未移除线路的熔断状态也会保留。停止客户端会断开现有连接。

「开机自动启动」让客户端随 Code Proxy 一起启动。macOS 登录自启需先按上节说明安装 LaunchAgent。手动停止不会关闭下次自启动。配置存放在数据目录的 `client.json` 中。导出文件仅包含格式版本、按优先级排列的名称和地址，不含密钥或启动偏好。导入后需审核并保存才会生效。

### 独立命令行客户端

在实际发起请求的机器上运行同一个程序。把下方示例替换为同一台 Code Proxy 的可信 HTTPS 隧道地址，可按顺序填写 1 至 4 个。

```sh
./code-proxy --client https://primary.example/v1 https://backup.example/v1
```

保持程序运行，将能访问本机回环地址的客户端 Base URL 设为 `http://127.0.0.1:3458/v1`，继续使用 Code Proxy 的 API Key。调用端直连公网 IP，错开尝试多个地址、验证原域名证书并复用连接。Funnel 使用公网 DNS。建连失败时，客户端可在发送 HTTP 前切换线路。如果探测确认多条线路指向支持去重的同一服务进程，客户端还可在收到正常响应头之前遇到传输或网关故障时，用同一个 Request ID 在 90 秒内重试不超过 8 MiB 的对话请求。服务端鉴权后按密钥和 ID 共享生成结果与 SSE，完成后在内存保留两分钟（最多 256 条，单条响应 2 MiB，合计 32 MiB）。缓存超限时拒绝重放，服务重启后拒绝旧实例的请求。Client 和服务端均支持续传（v1.1.0 LTS 已包含）时，SSE 中断后可通过同一进程的另一条健康线路续传。Client 保持下游连接，使用原请求 ID、字节偏移和已转发内容的 SHA-256 申请剩余数据。续传接口不能启动模型。记录不可用或没有兼容线路接受断点时，流会中断，不会伪造完成标记。调用方自行重新提交会生成新 ID。每个配置的地址都可能收到密钥和提示词，请及时移除已失效或转让的域名。

每条线路独立熔断，按配置顺序使用第一条可用线路。客户端每 15 秒向各地址发送一次不带密钥的 `GET /v1/models`，检查是否收到 Code Proxy 的缺少密钥响应（HTTP 401）。探测会产生隧道流量，不调用模型。线路熔断后，首次复查等待 5 秒，失败后等待时间逐次翻倍，最长 60 秒。连续两次探测通过后恢复原优先级，已开始的请求继续走原线路。所有线路都熔断时快速返回 502。切换和恢复情况会记录在客户端终端，重启后重新判断。

### Codex 延迟

`CODEX_WORKER_IDLE=30m` 设置无状态进程空闲回收时间，范围 1 分钟到 24 小时。设置 `CODEX_PREWARM=true` 可在启动时初始化一个进程并请求一次模型列表，默认关闭。预热不会提交提示词，模型缓存仍由 CLI 管理。请求日志中，服务端首字耗时包含获取进程的时间，不含调用方网络延迟。单列的获取进程耗时含排队和进程启动，不含协议握手。

## API 示例

在本机环境中安全设置 `CODE_PROXY_API_KEY`，将 `MODEL_ID` 设置为从控制台复制的完整模型 ID。以下示例中的第二条请求会调用模型。

```sh
curl -fsS http://127.0.0.1:3456/v1/models \
  -H "Authorization: Bearer $CODE_PROXY_API_KEY"

curl -fsS http://127.0.0.1:3456/v1/chat/completions \
  -H "Authorization: Bearer $CODE_PROXY_API_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"model\":\"$MODEL_ID\",\"messages\":[{\"role\":\"user\",\"content\":\"Reply only with PONG\"}]}"
```

## 配置与维护

`PORT` 默认是 3456，`DATA_DIR` 默认是 `~/.code-proxy`，`WORK_DIR` 控制 CLI 工作目录。建议在「设置」启用控制台密码，妥善保管包含账号和密钥的备份。更多信息见[配置参数](README.md#configuration)、[VPS 部署](README.md#deploy-on-a-vps)和[发布流程](README.md#releases)。

语言包位于 [frontend/src/i18n/locales](frontend/src/i18n/locales)。修改文案时请同步更新两种语言，并在 frontend 目录运行 `npm test` 检查键名和占位符。

## 版本与发布

v1.1.x 稳定版作为 LTS 系列维护。旧版同名安装包已替换，请参阅[变更记录](CHANGELOG.md)，在「关于」中核对提交号和构建时间。

| 渠道 | 示例 | 分发方式 |
| --- | --- | --- |
| Stable | `v1.1.0` | GitHub Latest，v1.1.x 稳定版标记为 LTS |
| Preview | `v1.2.0-preview.1` | GitHub 预发布，不替换 Latest |
| Dev | `v1.2.0-dev.20261217.42+782bfd0` | 推送分支后生成 Actions 构建产物，保留 14 天，不创建标签或 Release |

合并请求运行测试。正式版和预览版由对应标签触发。开发版本号使用 UTC 日期、工作流序号（本地使用 UTC 时间）和短提交号。开发目标变化时更新 `scripts/release.py` 的 `NEXT`。在 frontend 目录运行 `npm ci`，再从仓库根目录执行 `python3 scripts/release.py dev` 可生成开发包。将 `dev` 换为正式或预览标签即可构建对应渠道。

## 许可证

项目采用 [MIT 许可证](LICENSE)。发布包包含第三方许可声明。服务商名称和标志归各自所有者所有。
