#!/usr/bin/env bash
# Exercises the hub URL that install.sh prints for the display and agents.
#
# Release daemons build with CGO_ENABLED=0, so Go uses its pure resolver, which
# cannot consult NSS/avahi. A "<host>.local" hub then fails with
# "server misbehaving" while getent still resolves the name. install.sh must
# therefore advertise a LAN IPv4 address when one exists, and fall back to the
# avahi name only when it cannot find one.
#
# Each case stubs uname/ip/ipconfig/hostname on PATH and calls the real
# install.sh, so this asserts the shipped executable behavior, not its text.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
INSTALL="${ROOT}/install.sh"
FAILURES=0
STUB_ROOT="$(mktemp -d)"
trap 'rm -rf "${STUB_ROOT}"' EXIT

fail() {
  echo "FAIL: $*" >&2
  FAILURES=$((FAILURES + 1))
}

# with_stubs runs install.sh --print-hub-url with a fake command set. The env
# vars select the stubbed answers:
#   STUB_OS       Linux or Darwin
#   STUB_ROUTE    full text `ip -4 route get` prints (Linux)
#   STUB_HOST_I   text `hostname -I` prints (Linux)
#   STUB_IFADDR   address `ipconfig getifaddr` prints (Darwin)
#   STUB_HOSTNAME text `hostname` prints
with_stubs() {
  local bin
  bin="$(mktemp -d "${STUB_ROOT}/case.XXXXXX")"
  cat > "${bin}/uname" <<'EOF'
#!/usr/bin/env bash
case "$1" in
  -s) printf '%s\n' "${STUB_OS}" ;;
  -m) printf 'x86_64\n' ;;
  *) printf '%s\n' "${STUB_OS}" ;;
esac
EOF
  cat > "${bin}/ip" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "${STUB_ROUTE}"
EOF
  cat > "${bin}/ipconfig" <<'EOF'
#!/usr/bin/env bash
[[ -n "${STUB_IFADDR}" ]] && printf '%s\n' "${STUB_IFADDR}"
exit 0
EOF
  cat > "${bin}/hostname" <<'EOF'
#!/usr/bin/env bash
if [[ "$1" == "-I" ]]; then
  printf '%s\n' "${STUB_HOST_I}"
else
  printf '%s\n' "${STUB_HOSTNAME}"
fi
EOF
  chmod +x "${bin}/uname" "${bin}/ip" "${bin}/ipconfig" "${bin}/hostname"
  PATH="${bin}:${PATH}" bash "${INSTALL}" --print-hub-url "${1:-:8787}"
}

expect() {
  local desc="$1" want="$2" got="$3"
  if [[ "${got}" != "${want}" ]]; then
    fail "${desc}: got '${got}', want '${want}'"
  else
    echo "ok: ${desc}"
  fi
}

# Linux with a routable source address: print the IP, never the .local name.
got="$(STUB_OS=Linux \
  STUB_ROUTE='1.1.1.1 via 192.168.1.1 dev eth0 src 192.168.1.50 uid 1000' \
  STUB_HOST_I='192.168.1.50 10.0.0.2' \
  STUB_IFADDR='' \
  STUB_HOSTNAME='cachyos' \
  with_stubs)"
expect "linux routing-table address beats .local" 'http://192.168.1.50:8787' "${got}"

# Linux where `ip route get` is unavailable: fall back to `hostname -I`.
got="$(STUB_OS=Linux \
  STUB_ROUTE='' \
  STUB_HOST_I='10.1.2.3 10.9.9.9' \
  STUB_IFADDR='' \
  STUB_HOSTNAME='cachyos' \
  with_stubs)"
expect "linux falls back to hostname -I when the route query is empty" \
  'http://10.1.2.3:8787' "${got}"

# macOS primary interface address.
got="$(STUB_OS=Darwin \
  STUB_ROUTE='' \
  STUB_HOST_I='' \
  STUB_IFADDR='192.168.0.42' \
  STUB_HOSTNAME='macbook' \
  with_stubs)"
expect "darwin ipconfig address beats .local" 'http://192.168.0.42:8787' "${got}"

# No address anywhere: the avahi name is the only remaining reachable hint.
got="$(STUB_OS=Linux \
  STUB_ROUTE='' \
  STUB_HOST_I='' \
  STUB_IFADDR='' \
  STUB_HOSTNAME='cachyos' \
  with_stubs)"
expect "falls back to the avahi name when no IP is found" \
  'http://cachyos.local:8787' "${got}"

# A hostname already ending in .local is not doubled.
got="$(STUB_OS=Linux \
  STUB_ROUTE='' \
  STUB_HOST_I='' \
  STUB_IFADDR='' \
  STUB_HOSTNAME='cachyos.local' \
  with_stubs)"
expect "does not double an existing .local suffix" \
  'http://cachyos.local:8787' "${got}"

# The passed listen address supplies the port, exactly as the final banner does.
got="$(STUB_OS=Linux \
  STUB_ROUTE='1.1.1.1 via 192.168.1.1 dev eth0 src 192.168.1.50 uid 1000' \
  STUB_HOST_I='' \
  STUB_IFADDR='' \
  STUB_HOSTNAME='cachyos' \
  with_stubs ':9090')"
expect "honours the listen port" 'http://192.168.1.50:9090' "${got}"

got="$(STUB_OS=Linux \
  STUB_ROUTE='1.1.1.1 via 192.168.1.1 dev eth0 src 192.168.1.50 uid 1000' \
  STUB_HOST_I='' \
  STUB_IFADDR='' \
  STUB_HOSTNAME='cachyos' \
  with_stubs '127.0.0.1:8787')"
expect "honours a host:port listen address" 'http://192.168.1.50:8787' "${got}"

if [[ "${FAILURES}" -ne 0 ]]; then
  echo "${FAILURES} failure(s)" >&2
  exit 1
fi
echo "all install host-url cases passed"
