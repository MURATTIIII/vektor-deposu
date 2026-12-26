//go:build linux

package sinama

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"vektordeposu/dugum"
	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

func kaydet(t *testing.T, dizin, ad, s string) {
	t.Helper()
	kontrol(t, os.WriteFile(filepath.Join(dizin, ad), []byte(s), 0644))
}

func once(t *testing.T, adres, dizin string) {
	bekle(t, adres, 5, 0, 0)
	ekle(t, adres, dizin, 10000, 8, nil, false)
	s := bekle(t, adres, 5, 10000, 20000)
	kaydet(t, dizin, "T1-stats.txt", s.metin)
	t.Logf("T1 STATS\n%s", s.metin)
	for id, n := range s.adet {
		if n < 3200 || n > 4800 {
			t.Fatalf("düğüm %d sınır dışında: %d", id, n)
		}
	}
	t.Log("T1 GECTI | ortalama=4000, izin verilen aralık [3200,4800]")
	kaydet(t, dizin, "ask-once.txt", sor(t, adres, 5, 20, 10000))
}

func sonra(t *testing.T, adres, dizin string) {
	s := bekle(t, adres, 4, 10000, -1)
	kaydet(t, dizin, "T2-stats.txt", s.metin)
	ids := make([]int, 10000)
	for i := range ids {
		ids[i] = ilk + i
	}
	getir(t, adres, ids)
	onceki := dizin
	if t.Name() == "TestT6Sonra" {
		onceki = filepath.Join(filepath.Dir(dizin), "T6Once")
	}
	a, err := os.ReadFile(filepath.Join(onceki, "ask-once.txt"))
	kontrol(t, err)
	b := sor(t, adres, 4, 20, 10000)
	kaydet(t, dizin, "ask-sonra.txt", b)
	if string(a) != b {
		t.Fatal("20 ASK 10 sonucu değişti, ask-once.txt ile ask-sonra.txt dosyalarını karşılaştırın")
	}
	t.Log("20/20 ASK 10 aynı (sıra, id, skor, metin). Başlık 5/5 → 4/4.")
}

func TestT2(t *testing.T) {
	c := yeniKume(t, 5, 2)
	once(t, c.adres, c.sonuc)
	c.oldur(3)
	sonra(t, c.adres, c.sonuc)
}

func TestT3(t *testing.T) {
	c := yeniKume(t, 5, 2)
	no := 1 + rand.IntN(5)
	ids := ekle(t, c.adres, c.sonuc, 10000, 8, func() { c.oldur(no) }, false)
	bekle(t, c.adres, 4, len(ids), -1)
	c.baslat(no)
	bekle(t, c.adres, 5, len(ids), -1)
	getir(t, c.adres, ids)
	// GET diğer kopyadan dönebilir. Kurtarılan düğümdeki her tam vektörün
	// metnini ayrıca doğrudan aynı düğümden doğrula.
	yol := filepath.Join(c.dizin, fmt.Sprintf("dugum-%d", no), "vektor.dat")
	veri, err := os.ReadFile(yol)
	kontrol(t, err)
	const boy = 8 + vektor.Bayt
	if len(veri) == 0 || len(veri)%boy != 0 {
		t.Fatalf("kurtarılan vektör boyu %d", len(veri))
	}
	conn, err := grpc.NewClient(c.adresler[no], dugum.BaglantiAyarlari...)
	kontrol(t, err)
	defer conn.Close()
	d := kumepb.NewDugumClient(conn)
	goruldu := map[uint64]bool{}
	for i := 0; i < len(veri); i += boy {
		id := binary.LittleEndian.Uint64(veri[i:])
		ctx, bitir := context.WithTimeout(context.Background(), time.Second)
		g, err := d.Getir(ctx, &kumepb.GetirIstek{Id: id})
		bitir()
		kontrol(t, err)
		if goruldu[id] || !g.Bulundu || g.Metin != metin(int(id)) {
			t.Fatalf("kurtarılan düğüm %d, sorunlu id %d", no, id)
		}
		goruldu[id] = true
	}
	t.Logf("Düğüm %d yeniden katıldı, %d yerel metin-vektör çifti doğrulandı.", no, len(goruldu))
	sor(t, c.adres, 5, 1, 10000)
}

func TestT4(t *testing.T) {
	c := yeniKume(t, 5, 2)
	ids := ekle(t, c.adres, c.sonuc, 5000, 8, nil, false)
	c.oldur(0)
	c.baslat(0)
	s := bekle(t, c.adres, 5, 5000, 10000)
	kaydet(t, c.sonuc, "kurtarma.txt", s.metin)
	getir(t, c.adres, ids)
	tek(t, c.adres, "ADD 1000000 başka bir metin", "ERROR VAR")
	tek(t, c.adres, "ADD 0 Çökmeden sonra yeni bir kayıt.", "OK")
	tek(t, c.adres, "GET 0", "TEXT Çökmeden sonra yeni bir kayıt.")
	bekle(t, c.adres, 5, 5001, -1)
	t.Log("Yinelenen ADD reddedildi. Yeni ADD ve GET doğru, TOPLAM 5001.")
}

// Bölüm 6, T4'e ek olarak koordinatörün yük SÜRERKEN ölmesini de istiyor.
func TestYuk(t *testing.T) {
	c := yeniKume(t, 5, 2)
	ids := ekle(t, c.adres, c.sonuc, 10000, 8, func() { c.oldur(0) }, true)
	c.baslat(0)
	s := bekle(t, c.adres, 5, -1, -1)
	if s.toplam < len(ids) {
		t.Fatal("katalog kurtarması eksik")
	}
	getir(t, c.adres, ids)
	t.Logf("Kurtarılan katalog %d, istemcinin OK aldığı %d kayıt", s.toplam, len(ids))
	tek(t, c.adres, "ADD 9000000 Yeni kayıt", "OK")
	tek(t, c.adres, "GET 9000000", "TEXT Yeni kayıt")
}

func TestT6Once(t *testing.T)  { d := deney(t); once(t, os.Getenv("ADRES"), d) }
func TestT6Sonra(t *testing.T) { d := deney(t); sonra(t, os.Getenv("ADRES"), d) }
