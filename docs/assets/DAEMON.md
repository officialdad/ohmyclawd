# ohmyclawd daemon

One hub machine probes Anthropic `/v1/messages` every 60s with a 1-Haiku-token call. It parses the `anthropic-ratelimit-unified-*` headers into compact JSON. Every other machine runs an agent that pushes its tmux pane counts to the hub. One ESP32 display points at the hub.

## Install

One installer covers Linux and macOS, both architectures, and both roles. It picks the matching release binary.

```bash
# Linux hub (downloads the latest release binary)
curl -fsSL https://raw.githubusercontent.com/opariffazman/ohmyclawd/master/install.sh | sudo bash

# Linux hub with a token
curl -fsSL https://raw.githubusercontent.com/opariffazman/ohmyclawd/master/install.sh \
  | OHMYCLAWD_TOKEN=yourpassphrase sudo -E bash

# Linux agent on another machine
curl -fsSL https://raw.githubusercontent.com/opariffazman/ohmyclawd/master/install.sh \
  | OHMYCLAWD_ROLE=agent OHMYCLAWD_HUB=http://192.168.x.y:8787 \
    OHMYCLAWD_TOKEN=yourpassphrase sudo -E bash

# macOS: same commands without sudo
curl -fsSL https://raw.githubusercontent.com/opariffazman/ohmyclawd/master/install.sh | bash

# local build install from a checkout
sudo OHMYCLAWD_USER=youruser ./daemon/install.sh
```

On Linux the installer writes `/usr/local/bin/ohmyclawd-daemon` and a systemd unit. On macOS it writes `~/.local/bin/ohmyclawd-daemon`, a per-user launchd LaunchAgent, and a launcher that sources the env file. On both, the daemon runs as the target user to read that user's Claude Code credentials.

The installer prints the URL to enter in the display portal, as the hub's LAN IPv4 address (`http://192.168.x.y:8787`). It falls back to the avahi name only when no address is found. Linux release daemons (amd64, arm64) build with cgo and resolve through the system resolver, so `OHMYCLAWD_HUB=http://<hostname>.local:8787` works where `getent` resolves it. Linux daemons link glibc 2.31 dynamically, so they run on Debian 11+, Ubuntu 20.04+, and Raspberry Pi OS bullseye+, but not on musl hosts such as Alpine. macOS and Windows daemons use Go's pure resolver, which cannot resolve `.local` names there. Use the IP on those.

## One hub, many agents

| Role | Runs | Probes Anthropic | Listens | Needs credentials |
|------|------|------------------|---------|-------------------|
| `hub` (default) | probe, tmux watch, HTTP, report receiver | yes | `:8787` | yes |
| `agent` | tmux watch, push sender | no | nothing | no |

- A display points at one hub. One hub per home.
- Each extra machine runs an agent. It pushes `{id, cs, cw, ts}` to `POST /report` every 10s.
- The hub keeps its own tmux as one more machine entry.
- The hub drops a machine 60s after its last report. A machine that leaves the LAN stops counting with no action, and returns when its pushes resume.

The usage bars stay correct with many machines. The Anthropic rate-limit figures are per account, so the hub takes `s`, `sr`, `w`, `wr` and `st` from its own probe and never sums them. Only `cs` and `cw` are summed across live machines, because tmux panes belong to one machine.

## Config

Configuration lives in an env file, not the unit. On Linux: `/etc/ohmyclawd/ohmyclawd.env`. On macOS: `~/.config/ohmyclawd/ohmyclawd.env`. The installer writes it with mode 600, so the token is not world-readable. Edit it, then `systemctl daemon-reload && systemctl restart ohmyclawd-daemon` on Linux, or relaunch the agent on macOS.

| Var | Default | What |
|-----|---------|------|
| `OHMYCLAWD_ROLE` | `hub` | `hub` probes and serves. `agent` watches tmux and pushes |
| `OHMYCLAWD_HUB` | *(empty)* | Hub URL an agent reports to. Required for `role=agent` |
| `OHMYCLAWD_MACHINE_ID` | hostname | Stable key for this machine. A second report from the same id replaces the first |
| `OHMYCLAWD_LISTEN` | `:8787` | Hub bind address. `:8787` is the LAN |
| `OHMYCLAWD_TOKEN` | *(empty)* | Bearer token for `/usage`, `/metrics`, `/fleet` and `/report` |
| `OHMYCLAWD_PROBE_INTERVAL` | `60s` | Hub probe frequency |
| `OHMYCLAWD_PUSH_INTERVAL` | `10s` | Agent push frequency |
| `OHMYCLAWD_CREDS_PATH` | `~/.claude/.credentials.json` | Claude Code login file the hub reads by default, as the service user. On macOS the Keychain is the fallback. The hub never writes or refreshes it: Claude Code does, and the hub re-reads it after a 401. Ignored when `CLAUDE_CODE_OAUTH_TOKEN` is set |
| `CLAUDE_CODE_OAUTH_TOKEN` | *(empty)* | Optional override. A token from `claude setup-token`. When set, the hub probes with it instead of the Claude Code login, so a revoked token leaves `/usage` at `ok:false` even while the login works. Leave it unset to use the login. install.sh keeps it across upgrades. Rotate it in the env file and restart the daemon to pick up a new value |
| `OHMYCLAWD_ANTHROPIC_URL` | `https://api.anthropic.com/v1/messages` | API endpoint |

The installer keeps `LISTEN`, `TOKEN`, `ROLE`, `HUB`, `MACHINE_ID`, `PROBE_INTERVAL` and `PUSH_INTERVAL` from the existing env file on upgrade. It also reads them from an older systemd unit or plist, so an upgrade loses no setting.

### Access modes

| Scenario | LISTEN | TOKEN |
|----------|--------|-------|
| LAN, one hub (default) | `:8787` | unset |
| LAN with auth (recommended) | `:8787` | `<passphrase>` |
| CF Tunnel (remote) | `127.0.0.1:8787` | `<passphrase>` |

`/report` needs a token. When the hub has no token, it refuses every report with 403. An open write endpoint on the LAN lets anyone fake the waiting state.

## Endpoints

| Path | Method | Auth | Response |
|------|--------|------|----------|
| `GET /usage` | GET | token (if set) | JSON `{s, sr, w, wr, st, ok, ts, cs, cw}` with `cs`/`cw` summed over live machines |
| `POST /report` | POST | token, mandatory | One machine's `{id, cs, cw, ts}`. Refused when no token is set |
| `GET /fleet` | GET | token (if set) | JSON list of `{id, cs, cw, last_seen}` |
| `GET /healthz` | GET | none | `ok` plain text |
| `GET /metrics` | GET | token (if set) | Prometheus exposition |

The `/usage` wire format is unchanged. The display firmware needs no update.

## Fake mode

```bash
OHMYCLAWD_ROLE=hub ohmyclawd-daemon --fake
```

Scripted utilization curve. No Anthropic calls. Test firmware in isolation.

## Version

```bash
ohmyclawd-daemon --version
```

Prints the release tag. Release builds set it with `-X main.version`.

## Tests

```bash
go test -race -count=1 ./...
```
