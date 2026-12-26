package koordinator

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
)

// KAT1, little-endian: imza(4), id(8), shard(4), R(4), 8 düğüm(32), CRC(4).
// Sekiz yuva ödevdeki en büyük kümeyi karşılar. Kullanılmayanlar sıfırdır.
const katalogBoyu = 56
const enCokKopya = 8

type katalogDosyasi interface {
	io.WriteCloser
	Sync() error
	Truncate(int64) error
}

type katalog struct {
	mu     sync.RWMutex
	durdu  bool
	indeks map[uint64]uint32 // id → shard
	// Yedek kullanılırsa aynı shard'daki iki kaydın gerçek konumları ayrılabilir.
	shardlar map[uint32]map[uint64][]uint32
	bekleyen map[uint64]bool
	r        int

	// Yalnızca log yazıcıları birbirini bekler. RPC ve okuma sırasında tutulmaz.
	yazMu sync.Mutex
	dosya katalogDosyasi
	son   int64
	ariza error
}

func katalogAc(klasor string, r int) (*katalog, error) {
	if r < 1 || r > enCokKopya {
		return nil, fmt.Errorf("KOPYA 1–%d olmalı", enCokKopya)
	}
	if err := os.MkdirAll(klasor, 0755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(klasor, "katalog.log"), os.O_CREATE|os.O_RDWR|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	hata := func(err error) (*katalog, error) { return nil, errors.Join(err, f.Close()) }
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return hata(fmt.Errorf("katalog kilitlenemedi: %w", err))
	}
	k := &katalog{
		dosya: f, r: r,
		indeks:   make(map[uint64]uint32),
		shardlar: make(map[uint32]map[uint64][]uint32),
		bekleyen: make(map[uint64]bool),
	}
	if err = k.yukle(bufio.NewReader(f)); err != nil {
		return hata(err)
	}
	// Yeni dosyanın adı da kalıcı olmalı. Kurtarmada kesilen kuyruk da burada diske aktarılır.
	if err = f.Sync(); err != nil {
		return hata(err)
	}
	d, err := os.Open(klasor)
	if err != nil {
		return hata(err)
	}
	if err = errors.Join(d.Sync(), d.Close()); err != nil {
		return hata(err)
	}
	return k, nil
}

func kopyaKontrol(ids []uint32, r int) error {
	if len(ids) != r {
		return ErrYetersizKopya
	}
	for i, id := range ids {
		if id == 0 || slices.Contains(ids[:i], id) {
			return ErrYetersizKopya
		}
	}
	return nil
}

func kodlaKayit(id uint64, shard uint32, ids []uint32) []byte {
	b := make([]byte, katalogBoyu)
	le := binary.LittleEndian
	copy(b, "KAT1")
	le.PutUint64(b[4:], id)
	le.PutUint32(b[12:], shard)
	le.PutUint32(b[16:], uint32(len(ids)))
	for i, d := range ids {
		le.PutUint32(b[20+4*i:], d)
	}
	le.PutUint32(b[52:], crc32.ChecksumIEEE(b[:52]))
	return b
}

// Tam boylu fakat bozuk bir satırı silmek daha önce OK almış veriyi kaybettirebilir.
// Yalnız EOF'ta tamamlanmamış son kayıt kesilir. Diğer hatalarda açılış durur.
func (k *katalog) yukle(oku io.Reader) error {
	var b [katalogBoyu]byte
	le := binary.LittleEndian
	for {
		_, err := io.ReadFull(oku, b[:])
		switch err {
		case io.EOF:
			return nil
		case io.ErrUnexpectedEOF:
			return k.dosya.Truncate(k.son)
		case nil:
		default:
			return err
		}
		if string(b[:4]) != "KAT1" || crc32.ChecksumIEEE(b[:52]) != le.Uint32(b[52:]) {
			return fmt.Errorf("katalog.log ofset %d: imza/CRC hatası", k.son)
		}
		id, shard, r := le.Uint64(b[4:]), le.Uint32(b[12:]), le.Uint32(b[16:])
		if r != uint32(k.r) {
			return fmt.Errorf("katalog KOPYA=%d ile oluşturulmuş, ayar %d", r, k.r)
		}
		if _, ok := k.indeks[id]; ok {
			return fmt.Errorf("katalogda yinelenen id %d", id)
		}
		ids := make([]uint32, k.r)
		for i := range ids {
			ids[i] = le.Uint32(b[20+4*i:])
		}
		if err := kopyaKontrol(ids, k.r); err != nil {
			return fmt.Errorf("katalog id %d: %w", id, err)
		}
		k.yayinla(id, shard, ids)
		k.son += katalogBoyu
	}
}

