//go:build linux

package sinama

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// M3: tek çalışan disk düğümü ve R=1. Başka düğüme dağılma yok.
// Go'nun bütün iş parçacıkları için -f, özet için -c.
func izle(t *testing.T, c *kume) func() map[string]int {
	pid := strconv.Itoa(c.surecler[1].Process.Pid)
	dosya := filepath.Join(c.sonuc, "strace.txt")
	cmd := exec.Command("strace", "-q", "-f", "-c", "-o", dosya, "-p", pid)
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	kontrol(t, cmd.Start())
	bitti := make(chan error, 1)
	go func() { bitti <- cmd.Wait(); close(bitti) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-bitti })
	hedef := "TracerPid:\t" + strconv.Itoa(cmd.Process.Pid) + "\n"
	for son := time.Now().Add(8 * time.Second); ; {
		select {
		case err := <-bitti:
			t.Fatalf("strace bağlanamadı (%v), Docker test kipini deneyin", err)
		default:
		}
		b, err := os.ReadFile("/proc/" + pid + "/status")
		kontrol(t, err)
		if strings.Contains(string(b), hedef) {
			break
		}
		if time.Now().After(son) {
			t.Fatal("strace bağlantısı doğrulanamadı")
		}
		time.Sleep(30 * time.Millisecond)
	}
	return func() map[string]int {
		t.Helper()
		kontrol(t, cmd.Process.Signal(syscall.SIGINT))
		select {
		case durum := <-bitti:
			say, err := izlemeOzeti(dosya, durum)
			kontrol(t, err)
			return say
		case <-time.After(10 * time.Second):
			t.Fatal("strace bitmedi")
			return nil
		}
	}
}

// Yalnız yük bittikten ve SIGINT başarıyla gönderildikten sonra çağrılır.
// strace özeti yazıp aynı sinyalle kapanabilir. Bu durumda da özet zorunludur.
func izlemeOzeti(dosya string, durum error) (map[string]int, error) {
	if durum != nil {
		cikis, ok := durum.(*exec.ExitError)
		if !ok {
			return nil, durum
		}
		s, ok := cikis.Sys().(syscall.WaitStatus)
		if !ok || !s.Signaled() || s.Signal() != syscall.SIGINT {
			return nil, fmt.Errorf("strace beklenmedik biçimde kapandı: %w", durum)
		}
	}
	b, err := os.ReadFile(dosya)
	if err != nil {
		return nil, err
	}
	return sayilar(string(b))
}

// Özet satırı: %time seconds usecs/call calls [errors] syscall
func sayilar(veri string) (map[string]int, error) {
	m := map[string]int{}
	for _, s := range strings.Split(veri, "\n") {
		a := strings.Fields(s)
		if len(a) < 5 {
			continue
		}
		if _, err := strconv.ParseFloat(a[0], 64); err != nil {
			continue
		}
		n, err := strconv.Atoi(a[3])
		if err != nil {
			return nil, err
		}
		m[a[len(a)-1]] = n
	}
	if m["fsync"] < 2000 || m["total"] < m["fsync"] {
		return nil, fmt.Errorf("eksik M3 çıktısı: total=%d fsync=%d", m["total"], m["fsync"])
	}
	return m, nil
}

