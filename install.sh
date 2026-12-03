#!/usr/bin/env bash
set -euo pipefail

# OhMyClawd daemon installer — one script for one hub, many agents, one display.
#
# Linux:
#   curl -fsSL https://raw.githubusercontent.com/opariffazman/ohmyclawd/master/install.sh | sudo bash
# macOS:
#   curl -fsSL https://raw.githubusercontent.com/opariffazman/ohmyclawd/master/install.sh | bash
#
# The same script installs the hub that probes Anthropic and the agents that
# report their tmux panes to it. The display always points at the hub.
#
# Environment variables (optional):
#   OHMYCLAWD_USER            — user who runs Claude Code (defaults to SUDO_USER on Linux, current user on macOS)
#   OHMYCLAWD_ROLE            — hub or agent (default: hub)
#   OHMYCLAWD_HUB             — hub URL an agent reports to (required for role=agent)
#   OHMYCLAWD_MACHINE_ID      — stable key for this machine (default: hostname)
#   OHMYCLAWD_LISTEN          — bind address (default: :8787, the LAN)
#   OHMYCLAWD_TOKEN           — bearer token for /usage, /metrics, /fleet and /report
#   OHMYCLAWD_PROBE_INTERVAL  — hub probe interval (default: 60s)
#   OHMYCLAWD_PUSH_INTERVAL   — agent push interval (default: 10s)
#   CLAUDE_CODE_OAUTH_TOKEN   — long-lived Claude token from `claude setup-token`, kept across upgrades
#   OHMYCLAWD_BINARY_PATH     — install this local binary instead of downloading a release (offline installs)

REPO="opariffazman/ohmyclawd"
SERVICE_NAME="ohmyclawd-daemon"
OS="$(uname -s)"
ARCH="$(uname -m)"

xml_escape() {
  printf '%s' "$1" | sed \
    -e 's/&/\&amp;/g' \
    -e 's/</\&lt;/g' \
    -e 's/>/\&gt;/g' \
    -e 's/"/\&quot;/g' \
    -e "s/'/\&apos;/g"
}

# lan_ip prints the IPv4 address of the interface that reaches the LAN, or
# nothing when none can be determined. Linux asks the routing table for the
# source address toward a public resolver; macOS asks the primary interfaces.
lan_ip() {
  local addr=""
  case "${OS}" in
    Linux)
      addr="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]\{1,\}\).*/\1/p' | head -1 || true)"
      if [[ -z "${addr}" ]]; then
        addr="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
      fi
      ;;
    Darwin)
      local iface
      for iface in en0 en1; do
        addr="$(ipconfig getifaddr "${iface}" 2>/dev/null || true)"
        [[ -n "${addr}" ]] && break
      done
      ;;
  esac
  printf '%s' "${addr}"
}

# daemon_host prints the address the display and agents should use to reach the
# hub. Release daemons build with CGO_ENABLED=0, so Go uses its pure resolver,
# which cannot consult NSS/avahi: a ".local" hub fails with "server misbehaving"
# even while getent resolves the same name. The LAN IPv4 address resolves for
# both, so prefer it and fall back to the avahi name only when none is found.
daemon_host() {
  local addr
  addr="$(lan_ip)"
  if [[ -n "${addr}" ]]; then
    printf '%s' "${addr}"
    return
  fi
  local host
  host="$(hostname)"
  if [[ "${host}" == *.local ]]; then
    printf '%s' "${host}"
  else
    printf '%s.local' "${host}"
  fi
}

# hub_url prints the URL the display and agents use to reach a hub listening on
# the given address, taking the port the same way the final banner does.
hub_url() {
  printf 'http://%s:%s' "$(daemon_host)" "${1##*:}"
}

# --print-hub-url answers the one question a display needs without installing
# anything, so the host choice can be exercised by a test.
if [[ "${1:-}" == "--print-hub-url" ]]; then
  hub_url "${2:-:8787}"
  echo
  exit 0
fi

# make_dirs creates directories as TARGET_USER on a macOS sudo run, so new
# parents such as ~/.config and ~/.local are not left owned by root. Existing
# directories keep their owner.
make_dirs() {
  if [[ "${OS}" == "Darwin" && "${EUID}" -eq 0 ]]; then
    sudo -u "${TARGET_USER}" mkdir -p "$@"
  else
    mkdir -p "$@"
  fi
}

