package dugum

// ★★★ BU DOSYA SİZİN YAZACAĞINIZ KISIMDIR (Görev A: sistem çağrılarıyla diske yazma) ★★★
//
// DiskDepo, Depo arayüzünü (depo.go) diske yazarak gerçekleştirmektedir. Düğüm
// "-depo disk" parametresiyle (docker-compose.yml'de DEPO=disk) bu depoyu kullanmaktadır.
// Bütün ayrıntılar ödev dokümanının "Görev A" bölümündedir. Özet:
//
// DOSYALAR (veri klasöründe, ikisi de yalnızca sona ekleme ile yazılmaktadır):
//
//	metin.dat   [id: uint64][uzunluk: uint32][crc32: uint32][metin: uzunluk bayt]
//	vektor.dat  [id: uint64][384 × float32]            (sabit 1544 bayt)
//
//	Bütün sayılar little-endian'dır. crc32, metin baytlarının IEEE CRC32 değeridir.
//
// KAYDET (yazma sırası değiştirilmemelidir):
//
//  1. metin.dat sonuna ekleyiniz → fsync
//  2. vektor.dat sonuna ekleyiniz → fsync
//  3. Ancak bundan sonra nil döndürünüz.
//
//	Aynı id ikinci kez gelirse diske yazmadan nil döndürünüz.
//
// AÇILIŞ (kill -9 sonrası kurtarma):
//
//  1. metin.dat'ı baştan okuyunuz, her kaydın CRC'sini doğrulayınız ve bellekte
//     id → dosya ofseti haritasını kurunuz. Sondaki yarım ya da bozuk kaydı
//     ftruncate ile kesiniz.
//  2. vektor.dat boyutu 1544'ün katı değilse sondaki yarım kaydı kesiniz.
//     (metin.dat'ta olmayan id'lerin vektörleri ne olacak? Kurgulayınız.)
//  3. vektor.dat'ı mmap ile belleğe eşleyiniz.
//
// ARA:
//
//	mmap edilmiş vektor.dat üzerinde brute-force iç çarpım yapınız (vektor.IcCarpim,
//	vektor.EnIyiK hazırdır). Dosya büyüdükçe eşlemenin nasıl genişletileceğini
//	kurgulayınız ve README'de açıklayınız. Ara sürerken Kaydet gelebilmektedir.
//
// Kullanılabilecek paketler: os, syscall, golang.org/x/sys/unix, encoding/binary,
// hash/crc32, sync. Hazır veritabanı kütüphanesi kullanılamaz.

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"vektordeposu/vektor"
)

const vektKayitBoyu = 8 + vektor.Bayt // vektor.dat'ta bir kayıt: 1544 bayt

type DiskDepo struct {
	klasor string

	mu     sync.RWMutex     // aynı anda gelen Kaydet/Getir/Ara çağrılarını sıraya sokar
	metinF *os.File         // açık metin.dat
	vektF  *os.File         // açık vektor.dat
	ofset  map[uint64]int64 // id → kaydın metin.dat'taki başlangıç baytı
	// TODO: açık dosyalar, id → ofset haritası, mmap edilmiş bölge, kilitler...

	// olcumFsyncYok yalnızca M2 ölçümü içindir (disk_m2_test.go). Küçük harfle
	// başladığı için paket dışından değiştirilemez; düğüm programında her zaman
	// false'tur, yani her Kaydet fsync yapar.
	olcumFsyncYok bool
}

// AcDiskDepo, klasördeki dosyaları açmakta (yoksa oluşturmakta), kurtarma
// adımlarını uygulamakta ve depoyu kullanıma hazırlamaktadır.
func AcDiskDepo(klasor string) (*DiskDepo, error) {
	if err := os.MkdirAll(klasor, 0o755); err != nil {
		return nil, err
	}
	bayraklar := os.O_RDWR | os.O_CREATE | os.O_APPEND

	metinF, err := os.OpenFile(filepath.Join(klasor, "metin.dat"), bayraklar, 0o644)
	if err != nil {
		return nil, err
	}
	vektF, err := os.OpenFile(filepath.Join(klasor, "vektor.dat"), bayraklar, 0o644)
	if err != nil {
		metinF.Close() // ikincisi açılamadı: birincisini kapat, fd sızmasın
		return nil, err
	}

	d := &DiskDepo{
		klasor: klasor,
		metinF: metinF,
		vektF:  vektF,
		ofset:  make(map[uint64]int64), // nil map'e yazmak panic yapar
	}
	if err := d.kurtar(); err != nil {
		metinF.Close()
		vektF.Close()
		return nil, err
	}
	return d, nil
}

