//go:build linux && sinama

package koordinator

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	"vektordeposu/dugum"
)

// T5KatalogHazirla yalnız "sinama" derlemesinde bulunur. Üye 2'nin arama-verisi
// programı kayıtları 1..n sırasıyla, tek düğüme yazar. Açılış kurtarması CRC'leri ve
// ortak id sırasını doğrular. Bu işlemde istemci, ADD veya OK yoktur.
// Normal sunucu bu işlevi içermez, düğüm dosyasından kendiliğinden id kabul etmez.
func T5KatalogHazirla(dugumDizin, koordDizin string, n int) error {
	d, err := dugum.AcDiskDepo(dugumDizin)
	if err != nil {
		return err
	}
	adet := d.Sayi()
	if err = d.Kapat(); err != nil {
		return err
	}
	if adet != n {
		return fmt.Errorf("T5 beklenen %d, bulunan %d", n, adet)
	}
	if err = os.Mkdir(koordDizin, 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(koordDizin, "katalog.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	tampon := bufio.NewWriterSize(f, 256*1024)
	for id := 1; id <= n; id++ {
		if _, err = tampon.Write(kodlaKayit(uint64(id), uint32(shardBul(uint64(id))), []uint32{1})); err != nil {
			return err
		}
	}
	if err = tampon.Flush(); err != nil {
		return err
	}
	return f.Sync()
}
