package koordinator

import (
	"slices"
	"testing"
)

func TestShardBul(t *testing.T) {
	ornekler := map[uint64]int{0: 0, 12: 12, 59: 59, 60: 0, 125: 5}
	for id, beklenen := range ornekler {
		if bulunan := shardBul(id); bulunan != beklenen {
			t.Errorf("shardBul(%d) = %d, beklenen %d", id, bulunan, beklenen)
		}
	}
}

// Düğüm sayısı 2'den 10'a çıkarken her adımda 10.000 kaydın dağılımına bakılır.
func TestShardHaritasiDengesi(t *testing.T) {
	h := yeniShardHaritasi(2)
	h.dugumEkle(1)
	for n := 2; n <= 10; n++ {
		h.dugumEkle(uint32(n))
		sayi := map[uint32]int{}
		for id := uint64(1); id <= 10000; id++ {
			kopyalar := h.tablo[shardBul(id)]
			if len(kopyalar) != 2 || kopyalar[0] == kopyalar[1] {
				t.Fatalf("%d düğüm: id %d için kopyalar %v", n, id, kopyalar)
			}
			for _, d := range kopyalar {
				sayi[d]++
			}
		}
		ortalama := 10000.0 * 2 / float64(n)
		for d := uint32(1); d <= uint32(n); d++ {
			if s := float64(sayi[d]); s < ortalama*0.8 || s > ortalama*1.2 {
				t.Errorf("%d düğüm: dugum-%d %v kayıt, ortalama %.0f", n, d, s, ortalama)
			}
		}
		t.Logf("%d düğüm: %v", n, sayi)
	}
}

// 5 düğümlü kümeye 6. katılınca yalnızca 20 kopya yer değiştirmelidir.
func TestShardDugumKatilinca(t *testing.T) {
	h := yeniShardHaritasi(2)
	for d := uint32(1); d <= 5; d++ {
		h.dugumEkle(d)
	}
	once := make([][]uint32, shardSayisi)
	for s := range h.tablo {
		once[s] = slices.Clone(h.tablo[s])
	}
	h.dugumEkle(6)
	degisen := 0
	for s := range h.tablo {
		for i := range h.tablo[s] {
			if h.tablo[s][i] != once[s][i] {
				degisen++
			}
		}
	}
	if degisen != 20 || h.yuk(6) != 20 {
		t.Errorf("%d kopya değişti, dugum-6'da %d kopya; ikisi de 20 olmalı", degisen, h.yuk(6))
	}
}