func m3(t *testing.T, izli bool) {
	ana := deney(t)
	var tekrarlar []map[string]int
	isimler := map[string]bool{}
	var sureler []float64
	for i := 1; i <= 3; i++ {
		ok := t.Run(fmt.Sprintf("tur%d", i), func(t *testing.T) {
			d := filepath.Join(ana, fmt.Sprintf("tur%d", i))
			t.Setenv("SONUC", d)
			c := yeniKume(t, 1, 1)
			var durdur func() map[string]int
			if izli {
				durdur = izle(t, c)
			}
			basla := time.Now()
			ekle(t, c.adres, d, 1000, 1, nil, false)
			sor(t, c.adres, 1, 100, 1000)
			sure := time.Since(basla).Seconds()
			var say map[string]int
			if izli {
				say = durdur()
			}
			bekle(t, c.adres, 1, 1000, 1000)
			if !izli {
				sureler = append(sureler, sure)
				return
			}
			t.Logf("Özet doğrulandı: fsync=%d, total=%d", say["fsync"], say["total"])
			tekrarlar = append(tekrarlar, say)
			for ad := range say {
				isimler[ad] = true
			}
		})
		if !ok {
			return
		}
	}
	if !izli {
		ort := (sureler[0] + sureler[1] + sureler[2]) / 3
		s := fmt.Sprintf("İzlemesiz 1000 ADD + 100 ASK 10 (sn) | %.3f | %.3f | %.3f | %.3f", sureler[0], sureler[1], sureler[2], ort)
		kaydet(t, ana, "sure.txt", s+"\n")
		t.Log(s)
		return
	}
	var adlar []string
	for ad := range isimler {
		adlar = append(adlar, ad)
	}
	sort.Strings(adlar)
	var b strings.Builder
	b.WriteString("| Sistem çağrısı | 1 | 2 | 3 | Ortalama |\n|---|---:|---:|---:|---:|\n")
	for _, ad := range adlar {
		a, b2, c := tekrarlar[0][ad], tekrarlar[1][ad], tekrarlar[2][ad]
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %.2f |\n", ad, a, b2, c, float64(a+b2+c)/3)
	}
	kaydet(t, ana, "M3-tablo.md", b.String())
	t.Log("\n" + b.String())
}

func TestM3(t *testing.T)   { m3(t, true) }
func TestSure(t *testing.T) { m3(t, false) }

// Sinyal durumunu gerçek bir alt süreçten al. Örnek tablo yalnız birim testi içindir.
func TestIzlemeKapanisi(t *testing.T) {
	dosya := filepath.Join(t.TempDir(), "strace.txt")
	ozet := "90.00 0.987 10 2000 fsync\n10.00 0.010 1 25 3 futex\n100.00 0.997 5 2025 3 total\n"
	kontrol(t, os.WriteFile(dosya, []byte(ozet), 0600))
	sinyal := func(s syscall.Signal) error {
		t.Helper()
		cmd := exec.Command("sleep", "10")
		kontrol(t, cmd.Start())
		kontrol(t, cmd.Process.Signal(s))
		err := cmd.Wait()
		if err == nil {
			t.Fatal("sinyalle sonlanma bekleniyordu")
		}
		return err
	}
	kesildi := sinyal(syscall.SIGINT)
	for _, durum := range []error{nil, kesildi} {
		m, err := izlemeOzeti(dosya, durum)
		if err != nil || m["total"] != 2025 {
			t.Fatalf("geçerli özet okunamadı: %v, %v", m, err)
		}
	}
	for _, durum := range []error{sinyal(syscall.SIGTERM), exec.Command("false").Run()} {
		if _, err := izlemeOzeti(dosya, durum); err == nil {
			t.Fatalf("beklenmeyen çıkış kabul edildi: %v", durum)
		}
	}
	for _, eksik := range []string{"", "100.00 0.987 10 2000 fsync\n", "100.00 0.987 10 1999 fsync\n100.00 0.987 10 1999 total\n"} {
		kontrol(t, os.WriteFile(dosya, []byte(eksik), 0600))
		if _, err := izlemeOzeti(dosya, kesildi); err == nil {
			t.Fatal("SIGINT sonrası eksik özet kabul edildi")
		}
	}
}

func TestOzetOkuma(t *testing.T) {
	m, err := sayilar(" % time seconds usecs/call calls errors syscall\n 90.00 0.987 10 2000 fsync\n 10.00 0.010 1 25 3 futex\n100.00 0.997 5 2025 3 total\n")
	if err != nil || m["futex"] != 25 || m["total"] != 2025 || m["fsync"] != 2000 {
		t.Fatal(m, err)
	}
	if _, err = sayilar(""); err == nil {
		t.Fatal("boş strace kabul edildi")
	}
}
