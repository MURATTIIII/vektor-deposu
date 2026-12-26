//go:build linux

// Bu paket dışarıdan yönetilen bir kümeyi kendiliğinden durdurmaz.
// Yerel deneyler yalnız kendi başlattıkları process'lere sinyal gönderir.
package sinama

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func kontrol(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func deney(t *testing.T) string {
	t.Helper()
	if os.Getenv("VD_SINAMA") != "1" {
		t.Skip("scripts/cokme-testi.sh, scripts/m3.sh veya scripts/t6.sh ile çalıştırın")
	}
	d := os.Getenv("SONUC")
	if d == "" {
		t.Fatal("SONUC klasörü yok")
	}
	kontrol(t, os.MkdirAll(d, 0755))
	return d
}

type kume struct {
	t                        *testing.T
	dizin, sonuc, adres, rpc string
	r                        int
	surecler                 map[int]*exec.Cmd // 0 = koordinatör
	adresler                 map[int]string
}

func yeniKume(t *testing.T, n, r int) *kume {
	return kur(t, n, r, nil, 0)
}
func kur(t *testing.T, n, r int, hazirla func(string), toplam int) *kume {
	c := &kume{t: t, sonuc: deney(t), dizin: t.TempDir(), r: r, surecler: map[int]*exec.Cmd{}, adresler: map[int]string{}}
	// Atamalar birbirine çakışmasın diye hepsini ayırıp birlikte bırak.
	var dinleyiciler []net.Listener
	adres := func() string {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		kontrol(t, err)
		dinleyiciler = append(dinleyiciler, ln)
		return ln.Addr().String()
	}
	c.adres, c.rpc = adres(), adres()
	for i := 1; i <= n; i++ {
		c.adresler[i] = adres()
	}
	for _, ln := range dinleyiciler {
		kontrol(t, ln.Close())
	}
	t.Cleanup(func() {
		for _, cmd := range c.surecler {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	if hazirla != nil {
		hazirla(c.dizin)
	}
	c.baslat(0)
	for i := 1; i <= n; i++ {
		c.baslat(i)
	}
	bekle(t, c.adres, n, toplam, toplam*r)
	return c
}

func (c *kume) baslat(no int) {
	t := c.t
	t.Helper()
	ad := fmt.Sprintf("dugum-%d", no)
	if no == 0 {
		ad = "koordinator"
	}
	klasor := filepath.Join(c.dizin, ad)
	var cmd *exec.Cmd
	if no == 0 {
		cmd = exec.Command("koordinator", "-conf", filepath.Join(c.dizin, "sinama.conf"), "-istemci", c.adres, "-kume", c.rpc)
		cmd.Env = append(os.Environ(), "VERI="+klasor, "YERLESIM=shard", fmt.Sprintf("KOPYA=%d", c.r), "EMBEDDER=sahte-embedder", "URETICI=")
	} else {
		cmd = exec.Command("dugum", "-ad", ad, "-koordinator", c.rpc, "-dinle", c.adresler[no], "-ilan", c.adresler[no], "-depo", "disk", "-veri", klasor)
	}
	f, err := os.OpenFile(filepath.Join(c.sonuc, ad+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	kontrol(t, err)
	defer f.Close()
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	kontrol(t, cmd.Start())
	c.surecler[no] = cmd
}

func (c *kume) oldur(no int) {
	t := c.t
	t.Helper()
	cmd := c.surecler[no]
	kontrol(t, cmd.Process.Kill()) // Linux SIGKILL, kill -9 ile aynı
	err := cmd.Wait()
	delete(c.surecler, no)
	if err == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("SIGKILL doğrulanamadı: %v", err)
	}
	t.Logf("SIGKILL doğrulandı: %s, sıra=%d, pid=%d", filepath.Base(cmd.Path), no, cmd.Process.Pid)
}

// STATS'ta sayılar kalp atışıyla güncellenir. Sabit sleep başarı ölçütü değildir.
// kopyalar=-1 iken yalnız katalog büyüklüğü ve canlı üye sayısı aranır.
type durum struct {
	canli, toplam, kopyalar int
	adet                    map[int]int
	metin                   string
}

func istatistik(adres string) (durum, error) {
	s := durum{adet: map[int]int{}}
	b, err := baglan(adres)
	if err != nil {
		return s, err
	}
	defer b.Close()
	satir, err := b.komut("STATS")
	for err == nil {
		s.metin += satir + "\n"
		if _, e := fmt.Sscanf(satir, "TOPLAM %d", &s.toplam); e == nil {
			return s, nil
		}
		var id, n int
		var ip, hal string
		if _, e := fmt.Sscanf(satir, "DUGUM %d %s %s %d", &id, &ip, &hal, &n); e != nil {
			return s, fmt.Errorf("STATS: %s", satir)
		}
		if hal == "CANLI" {
			s.canli++
			s.kopyalar += n
			s.adet[id] = n
		}
		satir, err = b.oku()
	}
	return s, err
}

func bekle(t *testing.T, adres string, canli, toplam, kopyalar int) durum {
	t.Helper()
	var s durum
	var err error
	for son := time.Now().Add(35 * time.Second); time.Now().Before(son); {
		s, err = istatistik(adres)
		if err == nil && s.canli == canli && (toplam < 0 || s.toplam == toplam) && (kopyalar < 0 || s.kopyalar == kopyalar) {
			return s
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("beklenen canlı=%d toplam=%d kopya=%d, son STATS:\n%s hata=%v", canli, toplam, kopyalar, s.metin, err)
	return s
}
