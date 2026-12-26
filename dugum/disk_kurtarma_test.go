package dugum

import (
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"

	"vektordeposu/vektor"
)



type ornek struct {
	id    uint64
	metin string
}

// testVektor, id'inci ekseni 1 olan birim vektörü bayt olarak döndürür.
func testVektor(id uint64) []byte {
	v := make([]float32, vektor.Boyut)
	v[int(id)%vektor.Boyut] = 1
	return vektor.Kodla(v)
}

// ac, depoyu açar ve test bitince kapatır.
func ac(t *testing.T, klasor string) *DiskDepo {
	t.Helper()
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Kapat() })
	return d
}

// ornekYaz, depoyu açıp kayıtları yazar ve kapatır (diskteki hâl = çöküş anı).
func ornekYaz(t *testing.T, klasor string, kayitlar []ornek) {
	t.Helper()
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range kayitlar {
		if err := d.Kaydet(k.id, k.metin, testVektor(k.id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
}

// metinKaydi, metin.dat biçiminde bir kayıt üretir; crcFark != 0 ise CRC bozulur.
func metinKaydi(id uint64, metin string, crcFark uint32) []byte {
	b := make([]byte, 16+len(metin))
	binary.LittleEndian.PutUint64(b[0:8], id)
	binary.LittleEndian.PutUint32(b[8:12], uint32(len(metin)))
	binary.LittleEndian.PutUint32(b[12:16], crc32.ChecksumIEEE([]byte(metin))+crcFark)
	copy(b[16:], metin)
	return b
}

// vektorKaydi, vektor.dat biçiminde bir kayıt üretir.
func vektorKaydi(id uint64) []byte {
	b := make([]byte, 8, vektKayitBoyu)
	binary.LittleEndian.PutUint64(b, id)
	return append(b, testVektor(id)...)
}

func sonunaEkle(t *testing.T, yol string, b []byte) {
	t.Helper()
	f, err := os.OpenFile(yol, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
}

func boyut(t *testing.T, yol string) int64 {
	t.Helper()
	b, err := os.Stat(yol)
	if err != nil {
		t.Fatal(err)
	}
	return b.Size()
}

func getirBekle(t *testing.T, d *DiskDepo, id uint64, beklenen string) {
	t.Helper()
	m, var_, err := d.Getir(id)
	if err != nil || !var_ || m != beklenen {
		t.Fatalf("Getir(%d) = %q, %v, %v; beklenen %q", id, m, var_, err, beklenen)
	}
}

var ikiKayit = []ornek{{1, "bir"}, {2, "iki"}}

// --- testler ---

func TestKurtarmaYenidenAcma(t *testing.T) {
	klasor := t.TempDir()
	ornekYaz(t, klasor, []ornek{{1, "bir"}, {2, "iki"}, {42, "kırk iki"}})

	d := ac(t, klasor)
	if d.Sayi() != 3 {
		t.Fatalf("Sayi = %d, beklenen 3", d.Sayi())
	}
	getirBekle(t, d, 1, "bir")
	getirBekle(t, d, 2, "iki")
	getirBekle(t, d, 42, "kırk iki")

	sorgu, _ := vektor.Coz(testVektor(42))
	s, err := d.Ara(sorgu, 1)
	if err != nil || len(s) != 1 || s[0].ID != 42 || s[0].Metin != "kırk iki" {
		t.Fatalf("Ara = %+v, %v", s, err)
	}
}

func TestKurtarmaYarimMetinKaydi(t *testing.T) {
	klasor := t.TempDir()
	ornekYaz(t, klasor, ikiKayit)
	metinYol := filepath.Join(klasor, "metin.dat")
	temiz := boyut(t, metinYol)
	sonunaEkle(t, metinYol, metinKaydi(3, "üç", 0)[:10]) // yarım başlık

	d := ac(t, klasor)
	if got := boyut(t, metinYol); got != temiz {
		t.Fatalf("metin.dat = %d bayt, beklenen %d (yarım kayıt kesilmeliydi)", got, temiz)
	}
	if d.Sayi() != 2 {
		t.Fatalf("Sayi = %d, beklenen 2", d.Sayi())
	}
	// kesilen yerin üstüne yeni kayıt düzgün yazılabilmeli
	if err := d.Kaydet(3, "üç", testVektor(3)); err != nil {
		t.Fatal(err)
	}
	getirBekle(t, d, 3, "üç")
}

func TestKurtarmaBozukCRC(t *testing.T) {
	klasor := t.TempDir()
	ornekYaz(t, klasor, ikiKayit)
	metinYol := filepath.Join(klasor, "metin.dat")
	vektYol := filepath.Join(klasor, "vektor.dat")
	temiz := boyut(t, metinYol)
	sonunaEkle(t, metinYol, metinKaydi(3, "üç", 1)) // tam boy ama CRC yanlış
	sonunaEkle(t, vektYol, vektorKaydi(3))

	d := ac(t, klasor)
	if got := boyut(t, metinYol); got != temiz {
		t.Fatalf("metin.dat = %d, beklenen %d", got, temiz)
	}
	if got := boyut(t, vektYol); got != 2*vektKayitBoyu {
		t.Fatalf("vektor.dat = %d, beklenen %d", got, 2*vektKayitBoyu)
	}
	if _, var_, _ := d.Getir(3); var_ {
		t.Fatal("CRC'si bozuk kayıt haritaya girmemeliydi")
	}
}

// Durum A: metin yazıldı, vektör yazılmadan çöktü.
func TestKurtarmaVektoruOlmayanMetin(t *testing.T) {
	klasor := t.TempDir()
	ornekYaz(t, klasor, ikiKayit)
	metinYol := filepath.Join(klasor, "metin.dat")
	temiz := boyut(t, metinYol)
	sonunaEkle(t, metinYol, metinKaydi(3, "üç", 0)) // CRC'si sağlam ama vektörü yok

	d := ac(t, klasor)
	if _, var_, _ := d.Getir(3); var_ {
		t.Fatal("vektörü olmayan kayıt haritaya girmemeliydi")
	}
	if got := boyut(t, metinYol); got != temiz {
		t.Fatalf("metin.dat = %d, beklenen %d", got, temiz)
	}
	// koordinatör tekrar dener: bu sefer iki dosyaya da yazılmalı
	if err := d.Kaydet(3, "üç", testVektor(3)); err != nil {
		t.Fatal(err)
	}
	getirBekle(t, d, 3, "üç")
	sorgu, _ := vektor.Coz(testVektor(3))
	s, err := d.Ara(sorgu, 1)
	if err != nil || len(s) != 1 || s[0].ID != 3 || s[0].Metin != "üç" {
		t.Fatalf("Ara = %+v, %v", s, err)
	}
}

func TestKurtarmaYarimVektor(t *testing.T) {
	klasor := t.TempDir()
	ornekYaz(t, klasor, ikiKayit)
	vektYol := filepath.Join(klasor, "vektor.dat")
	sonunaEkle(t, vektYol, make([]byte, 100)) // 1544'ün katı değil

	d := ac(t, klasor)
	if got := boyut(t, vektYol); got != 2*vektKayitBoyu {
		t.Fatalf("vektor.dat = %d, beklenen %d", got, 2*vektKayitBoyu)
	}
	sorgu, _ := vektor.Coz(testVektor(1))
	if _, err := d.Ara(sorgu, 2); err != nil {
		t.Fatalf("kurtarmadan sonra Ara hata verdi: %v", err)
	}
}

func TestKurtarmaSonrasiIdempotent(t *testing.T) {
	klasor := t.TempDir()
	ornekYaz(t, klasor, ikiKayit)
	metinYol := filepath.Join(klasor, "metin.dat")
	once := boyut(t, metinYol)

	d := ac(t, klasor)
	if err := d.Kaydet(1, "bir", testVektor(1)); err != nil {
		t.Fatal(err)
	}
	if got := boyut(t, metinYol); got != once {
		t.Fatalf("aynı id tekrar yazıldı: %d → %d bayt", once, got)
	}
}

// Yarım kalmış ADD: kayıt diske tam yazıldı ama OK verilmeden süreç öldü.
// Aynı id farklı metinle gelirse Kaydet nil dönmemeli (yoksa koordinatör
// yeni metin için OK verir, bu düğümde eski metin kalır).
func TestKurtarmaSonrasiFarkliMetin(t *testing.T) {
	klasor := t.TempDir()
	ornekYaz(t, klasor, []ornek{{7, "elma"}})
	metinYol := filepath.Join(klasor, "metin.dat")
	once := boyut(t, metinYol)

	d := ac(t, klasor)
	if err := d.Kaydet(7, "armut", testVektor(7)); err == nil {
		t.Fatal("aynı id farklı metinle geldi, Kaydet hata dönmeliydi")
	}
	if got := boyut(t, metinYol); got != once {
		t.Fatalf("farklı metin diske yazıldı: %d → %d bayt", once, got)
	}
	getirBekle(t, d, 7, "elma")

	// Aynı metinle gelen tekrar deneme hâlâ başarılı olmalı (idempotent).
	if err := d.Kaydet(7, "elma", testVektor(7)); err != nil {
		t.Fatalf("aynı metinle tekrar: %v", err)
	}
}