# legacy_unit_value reads an Environment= line from the previous systemd unit.
# sed, not grep -P: macOS ships BSD grep, which has no -P.
legacy_unit_value() {
  sed -n "s/^Environment=$1=//p" "${SERVICE_FILE}" 2>/dev/null | head -1 || true
}

# existing_env_value reads a key from this installer's previous env file and
# undoes the env_line quoting, so upgrades keep the raw value.
existing_env_value() {
  local raw
  raw="$(sed -n "s/^$1=//p" "${ENV_FILE}" 2>/dev/null | head -1 || true)"
  if [[ "${raw}" == \'*\' ]]; then
    raw="${raw#\'}"
    raw="${raw%\'}"
  fi
  printf '%s' "${raw}"
}

# env_line prints KEY='value'. The macOS launcher sources the file with sh and
# systemd reads it as an EnvironmentFile. Both read a single-quoted value as the
# same literal, but they escape a quote differently and drop a newline, so a
# value holding either is refused.
env_line() {
  local key="$1" value="$2"
  if [[ "${value}" == *\'* || "${value}" == *$'\n'* ]]; then
    echo "error: ${key} contains a single quote or a newline, which the env file cannot hold. Set ${key} without them." >&2
    exit 1
  fi
  printf "%s='%s'\n" "${key}" "${value}"
}

# keep returns the first non-empty value: explicit env var, prior env file,
# legacy unit or plist, then the given default.
keep() {
  local explicit="$1" key="$2" legacy="$3" fallback="$4"
  if [[ -n "${explicit}" ]]; then
    printf '%s' "${explicit}"
  elif [[ -n "$(existing_env_value "${key}")" ]]; then
    existing_env_value "${key}"
  elif [[ -n "${legacy}" ]]; then
    printf '%s' "${legacy}"
  else
    printf '%s' "${fallback}"
  fi
}

case "${OS}" in
  Linux)
    INSTALL_DIR="/usr/local/bin"
    SERVICE_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
    ENV_DIR="/etc/ohmyclawd"
    ENV_FILE="${ENV_DIR}/ohmyclawd.env"
    DEFAULT_LISTEN=":8787"

    if [[ "${EUID}" -ne 0 ]]; then
      echo "error: must run as root (sudo) on Linux" >&2
      exit 1
    fi

    TARGET_USER="${OHMYCLAWD_USER:-${SUDO_USER:-}}"
    if [[ -z "${TARGET_USER}" ]]; then
      echo "error: set OHMYCLAWD_USER=<user who runs Claude Code> or invoke via sudo" >&2
      exit 1
    fi
    if ! id -u "${TARGET_USER}" >/dev/null 2>&1; then
      echo "error: user '${TARGET_USER}' does not exist" >&2
      exit 1
    fi
    ;;
  Darwin)
    case "${ARCH}" in
      arm64) BINARY="ohmyclawd-daemon-darwin-arm64" ;;
      x86_64) BINARY="ohmyclawd-daemon-darwin-amd64" ;;
      *)
        echo "error: unsupported macOS architecture '${ARCH}'" >&2
        exit 1
        ;;
    esac

    TARGET_USER="${OHMYCLAWD_USER:-${SUDO_USER:-${USER:-}}}"
    if [[ -z "${TARGET_USER}" ]]; then
      echo "error: could not determine the macOS user" >&2
      exit 1
    fi
    if [[ "${EUID}" -ne 0 && "${TARGET_USER}" != "$(id -un)" ]]; then
      echo "error: macOS installs must target the current user unless run with sudo" >&2
      exit 1
    fi
    if ! id -u "${TARGET_USER}" >/dev/null 2>&1; then
      echo "error: user '${TARGET_USER}' does not exist" >&2
      exit 1
    fi
    if [[ "${EUID}" -eq 0 && -z "${SUDO_USER:-}" && -z "${OHMYCLAWD_USER:-}" ]]; then
      echo "error: set OHMYCLAWD_USER=<user who runs Claude Code> when running as root" >&2
      exit 1
    fi

    TARGET_HOME="$(dscl . -read "/Users/${TARGET_USER}" NFSHomeDirectory | awk '{print $2}' || true)"
    if [[ -z "${TARGET_HOME}" ]]; then
      echo "error: could not determine home directory for '${TARGET_USER}'" >&2
      exit 1
    fi
    TARGET_UID="$(id -u "${TARGET_USER}")"
    INSTALL_DIR="${TARGET_HOME}/.local/bin"
    PLIST_DIR="${TARGET_HOME}/Library/LaunchAgents"
    PLIST_FILE="${PLIST_DIR}/local.${SERVICE_NAME}.plist"
    LOG_DIR="${TARGET_HOME}/Library/Logs"
    ENV_DIR="${TARGET_HOME}/.config/ohmyclawd"
    ENV_FILE="${ENV_DIR}/ohmyclawd.env"
    DEFAULT_LISTEN=":8787"
    ;;
  *)
    echo "error: unsupported OS '${OS}'" >&2
    exit 1
    ;;
