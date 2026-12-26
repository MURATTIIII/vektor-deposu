//go:build linux && sinama

package sinama

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vektordeposu/koordinator"
)

// Bölüm 7, T5 verisinin çevrimdışı hazırlanmasına izin verir.
// Süre yalnız gerçek istemci isteğinden 10. yanıt satırına kadardır.
func TestT5(t *testing.T) {
	const n = 1_000_000
	c := kur(t, 1, 1, func(dizin string) {
		d := filepath.Join(dizin, "dugum-1")
		cmd := exec.Command("arama-verisi", "-n", "1000000", "-klasor", d)
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		kontrol(t, err)
		kontrol(t, koordinator.T5KatalogHazirla(d, filepath.Join(dizin, "koordinator"), n))
	}, n)
	bekle(t, c.adres, 1, n, n)
	b, err := baglan(c.adres)
	kontrol(t, err)
	defer b.Close()
	var toplam time.Duration
	var onceki string
	var yavas bool
	for i := 0; i <= 3; i++ {
		basla := time.Now()
		s, err := b.komut("ASK 10 arama deneme kaydi")
		kontrol(t, err)
		if s != "RESULTS 10 1/1" {
			t.Fatal(s)
		}
		var satirlar [10]string
		for j := range satirlar {
			satirlar[j], err = b.oku()
			kontrol(t, err)
		}
		sure := time.Since(basla)
		idler := map[int]bool{}
		for _, satir := range satirlar {
			var id int
			var skor float64
			if _, err = fmt.Sscanf(satir, "%d %f", &id, &skor); err != nil || idler[id] || id < 1 || id > n || !strings.HasSuffix(satir, fmt.Sprintf(" Arama deneme kaydı %d", id)) {
				t.Fatalf("geçersiz satır: %s", satir)
			}
			idler[id] = true
		}
		liste := strings.Join(satirlar[:], "\n")
		if i == 0 {
			onceki = liste
			kaydet(t, c.sonuc, "ilk10.txt", liste+"\n")
			t.Logf("Isınma: %v", sure)
			continue
		}
		if liste != onceki {
			t.Fatal("T5 sonuçları değişti")
		}
		t.Logf("Sıcak %d: %v", i, sure)
		yavas = yavas || sure >= 2*time.Second
		toplam += sure
	}
	t.Logf("Sıcak ortalama: %v", toplam/3)
	if yavas {
		t.Fatal("en az bir sıcak tarama 2 saniye sınırına ulaştı")
	}
}