// kurtar, açılışta iki dosyayı tutarlı hâle getirir ve id → ofset haritasını kurar.
// AcDiskDepo içinden, depo daha kimseye verilmeden çağrılır; kilit gerekmez.
func (d *DiskDepo) kurtar() error {
	// 1) metin.dat: baştan sona geçerli kayıtları sırayla bul
	mBilgi, err := d.metinF.Stat()
	if err != nil {
		return err
	}
	metinBoyut := mBilgi.Size()

	type kayit struct {
		id  uint64
		ofs int64
	}
	var kayitlar []kayit
	var ofs int64
	baslik := make([]byte, 16)
	for ofs+16 <= metinBoyut {
		if _, err := d.metinF.ReadAt(baslik, ofs); err != nil {
			return err
		}
		id := binary.LittleEndian.Uint64(baslik[0:8])
		uzunluk := int64(binary.LittleEndian.Uint32(baslik[8:12]))
		crc := binary.LittleEndian.Uint32(baslik[12:16])

		if ofs+16+uzunluk > metinBoyut {
			break // yarım kayıt: metin dosya sonuna sığmıyor
		}
		metin := make([]byte, uzunluk)
		if _, err := d.metinF.ReadAt(metin, ofs+16); err != nil {
			return err
		}
		if crc32.ChecksumIEEE(metin) != crc {
			break // bozuk kayıt
		}
		kayitlar = append(kayitlar, kayit{id: id, ofs: ofs})
		ofs += 16 + uzunluk
	}

	// 2) vektor.dat: kaç tam kayıt var (yarım olan sayılmaz)
	vBilgi, err := d.vektF.Stat()
	if err != nil {
		return err
	}
	vektBoyut := vBilgi.Size()
	n := min(len(kayitlar), int(vektBoyut/vektKayitBoyu))

	// 3) ortak önek: i'nci vektörün id'si i'nci metninkiyle aynı olmalı
	idBayt := make([]byte, 8)
	for i := 0; i < n; i++ {
		if _, err := d.vektF.ReadAt(idBayt, int64(i)*vektKayitBoyu); err != nil {
			return err
		}
		if binary.LittleEndian.Uint64(idBayt) != kayitlar[i].id {
			n = i
			break
		}
	}

	// 4) fazlalıkları kes (ftruncate) ve kesmeyi de kalıcı yap (fsync)
	metinSon := ofs // geçerli kayıtların hepsi tutuluyorsa
	if n < len(kayitlar) {
		metinSon = kayitlar[n].ofs // n'inci kayıttan itibaren at
	}
	if metinSon < metinBoyut {
		if err := d.metinF.Truncate(metinSon); err != nil {
			return err
		}
		if err := d.metinF.Sync(); err != nil {
			return err
		}
	}
	vektSon := int64(n) * vektKayitBoyu
	if vektSon < vektBoyut {
		if err := d.vektF.Truncate(vektSon); err != nil {
			return err
		}
		if err := d.vektF.Sync(); err != nil {
			return err
		}
	}

	// 5) haritayı yalnızca iki dosyada da tam olan kayıtlarla kur
	for i := 0; i < n; i++ {
		d.ofset[kayitlar[i].id] = kayitlar[i].ofs
	}
	return nil
}