esac

case "${OS}" in
  Linux)
    case "${ARCH}" in
      x86_64 | amd64) BINARY="ohmyclawd-daemon-linux-amd64" ;;
      aarch64 | arm64) BINARY="ohmyclawd-daemon-linux-arm64" ;;
      *)
        echo "error: unsupported Linux architecture '${ARCH}'" >&2
        exit 1
        ;;
    esac
    ;;
esac

# --- Resolve config, keeping prior values on upgrade ---
EXISTING_LISTEN=""
EXISTING_TOKEN=""
EXISTING_PROBE=""
EXISTING_PUSH=""
EXISTING_ROLE=""
EXISTING_HUB=""
EXISTING_MACHINE_ID=""

if [[ -f "${ENV_FILE}" ]]; then
  EXISTING_LISTEN="$(existing_env_value OHMYCLAWD_LISTEN)"
  EXISTING_TOKEN="$(existing_env_value OHMYCLAWD_TOKEN)"
  EXISTING_PROBE="$(existing_env_value OHMYCLAWD_PROBE_INTERVAL)"
  EXISTING_PUSH="$(existing_env_value OHMYCLAWD_PUSH_INTERVAL)"
  EXISTING_ROLE="$(existing_env_value OHMYCLAWD_ROLE)"
  EXISTING_HUB="$(existing_env_value OHMYCLAWD_HUB)"
  EXISTING_MACHINE_ID="$(existing_env_value OHMYCLAWD_MACHINE_ID)"
elif [[ "${OS}" == "Linux" && -f "${SERVICE_FILE}" ]]; then
  EXISTING_LISTEN="$(legacy_unit_value OHMYCLAWD_LISTEN)"
  EXISTING_TOKEN="$(legacy_unit_value OHMYCLAWD_TOKEN)"
  EXISTING_PROBE="$(legacy_unit_value OHMYCLAWD_PROBE_INTERVAL)"
elif [[ "${OS}" == "Darwin" && -f "${PLIST_FILE}" ]]; then
  EXISTING_LISTEN="$(/usr/libexec/PlistBuddy -c 'Print :EnvironmentVariables:OHMYCLAWD_LISTEN' "${PLIST_FILE}" 2>/dev/null || true)"
  EXISTING_TOKEN="$(/usr/libexec/PlistBuddy -c 'Print :EnvironmentVariables:OHMYCLAWD_TOKEN' "${PLIST_FILE}" 2>/dev/null || true)"
  EXISTING_PROBE="$(/usr/libexec/PlistBuddy -c 'Print :EnvironmentVariables:OHMYCLAWD_PROBE_INTERVAL' "${PLIST_FILE}" 2>/dev/null || true)"
fi

ROLE="$(keep "${OHMYCLAWD_ROLE:-}" OHMYCLAWD_ROLE "${EXISTING_ROLE}" hub)"
case "${ROLE}" in
  hub | agent) ;;
  *)
    echo "error: OHMYCLAWD_ROLE='${ROLE}' is not hub or agent" >&2
    exit 1
    ;;
esac
HUB="$(keep "${OHMYCLAWD_HUB:-}" OHMYCLAWD_HUB "${EXISTING_HUB}" "")"
if [[ "${ROLE}" == "agent" && -z "${HUB}" ]]; then
  echo "error: role=agent needs OHMYCLAWD_HUB=<hub url>" >&2
  exit 1
