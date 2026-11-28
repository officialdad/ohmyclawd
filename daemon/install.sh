#!/usr/bin/env bash
set -euo pipefail

# Local-build wrapper for the root installer. Builds the daemon from this
# checkout, then hands off to ../install.sh so one installer path remains.
# Usage: sudo OHMYCLAWD_USER=you ./daemon/install.sh
#
# Every OHMYCLAWD_* variable documented in ../install.sh applies here too,
# including OHMYCLAWD_ROLE, OHMYCLAWD_HUB and OHMYCLAWD_MACHINE_ID.

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BUILD_DIR="$(mktemp -d)"
trap 'rm -rf "${BUILD_DIR}"' EXIT

echo "==> building daemon from ${ROOT}/daemon..."
( cd "${ROOT}/daemon" && go build -trimpath -ldflags='-s -w' -o "${BUILD_DIR}/ohmyclawd-daemon" . )

echo "==> running ${ROOT}/install.sh with the local binary..."
OHMYCLAWD_BINARY_PATH="${BUILD_DIR}/ohmyclawd-daemon" bash "${ROOT}/install.sh"
