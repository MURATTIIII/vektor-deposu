package koordinator

import "slices" // Contains, Index

// Shard sayısı sabittir; düğüm sayısı değişse de değişmez. Böylece bir id her
// zaman aynı shard'da kalır. 60 × 2 kopya = 120; 2, 3, 4, 5, 6, 8 ve 10 düğüme
// tam bölünür.
const shardSayisi = 60

// shardBul, verilen id'nin hangi shard'a ait olduğunu döndürür.
func shardBul(id uint64) int {
	return int(id % shardSayisi)
}

// shardHaritasi "yeni kayıt hangi düğümlere yazılsın?" sorusunu cevaplar.
// Var olan bir kaydın nerede olduğunu ise katalog söyler.
type shardHaritasi struct {
	kopya    int        // R
	dugumler []uint32   // haritadaki düğümler, katılma sırasıyla
	tablo    [][]uint32 // tablo[shard] = o shard'ın kopyalarını tutan düğümler
}

func yeniShardHaritasi(kopya int) *shardHaritasi {
	return &shardHaritasi{kopya: kopya, tablo: make([][]uint32, shardSayisi)}
}

// yuk, düğümün kaç shard kopyası tuttuğunu sayar.
func (h *shardHaritasi) yuk(dugum uint32) int {
	n := 0
	for _, kopyalar := range h.tablo {
		if slices.Contains(kopyalar, dugum) {
			n++
		}
	}
	return n
}

// enYuklu, en çok kopya tutan düğümü döndürür.
func (h *shardHaritasi) enYuklu() uint32 {
	secilen := h.dugumler[0]
	for _, d := range h.dugumler {
		if h.yuk(d) > h.yuk(secilen) {
			secilen = d
		}
	}
	return secilen
}

// dugumEkle, yeni düğümü haritaya katar. Yeni düğüm, payına düşen sayıya
// ulaşana kadar her seferinde en yüklü düğümden bir kopya devralır.
// Yalnızca tablo değişir; diskteki kayıtlar taşınmaz.
func (h *shardHaritasi) dugumEkle(yeni uint32) {
	if slices.Contains(h.dugumler, yeni) {
		return
	}
	h.dugumler = append(h.dugumler, yeni)

	// Düğüm sayısı R'den azken tabloda boş yer vardır; her shard'a eklenir.
	if len(h.dugumler) <= h.kopya {
		for s := range h.tablo {
			h.tablo[s] = append(h.tablo[s], yeni)
		}
		return
	}

	pay := shardSayisi * h.kopya / len(h.dugumler)
	for h.yuk(yeni) < pay {
		h.devral(h.enYuklu(), yeni)
	}
}

// devral, eski düğümün bir shard'ını yeni düğüme verir. Yeni düğümün zaten
// tuttuğu shard atlanır; aynı shard'ın iki kopyası aynı düğümde olamaz.
func (h *shardHaritasi) devral(eski, yeni uint32) {
	for s, kopyalar := range h.tablo {
		i := slices.Index(kopyalar, eski)
		if i >= 0 && !slices.Contains(kopyalar, yeni) {
			h.tablo[s][i] = yeni
			return
		}
	}
}

// adaylar, id'nin yazılabileceği canlı düğümleri deneme sırasıyla döndürür:
// önce haritadaki R düğüm, sonra yedek olarak diğerleri.
func (h *shardHaritasi) adaylar(id uint64, canlilar []uint32) []uint32 {
	shard := shardBul(id)
	var sira []uint32
	for _, d := range h.tablo[shard] {
		if slices.Contains(canlilar, d) {
			sira = append(sira, d)
		}
	}
	// Yedekler her shard'da farklı düğümden başlar; yoksa ölen düğümün bütün
	// yükü tek bir yedeğe binerdi.
	for i := range canlilar {
		d := canlilar[(shard+i)%len(canlilar)]
		if !slices.Contains(sira, d) {
			sira = append(sira, d)
		}
	}
	return sira
}
