package dugum

import (
	"os"
	"testing"
	"time"
)

// TestM2: saniyedeki Kaydet sayısı, fsync'li ve fsync'siz (ödev Tablo 7, M2).
// Normal go test'te atlanır. Çalıştırma (-race OLMADAN, ölçümü yavaşlatır):
//
//	M2=1 go test -run TestM2 -v -count=1 ./dugum/
func TestM2(t *testing.T) {
	if os.Getenv("M2") == "" {
		t.Skip("M2=1 ile çalıştırın")
	}
	const sure = 2 * time.Second
	const tekrarSayisi = 3
	metin := "deneme kaydi 1234567890" // Docker testindeki kayıtlarla aynı uzunluk
	v := testVektor(1)                 // her Kaydet'te aynı vektör: yalnızca diske yazmayı ölçelim

	modlar := []struct {
		ad       string
		fsyncYok bool
	}{{"fsync", false}, {"fsyncsiz", true}}

	for _, mod := range modlar {
		t.Run(mod.ad, func(t *testing.T) {
			var toplam float64
			for tekrar := 1; tekrar <= tekrarSayisi; tekrar++ {
				klasor, err := os.MkdirTemp("", "m2-")
				if err != nil {
					t.Fatal(err)
				}
				d, err := AcDiskDepo(klasor)
				if err != nil {
					t.Fatal(err)
				}
				d.olcumFsyncYok = mod.fsyncYok

				var id uint64
				bas := time.Now()
				for time.Since(bas) < sure {
					id++
					if err := d.Kaydet(id, metin, v); err != nil {
						t.Fatal(err)
					}
				}
				gecen := time.Since(bas)
				d.Kapat()
				os.RemoveAll(klasor) // fsync'siz modda yüzlerce MB olabilir

				hiz := float64(id) / gecen.Seconds()
				t.Logf("tekrar %d: %d Kaydet / %.2f sn = %.0f Kaydet/sn", tekrar, id, gecen.Seconds(), hiz)
				toplam += hiz
			}
			t.Logf("ORTALAMA (%s): %.0f Kaydet/sn", mod.ad, toplam/tekrarSayisi)
		})
	}
}