fi
MACHINE_ID="$(keep "${OHMYCLAWD_MACHINE_ID:-}" OHMYCLAWD_MACHINE_ID "${EXISTING_MACHINE_ID}" "$(hostname)")"
LISTEN="$(keep "${OHMYCLAWD_LISTEN:-}" OHMYCLAWD_LISTEN "${EXISTING_LISTEN}" "${DEFAULT_LISTEN}")"
TOKEN="$(keep "${OHMYCLAWD_TOKEN:-}" OHMYCLAWD_TOKEN "${EXISTING_TOKEN}" "")"
if [[ "${ROLE}" == "agent" && -z "${TOKEN}" ]]; then
  echo "error: role=agent needs OHMYCLAWD_TOKEN=<the hub token>, because the hub refuses /report without one" >&2
  exit 1
fi
PROBE="$(keep "${OHMYCLAWD_PROBE_INTERVAL:-}" OHMYCLAWD_PROBE_INTERVAL "${EXISTING_PROBE}" 60s)"
PUSH="$(keep "${OHMYCLAWD_PUSH_INTERVAL:-}" OHMYCLAWD_PUSH_INTERVAL "${EXISTING_PUSH}" 10s)"
CLAUDE_TOKEN="$(keep "${CLAUDE_CODE_OAUTH_TOKEN:-}" CLAUDE_CODE_OAUTH_TOKEN "" "")"

# Build the env file now so a value it cannot hold stops the install before
# the running service is touched.
ENV_CONTENT="$(
  echo "# ohmyclawd daemon configuration. Written by install.sh, mode 600."
  echo "# This file can hold OHMYCLAWD_TOKEN and CLAUDE_CODE_OAUTH_TOKEN. Keep it readable only by its owner."
  env_line OHMYCLAWD_ROLE "${ROLE}"
  env_line OHMYCLAWD_MACHINE_ID "${MACHINE_ID}"
  env_line OHMYCLAWD_LISTEN "${LISTEN}"
  env_line OHMYCLAWD_PROBE_INTERVAL "${PROBE}"
  env_line OHMYCLAWD_PUSH_INTERVAL "${PUSH}"
  if [[ -n "${HUB}" ]]; then
    env_line OHMYCLAWD_HUB "${HUB}"
  fi
  if [[ -n "${TOKEN}" ]]; then
    env_line OHMYCLAWD_TOKEN "${TOKEN}"
  fi
  if [[ -n "${CLAUDE_TOKEN}" ]]; then
    env_line CLAUDE_CODE_OAUTH_TOKEN "${CLAUDE_TOKEN}"
  fi
)" || exit 1

# --- Fetch the binary for this OS and arch ---
if [[ -n "${OHMYCLAWD_BINARY_PATH:-}" ]]; then
  echo "==> using local binary ${OHMYCLAWD_BINARY_PATH}"
  TMP_BINARY="$(mktemp)"
  cp "${OHMYCLAWD_BINARY_PATH}" "${TMP_BINARY}"
else
  echo "==> fetching latest release..."
  RELEASE_JSON="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest")"
  DOWNLOAD_URL="$(printf '%s' "${RELEASE_JSON}" | grep "browser_download_url.*${BINARY}" | cut -d '"' -f 4 | head -1)"
  if [[ -z "${DOWNLOAD_URL}" ]]; then
    echo "error: could not find ${BINARY} in latest release" >&2
    exit 1
  fi
  echo "==> downloading ${DOWNLOAD_URL}..."
  TMP_BINARY="$(mktemp)"
  curl -fsSL -o "${TMP_BINARY}" "${DOWNLOAD_URL}"
fi

# --- Stop the service before replacing the binary (avoids "Text file busy") ---
if [[ "${OS}" == "Linux" ]] && systemctl is-active --quiet "${SERVICE_NAME}" 2>/dev/null; then
  echo "==> stopping ${SERVICE_NAME}..."
  systemctl stop "${SERVICE_NAME}"
elif [[ "${OS}" == "Darwin" ]]; then
  launchctl bootout "gui/${TARGET_UID}/local.${SERVICE_NAME}" 2>/dev/null || true
fi

make_dirs "${INSTALL_DIR}"
install -m 0755 "${TMP_BINARY}" "${INSTALL_DIR}/ohmyclawd-daemon"
rm -f "${TMP_BINARY}"

