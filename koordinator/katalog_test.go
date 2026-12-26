package koordinator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"vektordeposu/kumepb"
)

func denemeKatalog(t *testing.T, klasor string) *katalog {
	t.Helper()
	k, err := katalogAc(klasor, 2)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
func ikiOnay() ([]uint32, error) { return []uint32{8, 3}, nil }

func TestKatalogEszamanli(t *testing.T) {
	dir := t.TempDir()
	k := denemeKatalog(t, dir)
	var wg sync.WaitGroup
	var cagrilar, basari atomic.Int32
	basla := make(chan struct{})
	for range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-basla
			err := k.ekle(0, 0, func() ([]uint32, error) {
				cagrilar.Add(1)
				if k.toplam() != 0 || k.icerir(0, 8) {
					t.Error("onaysız id göründü")
				}
				return ikiOnay()
			})
			if err == nil {
				basari.Add(1)
			} else if !errors.Is(err, ErrVar) {
				t.Error(err)
			}
		}()
	}
	close(basla)
	wg.Wait()
	if basari.Load() != 1 || cagrilar.Load() != 1 || k.toplam() != 1 {
		t.Fatal("bir id bir kez yazılmalı")
	}
	for i := 1; i <= 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := k.ekle(uint64(i), uint32(i%5), ikiOnay); err != nil {
				t.Error(err)
			}
			k.kopyalar(0)
		}()
	}
	wg.Wait()
	if err := k.kapat(); err != nil {
		t.Fatal(err)
	}
	k = denemeKatalog(t, dir)
	defer k.kapat()
	if k.toplam() != 65 || len(k.shardlar) != 5 {
		t.Fatal("kurtarma eksik")
	}
	for i := 0; i <= 64; i++ {
		if !slices.Equal(k.shardlar[uint32(i%5)][uint64(i)], []uint32{8, 3}) {
			t.Fatalf("id %d kayıp", i)
		}
	}
}

func TestKatalogGecersizKopya(t *testing.T) {
	k := denemeKatalog(t, t.TempDir())
	defer k.kapat()
	for _, ids := range [][]uint32{nil, {7}, {1, 1}, {0, 1}, {1, 2, 3}} {
		if err := k.ekle(9, 3, func() ([]uint32, error) { return ids, nil }); !errors.Is(err, ErrYetersizKopya) {
			t.Fatal(ids, err)
		}
	}
	if k.toplam() != 0 || k.kopyalar(9) != nil {
		t.Fatal("onaysız kopya")
	}
	if err := k.ekle(9, 3, ikiOnay); err != nil {
		t.Fatal(err)
	}
	k.kopyalar(9)[0] = 123
	if !k.icerir(9, 8) || k.icerir(9, 123) {
		t.Fatal("dışarıdan değiştirilebilen dilim")
	}
}

func TestKatalogKurtarma(t *testing.T) {
	dir := t.TempDir()
	dosya := filepath.Join(dir, "katalog.log")
	k := denemeKatalog(t, dir)
	if b, err := katalogAc(dir, 2); err == nil {
		b.kapat()
		t.Fatal("ikinci yazıcı kabul edildi")
	}
	id := ^uint64(0)
	if err := k.ekle(id, 12, ikiOnay); err != nil {
		t.Fatal(err)
	}
	if err := k.kapat(); err != nil {
		t.Fatal(err)
	}
	asli, err := os.ReadFile(dosya)
	if err != nil || len(asli) != katalogBoyu {
		t.Fatal(err, len(asli))
	}
	son := kodlaKayit(22, 2, []uint32{1, 2})
	for n := 1; n < katalogBoyu; n++ {
		if err := os.WriteFile(dosya, append(slices.Clone(asli), son[:n]...), 0644); err != nil {
			t.Fatal(err)
		}
		k = denemeKatalog(t, dir)
		if k.toplam() != 1 || !k.icerir(id, 3) || k.icerir(22, 1) || k.indeks[id] != 12 {
			t.Fatal("eksik kuyruk", n)
		}
		if err := k.ekle(id, 12, ikiOnay); !errors.Is(err, ErrVar) {
			t.Fatal("eski id tekrar yazıldı")
		}
		if err := k.ekle(22, 2, ikiOnay); err != nil {
			t.Fatal(err)
		}
		if err := k.kapat(); err != nil {
			t.Fatal(err)
		}
		if s, err := os.Stat(dosya); err != nil || s.Size() != 2*katalogBoyu {
			t.Fatal("kesme", n, err)
		}
	}
	if b, err := katalogAc(dir, 1); err == nil {
		b.kapat()
		t.Fatal("yanlış R")
	}
	asli[9] ^= 1
	if err := os.WriteFile(dosya, append(asli, son...), 0644); err != nil {
		t.Fatal(err)
	}
	if b, err := katalogAc(dir, 2); err == nil {
		b.kapat()
		t.Fatal("bozuk kayıt atlandı")
	}
	if s, err := os.Stat(dosya); err != nil || s.Size() != 2*katalogBoyu {
		t.Fatal("sağlam kuyruk silindi")
	}
}