func (d *DiskDepo) Kaydet(id uint64, metin string, v []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if len(v) != 384*4 {
		return fmt.Errorf("vektor uzunluğu 384*4 olmali, %d", len(v))
	}

	if _, varMi := d.ofset[id]; varMi {
		// Aynı id tekrar geldi. Metin de aynıysa bu, koordinatörün yeniden
		// denemesidir: kayıt zaten kalıcı, yazmadan nil. Metin farklıysa bu id
		// daha önce yarım kalmış bir ADD'den kalmıştır; nil dönersek koordinatör
		// yeni metin için OK verir ama bu düğümde eski metin durur (OK sözü
		// bozulur). Bu yüzden hata dönüyoruz; koordinatör başka düğüm dener.
		eski, _, err := d.getirKilitli(id) // Lock tutuluyor
		if err != nil {
			return err
		}
		if eski != metin {
			return fmt.Errorf("id %d bu düğümde farklı bir metinle kayıtlı", id)
		}
		return nil
	}

	bilgi, err := d.metinF.Stat()
	if err != nil {
		return err
	}
	baslangic := bilgi.Size()

	tampon := make([]byte, 16+len(metin)) // metin kaydı: [id 8][uzunluk 4][crc32 4][metin]
	binary.LittleEndian.PutUint64(tampon[0:8], id)
	binary.LittleEndian.PutUint32(tampon[8:12], uint32(len(metin)))
	binary.LittleEndian.PutUint32(tampon[12:16], crc32.ChecksumIEEE([]byte(metin)))
	copy(tampon[16:], metin)

	if _, err := d.metinF.Write(tampon); err != nil {
		d.metinF.Truncate(baslangic) // yarım yazılanı geri al
		return err
	}
	if !d.olcumFsyncYok {
		if err := d.metinF.Sync(); err != nil {
			d.metinF.Truncate(baslangic)
			return err
		}
	}

	vBilgi, err := d.vektF.Stat()
	if err != nil {
		d.metinF.Truncate(baslangic)
		return err
	}
	vektBaslangic := vBilgi.Size()

	vk := make([]byte, 8+len(v)) // vektor kaydi: [id 8][384*float32]
	binary.LittleEndian.PutUint64(vk[0:8], id)
	copy(vk[8:], v)

	if _, err := d.vektF.Write(vk); err != nil {
		d.vektF.Truncate(vektBaslangic)
		d.metinF.Truncate(baslangic) // metin de geri: ikisi birlikte ya var ya yok
		return err
	}
	if !d.olcumFsyncYok {
		if err := d.vektF.Sync(); err != nil {
			d.vektF.Truncate(vektBaslangic)
			d.metinF.Truncate(baslangic)
			return err
		}
	}

	d.ofset[id] = baslangic // EN SON: iki fsync de bittikten sonra
	return nil
}

func (d *DiskDepo) Getir(id uint64) (string, bool, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.getirKilitli(id)
}

// getirKilitli çağrılırken mu tutulmalıdır.
func (d *DiskDepo) getirKilitli(id uint64) (string, bool, error) {
	ofs, varMi := d.ofset[id]
	if !varMi {
		return "", false, nil
	}
	baslik := make([]byte, 16) // [id 8][uzunluk 4][crc32 4]
	if _, err := d.metinF.ReadAt(baslik, ofs); err != nil {
		return "", false, err
	}
	uzunluk := binary.LittleEndian.Uint32(baslik[8:12])
	crcBeklenen := binary.LittleEndian.Uint32(baslik[12:16])
	metinBayt := make([]byte, uzunluk)
	if _, err := d.metinF.ReadAt(metinBayt, ofs+16); err != nil {
		return "", false, err
	}
	if crc32.ChecksumIEEE(metinBayt) != crcBeklenen {
		return "", false, fmt.Errorf(" id=%d:crc uyuşmuyor", id)
	}
	return string(metinBayt), true, nil
}