# --- Write the config env file, mode 600 so the token is not world-readable ---
# Environment= lines in a 644 unit file exposed the token to every local user.
# Linux reads this file through systemd EnvironmentFile. macOS reads it through
# the launchd shell wrapper below, because launchd has no env file of its own.
make_dirs "${ENV_DIR}"
ENV_TMP="$(mktemp)"
(
  umask 077
  printf '%s\n' "${ENV_CONTENT}" > "${ENV_TMP}"
)
chmod 600 "${ENV_TMP}"
mv -f "${ENV_TMP}" "${ENV_FILE}"
if [[ "${OS}" == "Darwin" && "${EUID}" -eq 0 ]]; then
  chown "${TARGET_USER}" "${ENV_FILE}"
fi

if [[ "${OS}" == "Linux" ]]; then
  echo "==> installing systemd service for user '${TARGET_USER}'..."
  cat > "${SERVICE_FILE}" << EOF
[Unit]
Description=ohmyclawd daemon — Claude Code usage hub and agent
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
ExecStart=${INSTALL_DIR}/ohmyclawd-daemon
EnvironmentFile=-${ENV_FILE}
Restart=always
RestartSec=5
User=${TARGET_USER}
Group=${TARGET_USER}
NoNewPrivileges=true
PrivateTmp=false
ProtectSystem=strict
ProtectHome=read-only

[Install]
WantedBy=multi-user.target
EOF

  systemctl daemon-reload
  systemctl enable "${SERVICE_NAME}.service"
  systemctl restart "${SERVICE_NAME}.service"
else
  make_dirs "${PLIST_DIR}" "${LOG_DIR}"

  # launchd has no EnvironmentFile, so a small launcher sources the 600 env
  # file and then execs the daemon in its place.
  echo "==> installing launchd agent for user '${TARGET_USER}'..."
  LAUNCHER="${INSTALL_DIR}/ohmyclawd-daemon-run"
  cat > "${LAUNCHER}" << EOF
#!/bin/sh
set -a
. "${ENV_FILE}"
exec "${INSTALL_DIR}/ohmyclawd-daemon"
EOF
  chmod 700 "${LAUNCHER}"
  if [[ "${EUID}" -eq 0 ]]; then
    chown "${TARGET_USER}" "${LAUNCHER}"
  fi

  cat > "${PLIST_FILE}" << EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>local.${SERVICE_NAME}</string>
  <key>ProgramArguments</key>
  <array>
    <string>$(xml_escape "${LAUNCHER}")</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>${LOG_DIR}/${SERVICE_NAME}.log</string>
  <key>StandardErrorPath</key>
  <string>${LOG_DIR}/${SERVICE_NAME}.log</string>
</dict>
</plist>
EOF
  chmod 600 "${PLIST_FILE}"
  if [[ "${EUID}" -eq 0 ]]; then
    chown "${TARGET_USER}" "${PLIST_FILE}"
  fi
  plutil -lint "${PLIST_FILE}"
  launchctl bootstrap "gui/${TARGET_UID}" "${PLIST_FILE}"
  launchctl kickstart -k "gui/${TARGET_UID}/local.${SERVICE_NAME}"
fi

HUB_URL="$(hub_url "${LISTEN}")"

echo "==> done! ohmyclawd-daemon is running"
if [[ "${OS}" == "Linux" ]]; then
  systemctl --no-pager status "${SERVICE_NAME}.service" | head -5
else
  echo "  logs:   ${LOG_DIR}/${SERVICE_NAME}.log"
fi
echo ""
echo "config:"
echo "  role:   ${ROLE}"
echo "  id:     ${MACHINE_ID}"
echo "  listen: ${LISTEN}"
if [[ "${ROLE}" == "agent" ]]; then
  echo "  hub:    ${HUB} (display points here)"
else
  echo "  display URL: ${HUB_URL}"
fi
if [[ -n "${TOKEN}" ]]; then
  echo "  token:  set (${#TOKEN} chars)"
  echo "  usage:  curl -H 'Authorization: Bearer <token>' ${HUB_URL}/usage"
else
  echo "  token:  none (open on the LAN, /report is refused)"
  echo "  usage:  curl ${HUB_URL}/usage"
fi
if [[ "${ROLE}" == "hub" ]]; then
  echo ""
  echo "Enter this in the display portal: ${HUB_URL}"
  case "${LISTEN}" in
    127.* | localhost:* | "[::1]":*)
      echo "" >&2
      echo "warning: the hub listens on loopback (${LISTEN}), so the display and agents cannot reach it." >&2
      echo "         Re-run with OHMYCLAWD_LISTEN=:8787 to listen on the LAN." >&2
      ;;
  esac
fi
