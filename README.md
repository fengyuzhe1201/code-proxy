# Code Proxy

English · [简体中文](README.zh-CN.md)

This community fork of [rodrigorodriguescosta/code-proxy](https://github.com/rodrigorodriguescosta/code-proxy) maintains Codex CLI compatibility and multi-provider tunnels, including Tailscale Funnel. The upstream main branch last changed in March 2026 when this fork was created. See [upstream issue #1](https://github.com/rodrigorodriguescosta/code-proxy/issues/1).

Codex runs in read-only, ephemeral sessions. The provider reads visible models from `$CODEX_HOME/models_cache.json` (default `~/.codex`) and falls back to legacy IDs when unavailable. Use a full ID such as `cli-codex/gpt-6.3-astra` if listed. Both regular and streaming requests use the local `codex app-server` over stdio. Streaming forwards final-answer deltas as SSE. The server must confirm an ephemeral, read-only thread. Versions that supply only a completed answer may return a single chunk. These sessions do not normally appear in Codex chat history. Code Proxy still records request and usage metadata.

A unified proxy that lets you use **Claude Code**, **OpenAI Codex**, **Gemini** and other AI coding agents through any OpenAI-compatible client — like **Cursor**, VS Code, or any tool that speaks the OpenAI API.

## Codex conversations

**Stateless** is the default. Send the history with each request. The proxy starts up to four local app-server processes on demand. Each handles one request at a time, with a fresh temporary read-only thread per request. Additional requests wait for a free process. A process is discarded on failure, unsuccessful thread cleanup, 30 idle minutes or after 64 threads. Session processes are separate. Thread isolation does not isolate the underlying CLI account or working directory.

For **Session** mode use an authenticated Codex CLI model such as `cli-codex/gpt-6.3-astra` and select **Session** under **API Keys → Edit mode**. Set an idle timeout of 1–1440 minutes (default 30). OpenAI-compatible clients can then use `/v1/chat/completions` without extra headers. To override the key for a request, send `X-Code-Proxy-Mode: stateless` or the following header.

```http
X-Code-Proxy-Mode: session
```

The same API key and model share one in-memory, read-only Codex thread. For separate conversations add a different `X-Session-ID` per chat (1–96 ASCII letters, digits, dots, underscores or hyphens). Give each user their own key. Anyone sharing a key can reuse its threads. IDs do not grant access on their own.

Send just the next user message or an exact replay of prior text messages plus the new turn. The proxy skips matching history and rebuilds the thread if the replay diverges. To start over, include `X-Session-Reset: true` once and send only the new prompt. Both streaming and non-streaming Session requests require the local Codex app-server. Restarting the proxy, an interrupted turn or the configured idle timeout clears the thread. Up to eight sessions can be held at once. HTTP 409 means the same thread is busy, and 429 means capacity is reached.

The Quick Start selector changes the Python and cURL examples only. Use **Reset Session** under API Keys to clear every thread for that key across models and session IDs. Active turns finish before disposal. Start a fresh client chat to avoid resending history.

## Why Code Proxy?

AI coding tools like **Cursor**, **Windsurf**, **Cline**, **Continue**, and others offer great agent capabilities — but using their built-in model credits can be expensive. Meanwhile, you're already paying for a Claude Max or Codex Pro subscription that includes powerful models.

**Code Proxy bridges this gap.** It lets any OpenAI-compatible client use your existing subscriptions — so you get the best of both worlds: **your favorite IDE's agent + your subscription's models**.

### Three modes, one endpoint

| Mode | What happens | Who is the agent? | Best for |
|------|-------------|-------------------|----------|
| **CLI Agent** | Spawns `claude` / `codex` binary | The CLI tool (reads files, runs commands) | Complex tasks — the AI *does* the work |
| **OAuth Provider** | Direct API call using your subscription token | **Your IDE** (reads files, runs commands, edits code) | Best of both worlds — your IDE's agent + subscription models |
| **API Key** | Direct API call using API key | Your IDE or chat-only | Quick questions, pay-per-token usage |

The **OAuth Provider** mode is the key differentiator. It works like [OpenCode](https://github.com/opencode-ai/opencode) or similar tools — but instead of a separate app, you use **your preferred IDE as the coding agent** (Cursor, Windsurf, Cline, Continue, or any OpenAI-compatible client), powered by models from your Claude Code, Codex, or Gemini subscription. No CLI binary needed, no extra token costs.

### Key benefits

- **Use your IDE with your subscription** — connect your Claude Max / Codex Pro / Gemini account via OAuth and let your IDE's agent (Cursor, Windsurf, Cline, etc.) use those models at no extra cost
- **Centralize subscriptions** — connect multiple accounts and share them across your team
- **Track usage** — see token counts, costs, and request history per model, per account, per API key
- **Control access** — create API keys, set quotas, revoke access instantly
- **One endpoint, all providers** — Claude, GPT, Gemini, DeepSeek, Groq, Together, Ollama — all through `http://localhost:3456/v1`

## How it works

```
Cursor / VS Code / any client
        │
        ▼
   Code Proxy (:3456)
   ┌─────────────────────────┐
   │  OpenAI-compatible API  │
   │  /v1/chat/completions   │
   │  /v1/models             │
   └────────┬────────────────┘
            │ routes by model prefix
            │
            │  CLI Agent (spawns local binary)
            ├── cli-cc/*    → Claude Code CLI (subscription)
            ├── cli-codex/* → Codex CLI (subscription)
            ├── cli-gc/*    → Gemini CLI (subscription)
            │
            │  OAuth Provider (subscription → direct API)
            ├── cc/*        → Claude via OAuth (subscription)
            ├── openai/*    → OpenAI via OAuth (subscription)
            ├── gemini/*    → Gemini via OAuth (subscription)
            │
            │  API Key Provider (pay-per-token)
            ├── anthropic/* → Anthropic API
            ├── openai/*    → OpenAI API
            ├── gemini/*    → Gemini API
            ├── deepseek/*  → DeepSeek API
            ├── groq/*      → Groq API
            └── generic/*   → Any OpenAI-compatible endpoint
```

> **Note:** When the same prefix (e.g. `openai/`) has both OAuth and API key accounts, Code Proxy picks from the available accounts using round-robin.

### Understanding the three modes

#### 1. CLI Agent — the AI does the work

Model prefix: `cli-cc/`, `cli-codex/`, `cli-gc/`

Code Proxy spawns the actual `claude` or `codex` binary on your machine:

- Uses your **subscription** (Claude Max, Codex Pro, etc.) — not API tokens
- The AI runs as a **full code agent** — it reads your files, runs commands, searches your codebase
- Your IDE acts as the display, but the agent doing the work is Claude Code or Codex

#### 2. OAuth Provider — Cursor as the agent, your subscription's models

Model prefix: `cc/`, `openai/`, `gemini/` (with OAuth account connected)

Code Proxy calls the provider API using your **subscription's OAuth token**:

- Uses your **subscription** — same models, same quota, no extra cost
- **Your IDE is the coding agent** — it reads files, runs commands, edits code using its own agent loop
- No CLI binary needed — works on any machine with just Code Proxy
- Works with any OpenAI-compatible client: Cursor, Windsurf, Cline, Continue, etc.

This is similar to how Claude Code or Codex work natively, but **your IDE replaces the CLI** as the agent. You get your IDE's UI, inline diffs, multi-file editing, and native integration — all powered by your existing subscription.

#### 3. API Key — pay-per-token

Model prefix: `anthropic/`, `openai/`, `gemini/`, `deepseek/`, etc. (with API key configured)

Code Proxy sends requests directly to the provider's HTTP API:

- Uses **API keys** — standard pay-per-token pricing
- Works for all 15+ supported providers
- Lower latency for quick questions

## Installation

### Download a release

Download a ZIP and `SHA256SUMS` from the [fork releases](https://github.com/fengyuzhe1201/code-proxy/releases/latest). Choose `darwin-arm64` for Apple Silicon, `darwin-amd64` for Intel Macs, `linux-amd64` or `linux-arm64` for Linux, or `windows-amd64` for Windows x64.

Compare the ZIP's SHA-256 with the matching entry before extracting. Use `shasum -a 256 FILE.zip` on macOS, `sha256sum FILE.zip` on Linux or `Get-FileHash FILE.zip -Algorithm SHA256` in PowerShell. The binaries are unsigned.

Run `./code-proxy` on macOS or Linux, or `.\code-proxy.exe` in PowerShell. Open [Quick Start](http://127.0.0.1:3456/) to choose a provider, model, API key and access method. Run the binary with `--version` to check the installed version. Install any required provider CLIs or tunnel connectors separately.

### From source

Use Node.js 22, npm and the Go toolchain specified by `backend/go.mod`. The frontend must be built before the backend embeds it.

```bash
git clone https://github.com/fengyuzhe1201/code-proxy.git
cd code-proxy
(cd frontend && npm ci && npm run build)
(cd backend && go build -o ../code-proxy .)
./code-proxy
```

### Deploy on a VPS

Keep port 3456 private. The server listens on all interfaces by default. Restrict access using the host firewall before starting the service. Use an SSH tunnel to administer the dashboard and publish only the dedicated API listener.

```bash
# After verifying and extracting the Linux archive
sudo install -m 755 code-proxy /usr/local/bin/code-proxy
```

#### Systemd service (recommended for VPS)

```ini
# /etc/systemd/system/code-proxy.service
[Unit]
Description=Code Proxy
After=network.target

[Service]
Type=simple
User=code-proxy
ExecStart=/usr/local/bin/code-proxy
Environment=PORT=3456
Environment=DATA_DIR=/var/lib/code-proxy
Restart=always

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable --now code-proxy
```

#### Tunnel setup

Install the connector on PATH, create a Code Proxy API key, and open **Tunnel** on localhost. Select a provider card and click **Start tunnel**. Use **Copy URL** for the client base URL including `/v1`.

| Mode | Setup |
| --- | --- |
| ngrok (default) | Install ngrok v3 and save your [Authtoken](https://dashboard.ngrok.com/get-started/your-authtoken). Uses the account’s assigned HTTPS endpoint. |
| Cloudflare Quick | Install cloudflared. The temporary URL changes on each start. Quick Tunnels do not support SSE. |
| Cloudflare Named | Install cloudflared. Create a dedicated remotely managed tunnel. Route the public hostname to **http://127.0.0.1:3457**, then enter the hostname and tunnel token. Avoid running another connector with the same token. |
| Tailscale Funnel | Install [Tailscale](https://tailscale.com/docs/features/tailscale-funnel), sign in locally and enable MagicDNS, HTTPS and Funnel for your device. Leave port 443 free in Tailscale Serve. |

Tailscale uses the local CLI session without a separate token. Code Proxy starts a foreground Funnel pointing to its loopback API listener. Stopping the connector ends only that session. Existing Serve and Funnel rules are never reset. Before starting, check `tailscale status` and `tailscale funnel status --json` if the page reports a conflict.

The tunnel accepts authenticated `GET /v1/models`, `POST /v1/chat/completions` and the Client’s authenticated retry and resume requests. Keep the dashboard port private. Stop any standalone agent using the same endpoint before starting. Each online tunnel verifies its own public route.

Probes query Cloudflare and Google over HTTPS, falling back to ordinary DNS at 1.1.1.1 if needed. System DNS is shown for comparison. For each reachable public IP the probe checks TLS with the original hostname and verifies a one-time challenge through the tunnel. Probes count toward tunnel traffic but never invoke a model. Inconclusive DNS or missing public routes do not trigger restarts. Degraded nodes are checked again after two minutes. The last 24 hours of health samples are kept in memory until Code Proxy exits. Results reflect this machine’s network.

To run **Test connection**, save a Code Proxy API key in `~/.config/api-keys/code-proxy.key` (file mode 600, directory mode 700). The check fetches the model list through the selected HTTPS endpoint with a single-use token. The gateway validates the actual key locally. **Test chat** and **Test SSE** each send one model request and may consume quota. For an independent check, run the supplied curl example from another network.

Credentials come from `NGROK_AUTHTOKEN` or `TUNNEL_TOKEN`, then private files in `~/.config/api-keys/` (`ngrok.key` and `cloudflare-tunnel.key`). Existing database tokens remain readable until replaced. The dashboard saves new tokens to files and never returns the values. Stop the relevant tunnel before replacing or removing its token.

All four tunnels can run concurrently. Each enabled connector resumes independently after restart, with its own diagnostics, health checks and retry timer. Select any online endpoint in Quick Start. Starting or stopping a connector only affects that endpoint. Unexpected exits retry after 5 seconds with exponential backoff capped at five minutes. Known credential and account errors stop retries. Cloudflare error 1015 disables retries across restarts until manual intervention. An upgrade carries over only the previously enabled provider.

### Tunnel monitoring and macOS startup

Open **Logs → Tunnel Logs** on localhost for the latest 200 events in `~/.code-proxy/tunnel-events.json`. The connector process is monitored continuously. A one-time challenge checks the local gateway and public route after connection and every five minutes. These HTTPS checks count as tunnel requests without using a model or real API key. Failures are rechecked after 15 seconds. Three consecutive failures trigger a restart, limited to one health-triggered restart per 15 minutes. Quick Tunnel URLs can change after reconnection.

From an extracted macOS ZIP or the source checkout, stop any manually started instance before running `python3 scripts/launchd.py install` as the logged-in macOS user. The LaunchAgent starts at login and restarts after abnormal exits. Use `python3 scripts/launchd.py status` or `python3 scripts/launchd.py remove` to inspect or stop and uninstall it. It uses the default port and data directory and reads tokens from files, without copying your shell environment. Keep the binary in place.

### Client dashboard

Open **Client** on the computer running your IDE. Choose **Add route**, **Use local tunnels**, or **Import** a JSON file exported from **Tunnel → Export client routes** on the server. Check every address, drag or use the arrows to order up to four routes, save, then click **Start client**. Use `http://127.0.0.1:3458/v1` with your remote Code Proxy API key. The dashboard and standalone client share this port. Run only one at a time.

The first available route is selected for new requests. The last successful route can differ until the next request. **Check all** runs credential-free health probes. Watch the status, latency, failure reason and retry countdown. Editing priorities preserves current streams and each retained endpoint’s circuit state. Stopping the client closes active connections.

**Start automatically** restores forwarding when Code Proxy starts. For macOS login startup, install the LaunchAgent described above once. Stopping the client does not change this preference. The local configuration is stored in `client.json` under the data directory. Exported JSON contains the schema version, names and URLs in priority order. Neither API keys nor startup preferences are exported. Imported changes require review and Save.

### Standalone client

On the machine making requests, run the same binary with one to four trusted HTTPS endpoints for **the same proxy**. Replace the examples before use.

```sh
./code-proxy --client https://primary.example/v1 https://backup.example/v1
```

Keep the command running. Set your local API client's base URL to `http://127.0.0.1:3458/v1` and use your Code Proxy API key. Only clients able to access this loopback address can use it. The client connects directly, races public IPs with TLS hostname verification, and reuses connections. Funnel uses public DNS. After a failed dial the client can switch before sending HTTP. When probes identify the same retry-capable server process, the client can also retry a chat POST of up to 8 MiB on a transport or gateway failure before response headers, using one generated request ID for up to 90 seconds. The authenticated server shares generation and SSE output by key and ID. It retains results in memory for two minutes after completion (256 entries, 2 MiB per response, 32 MiB total). Overflow prevents replay, and a changed process rejects stale IDs. With a Client and server that both support SSE resumption (included in v1.1.0 LTS), an interrupted SSE stream can continue on another healthy route to the same process. The Client keeps the downstream connection open and requests only the remaining bytes using the original request ID, byte offset and SHA-256 of the delivered prefix. The resume endpoint cannot start a model. If the record is unavailable or no compatible route accepts the cursor, the stream ends without a synthetic completion marker. Separate client submissions get separate IDs. Each listed endpoint can receive your key and prompt. Remove expired or reassigned tunnel URLs.

Each endpoint has its own circuit breaker. The client selects the first available endpoint in configuration order. Every 15 seconds it checks each healthy endpoint with an unauthenticated `GET /v1/models` and expects the Code Proxy missing-key response (HTTP 401). Checks consume tunnel traffic without calling a model. An open circuit is probed after five seconds. Each failure doubles the delay up to one minute. Two consecutive successful probes restore the endpoint’s priority for new requests without moving active streams. If every circuit is open, requests fail fast with HTTP 502. The client logs route changes to the terminal and resets its circuit state on restart.

### Codex latency

`CODEX_WORKER_IDLE=30m` controls stateless worker retention (1m to 24h). Set `CODEX_PREWARM=true` to initialize one worker and request the model list once at startup without submitting a prompt. It is off by default. The CLI controls its own model cache. Request logs show elapsed time until Codex first emits text on the server, including worker acquisition. The separate acquisition figure includes queueing and process launch, excluding the protocol handshake and client network.

## Quick start with Cursor

> **Important:** Cursor does **not** support `localhost` as the OpenAI Base URL. You must expose Code Proxy via a **public URL** — either a VPS with a public IP, a Cloudflare tunnel, or any reverse proxy/tunnel solution. See [Tunnel setup](#tunnel-setup) below.

1. Start Code Proxy:
   ```bash
   code-proxy
   ```
2. Open Quick Start at `http://localhost:3456` and choose a provider and API key.
3. Enable a tunnel (Dashboard → Tunnel) or deploy on a VPS to get a public URL
4. In Cursor → Settings → Models → OpenAI API Key: enter an active Code Proxy API key. Public tunnels always require one.
5. Set the Base URL to `https://your-public-url/v1`
6. Pick a model — use the prefix to choose the provider:

| Model ID | Mode | What happens |
|----------|------|--------------|
| `cli-cc/claude-sonnet-4-6` | CLI Agent | Spawns `claude` binary (subscription) |
| `cli-cc/claude-opus-4-6:max` | CLI Agent | Spawns `claude` binary (max effort) |
| `cli-codex/o3-pro` | CLI Agent | Spawns `codex` binary (subscription) |
| `cc/claude-sonnet-4-6` | OAuth | IDE as agent, Claude subscription |
| `cc/claude-opus-4-6` | OAuth | IDE as agent, Claude subscription |
| `openai/gpt-4o` | OAuth / API Key | IDE as agent, OpenAI subscription or API key |
| `gemini/gemini-2.5-pro` | OAuth / API Key | IDE as agent, Gemini subscription or API key |
| `anthropic/claude-sonnet-4-6` | API Key | Pay-per-token |
| `deepseek/deepseek-chat` | API Key | Pay-per-token |

### Effort levels

Append `:low`, `:medium`, `:high`, or `:max` to CLI models to control token usage:

```
cli-cc/claude-sonnet-4-6:low    → fast, minimal tokens
cli-cc/claude-sonnet-4-6:max    → thorough, more tokens
```

### CLI Agent limitations

The CLI Agent mode communicates with the `claude`/`codex` binary via a text-based protocol. Some IDE features are **not supported** in this mode:

- **Inline diffs** — the CLI protocol doesn't support structured diff output, so the IDE can't show inline change previews
- **Multi-file edit previews** — edits happen inside the CLI agent, not through the IDE's UI
- **Tool approval** — tool calls are managed by the CLI, not by the IDE

For the best experience, prefer the **OAuth Provider** mode — your IDE handles everything natively with full integration (diffs, multi-file edits, tool approval, etc.).

## Dashboard

The dashboard supports English and Simplified Chinese. It follows the browser language on first use and falls back to English. Choose **简体中文** or **English** at the bottom of the sidebar or below the sign-in form. The browser remembers the choice. Language files live in `frontend/src/i18n/locales/`. Run `npm test` in `frontend` to check both dictionaries.

The web dashboard at `http://localhost:3456` gives you full visibility and control over your proxy.

### Providers

Connect your accounts — detect local CLI tools, authenticate via OAuth, or add API keys. All 15+ providers are shown in one place.

![Providers](docs/screenshot-providers.png)

### Usage & Analytics

Track requests, input/output token consumption, and estimated cost — broken down by model, by API key, and over configurable time windows (24h, 7d, 30d, 60d, all time). Click any API key to drill into its per-model breakdown.

![Usage & Analytics](docs/screenshot-usage.png)

### All dashboard features

| Feature | Description |
|---------|-------------|
| **Providers** | Connect accounts via OAuth or API key; detect local CLI tools |
| **Combos** | Define named model groups with sequential fallback (try model A → B → C) |
| **Usage & Analytics** | Requests, tokens, and estimated costs by model and API key |
| **Account Usage** | Per-account consumption breakdown across all providers |
| **Logs** | Full request history with model, tokens, cost, and duration |
| **API Keys** | Create, toggle, and revoke access keys; set usage quotas |
| **Quick Start** | Choose a model, create a key and verify local or public chat and SSE |
| **Tunnel** | Manage ngrok, Cloudflare Quick or Named, and Tailscale Funnel |
| **Settings** | Default model, dashboard password, require API key toggle |
| **Export / Import** | Export all configuration and accounts to JSON; restore on a new machine |

## Configuration

Create an active key and enable the API key requirement on the API Keys page. Public tunnels always require authentication. The following environment variables configure the server.

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `3456` | HTTP port |
| `DATA_DIR` | `~/.code-proxy` | SQLite database location |
| `CLAUDE_MODEL` | `sonnet` | Default model when none specified |
| `WORK_DIR` | current dir | Working directory for CLI agents |
| `PROXY_API_KEY` | — | Comma-separated fallback API keys |
| `USE_ACP` | `false` | Use ACP protocol instead of CLI exec |
| `ACP_COMMAND` | — | Path to ACP subprocess binary |

## Multi-account & rotation

Connect multiple accounts of the same provider. Code Proxy will:

- **Round-robin** across active accounts
- **Auto-cooldown** accounts that hit rate limits (exponential backoff)
- **Refresh OAuth tokens** automatically before they expire (checks every 5 minutes)
- **Skip inactive** or expired accounts

This lets you pool subscriptions across a team without sharing credentials.

## API

Code Proxy implements the OpenAI Chat Completions API:

```bash
# OAuth provider — Cursor as agent, using your subscription
curl http://localhost:3456/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-api-key" \
  -d '{
    "model": "cc/claude-sonnet-4-6",
    "messages": [{"role": "user", "content": "Hello"}],
    "stream": true
  }'

# CLI agent — spawns the claude binary
curl http://localhost:3456/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-api-key" \
  -d '{
    "model": "cli-cc/claude-sonnet-4-6",
    "messages": [{"role": "user", "content": "Refactor the auth module"}],
    "stream": true
  }'

# List models
curl http://localhost:3456/v1/models
```

## Security

- **Dashboard password** — optional password protection for the web UI
- **API key enforcement** — require Bearer token for all `/v1/*` requests
- **No credentials exposed** — API keys are stored hashed; OAuth tokens are encrypted at rest
- **CORS headers** — configurable for cross-origin access

## Prerequisites

For **CLI Agent** mode (`cli-cc/`, `cli-codex/`, `cli-gc/`), you need the CLI tool installed locally:

- **Claude Code**: `npm install -g @anthropic-ai/claude-code` and authenticate with `claude`
- **Codex**: `npm install -g @openai/codex` and authenticate with `codex`
- **Gemini CLI**: install and authenticate per Google's instructions

For **OAuth Provider** mode (`cc/`, `openai/`, `gemini/`), just connect your account via the dashboard — no CLI installation needed. Code Proxy handles OAuth token management and refresh automatically.

For **API Key** mode, you just need an API key from the provider.

## Releases

The v1.1.x stable series receives LTS maintenance fixes. The [changelog](CHANGELOG.md) explains the version reset and how to distinguish the two v1.1.0 builds. Check the commit and build time in About.

| Channel | Example | Distribution |
| --- | --- | --- |
| Stable | `v1.1.0` | Latest on GitHub Releases. Stable v1.1.x carries the LTS badge. |
| Preview | `v1.2.0-preview.1` | GitHub pre-release. Does not replace Latest. |
| Dev | `v1.2.0-dev.20261217.42+782bfd0` | Branch pushes build Actions artifacts retained for 14 days. No tag or Release. |

Pull requests run tests. For a Stable or Preview release, push a new tag in the format above on a tested commit. Update `NEXT` in `scripts/release.py` when the development target changes. To build locally, run `npm ci` in `frontend`, then `python3 scripts/release.py dev` from the repository root. Replace `dev` with a Stable or Preview tag to reproduce that channel. Packages include five platform ZIPs, licenses, the changelog and SHA256SUMS. The Dev suffix uses the UTC date, CI run number (local builds use UTC time), and short commit hash.

## Credits

- Original author · [Rodrigo Rodrigues](https://github.com/rodrigorodriguescosta)
- Independent fork maintained by [fengyuzhe1201](https://github.com/fengyuzhe1201)

## License

[MIT](LICENSE). The [upstream v1.0.2 README](https://github.com/rodrigorodriguescosta/code-proxy/blob/v1.0.2/README.md#license) declares MIT. This fork supplies the full license text and credits the original author and contributors. Release archives include third-party notices. Provider names and logos belong to their respective owners.
