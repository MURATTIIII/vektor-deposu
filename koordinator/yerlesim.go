package koordinator

import (
	"context" // Context, WithTimeout
	"errors"  // New
	"google.golang.org/grpc/metadata"
	"log" // Printf
	"strconv"
	"sync" // Mutex
	"time" // Second

	"vektordeposu/kumepb" // KaydetIstek, GetirIstek, AraIstek
	"vektordeposu/vektor" // Sonuc, EnIyiK
)

// Yerlesim, kayıtların hangi düğümlerde saklanacağına karar veren ve kayıtları
// o düğümlerden geri toplayan katmandır. İstemci sunucusu (sunucu.go) yalnızca
// bu arayüzü kullanmaktadır; kume.conf'taki YERLESIM değeriyle seçilmektedir:
//
//	YERLESIM=basit   BasitYerlesim (basit_yerlesim.go): hazır, geçici
//	YERLESIM=shard   ShardYerlesim (aşağıda): ★ sizin yazacağınız
type Yerlesim interface {
	// Ekle, kaydı R düğüme yazmaktadır. nil döndüyse kayıt R düğümde fsync ile
	// yazılmış ve katalog da diske fsync ile yazılmıştır ("OK bir sözdür").
	// Hatalar: ErrVar, ErrYetersizKopya.
	Ekle(ctx context.Context, id uint64, metin string, v []byte) error

	// Getir, kaydın metnini kopyaların bulunduğu düğümlerden okumaktadır.
	// Hatalar: ErrBulunamadi (katalogda yok), ErrErisilemez (bütün kopyalar ölü).
	Getir(ctx context.Context, id uint64) (string, error)

	// Sor, soru vektörüne en yakın k kaydı bulmaktadır. cevapVeren/sorgulanan,
	// istemciye "RESULTS n 4/5" biçiminde bildirilmektedir.
	Sor(ctx context.Context, v []byte, k int) (sonuclar []vektor.Sonuc, cevapVeren, sorgulanan int, err error)

	// Toplam, katalogdaki kayıt sayısıdır (STATS çıktısının TOPLAM satırı).
	Toplam() int
}

var (
	ErrVar           = errors.New("VAR")
	ErrYetersizKopya = errors.New("YETERSIZ_KOPYA")
	ErrBulunamadi    = errors.New("NOT_FOUND")
	ErrErisilemez    = errors.New("ERISILEMEZ")
	ErrYapilmadi     = errors.New("henüz yazılmadı")
)

// ★★★ BURADAN SONRASI SİZİN YAZACAĞINIZ KISIMDIR (Görev B: shard koordinasyonu) ★★★
//
// ShardYerlesim, kayıtları shard'lara bölmekte ve her shard'ı R düğümde
// saklamaktadır. Ayrıntılar ödev dokümanının "Görev B" bölümündedir. Özet:
//
//   - Shard haritası: hangi shard hangi düğümlerde? Shard sayısını, id → shard
//     eşlemesini ve yeni katılan düğümlerin nasıl kullanılacağını kurgulayınız.
//     Yük dengesi ölçütü: 10.000 ADD sonrasında her düğümdeki kayıt sayısı
//     ortalamanın ±%20'si içinde olmalıdır.
//   - Ekle: id katalogda varsa ErrVar. Aynı id için eşzamanlı iki Ekle'den yalnızca
//     biri başarılı olmalıdır. R düğüme Kaydet isteklerini PARALEL gönderiniz
//     (zaman aşımı 3 sn); başarısız olanların yerine başka canlı düğüm deneyiniz.
//     R onay toplanamazsa ErrYetersizKopya. R onay geldiyse katalog.log'a ekleyiniz
//     → fsync → nil.
//   - Katalog: katalog.log yalnızca sona ekleme ile yazılmaktadır, biçimi sizin
//     tasarımınızdır. Koordinatör kill -9 ile öldürülüp yeniden başlatıldığında
//     katalog diskten yüklenmelidir. Katalogda olmayan bir id, bir düğümde bulunsa
//     bile hiçbir cevapta görünmemelidir.
//   - Getir: kopyaları sırayla deneyiniz (canlılar önce, her biri 1 sn zaman aşımı).
//     Hiçbiri cevap vermezse ErrErisilemez.
//   - Sor: bütün canlı düğümlere PARALEL sorunuz (zaman aşımı 2 sn), sonuçları
//     birleştiriniz, aynı id'yi bir kez sayınız, katalogda olmayanları atınız,
//     en iyi k taneyi döndürünüz (vektor.EnIyiK hazırdır).
//
// Düğümlerin listesi ve onlara gRPC istemcisi kume.go'dadır:
// kume.CanliUyeler(), kume.Uye(id), kume.Istemci(id).