// Çağıran mu kilidini tutar veya henüz açılış aşamasındadır.
func (k *katalog) yayinla(id uint64, shard uint32, ids []uint32) {
	if k.shardlar[shard] == nil {
		k.shardlar[shard] = make(map[uint64][]uint32)
	}
	k.shardlar[shard][id] = ids
	k.indeks[id] = shard
}

// yaz, onay veren düğümlerin listesini sağlar.
// Ağ isteğinden önceki rezervasyonu ShardYerlesim.ayir yapar. Burada doğrudan katalog çağrıları da korunur.
func (k *katalog) ekle(id uint64, shard uint32, yaz func() ([]uint32, error)) error {
	k.mu.Lock()
	if k.durdu {
		k.mu.Unlock()
		return os.ErrClosed
	}
	if _, ok := k.indeks[id]; ok || k.bekleyen[id] {
		k.mu.Unlock()
		return ErrVar
	}
	k.bekleyen[id] = true
	k.mu.Unlock()
	defer func() { k.mu.Lock(); delete(k.bekleyen, id); k.mu.Unlock() }()

	ids, err := yaz()
	if err != nil {
		return err
	}
	if err = kopyaKontrol(ids, k.r); err != nil {
		return err
	}
	ids = slices.Clone(ids)
	k.yazMu.Lock()
	defer k.yazMu.Unlock()
	if k.ariza != nil {
		return k.ariza
	}
	b := kodlaKayit(id, shard, ids)
	n, err := k.dosya.Write(b)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = k.dosya.Sync()
	}
	if err != nil {
		// Hatalı fsync'i tekrar ederek başarı sayma. Kısmi kuyruğu geri al,
		// bu süreçte yeni yazıları durdur ve asıl hatayı çağırana bildir.
		k.mu.Lock()
		k.durdu = true
		k.mu.Unlock()
		k.ariza = fmt.Errorf("katalog yazımı durdu: %w", errors.Join(err, k.dosya.Truncate(k.son)))
		return k.ariza
	}
	k.son += katalogBoyu
	k.mu.Lock()
	k.yayinla(id, shard, ids)
	k.mu.Unlock()
	return nil
}

func (k *katalog) kopyalar(id uint64) []uint32 {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return slices.Clone(k.shardlar[k.indeks[id]][id])
}

func (k *katalog) icerir(id uint64, dugum uint32) bool {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return slices.Contains(k.shardlar[k.indeks[id]][id], dugum)
}

func (k *katalog) toplam() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return len(k.indeks)
}

func (k *katalog) kapat() error {
	k.yazMu.Lock()
	defer k.yazMu.Unlock()
	k.mu.Lock()
	k.durdu = true
	k.mu.Unlock()
	k.ariza = os.ErrClosed
	return k.dosya.Close()
}

// Katalog "bu kayıt hangi düğümlerde?" sorusunu cevaplar. ShardYerlesim
// yalnızca bu arayüzü kullanır; eşzamanlı çağrılara dayanıklı olmalıdır.
type Katalog interface {
	// Ekle nil döndürdüyse kayıt katalog.log'a fsync ile yazılmış olmalıdır.
	Ekle(id uint64, dugumler []uint32) error
	// Bul, kaydın kopyalarını tutan düğümleri döndürür.
	Bul(id uint64) (dugumler []uint32, var_ bool)
	Sayi() int
	icerir(id uint64, dugum uint32) bool
	kapat() error
}

var _ Katalog = (*katalog)(nil)

func (k *katalog) Ekle(id uint64, dugumler []uint32) error {
	return k.ekle(id, uint32(shardBul(id)), func() ([]uint32, error) { return dugumler, nil })
}
func (k *katalog) Bul(id uint64) ([]uint32, bool) {
	d := k.kopyalar(id)
	return d, len(d) > 0
}
func (k *katalog) Sayi() int          { return k.toplam() }
func (y *ShardYerlesim) Kapat() error { return y.katalog.kapat() }
