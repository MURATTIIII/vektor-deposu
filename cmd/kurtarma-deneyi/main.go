// kurtarma-deneyi: DiskDepo'yu gerçek kill -9 ile sınayan deney programı (T3, düğüm tarafı).
//
//	kurtarma-deneyi yaz     -veri DIR             durmadan Kaydet yapar; OK alan her id'yi stdout'a yazar
//	kurtarma-deneyi kontrol -veri DIR -ok DOSYA   depoyu açar (kurtarma çalışır); OK listesindeki her id'yi arar
//
// scripts/dugum-kurtarma.sh bu programı çalıştırıp kill -9 ile öldürmektedir.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"vektordeposu/dugum"
	"vektordeposu/vektor"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "kullanım: kurtarma-deneyi yaz|kontrol -veri DIR [-ok DOSYA]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	veri := fs.String("veri", "/tmp/kurtarma-deneyi", "depo klasörü")
	okDosya := fs.String("ok", "ok.txt", "yaz modunun çıktısı (kontrol için)")
	fs.Parse(os.Args[2:])

	switch os.Args[1] {
	case "yaz":
		yaz(*veri)
	case "kontrol":
		os.Exit(kontrol(*veri, *okDosya))
	default:
		fmt.Fprintln(os.Stderr, "bilinmeyen mod:", os.Args[1])
		os.Exit(2)
	}
}

// metinUret: uzunluk id'ye göre 0-4000 bayt arası değişir; yazmalar farklı boyda olsun.
func metinUret(id uint64) string {
	return fmt.Sprintf("kayit-%d-", id) + strings.Repeat("x", int(id%4000))
}

func vektorUret(id uint64) []byte {
	v := make([]float32, vektor.Boyut)
	v[id%vektor.Boyut] = 1
	return vektor.Kodla(v)
}

func yaz(veri string) {
	d, err := dugum.AcDiskDepo(veri)
	if err != nil {
		fmt.Fprintln(os.Stderr, "AcDiskDepo:", err)
		os.Exit(1)
	}
	id := uint64(time.Now().UnixNano()) // her turda öncekilerle çakışmayan id'ler
	for {
		if err := d.Kaydet(id, metinUret(id), vektorUret(id)); err != nil {
			fmt.Fprintln(os.Stderr, "Kaydet:", err)
			os.Exit(1)
		}
		// Buraya gelindiyse Kaydet nil döndürdü: OK sözü verildi.
		// os.Stdout tamponsuzdur; her Println tek bir write(2) çağrısıdır.
		fmt.Println(id)
		id++
	}
}

func kontrol(veri, okDosya string) int {
	f, err := os.Open(okDosya)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var oklar []uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		id, err := strconv.ParseUint(strings.TrimSpace(sc.Text()), 10, 64)
		if err != nil {
			continue // yarım kalmış son satır: bu id'yi denetlemeden geçiyoruz
		}
		oklar = append(oklar, id)
	}
	f.Close()

	d, err := dugum.AcDiskDepo(veri) // kurtarma burada çalışır
	if err != nil {
		fmt.Println("KALDI: depo açılamadı:", err)
		return 1
	}
	defer d.Kapat()

	bulunamayan := 0
	for _, id := range oklar {
		m, var_, err := d.Getir(id)
		if err != nil || !var_ || m != metinUret(id) {
			bulunamayan++
			if bulunamayan <= 5 {
				fmt.Printf("  eksik: id=%d var=%v err=%v\n", id, var_, err)
			}
		}
	}
	araHatasi := false
	if len(oklar) > 0 {
		sorgu, _ := vektor.Coz(vektorUret(oklar[len(oklar)-1]))
		if _, err := d.Ara(sorgu, 5); err != nil {
			fmt.Println("  Ara hata verdi:", err)
			araHatasi = true
		}
	}

	fmt.Printf("OK alan: %d  depodaki: %d  bulunamayan: %d\n", len(oklar), d.Sayi(), bulunamayan)
	if bulunamayan == 0 && !araHatasi {
		fmt.Println("GECTI")
		return 0
	}
	fmt.Println("KALDI")
	return 1
}