type hataliDisk struct {
	katalogDosyasi
	kisa       bool
	syncSayisi int
}

func (d *hataliDisk) Write(b []byte) (int, error) {
	if d.kisa {
		return d.katalogDosyasi.Write(b[:7])
	}
	return d.katalogDosyasi.Write(b)
}
func (d *hataliDisk) Sync() error { d.syncSayisi++; return errors.New("deneme: fsync hatası") }

func TestKatalogYazmaHatasi(t *testing.T) {
	for _, kisa := range []bool{false, true} {
		dir := t.TempDir()
		k := denemeKatalog(t, dir)
		if err := k.ekle(1, 1, ikiOnay); err != nil {
			t.Fatal(err)
		}
		d := &hataliDisk{katalogDosyasi: k.dosya, kisa: kisa}
		k.dosya = d
		if k.ekle(2, 2, ikiOnay) == nil || k.toplam() != 1 || k.icerir(2, 8) {
			t.Fatal("hatalı kayıt görünür")
		}
		if k.ekle(3, 3, ikiOnay) == nil {
			t.Fatal("arıza sonrası yazım")
		}
		if (!kisa && d.syncSayisi != 1) || (kisa && d.syncSayisi != 0) {
			t.Fatal("fsync sayısı", d.syncSayisi)
		}
		if err := k.kapat(); err != nil {
			t.Fatal(err)
		}
		k = denemeKatalog(t, dir)
		if k.toplam() != 1 || !k.icerir(1, 8) {
			t.Fatal("geri alma")
		}
		k.kapat()
	}
}

func TestKatalogAsyaYenidenAcilis(t *testing.T) {
	dir := t.TempDir()
	k, err := YeniKume(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		if _, err := k.UyeOl(context.Background(), &kumepb.UyeOlIstek{Adres: fmt.Sprintf("127.0.0.1:%d", 8100+i)}); err != nil {
			t.Fatal(err)
		}
	}
	y, err := YeniShardYerlesim(k, 2, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{42, 102} {
		if err := y.katalog.Ekle(id, []uint32{1, uint32(id/60) + 2}); err != nil {
			t.Fatal(err)
		}
	}
	if err := y.Kapat(); err != nil {
		t.Fatal(err)
	}
	k, err = YeniKume(dir)
	if err != nil {
		t.Fatal(err)
	}
	z, err := YeniShardYerlesim(k, 2, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Kapat()
	if len(z.harita.dugumler) != 5 || !reflect.DeepEqual(y.harita, z.harita) {
		t.Fatal("Üye listesi veya shard haritası değişti")
	}
	if z.Toplam() != 2 || !z.katalog.icerir(42, 2) || !z.katalog.icerir(102, 3) || z.katalog.icerir(102, 2) {
		t.Fatal("Aynı shard içindeki gerçek kopyalar karıştı")
	}
	if z.katalog.(*katalog).indeks[102] != 42 {
		t.Fatal("Shard numarası korunmadı")
	}
}
