#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $# -gt 0 ]] || exit 2
for test in "$@"; do
    case $test in T2|T3|T4|T5|Yuk|Sure|M3|T6Once|T6Sonra|Ek) ;; *) echo "Bilinmeyen test: $test" >&2; exit 2 ;; esac
done
export VD_SINAMA=1
export GOMAXPROCS=${GOMAXPROCS:-4}
ana=${SONUC:-"$PWD/sonuclar/$(date +%Y%m%d-%H%M%S)-$$"}
mkdir -p "$ana"
ana=$(cd "$ana" && pwd)
if [[ ${VD_HAZIR:-0} != 1 ]]; then
    echo "Sonuç dizini: $ana"
    kip=${KIP:-oto}
    if [[ $kip == oto ]]; then
        kip=docker
        if [[ $(uname -s) == Linux ]] && go version 2>/dev/null | grep -Eq 'go1\.(2[6-9]|[3-9][0-9])'; then kip=yerel; fi
    fi
    case $kip in
        docker)
            command -v docker >/dev/null || { echo "Docker veya Linux üzerinde Go 1.26+ gerekiyor." >&2; exit 1; }
            docker build --target sinama -t vektor-deposu-sinama .
            secenekler=()
            if [[ " $* " == *" M3 "* ]]; then secenekler+=(--cap-add SYS_PTRACE); fi
            exec docker run --rm --init -v /vd-veri "${secenekler[@]}" -e VD_HAZIR=1 -e GOMAXPROCS \
                -e SONUC=/sonuc -e ADRES -v "$ana:/sonuc" vektor-deposu-sinama bash /src/scripts/sinama.sh "$@"
            ;;
        yerel)
            bin=$(mktemp -d)
            trap 'rm -rf -- "$bin"' EXIT
            go build -o "$bin/" ./cmd/dugum ./cmd/koordinator ./cmd/sahte-embedder ./cmd/arama-verisi
            go test -tags sinama -c -o "$bin/sinama" ./sinama
            export PATH="$bin:$PATH"
            ;;
        *) echo 'KIP=yerel veya KIP=docker kullanın.' >&2; exit 2 ;;
    esac
else
    export PATH="/out:$PATH"
fi
# /tmp RAM diski olabilir. Yerelde çalışma dizini, Docker içinde geçici volume.
if [[ ${VD_HAZIR:-0} == 1 ]]; then
    export TMPDIR=/vd-veri
else
    export TMPDIR="$ana"
fi
if [[ $1 == T6Once ]]; then printf '%s\n' "$ADRES" > "$ana/adres.txt"; fi
{
    uname -srm
    go version
    printf 'GOMAXPROCS=%s  Docker test imajı=%s\n' "$GOMAXPROCS" "${VD_HAZIR:-0}"
    awk -F ': ' '/model name|Hardware/ {print $2;exit}' /proc/cpuinfo
    df -T "$TMPDIR"
} > "$ana/ortam.txt"
durum=0
for test in "$@"; do
    export SONUC="$ana/$test"
    mkdir -p "$SONUC"
    if sinama -test.v -test.timeout=30m -test.run "^Test${test}$" 2>&1 | tee "$SONUC/cikti.txt" \
        && grep -q "^--- PASS: Test${test} " "$SONUC/cikti.txt"; then
        echo "$test GECTI" | tee -a "$ana/ozet.txt"
    else
        echo "$test KALDI" | tee -a "$ana/ozet.txt" >&2
        durum=1
    fi
done
exit "$durum"
