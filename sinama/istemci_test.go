//go:build linux

package sinama

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type istemci struct {
	net.Conn
	r *bufio.Reader
}

func baglan(adres string) (*istemci, error) {
	c, err := net.DialTimeout("tcp", adres, 3*time.Second)
	if err != nil {
		return nil, err
	}
	return &istemci{c, bufio.NewReader(c)}, nil
}
func (b *istemci) oku() (string, error) {
	s, err := b.r.ReadString('\n')
	return strings.TrimRight(s, "\r\n"), err
}
func (b *istemci) komut(s string) (string, error) {
	if err := b.SetDeadline(time.Now().Add(18 * time.Second)); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintln(b, s); err != nil {
		return "", err
	}
	return b.oku()
}

func tek(t *testing.T, adres, komut, beklenen string) {
	t.Helper()
	b, err := baglan(adres)
	kontrol(t, err)
	defer b.Close()
	s, err := b.komut(komut)
	kontrol(t, err)
	if s != beklenen {
		t.Fatalf("%s: %q beklenirken %q geldi", komut, beklenen, s)
	}
}

// Veri ve sabit sorular şablondaki cmd/yuk üreticisi ile birebir aynı.
// ADD için -ilk 1000000 -tohum 1, ASK için -tohum 2.
const ilk = 1000000

func metin(id int) string    { return cumle(rand.New(rand.NewPCG(1, uint64(id-ilk)))) }
func sabitSoru(i int) string { return soru(rand.New(rand.NewPCG(2, uint64(i)))) }

type yanit struct {
	id  int
	s   string
	err error
}

// Her işçinin kendi kalıcı TCP bağlantısı vardır. Sadece toplayıcı dosyaya yazar.
func yuk(adres string, n, isci int) <-chan yanit {
	c := make(chan yanit, isci)
	var wg sync.WaitGroup
	for j := 0; j < isci; j++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := baglan(adres)
			if err != nil {
				c <- yanit{err: err}
				return
			}
			defer b.Close()
			for id := ilk + j; id < ilk+n; id += isci {
				s, err := b.komut(fmt.Sprintf("ADD %d %s", id, metin(id)))
				c <- yanit{id, s, err}
				if err != nil {
					return
				}
			}
		}()
	}
	go func() { wg.Wait(); close(c) }()
	return c
}

func ekle(t *testing.T, adres, dizin string, n, isci int, kes func(), koordinator bool) []int {
	t.Helper()
	f, err := os.Create(filepath.Join(dizin, "ok.tsv"))
	kontrol(t, err)
	defer f.Close()
	var ids []int
	var ilkHata error
	koptu := 0
	basla := time.Now()
	for y := range yuk(adres, n, isci) {
		if y.err != nil && koordinator && len(ids) >= n/4 {
			koptu++
			continue
		}
		if y.err != nil || y.s != "OK" {
			if ilkHata == nil {
				ilkHata = fmt.Errorf("ADD %d: %q, hata %v", y.id, y.s, y.err)
			}
			continue
		}
		if _, err := fmt.Fprintf(f, "%d\t%s\n", y.id, metin(y.id)); err != nil && ilkHata == nil {
			ilkHata = err
		}
		ids = append(ids, y.id)
		if kes != nil && len(ids) == n/4 {
			kes()
		}
	}
	kontrol(t, ilkHata)
	kontrol(t, f.Sync())
	if (!koordinator && len(ids) != n) || (koordinator && (koptu == 0 || len(ids) < n/4 || len(ids) == n)) {
		t.Fatalf("ADD sayısı tutarsız: %d OK, %d bağlantı kesildi", len(ids), koptu)
	}
	t.Logf("%d OK, %d kesilen bağlantı, %.3f sn", len(ids), koptu, time.Since(basla).Seconds())
	return ids
}

func getir(t *testing.T, adres string, ids []int) {
	t.Helper()
	b, err := baglan(adres)
	kontrol(t, err)
	defer b.Close()
	var hatali []int
	for _, id := range ids {
		s, err := b.komut(fmt.Sprintf("GET %d", id))
		kontrol(t, err)
		if s != "TEXT "+metin(id) {
			hatali = append(hatali, id)
		}
	}
	if len(hatali) > 0 {
		t.Fatalf("%d metin yanlış veya eksik, ilk id'ler %v", len(hatali), hatali[:min(10, len(hatali))])
	}
	t.Logf("GET %d/%d tam metin doğru", len(ids), len(ids))
}

// Başlık ve gövde ayrı kontrol edilir. Düğüm sayısı değişir, sıralı sonuçlar değişmemeli.
func sor(t *testing.T, adres string, canli, n, kayit int) string {
	t.Helper()
	b, err := baglan(adres)
	kontrol(t, err)
	defer b.Close()
	var sonuc strings.Builder
	for i := 0; i < n; i++ {
		soru := sabitSoru(i)
		s, err := b.komut("ASK 10 " + soru)
		kontrol(t, err)
		if s != fmt.Sprintf("RESULTS 10 %d/%d", canli, canli) {
			t.Fatalf("ASK %d: %s", i, s)
		}
		fmt.Fprintln(&sonuc, soru)
		gorulen := map[int]bool{}
		onceki := 2.0
		for range 10 {
			s, err = b.oku()
			kontrol(t, err)
			a := strings.SplitN(s, " ", 3)
			if len(a) != 3 {
				t.Fatalf("ASK biçimi: %s", s)
			}
			id, e := strconv.Atoi(a[0])
			kontrol(t, e)
			skor, e := strconv.ParseFloat(a[1], 64)
			kontrol(t, e)
			if gorulen[id] || id < ilk || id >= ilk+kayit || a[2] != metin(id) || skor > onceki || skor != skor || skor < -1.0001 || skor > 1.0001 {
				t.Fatalf("ASK sonucu geçersiz: %s", s)
			}
			gorulen[id] = true
			onceki = skor
			fmt.Fprintln(&sonuc, s)
		}
	}
	return sonuc.String()
}

var (
	ozneler = []string{"Yaşlı değirmenci", "Genç çoban", "Kuzeyli tüccar", "Demirci", "Kraliçenin elçisi",
		"Köyün ebesi", "Gezgin şarkıcı", "Kayıkçı", "Kalenin muhafızı", "Küçük kız"}
	yuklemler = []string{"nehrin kıyısında", "pazar yerinde", "dağ yolunda", "eski kulede", "ormanın içinde",
		"limanda", "kervansarayda", "bağ evinde", "köprünün altında", "han avlusunda"}
	nesneler = []string{"gümüş bir yüzük", "kırmızı bir at", "eski bir harita", "bir torba buğday",
		"mühürlü bir mektup", "bakır bir kazan", "üç altın", "yeşil bir şal", "kırık bir kılıç", "bir kafes güvercin"}
	fiiller = []string{"buldu", "sattı", "sakladı", "kaybetti", "hediye etti", "onardı", "çaldı", "taşıdı"}
)

func cumle(r *rand.Rand) string {
	return fmt.Sprintf("%s %d. gün %s %s %s.", ozneler[r.IntN(len(ozneler))], r.IntN(365)+1,
		yuklemler[r.IntN(len(yuklemler))], nesneler[r.IntN(len(nesneler))], fiiller[r.IntN(len(fiiller))])
}

func soru(r *rand.Rand) string {
	return fmt.Sprintf("%s %s ne %s?", ozneler[r.IntN(len(ozneler))], yuklemler[r.IntN(len(yuklemler))],
		fiiller[r.IntN(len(fiiller))])
}
