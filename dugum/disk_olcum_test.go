//go:build darwin || linux

package dugum

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"vektordeposu/vektor"
)

func TestM1(t *testing.T) {
	yol := os.Getenv("M1_VEKTOR")
	if yol == "" {
		t.Skip("M1_VEKTOR ile test dosyasını seçin")
	}

	dosya, err := os.Open(yol)
	if err != nil {
		t.Fatal(err)
	}
	defer dosya.Close()
	bilgi, err := dosya.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if bilgi.Size() != 1_000_000*(8+vektor.Bayt) {
		t.Fatalf("1 milyon kayıt bekleniyor, dosya boyutu %d", bilgi.Size())
	}

	sorgu := make([]float32, vektor.Boyut)
	sorgu[0] = 1
	for _, yontem := range []string{"mmap", "read"} {
		t.Run(yontem, func(t *testing.T) {
			var toplam time.Duration
			var minor, major int64
			for tekrar := 0; tekrar <= 3; tekrar++ {
				runtime.GC()
				var once, sonra syscall.Rusage
				if err := syscall.Getrusage(syscall.RUSAGE_SELF, &once); err != nil {
					t.Fatal(err)
				}
				baslangic := time.Now()
				var veri []byte
				var err error
				if yontem == "read" {
					veri, err = os.ReadFile(yol)
				} else {
					veri, err = syscall.Mmap(int(dosya.Fd()), 0, int(bilgi.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
				}
				if err != nil {
					t.Fatal(err)
				}
				sonuclar := vektorleriTara(veri, sorgu, 10)
				if yontem == "mmap" {
					if err := syscall.Munmap(veri); err != nil {
						t.Fatal(err)
					}
				}
				sure := time.Since(baslangic)
				if err := syscall.Getrusage(syscall.RUSAGE_SELF, &sonra); err != nil {
					t.Fatal(err)
				}
				if len(sonuclar) != 10 || sonuclar[0].ID != 1 {
					t.Fatalf("beklenmeyen sonuçlar: %+v", sonuclar)
				}
				if tekrar == 0 {
					continue
				}
				m := sonra.Minflt - once.Minflt
				p := sonra.Majflt - once.Majflt
				t.Logf("tekrar %d: %s, minor=%d, major=%d", tekrar, sure, m, p)
				toplam += sure
				minor += m
				major += p
			}
			t.Logf("ortalama: %s, minor=%.1f, major=%.1f", toplam/3, float64(minor)/3, float64(major)/3)
		})
	}
}
