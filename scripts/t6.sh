#!/usr/bin/env bash
# Yalnız T6 için, ekibin kontrol ettiği temiz laboratuvar kümesi.
# Kullanım: bash scripts/t6.sh once 10.0.0.5:7000 prova1
# Bir düğümü kendi makinesinde kapattıktan sonra aynı adres ve ad ile 'sonra'.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $# == 3 && $2 =~ ^[a-zA-Z0-9.-]+:[0-9]+$ && $3 =~ ^[a-zA-Z0-9_-]+$ ]] || {
    echo 'Kullanım: bash scripts/t6.sh once|sonra <IP:7000> <prova-adi>' >&2
    exit 2
}
export ADRES=$2 SONUC="$PWD/sonuclar/lab-$3"
case $1 in
    once)
        [[ ! -e "$SONUC" ]] || { echo 'Yeni bir prova adı seçin.' >&2; exit 1; }
        exec bash scripts/sinama.sh T6Once ;;
    sonra)
        [[ -s "$SONUC/T6Once/ask-once.txt" ]] || { echo 'Önceki sorgu dosyası bulunamadı.' >&2; exit 1; }
        [[ $(cat "$SONUC/adres.txt") == "$ADRES" ]] || { echo 'Koordinatör adresi değişti.' >&2; exit 1; }
        exec bash scripts/sinama.sh T6Sonra ;;
    *) echo 'İlk parametre once veya sonra olmalı.' >&2; exit 2 ;;
esac