type ShardYerlesim struct {
	kume    *Kume
	kopya   int // R
	katalog Katalog

	mu         sync.Mutex // aşağıdaki iki alanı korur
	harita     *shardHaritasi
	eklenenler map[uint64]bool // şu anda eklenmekte olan id'ler
}

// Zaman aşımları (ödev metni 6.2, 6.4, 6.5).
const (
	kaydetSuresi = 3 * time.Second
	getirSuresi  = 1 * time.Second
	araSuresi    = 2 * time.Second
)

// YeniShardYerlesim yerleşimi hazırlar. Harita ayrıca diske yazılmaz: Kume, üye
// listesini uyeler.txt'den yükler, harita da o listeden yeniden kurulur.
func YeniShardYerlesim(kume *Kume, kopya int, veri string) (*ShardYerlesim, error) {
	kat, err := katalogAc(veri, kopya)
	if err != nil {
		return nil, err
	}
	harita := yeniShardHaritasi(kopya)
	for _, u := range kume.Uyeler() {
		harita.dugumEkle(u.ID)
	}
	return &ShardYerlesim{
		kume:       kume,
		kopya:      kopya,
		katalog:    kat,
		harita:     harita,
		eklenenler: map[uint64]bool{},
	}, nil
}

// ayir, id'yi bu Ekle çağrısı için ayırır. Kontrol ve işaretleme aynı kilit
// altındadır; aynı id ile aynı anda gelen iki ADD'den yalnızca biri geçer.
func (y *ShardYerlesim) ayir(id uint64) bool {
	y.mu.Lock()
	defer y.mu.Unlock()
	if _, var_ := y.katalog.Bul(id); var_ || y.eklenenler[id] {
		return false
	}
	y.eklenenler[id] = true
	return true
}

func (y *ShardYerlesim) birak(id uint64) {
	y.mu.Lock()
	defer y.mu.Unlock()
	delete(y.eklenenler, id)
}

// adaylar, kümeye yeni katılan düğümleri haritaya ekler ve id'nin yazılabileceği
// canlı düğümleri deneme sırasıyla döndürür.
func (y *ShardYerlesim) adaylar(id uint64) []uint32 {
	y.mu.Lock()
	defer y.mu.Unlock()
	var canlilar []uint32
	for _, u := range y.kume.Uyeler() {
		y.harita.dugumEkle(u.ID) // zaten haritadaysa bir şey yapmaz
		if u.Canli {
			canlilar = append(canlilar, u.ID)
		}
	}
	return y.harita.adaylar(id, canlilar)
}

func (y *ShardYerlesim) Ekle(ctx context.Context, id uint64, metin string, v []byte) error {
	if !y.ayir(id) {
		return ErrVar
	}
	defer y.birak(id)

	adaylar := y.adaylar(id)
	if len(adaylar) < y.kopya {
		return ErrYetersizKopya
	}

	// Her goroutine sonucunu kanala yazar. Kanalda herkese yer vardır; hiçbir
	// goroutine yazarken beklemez.
	type cevap struct {
		dugum uint32
		err   error
	}
	cevaplar := make(chan cevap, len(adaylar))
	gonder := func(dugum uint32) {
		cevaplar <- cevap{dugum, y.kaydet(ctx, dugum, id, metin, v)}
	}

	// Önce R düğüme aynı anda gönder.
	for _, d := range adaylar[:y.kopya] {
		go gonder(d)
	}
	yedekler := adaylar[y.kopya:]
	beklenen := y.kopya // cevabı henüz gelmemiş istek sayısı

	var yazilan []uint32
	for beklenen > 0 {
		c := <-cevaplar
		beklenen--
		if c.err == nil {
			yazilan = append(yazilan, c.dugum)
			continue
		}
		log.Printf("id %d dugum-%d'ye yazılamadı: %v", id, c.dugum, c.err)
		if len(yedekler) > 0 { // başarısız olanın yerine sıradaki yedeği dene
			go gonder(yedekler[0])
			yedekler = yedekler[1:]
			beklenen++
		}
	}
	if len(yazilan) < y.kopya {
		return ErrYetersizKopya
	}
	// Katalog en son yazılır: OK denmeden önce R kopya hazırdır.
	return y.katalog.Ekle(id, yazilan)
}

