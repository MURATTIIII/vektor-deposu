// arama-verisi, DiskDepo arama ölçümleri için eşleşen metin ve vektör dosyaları üretir.
package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"hash/crc32"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"

	"vektordeposu/vektor"
)

func main() {
	adet := flag.Int("n", 10, "üretilecek kayıt sayısı")
	klasor := flag.String("klasor", "arama-verisi", "oluşturulacak yeni veri klasörü")
	flag.Parse()
	if *adet < 1 {
		log.Fatal("-n en az 1 olmalı")
	}
	if err := uret(*klasor, *adet); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d kayıt üretildi: %s\n", *adet, *klasor)
}

func uret(klasor string, adet int) (err error) {
	if err := os.Mkdir(klasor, 0755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(klasor)
		}
	}()

	metinDosyasi, err := os.Create(filepath.Join(klasor, "metin.dat"))
	if err != nil {
		return err
	}
	defer metinDosyasi.Close()

	vektorDosyasi, err := os.Create(filepath.Join(klasor, "vektor.dat"))
	if err != nil {
		return err
	}
	defer vektorDosyasi.Close()

	metinYazici := bufio.NewWriterSize(metinDosyasi, 256*1024)
	vektorYazici := bufio.NewWriterSize(vektorDosyasi, 256*1024)
	rastgele := rand.New(rand.NewSource(42))
	birim := float32(1 / math.Sqrt(vektor.Boyut))
	var baslik [16]byte
	var kayit [8 + vektor.Bayt]byte

	for sira := 0; sira < adet; sira++ {
		id := uint64(sira) + 1
		metin := []byte(fmt.Sprintf("Arama deneme kaydı %d", id))
		binary.LittleEndian.PutUint64(baslik[:8], id)
		binary.LittleEndian.PutUint32(baslik[8:12], uint32(len(metin)))
		binary.LittleEndian.PutUint32(baslik[12:], crc32.ChecksumIEEE(metin))
		if _, err := metinYazici.Write(baslik[:]); err != nil {
			return err
		}
		if _, err := metinYazici.Write(metin); err != nil {
			return err
		}

		binary.LittleEndian.PutUint64(kayit[:8], id)
		// ID 1, ilk bileşeni 1 olan sorgunun beklenen birincisidir.
		if id == 1 {
			binary.LittleEndian.PutUint32(kayit[8:12], math.Float32bits(1))
		} else {
			for i := 0; i < vektor.Boyut; i++ {
				deger := birim
				if rastgele.Intn(2) == 0 {
					deger = -birim
				}
				ofset := 8 + i*4
				binary.LittleEndian.PutUint32(kayit[ofset:ofset+4], math.Float32bits(deger))
			}
		}
		if _, err := vektorYazici.Write(kayit[:]); err != nil {
			return err
		}
	}

	if err := metinYazici.Flush(); err != nil {
		return err
	}
	if err := vektorYazici.Flush(); err != nil {
		return err
	}
	if err := metinDosyasi.Sync(); err != nil {
		return err
	}
	return vektorDosyasi.Sync()
}
