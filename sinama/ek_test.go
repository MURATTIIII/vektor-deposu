//go:build linux

package sinama

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"vektordeposu/dugum"
	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

// Katalogdaki id için aynı anda 32 TCP istemcisi yarışır.
// Doğrudan düğüme yazılan, katalogda olmayan kayıt en yüksek skora sahiptir.
func TestEk(t *testing.T) {
	c := yeniKume(t, 2, 2)
	const id = "18446744073709551615"
	start := make(chan struct{})
	cevap := make(chan string, 32)
	for i := 0; i < cap(cevap); i++ {
		b, err := baglan(c.adres)
		kontrol(t, err)
		go func() {
			defer b.Close()
			<-start
			s, e := b.komut("ADD " + id + " deneme")
			if e != nil {
				s = e.Error()
			}
			cevap <- s
		}()
	}
	close(start)
	n := map[string]int{}
	for range cap(cevap) {
		n[<-cevap]++
	}
	if n["OK"] != 1 || n["ERROR VAR"] != 31 {
		t.Fatal(n)
	}
	t.Logf("32 istemci: %v", n)
	tek(t, c.adres, "GET "+id, "TEXT deneme")
	conn, err := grpc.NewClient(c.adresler[1], dugum.BaglantiAyarlari...)
	kontrol(t, err)
	defer conn.Close()
	client := kumepb.NewDugumClient(conn)
	ctx, bitir := context.WithTimeout(context.Background(), 20*time.Second)
	defer bitir()
	// Bir tanecik karakterin üçlüsü " a ". Sahte embedder ile aynı FNV-1a.
	v := make([]float32, vektor.Boyut)
	h := uint32(2166136261)
	for _, b := range []byte(" a ") {
		h = (h ^ uint32(b)) * 16777619
	}
	v[h%vektor.Boyut] = 1
	if h&(1<<31) != 0 {
		v[h%vektor.Boyut] = -1
	}
	for i := 7; i <= 108; i++ {
		_, err = client.Kaydet(ctx, &kumepb.KaydetIstek{Id: uint64(i), Metin: "a", Vektor: vektor.Kodla(v)})
		kontrol(t, err)
	}
	tek(t, c.adres, "GET 7", "NOT_FOUND")
	b, err := baglan(c.adres)
	kontrol(t, err)
	defer b.Close()
	s, err := b.komut("ASK 1 a")
	kontrol(t, err)
	if s != "RESULTS 1 2/2" {
		t.Fatal(s)
	}
	s, err = b.oku()
	kontrol(t, err)
	if !strings.HasPrefix(s, id+" ") {
		t.Fatal(s)
	}
	t.Log("Katalog dışı kayıt GET ve ASK sonuçlarında yok.")
	c.oldur(2)
	bekle(t, c.adres, 1, 1, -1)
	tek(t, c.adres, "ADD 42 deneme", "ERROR YETERSIZ_KOPYA")
	tek(t, c.adres, "GET 42", "NOT_FOUND")
	tek(t, c.adres, "GET "+id, "TEXT deneme")
	s, err = b.komut("ASK 100 a")
	kontrol(t, err)
	if s != "RESULTS 1 1/1" {
		t.Fatal(s)
	}
	s, err = b.oku()
	kontrol(t, err)
	if !strings.HasPrefix(s, id+" ") {
		t.Fatal(s)
	}
	t.Log("İlk 102 aday katalog dışı, sonraki sayfada geçerli kayıt bulundu.")
	c.oldur(1)
	bekle(t, c.adres, 0, 1, -1)
	tek(t, c.adres, "GET "+id, "ERROR ERISILEMEZ")
	t.Log("Eksik kopya, son kopya ve tüm kopyaların kapalı olması doğrulandı.")
}
