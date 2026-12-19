package dugum

import (
	"encoding/binary"
	"testing"

	"vektordeposu/vektor"
)

func TestVektorleriTara(t *testing.T) {
	const kayitBoyutu = 8 + vektor.Bayt
	veri := make([]byte, 2*kayitBoyutu)
	sorgu := make([]float32, vektor.Boyut)
	sorgu[0] = 1
	diger := make([]float32, vektor.Boyut)
	diger[1] = 1

	binary.LittleEndian.PutUint64(veri[:8], 99)
	copy(veri[8:kayitBoyutu], vektor.Kodla(diger))
	binary.LittleEndian.PutUint64(veri[kayitBoyutu:kayitBoyutu+8], 42)
	copy(veri[kayitBoyutu+8:], vektor.Kodla(sorgu))

	beklenen := []vektor.Sonuc{{ID: 42, Skor: 1}, {ID: 99, Skor: 0}}
	for _, k := range []int{1, 2} {
		sonuclar := vektorleriTara(veri, sorgu, k)
		if len(sonuclar) != k {
			t.Fatalf("k=%d: %d sonuç geldi", k, len(sonuclar))
		}
		for i, sonuc := range sonuclar {
			if sonuc != beklenen[i] {
				t.Errorf("k=%d, sıra %d: gelen %+v, beklenen %+v", k, i, sonuc, beklenen[i])
			}
		}
	}
}

func TestVektorleriTaraParcalariBirlestirir(t *testing.T) {
	const adet = 40000
	const kayitBoyutu = 8 + vektor.Bayt
	veri := make([]byte, adet*kayitBoyutu)
	sorgu := make([]float32, vektor.Boyut)
	sorgu[0] = 1
	vektorBaytlari := vektor.Kodla(sorgu)
	for i := 0; i < adet; i++ {
		kayit := veri[i*kayitBoyutu : (i+1)*kayitBoyutu]
		binary.LittleEndian.PutUint64(kayit[:8], uint64(adet-i))
		copy(kayit[8:], vektorBaytlari)
	}
	sonuclar := vektorleriTara(veri, sorgu, 10)
	if len(sonuclar) != 10 {
		t.Fatalf("10 yerine %d sonuç geldi", len(sonuclar))
	}
	for i, sonuc := range sonuclar {
		if sonuc.ID != uint64(i+1) || sonuc.Skor != 1 {
			t.Errorf("sıra %d: beklenmeyen sonuç %+v", i, sonuc)
		}
	}
}
