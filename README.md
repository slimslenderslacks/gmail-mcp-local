# gmail-mcp-local

Local HTTP MCP server that mirrors the tool surface of Google's hosted
Gmail MCP (`https://gmailmcp.googleapis.com/mcp/v1`) but talks to the
standard Gmail API at `gmail.googleapis.com` using a bearer token
supplied per request via the `Authorization` header.

Built because the hosted endpoint is gated on the [Google Workspace
Developer Preview Program](https://developers.google.com/workspace/preview)
and admission is open-ended. The local server is a drop-in for
dev/test work in the meantime.

## Tools

All 12 tools the hosted server advertises:

```
create_draft   create_label    delete_label    get_thread
label_message  label_thread    list_drafts     list_labels
search_threads unlabel_message unlabel_thread  update_label
```

Each tool delegates to the corresponding `google.golang.org/api/gmail/v1`
endpoint. The `query` parameter on `search_threads` and `list_drafts`
accepts full Gmail `q=` syntax (e.g. `category:promotions`,
`from:foo@bar`, `is:unread label:CATEGORY_PROMOTIONS`).

## Run

```bash
go run . -addr 127.0.0.1:8080
```

Then point any MCP client at `http://127.0.0.1:8080/mcp` with
`Authorization: Bearer <gmail oauth access token>`. Any token with
either `gmail.readonly + gmail.compose` or `gmail.modify` scope
works — the server does not validate or refresh tokens; it just
forwards them to the Gmail API per request.

Flags:

| Flag    | Default        | Purpose                          |
|---------|----------------|----------------------------------|
| `-addr` | `127.0.0.1:8080` | listen address                 |
| `-path` | `/mcp`         | MCP endpoint path                |

A `/healthz` endpoint returns 200 OK with no auth check.

## Run on boot (macOS launchd)

To keep the server always running and have it come back after a reboot,
install it as a per-user LaunchAgent. This needs no `sudo` — it starts
when you log in and `KeepAlive` restarts it if it crashes.

Build a stable binary (the source dir is fine; `/gmail-mcp-local` is
gitignored):

```bash
go build -o gmail-mcp-local .
```

The agent is defined in
`~/Library/LaunchAgents/com.slimslenderslacks.gmail-mcp-local.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.slimslenderslacks.gmail-mcp-local</string>
	<key>ProgramArguments</key>
	<array>
		<string>/Users/slim/dev/repos_docker/slimslenderslacks/gmail-mcp-local/gmail-mcp-local</string>
		<string>-addr</string>
		<string>127.0.0.1:8901</string>
	</array>
	<key>WorkingDirectory</key>
	<string>/Users/slim/dev/repos_docker/slimslenderslacks/gmail-mcp-local</string>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>/Users/slim/Library/Logs/gmail-mcp-local.log</string>
	<key>StandardErrorPath</key>
	<string>/Users/slim/Library/Logs/gmail-mcp-local.log</string>
</dict>
</plist>
```

Load and start it (idempotent — `bootout` first ignores "not loaded"):

```bash
PLIST="$HOME/Library/LaunchAgents/com.slimslenderslacks.gmail-mcp-local.plist"
launchctl bootout  gui/$(id -u) "$PLIST" 2>/dev/null
launchctl bootstrap gui/$(id -u) "$PLIST"
launchctl enable    gui/$(id -u)/com.slimslenderslacks.gmail-mcp-local
launchctl kickstart -k gui/$(id -u)/com.slimslenderslacks.gmail-mcp-local
```

Manage it afterward:

```bash
# status / pid
launchctl print gui/$(id -u)/com.slimslenderslacks.gmail-mcp-local

# restart (e.g. after a rebuild)
launchctl kickstart -k gui/$(id -u)/com.slimslenderslacks.gmail-mcp-local

# stop & uninstall
launchctl bootout gui/$(id -u)/com.slimslenderslacks.gmail-mcp-local

# logs
tail -f ~/Library/Logs/gmail-mcp-local.log
```

A LaunchAgent starts at **login**, which on a single-user laptop is
effectively "always running." If you need it up before any user logs in
(e.g. headless over SSH), use a root-owned LaunchDaemon in
`/Library/LaunchDaemons` instead.

## Sanity check

```bash
TOKEN=<your gmail oauth bearer token>

curl -s -X POST http://127.0.0.1:8080/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Accept: application/json, text/event-stream' \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_threads","arguments":{"query":"category:promotions","pageSize":5}}}'
```

## Driving the mcpruntime integration test against it

The mcpruntime test `TestGmailRemoteBackend/live_list_promotions`
(in `../mcpruntime/integration/gmail/gmail_test.go`) honours the
`GMAIL_MCP_LOCAL_URL` env var. When set, the test still drives the
OAuth flow against Google (to obtain a fresh access token) but then
points the backend at the local server instead of the hosted
endpoint.

```bash
# from ../mcpruntime
GMAIL_MCP_LIVE=1 \
  GMAIL_MCP_LOCAL_URL='http://127.0.0.1:8080/mcp' \
  GMAIL_MCP_GOOGLE_CLIENT_ID='<your client id>' \
  GMAIL_MCP_GOOGLE_CLIENT_SECRET='<your client secret>' \
  GMAIL_MCP_LOGIN_HINT='<your email>' \
  go test -v -count=1 -timeout=6m \
    -run 'TestGmailRemoteBackend/live_list_promotions' \
    ./integration/gmail/...
```

## What this is NOT

- Not an OAuth server. The token must already exist; this server
  just forwards it. Drive consent elsewhere (e.g. via mcpruntime's
  OAuth override flow on the `gmail` branch).
- Not a session-stateful MCP server. Each MCP request is independent;
  there is no `Mcp-Session-Id` header issued. Mirrors how the hosted
  server behaves.
- Not a production binary. No rate limiting, no token validation, no
  TLS — listens on `127.0.0.1` only.

## Layout

```
main.go    flag parsing, HTTP listener, signal handling
server.go  bearer-token middleware, per-request Gmail client factory
tools.go   12 tool definitions and handlers (all delegate to Gmail v1)
```
