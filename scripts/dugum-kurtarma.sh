#!/usr/bin/env bash
# DiskDepo'yu gerçek kill -9 ile sınar (T3, düğüm tarafı).
# Her turda yazan programı rastgele bir anda öldürür, sonra depoyu açıp
# OK almış her id'nin okunabildiğini denetler. Veri turlar arasında silinmez.
#
# Kullanım: scripts/dugum-kurtarma.sh [tur sayısı]   (varsayılan 10)
set -euo pipefail

TUR=${1:-10}
IS=$(mktemp -d)
VERI="$IS/veri"
OK="$IS/ok.txt"
touch "$OK"

go build -buildvcs=false -o "$IS/kd" ./cmd/kurtarma-deneyi

sonuc=0
for t in $(seq 1 "$TUR"); do
	"$IS/kd" yaz -veri "$VERI" >>"$OK" &
	pid=$!
	sleep "0.$((RANDOM % 9 + 1))"
	kill -9 "$pid" 2>/dev/null || true
	wait "$pid" 2>/dev/null || true

	printf 'tur %2d: ' "$t"
	if ! "$IS/kd" kontrol -veri "$VERI" -ok "$OK"; then
		sonuc=1
	fi
done

ls -l "$VERI"
if [ "$sonuc" -eq 0 ]; then echo "SONUC: GECTI"; else echo "SONUC: KALDI"; fi
exit "$sonuc"