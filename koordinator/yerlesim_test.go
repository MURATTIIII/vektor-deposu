package koordinator

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"

	"vektordeposu/dugum"
	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

// yavasDepo, donmuş bir düğümü taklit eder.
type yavasDepo struct{ dugum.Depo }

func (yavasDepo) Ara([]float32, int) ([]vektor.Sonuc, error) {
	time.Sleep(5 * time.Second)
	return nil, nil
}

// testKumesi, bu process'in içinde n gerçek gRPC düğümü başlatır.
func testKumesi(t *testing.T, n int) (*ShardYerlesim, []*grpc.Server, []*dugum.Sunucu) {
	t.Helper()
	kume, err := YeniKume(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var sunucular []*grpc.Server
	var dugumler []*dugum.Sunucu
	for i := 0; i < n; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		d := &dugum.Sunucu{Depo: dugum.YeniBellekDepo()}
		g := grpc.NewServer()
		kumepb.RegisterDugumServer(g, d)
		go g.Serve(ln)
		t.Cleanup(g.Stop)
		if _, err := kume.UyeOl(context.Background(), &kumepb.UyeOlIstek{Adres: ln.Addr().String()}); err != nil {
			t.Fatal(err)
		}
		sunucular, dugumler = append(sunucular, g), append(dugumler, d)
	}
	y, err := YeniShardYerlesim(kume, 2, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := y.Kapat(); err != nil {
			t.Error(err)
		}
	})
	return y, sunucular, dugumler
}

func testVektoru(i int) []byte {
	v := make([]float32, vektor.Boyut)
	v[i%vektor.Boyut] = 1
	return vektor.Kodla(v)
}

func ekleHepsi(t *testing.T, y *ShardYerlesim, ilk, son int) {
	t.Helper()
	for i := ilk; i <= son; i++ {
		if err := y.Ekle(context.Background(), uint64(i), fmt.Sprint("metin ", i), testVektoru(i)); err != nil {
			t.Fatalf("Ekle(%d): %v", i, err)
		}
	}
}

func getirHepsi(t *testing.T, y *ShardYerlesim, ilk, son int) {
	t.Helper()
	for i := ilk; i <= son; i++ {
		m, err := y.Getir(context.Background(), uint64(i))
		if err != nil || m != fmt.Sprint("metin ", i) {
			t.Fatalf("Getir(%d) = %q, %v", i, m, err)
		}
	}
}

func TestYerlesimDugumOlunce(t *testing.T) {
	y, sunucular, dugumler := testKumesi(t, 5)
	ekleHepsi(t, y, 1, 300)
	for i, d := range dugumler {
		if d.Depo.Sayi() != 120 { // 300 × 2 / 5
			t.Errorf("dugum-%d: %d kayıt, beklenen 120", i+1, d.Depo.Sayi())
		}
	}
	once, _, _, _ := y.Sor(context.Background(), testVektoru(7), 10)

	sunucular[2].Stop() // düğüm 3 öldü, ama koordinatör onu hâlâ CANLI sanıyor
	getirHepsi(t, y, 1, 300)
	sonra, cevapVeren, sorgulanan, _ := y.Sor(context.Background(), testVektoru(7), 10)
	if fmt.Sprint(once) != fmt.Sprint(sonra) || cevapVeren != 4 || sorgulanan != 5 {
		t.Errorf("ASK değişti (%d/%d)\nönce  %v\nsonra %v", cevapVeren, sorgulanan, once, sonra)
	}
	ekleHepsi(t, y, 301, 400) // yedek düğümler devreye girmeli
	for i := uint64(301); i <= 400; i++ {
		if k, _ := y.katalog.Bul(i); len(k) != 2 || k[0] == k[1] || k[0] == 3 || k[1] == 3 {
			t.Fatalf("id %d kopyaları: %v", i, k)
		}
	}
	getirHepsi(t, y, 301, 400)
}

func TestYerlesimAyniAndaAyniID(t *testing.T) {
	y, _, _ := testKumesi(t, 3)
	var wg sync.WaitGroup
	sonuc := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sonuc <- y.Ekle(context.Background(), 7, "metin", testVektoru(7))
		}()
	}
	wg.Wait()
	close(sonuc)
	basarili := 0
	for err := range sonuc {
		if err == nil {
			basarili++
		} else if !errors.Is(err, ErrVar) {
			t.Errorf("beklenmeyen hata: %v", err)
		}
	}
	if basarili != 1 || y.Toplam() != 1 {
		t.Errorf("%d Ekle başarılı, katalogda %d kayıt; ikisi de 1 olmalı", basarili, y.Toplam())
	}
}

func TestYerlesimHatalar(t *testing.T) {
	y, sunucular, _ := testKumesi(t, 2)
	ekleHepsi(t, y, 1, 1)
	if _, err := y.Getir(context.Background(), 99); !errors.Is(err, ErrBulunamadi) {
		t.Errorf("olmayan id: %v", err)
	}
	sunucular[0].Stop()
	if err := y.Ekle(context.Background(), 2, "yarım kalan", testVektoru(2)); !errors.Is(err, ErrYetersizKopya) {
		t.Errorf("tek düğümle Ekle: %v", err)
	}
	// id 2 tek düğüme yazıldı ama OK denmedi; hiçbir cevapta görünmemeli.
	s, _, _, _ := y.Sor(context.Background(), testVektoru(2), 10)
	if len(s) != 1 || s[0].ID != 1 {
		t.Errorf("Sor = %v, yalnızca id 1 olmalı", s)
	}
	sunucular[1].Stop()
	if _, err := y.Getir(context.Background(), 1); !errors.Is(err, ErrErisilemez) {
		t.Errorf("bütün kopyalar ölü: %v", err)
	}
}

func TestYerlesimDonmusDugum(t *testing.T) {
	y, _, dugumler := testKumesi(t, 3)
	ekleHepsi(t, y, 1, 30)
	dugumler[0].Depo = yavasDepo{dugumler[0].Depo}
	basla := time.Now()
	s, cevapVeren, _, _ := y.Sor(context.Background(), testVektoru(5), 30)
	if sure := time.Since(basla); sure > 2500*time.Millisecond {
		t.Errorf("Sor %v sürdü, 2 sn'de dönmeliydi", sure)
	}
	if cevapVeren != 2 || len(s) != 30 {
		t.Errorf("%d düğüm cevap verdi, %d sonuç; 2 ve 30 olmalı", cevapVeren, len(s))
	}
}