// kaydet, kaydı tek bir düğüme yazar.
func (y *ShardYerlesim) kaydet(ctx context.Context, dugum uint32, id uint64, metin string, v []byte) error {
	c, err := y.kume.Istemci(dugum)
	if err != nil {
		return err
	}
	ctx, iptal := context.WithTimeout(ctx, kaydetSuresi)
	defer iptal()
	_, err = c.Kaydet(ctx, &kumepb.KaydetIstek{Id: id, Metin: metin, Vektor: v})
	return err
}

func (y *ShardYerlesim) Getir(ctx context.Context, id uint64) (string, error) {
	kopyalar, var_ := y.katalog.Bul(id)
	if !var_ {
		return "", ErrBulunamadi
	}
	// Canlılar önce. Ölü sayılanlar da denenir; düğüm az önce dönmüş olabilir.
	var canlilar, oluler []uint32
	for _, d := range kopyalar {
		if u, ok := y.kume.Uye(d); ok && u.Canli {
			canlilar = append(canlilar, d)
		} else {
			oluler = append(oluler, d)
		}
	}
	for _, d := range append(canlilar, oluler...) {
		if metin, ok := y.oku(ctx, d, id); ok {
			return metin, nil
		}
	}
	return "", ErrErisilemez
}

// oku, kaydı tek bir düğümden okur.
func (y *ShardYerlesim) oku(ctx context.Context, dugum uint32, id uint64) (string, bool) {
	c, err := y.kume.Istemci(dugum)
	if err != nil {
		return "", false
	}
	ctx, iptal := context.WithTimeout(ctx, getirSuresi)
	defer iptal()
	g, err := c.Getir(ctx, &kumepb.GetirIstek{Id: id})
	if err != nil || !g.Bulundu {
		return "", false
	}
	return g.Metin, true
}

func (y *ShardYerlesim) Sor(ctx context.Context, v []byte, k int) ([]vektor.Sonuc, int, int, error) {
	canlilar := y.kume.CanliUyeler()

	// Scatter: bütün canlı düğümlere aynı anda sor.
	type cevap struct {
		sonuclar []*kumepb.Sonuc
		err      error
	}
	cevaplar := make(chan cevap, len(canlilar))
	for _, u := range canlilar {
		go func() {
			s, err := y.ara(ctx, u.ID, v, k)
			cevaplar <- cevap{s, err}
		}()
	}

	// Gather: cevapları birleştir.
	var hepsi []vektor.Sonuc
	gorulen := map[uint64]bool{}
	cevapVeren := 0
	for range canlilar {
		c := <-cevaplar
		if c.err != nil {
			continue // ölü ya da yavaş düğüm; kopyaları diğer düğümlerde
		}
		cevapVeren++
		for _, s := range c.sonuclar {
			if gorulen[s.Id] {
				continue // aynı kaydın ikinci kopyası
			}
			gorulen[s.Id] = true
			if _, var_ := y.katalog.Bul(s.Id); !var_ {
				continue // yarım kalmış bir ADD'den kalmış; OK denmemişti
			}
			hepsi = append(hepsi, vektor.Sonuc{ID: s.Id, Skor: s.Skor, Metin: s.Metin})
		}
	}
	return vektor.EnIyiK(hepsi, k), cevapVeren, len(canlilar), nil
}

// ara, tek bir düğümde arama yapar.
func (y *ShardYerlesim) ara(ctx context.Context, dugum uint32, v []byte, k int) ([]*kumepb.Sonuc, error) {
	c, err := y.kume.Istemci(dugum)
	if err != nil {
		return nil, err
	}
	ctx, iptal := context.WithTimeout(ctx, araSuresi)
	defer iptal()
	// Katalog dışı kayıtlar ilk k sırayı doldurduğunda aynı süre içinde devam et.
	var sonuc []*kumepb.Sonuc
	gorulen := make(map[uint64]bool)
	for atla, n := 0, k; len(sonuc) < k; {
		sayfa := ctx
		if atla > 0 {
			sayfa = metadata.AppendToOutgoingContext(ctx, "ara-atla", strconv.Itoa(atla))
		}
		a, err := c.Ara(sayfa, &kumepb.AraIstek{Vektor: v, K: uint32(n)})
		if err != nil {
			return nil, err
		}
		for _, s := range a.Sonuclar {
			if !gorulen[s.Id] && y.katalog.icerir(s.Id, dugum) {
				gorulen[s.Id] = true
				sonuc = append(sonuc, s)
			}
		}
		if len(a.Sonuclar) < n {
			break
		}
		atla += n
		n = 100
	}
	return sonuc, nil

}

func (y *ShardYerlesim) Toplam() int {
	return y.katalog.Sayi()
}
