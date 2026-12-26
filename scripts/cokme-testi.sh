#!/usr/bin/env bash
# T2, T3 ve varsayılan olarak T4 + koordinatörün yük altında çökmesi.
# Her senaryo kendi geçici verisini, süreçlerini ve serbest yerel portlarını kullanır.
set -euo pipefail
cd "$(dirname "$0")/.."
if (( $# == 0 )); then set -- T2 T3 T4 Yuk; fi
exec bash scripts/sinama.sh "$@"
