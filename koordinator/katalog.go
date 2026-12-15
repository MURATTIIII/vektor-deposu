package koordinator

import "sync" // Mutex

// Katalog "bu kayıt hangi düğümlerde?" sorusunu cevaplar. ShardYerlesim
// yalnızca bu arayüzü kullanır; eşzamanlı çağrılara dayanıklı olmalıdır.
type Katalog interface {
	// Ekle nil döndürdüyse kayıt katalog.log'a fsync ile yazılmış olmalıdır.
	Ekle(id uint64, dugumler []uint32) error
	// Bul, kaydın kopyalarını tutan düğümleri döndürür.
	Bul(id uint64) (dugumler []uint32, var_ bool)
	Sayi() int
}

// BellekKatalog GEÇİCİDİR: diske yazmaz, koordinatör ölünce unutur.
// TODO (Üye 4): yerine katalog.log'a yazan ve açılışta onu okuyan sürüm gelecek.
type BellekKatalog struct {
	mu       sync.Mutex
	kayitlar map[uint64][]uint32 // id → düğüm id'leri
}

func YeniBellekKatalog() *BellekKatalog {
	return &BellekKatalog{kayitlar: map[uint64][]uint32{}}
}

func (k *BellekKatalog) Ekle(id uint64, dugumler []uint32) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kayitlar[id] = dugumler
	return nil
}

func (k *BellekKatalog) Bul(id uint64) ([]uint32, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	d, ok := k.kayitlar[id]
	return d, ok
}

func (k *BellekKatalog) Sayi() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.kayitlar)
}
