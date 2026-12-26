#!/usr/bin/env bash
# Aynı yük, ayrı koşular: önce duvar süresi, sonra strace -f -c çağrı sayıları.
set -euo pipefail
cd "$(dirname "$0")/.."
exec bash scripts/sinama.sh Sure M3