func (d *DiskDepo) Ara(sorgu []float32, k int) ([]vektor.Sonuc, error) {
	if len(sorgu) != vektor.Boyut {
		return nil, fmt.Errorf("sorgu %d sayi içermeli", vektor.Boyut)
	}
	if k <= 0 {
		return nil, nil
	}

	const kayitBoyutu = 8 + vektor.Bayt

	d.mu.RLock()
	defer d.mu.RUnlock()
	dosya := d.vektF

	bilgi, err := dosya.Stat()
	if err != nil {
		return nil, err
	}
	boyut := bilgi.Size()
	if boyut == 0 {
		return nil, nil
	}
	if boyut%kayitBoyutu != 0 {
		return nil, fmt.Errorf("vektor.dat sonunda eksik kayit var")
	}

	veri, err := syscall.Mmap(
		int(dosya.Fd()), 0, int(boyut), syscall.PROT_READ, syscall.MAP_SHARED,
	)
	if err != nil {
		return nil, err
	}
	defer syscall.Munmap(veri)

	enIyiler := vektorleriTara(veri, sorgu, k)
	for i := range enIyiler {
		id := enIyiler[i].ID
		metin, bulundu, err := d.getirKilitli(id)
		if err != nil {
			return nil, fmt.Errorf("ID %d için metin okunamadi: %w", id, err)
		}
		if !bulundu {
			return nil, fmt.Errorf("ID %d için metin bulunamadi", id)
		}
		enIyiler[i].Metin = metin
	}
	return enIyiler, nil
}

func vektorleriTara(veri []byte, sorgu []float32, k int) []vektor.Sonuc {
	const kayitBoyutu = 8 + vektor.Bayt
	adet := len(veri) / kayitBoyutu
	k = min(k, adet)
	if k <= 0 {
		return nil
	}

	isciSayisi := min(4, runtime.GOMAXPROCS(0), max(1, adet/10000))
	if isciSayisi == 1 {
		return vektorAraligiTara(veri, sorgu, k)
	}

	parcalar := make([][]vektor.Sonuc, isciSayisi)
	var bekle sync.WaitGroup
	for i := range parcalar {
		bas := adet * i / isciSayisi * kayitBoyutu
		son := adet * (i + 1) / isciSayisi * kayitBoyutu
		bekle.Add(1)
		go func() {
			defer bekle.Done()
			parcalar[i] = vektorAraligiTara(veri[bas:son], sorgu, k)
		}()
	}
	bekle.Wait()

	sonuclar := make([]vektor.Sonuc, 0, k*isciSayisi)
	for _, parca := range parcalar {
		sonuclar = append(sonuclar, parca...)
	}
	return vektor.EnIyiK(sonuclar, k)
}

// Her parça yalnızca kendi en iyi k sonucunu tutar.
func vektorAraligiTara(veri []byte, sorgu []float32, k int) []vektor.Sonuc {
	const kayitBoyutu = 8 + vektor.Bayt
	sonuclar := make([]vektor.Sonuc, 0, k)
	for len(veri) >= kayitBoyutu {
		kayit := (*[kayitBoyutu]byte)(veri[:kayitBoyutu])
		veri = veri[kayitBoyutu:]
		id := binary.LittleEndian.Uint64(kayit[:8])
		var skor float32
		for i, deger := range sorgu[:vektor.Boyut] {
			ofset := 8 + i*4
			skor += deger * math.Float32frombits(binary.LittleEndian.Uint32(kayit[ofset:]))
		}

		konum := len(sonuclar)
		if konum == k {
			konum--
			son := sonuclar[konum]
			if skor < son.Skor || (skor == son.Skor && id >= son.ID) {
				continue
			}
		} else {
			sonuclar = append(sonuclar, vektor.Sonuc{})
		}
		for konum > 0 {
			onceki := sonuclar[konum-1]
			if skor < onceki.Skor || (skor == onceki.Skor && id >= onceki.ID) {
				break
			}
			sonuclar[konum] = onceki
			konum--
		}
		sonuclar[konum] = vektor.Sonuc{ID: id, Skor: skor}
	}
	return sonuclar
}

func (d *DiskDepo) Sayi() int {
	d.mu.RLock()
	defer d.mu.RUnlock()

	return len(d.ofset)
}

func (d *DiskDepo) Kapat() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	hata1 := d.metinF.Close()
	hata2 := d.vektF.Close()
	if hata1 != nil {
		return hata1
	}
	return hata2
}
