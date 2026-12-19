package dugum

import (
	"testing"

	"vektordeposu/vektor"
)

func TestDiskDepoAramaVeYazma(t *testing.T) {
	d, err := AcDiskDepo(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Kapat()
	sorgu := make([]float32, vektor.Boyut)
	sorgu[0] = 1
	baytlar := vektor.Kodla(sorgu)
	if err := d.Kaydet(42, "ilk kayıt", baytlar); err != nil {
		t.Fatal(err)
	}
	yazma := make(chan error, 1)
	go func() { yazma <- d.Kaydet(7, "yeni kayıt", baytlar) }()
	sonuclar, err := d.Ara(sorgu, 2)
	if err != nil || len(sonuclar) == 0 {
		t.Fatalf("eşzamanlı arama: %+v, %v", sonuclar, err)
	}
	if err := <-yazma; err != nil {
		t.Fatal(err)
	}
	sonuclar, err = d.Ara(sorgu, 2)
	if err != nil || len(sonuclar) != 2 ||
		sonuclar[0] != (vektor.Sonuc{ID: 7, Skor: 1, Metin: "yeni kayıt"}) ||
		sonuclar[1] != (vektor.Sonuc{ID: 42, Skor: 1, Metin: "ilk kayıt"}) {
		t.Fatalf("yazma sonrası arama: %+v, %v", sonuclar, err)
	}
}
