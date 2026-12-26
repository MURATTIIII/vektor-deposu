# Dağıtık Vektör Deposu

OMÜ Bilgisayar Mühendisliği · Sistem Programlama 2026–2027 · Dört kişilik grup

[Ödev metni](odev/ODEV-METNI.md) · [Akış](odev/ODEV-AKISI.md) · [Deney çıktıları](kanit/uye4/) · [Laboratuvar planı](LAB-UYE4.md)

## Mimari ve tasarım kararları

Koordinatör, istemcinin `ADD` metnini çocuk süreçteki embedder'a iletir. Vektör, metin ve id gRPC ile düğümlere gider. Kalıcı katalog yalnızca yerleşim bilgisini tutar. Metinler ve vektörler düğümlerde kalır. `ANSWER`, `ASK` ile aynı süzgeçten geçen sonuçları kullanır.

### Yerleşim ve kopyalar

Asya'nın `koordinator/shard.go` dosyasında `shardBul(id)` değeri `id % 60` olarak hesaplanır. Başlangıçta koordinatör, `uyeler.txt` içindeki üyeleri kimlik sırasıyla haritaya ekler. Sonradan gelen üyeler yeni ADD işlemlerinde dikkate alınır. Katalog her id için gerçek kopyaları saklar.

İlk R düğüme aynı anda `Kaydet` gönderilir. Her denemenin süresi en fazla 3 saniyedir. Başarısız olanın yerine sıradaki farklı aday denenir. R onayı toplanamazsa istemci `ERROR YETERSIZ_KOPYA` alır. Üye sayısı değişince yeni eklemelerin hedefleri değişebilir. Eski kayıtların yerini katalogdaki gerçek kopyalar belirler. Bu sayede yedek düğüme düşen bir kayıt, aynı shard içindeki eski kayıtları yanlış düğüme yönlendirmez. Otomatik yeniden kopyalama bonusu uygulanmadı.

### Üye 4 · B2 · Katalog ve kurtarma

`koordinator/katalog.go`, koordinatörün `VERI` klasöründeki `katalog.log` dosyasını `O_CREATE | O_RDWR | O_APPEND` ile açar. `flock` aynı dosyanın ikinci bir koordinatörce yazılmasını engeller. Açılışta hem dosya hem de üst dizin için `Sync` çağrılır. Her sabit kayıt 56 bayttır. Sayısal alanlar little-endian biçimindedir.

| Bayt aralığı | Boyut | Anlam |
|---|---:|---|
| 0–3 | 4 | `KAT1` biçim imzası |
| 4–11 | 8 | İstemci id'si, uint64. Sıfır geçerlidir. |
| 12–15 | 4 | Shard numarası |
| 16–19 | 4 | Kopya sayısı R, 1–8 |
| 20–51 | 32 | Onay veren R farklı düğümün uint32 kimlikleri. Artan yuvalar sıfırdır. |
| 52–55 | 4 | İlk 52 baytın IEEE CRC32 değeri |

1. `ShardYerlesim.ayir`, aynı kilit altında hem tamamlanan hem bekleyen id'leri denetler. Çift istek `ErrVar` alır. İlk istek id'yi ayırır. Henüz `TOPLAM` artmaz.
2. Ağ istekleri boyunca harita kilidi serbesttir. Diğer id'ler ilerleyebilir. Hata dahil her dönüşte `defer` rezervasyonu kaldırır.
3. Tam R farklı onay denetlenir. `yazMu`, dosyaya ekleme ve `Sync` sırasını korur. Kısa yazmada veya `Sync` hatasında istek başarısız olur. Önceki uzunluğa dönülmeye çalışılır ve yeni yazılar durur. Depolama hatası araştırılmadan hizmete devam edilmemelidir.
4. Başarılı `Sync` sonrasında iki harita güncellenir. `Ekle` artık `nil` dönebilir ve istemci sunucusu `OK` yazar. Kabul edilen işin kaybolmaması için süreç kapanırken toplu yazmaya güvenilmez.
5. Açılışta `io.ReadFull` ile kayıtlar sırayla okunur. Son kayıt 56 bayttan kısa kalmışsa önceki sağlam sınıra `Truncate` uygulanır ve dosya `Sync` edilir. Tam kaydın CRC'si hatalıysa, id yineleniyorsa veya R değişmişse açılış durur. Sağlam kayıtları sessizce kaybetmemek için tüm devamı silinmez.
6. `indeks[id]` shard'ı, `shardlar[shard][id]` ise gerçek düğümleri verir. Her ikisi logdan yeniden kurulur. Üyelik bilgisi şablondaki `uyeler.txt` dosyasındadır. Yeniden başlatılan koordinatör üyeleri kalp atışı gelince canlı işaretler.

**Örnek.** 42 ve 102 numaralı kayıtlar aynı shard'a düşer. Birinin onayları 1 ve 2, diğerinin onayları 1 ve 3 numaralı düğümden gelmişse GET farklı kopya listelerini kullanır. `TestKatalogAsyaYenidenAcilis` bu durumu beş üye ile yeniden açılışta denetler.

### GET ve ASK

GET önce katalogda arar. İd yoksa `NOT_FOUND` döner. Canlılar önce olmak üzere kayıtlı kopyalar birer saniye sınırıyla denenir. Hiçbir kopya okunamazsa `ERROR ERISILEMEZ` döner. ASK bütün canlı düğümlere paralel gider. Düğüm başına iki saniyelik süre içinde yalnızca ilgili düğümde kaydı onaylı id'ler kabul edilir. Yinelenen id'ler ayıklanır. Eşit skorlarda küçük id önce gelir.

Katalog dışı sonuçlar ilk sayfayı doldurursa bir sonraki sayfa gRPC üstbilgisi `ara-atla` ile istenir. `dugum/sunucu.go` bu istekte önceki adayları atlar. İstemci komutları, 100 sonuç sınırı ve `.proto` değişmez. İki taraf aynı sürümü kullanmalıdır. Bu ek tarama yalnızca ilk sayfa elendikten sonra yeterli aday kalmazsa gerekir.

### Düğümdeki iki dosya

`dugum/disk.go` önce metin başlığını ve gövdesini yazar, `fsync` yapar, ardından 1544 baytlık vektör kaydını yazıp tekrar `fsync` yapar. Kurtarma metin CRC'lerini ve iki dosyadaki id sırasını karşılaştırır. Yalnız ortak sağlam önek tutulur. Fazlalıklar kesilir ve değişiklikler diske yazılır. Mevcut arama, sorgu başında güncel dosya boyunu eşler, sorgu sonunda `munmap` yapar. Okuma kilidi süresince gelen yazı bekler. Üye 2'nin özgün ölçüm notları aşağıdadır.

## Kurulum ve çalıştırma

Test ayarları `DEPO=disk`, `YERLESIM=shard`, `KOPYA=2`, `DUGUM_SAYISI=5` ve `EMBEDDER=sahte-embedder`. Linux ve Go 1.26+ ile yerel süreçler kullanılabilir. Windows'ta Docker Desktop ve WSL2 Bash kullanılır. Docker kipinde testler geçici bir konteynerde ayrı Linux süreçleridir. Model indirmeye veya açık bir Compose kümesine ihtiyaç duymazlar.

```bash
bash scripts/cokme-testi.sh
bash scripts/cokme-testi.sh Ek
bash scripts/cokme-testi.sh T5
KIP=docker bash scripts/m3.sh
```

İlk komut T2, T3, T4 ve koordinatör yük testini yürütür. T1, T2'nin ilk aşamasıdır. Tek başına çalıştırmak için örneğin `bash scripts/cokme-testi.sh T4` kullanılır. İstenirse `KIP=docker` veya `KIP=yerel` seçilebilir. Başarısız test çıkış kodunu 1 yapar. Her çalıştırma `sonuclar/` altında ayrı dizin açar. `ok.tsv` istemciye gerçekten gelen onayları ve metinleri kaydeder. Testler çalışan grubun verisini silmez. Laboratuvar komutu verilen ağ adresine yazdığı için yalnız temiz prova kümesinde kullanılır.

```bash
go test -race ./...
go vet -tags sinama ./...
docker compose up -d --build koordinator dugum
docker compose exec -T koordinator bash /kod/scripts/sor.sh STATS
```

İlk iki komut Go kurulu Linux içindir. Çökme senaryoları ayrıca yukarıdaki scriptlerle başlatılır. Gerçek model ve masal için test verisinden ayrı, boş bir Compose projesinde `EMBEDDER=model-embedder docker compose -p masal up -d --build` çalıştırılır. Sonraki Compose komutlarında da `-p masal` kullanılır. Aynı portları kullanan başka bir küme açık olmamalıdır. Aynı veri klasöründe embedding modeli veya R değiştirilmemelidir.

## Ölçüm tablosu ve yorumları

| Ölçüm | Durum | Ayrıntı |
|---|---|---|
| M1 | Üye 2'nin macOS sonuçları korunuyor | Alttaki özgün tablo. Soğuk Linux/WSL2 ölçümü ayrıca değerlendirilmeli. |
| M2 | Üye 1'in ölçümü bekleniyor | Her kayıtta `fsync` ve yalnız ölçüm amaçlı `fsync` olmadan verim, üç koşu ve yorum |
| M3 | Üç sayım ve üç süre ölçümü tamamlandı | Tek disk düğümünde 1.000 `Kaydet` ve 100 `Ara`, R=1 |

### Üye 4 · M3 · Bir düğümün sistem çağrıları

**Sonuç.** Düğüm bir koşuda ortalama **92.575,33 sistem çağrısı** yaptı. Her üç koşuda da 2.000 `fsync`, 2.100 `fstat` ve 2.000 `pread64` ölçüldü. İzleme kapalıyken aynı iş yükünün tamamı ortalama **15,994 saniye** sürdü.

#### Ortam ve yöntem

| Özellik | Değer |
|---|---|
| Ölçüm tarihi | 26 Aralık 2026 |
| İşlemci | 11. nesil Intel Core i7-11800H, 2,30 GHz |
| Disk | Samsung MZVL2512HCJQ-00B00, NVMe SSD |
| İşletim sistemi | Windows 10 Pro 64 bit, 22H2, derleme 19045.7943 |
| Çalışma ortamı | Ubuntu, WSL 2, WSL paketi 3.0.5.0, Docker Desktop 4.103.0, Docker Engine 29.10.2, Linux/amd64 |
| Test konteyneri | Linux 6.18.58.1-microsoft-standard-WSL2, Go 1.27.4, `GOMAXPROCS=4` |
| Veri yolu | Düğüm verileri Docker'ın geçici `/vd-veri` biriminde (ext4, `/dev/sdd`), ölçüm dosyaları Windows'taki proje klasöründe |
| Küme | Tek koordinatör, bir disk düğümü, `YERLESIM=shard`, `KOPYA=1`, `EMBEDDER=sahte-embedder` |
| İş yükü | Her tekrarda boş depoya tek istemciyle 1.000 ADD, ardından 100 ASK 10 |

Beş düğüm ve R=2 kullanıldığında 1.000 ADD toplam 2.000 kopyaya, düğüm başına ortalama 400 yazmaya karşılık gelir. M3'te R=1 ve tek düğüm seçilerek bütün isteklerin ölçülen süreçte işlenmesi sağlandı. Diğer testlerin küme ayarı değişmedi.

Proje kökünde Ubuntu Bash üzerinden kullanılan komutlar aşağıdadır.

```bash
KIP=docker bash scripts/m3.sh
```

Üç süre ve üç sistem çağrısı sayımı aynı betikle ayrı koşularda alındı.

[Ölçüm kodu](sinama/m3_test.go), `strace -q -f -c -o <çıktı> -p <düğüm_PID>` ile yalnızca depolama düğümüne bağlanır. `-f` iş parçacıklarını kapsar, `-c` özet verir. Test, `TracerPid` ile bağlantıyı doğruladıktan sonra yükü başlatır. Son sorgu doğrulandıktan sonra izleyiciyi durdurur. Beklenen kapanış sinyali ancak geçerli bir özetle birlikte kabul edilir. İstemci ve koordinatör ayrı süreçlerdir. Katalogdaki `fsync` çağrıları bu ölçüme girmez.

#### Deney dosyaları

| Ölçüm | Doğrudan çıktılar |
|---|---|
| İzlemesiz | [Üç süre](kanit/uye4/docker/Sure/sure.txt) · [Koşular](kanit/uye4/docker/Sure/cikti.txt) · [Ortam](kanit/uye4/docker/sure-ortam.txt) |
| İzlemeli | [1. strace özeti](kanit/uye4/docker/M3/tur1/strace.txt) · [2. strace özeti](kanit/uye4/docker/M3/tur2/strace.txt) · [3. strace özeti](kanit/uye4/docker/M3/tur3/strace.txt) |
| Sayım kontrolü | [Otomatik tablo](kanit/uye4/docker/M3/M3-tablo.md) · [M3 çıktısı](kanit/uye4/docker/M3/cikti.txt) · [Ortam](kanit/uye4/docker/olcum-ortam.txt) |

#### İzlemesiz süre

| İş yükü | 1. tekrar | 2. tekrar | 3. tekrar | Ortalama |
|---|---:|---:|---:|---:|
| 1.000 ADD ve 100 ASK 10 | 18,805 sn | 18,211 sn | 10,965 sn | **15,994 sn** |

Süre ilk ADD öncesinde başlar ve son ASK yanıtı doğrulandığında biter. TCP iletişimi, vektör üretimi, diske yazma, istemci günlüğü, arama ve doğrulama bu sürededir. Kümenin başlatılması ve Docker imajının hazırlanması ölçümün dışındadır. En hızlı ve en yavaş tekrar arasında 7,840 saniye fark vardır. `strace` çalışmanın zamanlamasını değiştirebildiğinden süre ve çağrı sayıları ayrı koşulardan alınmıştır.

#### Sistem çağrısı sayıları

Her çağrı satırı `strace -c` çıktısının `calls` sütunundaki sayıları gösterir. Ortalama üç sayının toplamının üçe bölümüdür. Bir tekrarda görünmeyen çağrı o tekrar için sıfır sayıldı. Son sütun çağrının işlevini açıklar. Özet tek başına her çağrıyı belirli bir kaynak satırına bağlamaz.

| Çağrı | 1. tekrar | 2. tekrar | 3. tekrar | Ortalama | İşlevi |
|---|---:|---:|---:|---:|---|
| `accept4` | 2 | 2 | 2 | 2,00 | Bağlantı kabul etme denemeleri. |
| `clone` | 2 | 2 | 1 | 1,67 | Yeni işletim sistemi iş parçacıkları oluşturma. |
| `close` | 1 | 1 | 1 | 1,00 | Açık bir dosya veya soket tanıtıcısını kapatma. |
| `epoll_ctl` | 1 | 1 | 1 | 1,00 | Ağ olayları için izlenen tanıtıcıları düzenleme. |
| `epoll_pwait` | 7.730 | 7.718 | 7.730 | 7.726,00 | Go ağ katmanında hazır soketleri bekleme. |
| `fstat` | 2.100 | 2.100 | 2.100 | 2.100,00 | Kayıt öncesi iki dosyanın, arama öncesi vektör dosyasının boyunu alma. |
| `fsync` | 2.000 | 2.000 | 2.000 | 2.000,00 | Her kayıtta metin ve vektörü ayrı ayrı kalıcılaştırma. |
| `futex` | 13.439 | 13.332 | 13.518 | 13.429,67 | İş parçacıklarını bekletme ve uyandırma. |
| `getpid` | 4 | 3 | 5 | 4,00 | Süreç kimliğini alma. |
| `getsockname` | 1 | 1 | 1 | 1,00 | Soketin yerel adresini öğrenme. |
| `getsockopt` | 4 | 4 | 4 | 4,00 | Soket seçeneklerini okuma. |
| `gettid` | 2 | 2 | 1 | 1,67 | İş parçacığı kimliğini alma. |
| `madvise` | 0 | 14 | 0 | 4,67 | Bellek bölgesinin kullanımına dair çekirdeğe ipucu verme. |
| `mmap` | 112 | 116 | 113 | 113,67 | Vektör dosyasını ve süreçte kullanılan başka bellek bölgelerini eşleme. |
| `mprotect` | 4 | 4 | 2 | 3,33 | Bellek sayfalarının erişim izinlerini düzenleme. |
| `munmap` | 103 | 101 | 100 | 101,33 | Arama bitince vektör eşlemesini veya başka bir bellek eşlemesini kaldırma. |
| `nanosleep` | 53.107 | 52.721 | 53.298 | 53.042,00 | Zamanlayıcı dahil kısa süreli beklemeler. |
| `openat` | 1 | 1 | 1 | 1,00 | Bir dosya veya dizin açma. |
| `prctl` | 8 | 12 | 11 | 10,33 | Süreç ya da iş parçacığı ayarları. Örneğin Go bellek bölgelerini adlandırabilir. |
| `pread64` | 2.000 | 2.000 | 2.000 | 2.000,00 | Her sonuç için metin başlığını ve gövdesini konum belirterek okuma. |
| `read` | 6.551 | 6.569 | 6.540 | 6.553,33 | Soketler dahil açık tanıtıcılardan okuma denemeleri. |
| `restart_syscall` | 1 | 1 | 1 | 1,00 | Kesintiye uğrayan uygun bir sistem çağrısını sürdürme. |
| `rseq` | 2 | 2 | 1 | 1,67 | İş parçacığına ait yeniden başlatılabilir kod bölgesi bilgisini kaydetme. |
| `rt_sigprocmask` | 12 | 12 | 6 | 10,00 | İş parçacığının engellediği sinyalleri yönetme. |
| `rt_sigreturn` | 4 | 3 | 5 | 4,00 | Sinyal işleyicisinden çıkıp önceki çalışma durumunu geri yükleme. |
| `sched_yield` | 171 | 247 | 176 | 198,00 | İşlemciyi çalışmaya hazır diğer iş parçacıklarına bırakma. |
| `set_robust_list` | 2 | 2 | 1 | 1,67 | İş parçacığı çıkışında çekirdeğin inceleyeceği kilit listesini kaydetme. |
| `setsockopt` | 6 | 6 | 6 | 6,00 | Soket seçeneklerini ayarlama. |
| `sigaltstack` | 4 | 4 | 2 | 3,33 | Sinyal işleyicileri için alternatif yığını yapılandırma. |
| `tgkill` | 4 | 3 | 5 | 4,00 | Belirli bir iş parçacığına sinyal gönderme. |
| `write` | 5.241 | 5.260 | 5.231 | 5.244,00 | Metin ve vektör kayıtları dahil dosya ve soketlere yazma. |
| **Toplam** | 92.619 | 92.244 | 92.863 | 92.575,33 | Tüm çağrıların sayısı. |

Üç tekrarda toplam 31 farklı çağrı türü görüldü. Satırları her sütunda ayrı topladığımızda 92.619, 92.244 ve 92.863 elde ettik. Bu değerler `strace` özetindeki `total` satırıyla aynıdır. Üç koşunun toplamı 277.726'dir. Tüm sayımlar üç ayrı `strace` özetiyle karşılaştırıldı.

#### Kod ile ölçümün karşılaştırılması

1. **İki kalıcılık adımı.** [DiskDepo.Kaydet](dugum/disk.go) metin başlığı ve gövdesini birlikte yazıp `metin.dat` için `Sync` çağırır. Ardından vektörü yazıp `vektor.dat` için `Sync` çağırır. Böylece 1.000 yeni kayıt × 2 dosya = **2.000 fsync** elde edilir. Bu sayı tek başına fiziksel diskte kaç yazma yapıldığını göstermez.
2. **Dosya boyu.** Yazmadan önce iki dosyanın uzunluğu, her aramadan önce de vektör dosyasının boyu alınır. 1.000 × 2 + 100 × 1 = **2.100 fstat**. İlk iki uzunluk, eksik yazma durumunda geri dönülecek konumları verir.
3. **Sonuç metinleri.** `Ara` en iyi on id'yi seçtikten sonra `getirKilitli` her id için başlığı ve metni iki ayrı `ReadAt` ile okur. 100 sorgu × 10 sonuç × 2 okuma = **2.000 pread64**. Vektörler `mmap` üzerinden tarandığı için her vektör için ayrı bir `pread64` çağrısı gerekmez.
4. **Bellek ve ağ.** Her sorgu bir eşleme açıp kaldırır. Düğümün tamamında ortalama 113,67 `mmap` ve 101,33 `munmap` ölçülmesi, diğer bellek işlemlerinin de sayıldığını gösterir. Kayıtlar iki dosya yazması gerektirirken ortalama 5.244 `write` görülür. Bu sayı soket yazmalarını da içerir. Yalnız özetten her yazmanın hedefi ayrılamaz.
5. **Bekleme ve değişkenlik.** En sık çağrı ortalama 53.042 ile `nanosleep` olmuştur. Bu, çağrıların yaklaşık %57,3'idir. Çağrı sıklığı süredeki payı göstermez. `epoll_pwait` ağ beklemeleriyle, `futex` iş parçacıklarının uyutulup uyandırılmasıyla ilişkilidir. Sadece `futex` sayısından uygulamada kilit darboğazı olduğu sonucu çıkarılamaz. İş yüküne doğrudan bağlı üç sayı sabit kalırken bekleme sayıları koşular arasında değişmiştir.

#### Ham özetleri okuma

Üç turda `errors` sütununda sırasıyla 3.887, 3.898 ve 3.837 dönüş sayıldı. Bunların çoğu `read` ve `futex` satırlarındadır. Örneğin bloklamayan bir sokette henüz veri yokken `read` geçici olarak `EAGAIN` döndürebilir. Özet dosyaları her dönüşün hata kodunu vermediği için bu ihtimal tek tek doğrulanamaz. `fsync`, `write`, `fstat` ve `pread64` satırlarında üç turda da hata görünmedi. Her turda 1.000 ADD onaylandı, bağlantı kopmadı ve 100 arama yanıtı doğrulandı. Sistem çağrısının hata dönmesi ile bir istemci isteğinin başarısız olması ayrı ayrı değerlendirilmelidir.

Tekrar çalıştırıldığında zaman damgalı `sonuclar` klasörü içinde `ortam.txt`, `Sure/sure.txt`, `M3/tur1/strace.txt`, `M3/tur2/strace.txt`, `M3/tur3/strace.txt` ve `M3/M3-tablo.md` üretilir. İki aşama ayrı komutlarla çalıştırılırsa çıktılar farklı klasörlerde bulunur.

## Birleşik sürümün test sonuçları

Asya'nın `190bb56` sürümü ve grubun `8d5ac37` sürümündeki disk kurtarma testi birlikte kullanıldı. 26 Aralık 2026 tarihli testler Docker Desktop ve WSL2 içinde Go 1.27.4 ile ext4 üzerinde yürütüldü. [Çökme ortamı](kanit/uye4/docker/test-ortam.txt) · [Ek ve T5 ortamı](kanit/uye4/docker/ek-ortam.txt). Birim testleri, yarış ve statik denetim ayrı Linux ortamında Go 1.26.6 ile yapıldı.

### T1 · Yük dengesi

```text
DUGUM 1 127.0.0.1:37369 CANLI 4004
DUGUM 2 127.0.0.1:35531 CANLI 4004
DUGUM 3 127.0.0.1:36505 CANLI 3992
DUGUM 4 127.0.0.1:46497 CANLI 3998
DUGUM 5 127.0.0.1:44285 CANLI 4002
TOPLAM 10000
```

10.000 benzersiz id ve iki kopyayla toplam 20.000 kayıt vardır. Düğüm başına ortalama 4.000, kabul aralığı 3.200–4.800'dür. En büyük mutlak sapma 8 kayıttır (%0,2). Beş düğüm de sınırlar içinde kaldı.

### T2–T5 · Çökme ve arama

| Test | Sonuç |
|---|---|
| [T2](kanit/uye4/birlesik/T2/cikti.txt) | Üçüncü düğüm durduruldu. 10.000 GET doğru. 20 ASK 10 sorgusunda sıra, id, skor ve metin aynı kaldı. Başlık 5/5’ten 4/4’e indi. |
| [T3](kanit/uye4/birlesik/T3/cikti.txt) | Düğüm 4 yeniden katıldı, 1.000 yerel metin-vektör çifti doğrulandı. Onaylanan 10.000 kaydın tamamı doğru okundu. |
| [T4](kanit/uye4/birlesik/T4/cikti.txt) | Koordinatör SIGKILL sonrasında 5.000 kaydı geri yükledi. Aynı id reddedildi, yeni ADD ve GET başarılı oldu. TOPLAM 5.001. |
| [T5](kanit/uye4/birlesik/T5/cikti.txt) | Bir milyon vektör üzerinde ASK 10. Üç sıcak koşu da 2 saniyenin altındadır. |

T2'de [önceki](kanit/uye4/birlesik/T2/ask-once.txt) ve [sonraki](kanit/uye4/birlesik/T2/ask-sonra.txt) dosyalar bayt bayt eşleşti. Ayrıca önceki Docker koşusuyla aynı 200 sonuç satırı elde edildi. Öğretim ekibinin bağımsız referans id listeleriyle karşılaştırma yapılmadı.

T5 için Üye 2'nin `arama-verisi` aracı ve yalnız `sinama` derlemesinde yer alan çevrimdışı katalog hazırlığı kullanıldı. Veri üretimi ve açılış zamanlamanın dışındadır. TCP sorgusundan onuncu satıra kadar ölçüm yapılır.

```text
=== RUN   TestT5
    t5_test.go:24: 1000000 kayıt üretildi: /vd-veri/TestT54191789567/001/dugum-1

    t5_test.go:61: Isınma: 94.729295ms
    t5_test.go:67: Sıcak 1: 97.829008ms
    t5_test.go:67: Sıcak 2: 98.643031ms
    t5_test.go:67: Sıcak 3: 101.589723ms
    t5_test.go:71: Sıcak ortalama: 99.35392ms
--- PASS: TestT5 (9.16s)
PASS
```

### Ek kontroller

- [Koordinatör yazarken SIGKILL](kanit/uye4/birlesik/Yuk/cikti.txt) sonrasında 2.501 kayıt kurtarıldı. İstemcinin OK aldığı 2.500 metnin tamamı doğrulandı. Son kayıt diske yazıldıktan sonra yanıt ulaşmadan süreç kapanabilir. Kurtarılan toplam onay sayısından büyük olabilir.
- [Eşzamanlı ADD ve yarım kayıtlar](kanit/uye4/birlesik/Ek/cikti.txt) için aynı id ile 32 istemciden biri OK aldı. 102 katalog dışı aday elendikten sonra geçerli sonuç bulundu.
- [Katalog ve yerleşim](kanit/uye4/birlesik/koordinator.txt), [Go yarış denetimi](kanit/uye4/birlesik/race.txt) ve [statik denetim](kanit/uye4/birlesik/vet.txt) çıktıları ektedir.
- T6 dört fiziksel makinede henüz çalıştırılmadı. [Laboratuvar planı ve savunma notları](LAB-UYE4.md).



## İş bölümü

| Üye | Sorumluluk | Doğrulama |
|---|---|---|
| 1 | Düğümde yazma, idempotent kayıt, CRC ve kurtarma | T3 düğüm tarafı, M2 |
| 2 | Vektör taraması, eşleme ve test verisi üretimi | T5, M1 |
| 3 · Asya | Shard seçimi, paralel yazma, yedekler, GET ve ASK | T1 ve dağılım, B1/B3 incelemesi |
| 4 · Turan Kayra Türkoğlu | Kalıcı katalog, katalog düzeyinde yinelenen id kontrolü, kurtarma, çökme scripti, laboratuvar hazırlığı | T2, T3 otomasyonu, T4, M3, T6 koordinasyonu |


## Grubun çalışma notları

Önceki sürümlere ait deneyler ve şablon açıklamaları aşağıdadır. Güncel kurulum ve birleşik test sonuçları yukarıdadır.

### 📄 [Ödev metni için tıklayınız](odev/ODEV-METNI.md)

- [Ödevin akışı: bir cümle sisteme nasıl girer, bir soru nasıl cevaplanır?](odev/ODEV-AKISI.md)
- [Uygulama: ödevdeki sistem çağrılarının C ve Go örnekleri](uygulama/README.md)

Şablon ilk günden uçtan uca çalışmaktadır: küme kurulmakta, masallar yüklenmekte,
sorular anlamca aranmakta ve dil modeli cevap üretmektedir. Ancak kayıtlar yalnızca
bellekte ve tek kopya tutulmaktadır; bir düğüm `kill -9` ile öldürüldüğünde kayıtlar
kaybolmaktadır. Bu eksikleri gidermek sizin görevinizdir.

## Repo nasıl kullanılmalıdır?

- Bu repo, grubun **yalnızca bir üyesi** tarafından fork'lanmalıdır (sağ üstteki
  **Fork** düğmesi). Diğer üyeler bu fork'a collaborator olarak eklenmeli
  (Settings → Collaborators) ve bütün grup aynı fork üzerinde çalışmalıdır.
- Biten ödev, fork'un `main` dalına **push** edilmeli ya da dallardan pull request
  açılarak fork'un içinde **merge** edilmelidir. Şablon repoya
  (`Omu-Ceng-Research/vektor-deposu`) pull request açılmamalıdır.
- Teslim, fork'un `main` dalına konan `v1.0` etiketiyle, en geç **3 Ocak 2027 Pazar 23.59**
  yapılmaktadır (ayrıntılar: [ödev metni, 11.1](odev/ODEV-METNI.md#111-teslim)).
- 3 ve 4 kişilik gruplar için önerilen iş bölümü ve haftalık plan
  [ödev metninin 10. bölümünde](odev/ODEV-METNI.md#10-çalışma-takvimi-ve-iş-bölümü) verilmektedir.

```bash
git clone https://github.com/<fork-sahibi>/vektor-deposu
cd vektor-deposu
# ... çalışma ...
git push origin main
git tag v1.0 && git push origin v1.0      # teslim
```

## İçindekiler

| Bileşen | Dosya | Durum |
|---|---|---|
| Küme üyeliği: katılım, kalp atışı, CANLI/OLU | `koordinator/kume.go`, `dugum/uyelik.go` | hazır |
| gRPC arayüzü ve üretilmiş kodu | `proto/kume.proto`, `kumepb/` | hazır |
| Düğümler arası mesaj (Selam) | `dugum/sunucu.go`, `dugum/uyelik.go` | hazır |
| İstemci protokolü (ADD, GET, ASK, ANSWER, STATS, QUIT) | `koordinator/protokol.go`, `koordinator/sunucu.go` | hazır |
| Embedding modeli (çocuk process, pipe) | `koordinator/embedder.go`, `cmd/sahte-embedder` | hazır |
| Dil modeli ile cevap üretme | `koordinator/uretici.go` | hazır |
| Tek komutla çalıştırma | `docker-compose.yml`, `Dockerfile`, `.env` | hazır |
| Ölçüm ve test araçları (`yuk`, `onbellek`, `strace-dugum.sh`) | `cmd/yuk`, `cmd/onbellek`, `scripts/strace-dugum.sh` | hazır |
| **Görev A:** sistem çağrılarıyla diske yazma | `dugum/disk.go` | **★ sizin** |
| **Görev B:** shard koordinasyonu, katalog | `koordinator/yerlesim.go` | **★ sizin** |
| Çökme testi scripti | `scripts/cokme-testi.sh` | **★ sizin** |
| Geçici yerine-koyucular | `dugum/bellek.go`, `koordinator/basit_yerlesim.go` | hazır, sonra kullanılmayacak |

## 1. Gereksinimler

- Docker Desktop (Windows, macOS) ya da Docker Engine (Linux)
- `go-baslangic` reposundaki ortam. İmajlar ilk çalıştırmada kendiliğinden
  indirilmektedir (toplam ~2,5 GB, bir kez).
- Docker Desktop'ta en az 4 GB bellek ayrılmış olmalıdır (Settings → Resources).

## 2. Tek komutla çalıştırma

Repo klasöründe:

```bash
docker compose up --build
```

1 koordinatör (gerçek embedding modeliyle), 5 depolama düğümü ve dil modeli
başlamaktadır. Düğümler kendiliğinden kümeye katılmakta ve birbirlerine selam
göndermektedir. Durdurmak için Ctrl+C'ye basınız.

Arka planda çalıştırmak ve günlükleri izlemek için:

```bash
docker compose up --build -d
docker compose logs -f koordinator
docker compose logs -f dugum
```

## 3. Masalınızı yükleme ve soru sorma

Grubunuza verilen `grup-NN.txt` dosyasını `veri/` klasörüne kopyalayınız. Sonra:

```bash
docker compose exec koordinator bash /kod/scripts/yukle.sh /kod/veri/grup-NN.txt
docker compose exec koordinator bash /kod/scripts/sor.sh "ASK 3 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh "ANSWER 5 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh STATS
```

Masalınız gelene kadar `veri/ornek-masal.txt` dosyası kullanılabilir; örnek
sorular ve beklenen cevaplar `veri/ornek-sorular.txt` dosyasındadır.
Bütün soruları tek seferde sormak ve beklenen cevabın bulunup bulunmadığını görmek için:

```bash
docker compose exec koordinator yuk soru-testi /kod/veri/ornek-sorular.txt          # yalnızca ASK
docker compose exec koordinator yuk soru-testi -answer /kod/veri/ornek-sorular.txt  # ANSWER da (yavaş)
```

Hazır `BellekDepo` ile 25 sorunun 21'inde doğru cümle ilk 5 sonuç içinde gelmektedir. Kendi
kodunuzla da aynı sonuç alınmalıdır. Kendi masalınız için aynı biçimde (`soru<TAB>beklenen`)
bir soru dosyası yazabilirsiniz.

Komutları elle yazmak için koordinatöre bağlanınız:

```bash
docker compose exec koordinator nc localhost 7000
```

Embedding modelinin metinleri nasıl sayılara çevirdiğini kümeden bağımsız görmek için:

```bash
docker compose exec koordinator vektorle /kod/veri/ornek-masal.txt
docker compose exec koordinator vektorle -sor "Değerli eşyayı kim çaldı?" /kod/veri/ornek-masal.txt
```

## 4. Kümeyle oynama

| Amaç | Komut |
|---|---|
| Düğüm sayısını 8 yapmak | `docker compose up -d --scale dugum=8` |
| 3. düğümü `kill -9` ile öldürmek | `docker kill -s KILL vektor-deposu-dugum-3` |
| 3. düğümü yeniden başlatmak | `docker start vektor-deposu-dugum-3` |
| Koordinatörü öldürmek | `docker kill -s KILL vektor-deposu-koordinator-1` |
| Embedder'ı öldürmek | `docker compose exec koordinator pkill -9 -f model-embedder` |
| 3. düğümün sistem çağrılarını izlemek | `docker compose exec --index 3 dugum sh -c 'strace -f -p $(pidof dugum)'` |
| 3. düğümün veri klasörüne bakmak | `docker compose exec --index 3 dugum ls -l /veri/dugum-3` |
| Kümeyi durdurmak (veriler kalır) | `docker compose down` |
| Kümeyi verileriyle birlikte silmek | `docker compose down -v` |

### 4.1 Ölçüm araçları

Ölçümler (ödev metni, bölüm 8) için şu araçlar hazır verilmektedir. Yük ölçümlerinde
`.env` dosyasında `EMBEDDER=sahte-embedder` kullanınız; gerçek model cümle başına 30–100 ms
harcadığı için sizin kodunuzun süresini gölgelemektedir.

| Amaç | Komut | Ölçüm |
|---|---|---|
| 10.000 ADD gönderip saniyedeki ADD sayısını ve gecikmeyi ölçmek | `docker compose exec koordinator yuk ekle -n 10000 -es 8` | M2 |
| 100 ASK gönderip gecikme dağılımını ölçmek | `docker compose exec koordinator yuk sor -n 100 -k 10` | M1, M4 |
| Bir düğümün sistem çağrılarını bir komut süresince saymak | `bash scripts/strace-dugum.sh 1 yuk ekle -n 1000 -es 1` | M3 |
| Bir dosyanın yüzde kaçının sayfa önbelleğinde olduğunu görmek | `docker compose exec --index 1 dugum onbellek durum /veri/dugum-1/vektor.dat` | M1, M5 |
| Bir dosyayı önbellekten atmak (soğuk önbellek; root gerekmez) | `docker compose exec --index 1 dugum onbellek bosalt /veri/dugum-1/vektor.dat` | M1, M5 |
| Bir komutun süresini, CPU zamanını ve page fault sayılarını görmek | `/usr/bin/time -v <komut>` | M1, M5 |

- `yuk ekle` her seferinde aynı cümleleri üretmektedir (`-tohum`); id'ler `-ilk` ile verilmektedir. Aynı id ikinci kez gönderilirse `ERROR VAR` alınmaktadır.
- `yuk` bilgisayarınızdan da çalıştırılabilmektedir: `go run ./cmd/yuk -adres 127.0.0.1:7000 sor -n 100`.
- `onbellek bosalt`, `posix_fadvise(POSIX_FADV_DONTNEED)` ile yalnızca verilen dosyanın sayfalarını atmaktadır; `echo 3 > /proc/sys/vm/drop_caches` gibi bütün sistemi etkilememekte ve Docker Desktop'ta da çalışmaktadır. Ardından `onbellek durum` ile %0'a indiği doğrulanmalıdır.
- `strace-dugum.sh` çıktısı `strace-dugum-<no>.txt` dosyasına da yazılmaktadır. R=2 ve 5 düğümde her kayıt yalnızca 2 düğüme gittiği için seçilen düğüm isteklerin bir kısmını görmektedir.

## 5. Ayarlar

`.env` (docker compose kendiliğinden okumaktadır):

| Değişken | Değerler |
|---|---|
| `DUGUM_SAYISI` | düğüm sayısı (varsayılan 5) |
| `DEPO` | `bellek` (hazır) · `disk` (Görev A) |
| `EMBEDDER` | `model-embedder` (gerçek model) · `sahte-embedder` (testler, hızlı ve deterministik) |

`kume.conf` (koordinatör):

| Değişken | Değerler |
|---|---|
| `KOPYA` | her kaydın kaç düğümde saklanacağı, R (varsayılan 2) |
| `YERLESIM` | `basit` (hazır) · `shard` (Görev B) |

Ayar değiştirildikten sonra `docker compose up --build -d` komutunu tekrar çalıştırınız.

## 6. Geliştirme döngüsü

Kodu değiştirdikten sonra yalnızca şu komut yeterlidir; değişen imajlar yeniden
derlenmekte ve değişen konteynerler yeniden başlatılmaktadır:

```bash
docker compose up --build -d
```

Docker Compose olmadan, process'ler hâlinde (strace ve `kill -9` denemeleri için
en kolay yol) `go-baslangic` ortamının içinde:

```bash
bash scripts/yerel-kume.sh 3 disk        # 1 koordinatör + 3 düğüm, sahte-embedder ile
kill -9 $(cat veri/log/dugum-2.pid)
strace -f -e trace=write,fsync -p $(cat veri/log/dugum-1.pid)
bash scripts/yerel-kume.sh durdur
```

## 7. Grupta çok makineli çalıştırma

Gruplar 3–4 kişiden oluşmaktadır; sistem en az iki makinede çalıştırılmaktadır.
Makineler iki türe ayrılmaktadır:

| Makine | Sayı | Çalışan | Script |
|---|---|---|---|
| Dil modeli makinesi | 1 | llama.cpp sunucusu (port 8081) | `scripts/dil-modeli.sh` |
| Küme makineleri | en az 1 | koordinatör (yalnızca birinde, port 7000/7001) ve düğümler (port 7101–7109) | `scripts/kume-makinesi.sh` |

**Her grup dil modelini kendi bilgisayarlarından birinde çalıştırmaktadır;** bölüm
tarafından ortak bir dil modeli sunucusu verilmemektedir. Ekran kartı
gerekmemektedir: Qwen3.5-4B (`orta`) yalnızca işlemciyle de çalışmaktadır (dizüstü
bir işlemcide bir cevap yaklaşık 10–30 saniye). **Dil modeli makinesi olarak belleği
en fazla olan (en az 8 GB) bilgisayarı seçiniz.** Grupta NVIDIA ekran kartlı bir
bilgisayar varsa o seçilip 9B modeli (`buyuk --gpu`) kullanılabilmektedir. Grup
sayısına göre dağılım şöyledir:

| Grup | Dil modeli makinesi | Küme makineleri |
|---|---|---|
| 3 kişi | A | B: koordinatör ve düğümler; C: düğümler |
| 4 kişi | A | B: koordinatör ve düğümler; C ve D: düğümler |

Dil modeli makinesi de isterse düğüm çalıştırabilmektedir (düğümler az bellek
kullanmaktadır). Bütün makineler aynı ağda olmalı ve güvenlik duvarı ilgili
portlara izin vermelidir.

### 7.1 Dil modeli makinesi

```bash
bash scripts/dil-modeli.sh kucuk         # Qwen3.5-0.8B, indirme yok, ~1,5 GB RAM
bash scripts/dil-modeli.sh orta          # Qwen3.5-4B, ~3 GB bir kez indirilir, ~4 GB RAM (önerilen)
bash scripts/dil-modeli.sh buyuk --gpu   # Qwen3.5-9B, ~5,7 GB, NVIDIA ekran kartıyla
```

Script modeli indirmekte (SHA-256 ile doğrulamaktadır), sunucuyu başlatmakta,
bir deneme sorusu göndermekte ve koordinatör makinesinde çalıştırılacak komutu
basmaktadır. Sunucu arka planda çalışmaya devam etmektedir:

```bash
bash scripts/dil-modeli.sh dene          # bir soru gönderip süresini ölçer
docker logs -f vektor-dil-modeli         # günlükler
bash scripts/dil-modeli.sh durdur
```

### 7.2 Küme makineleri

Koordinatör makinesinde (dil modeli 10.0.0.7'de çalışıyorsa):

```bash
bash scripts/kume-makinesi.sh koordinator 10.0.0.7
```

Her düğüm **ayrı bir terminalde** başlatılmaktadır; koordinatör makinesi de
düğüm çalıştırabilmektedir. Koordinatörün IP'si 10.0.0.5 ise:

```bash
bash scripts/kume-makinesi.sh dugum 10.0.0.5 1     # 1. terminal
bash scripts/kume-makinesi.sh dugum 10.0.0.5 2     # 2. terminal
```

Düğümün adı makinenin IP'sinin son sayısından ve düğüm numarasından
oluşmaktadır: 10.0.0.12 makinesindeki 2. düğüm `dugum-122` adını almakta ve
7102 portunu dinlemektedir. Aynı komut tekrar çalıştırıldığında düğüm aynı
kimlikle ve aynı veri klasörüyle kümeye geri dönmektedir.

| Amaç | Komut |
|---|---|
| Düğümü `kill -9` ile öldürmek | `docker kill -s KILL dugum-122` |
| Düğümü düzgünce durdurmak | düğümün terminalinde Ctrl+C |
| Düğümün sistem çağrılarını izlemek | `docker exec dugum-122 sh -c 'strace -f -p $(pidof dugum)'` |
| Bu makinedeki kümeyi durdurmak | `bash scripts/kume-makinesi.sh durdur` |

Depo türü `.env` dosyasındaki `DEPO` değişkeninden alınmaktadır. IP
kendiliğinden bulunamazsa (Windows/WSL'de) `ipconfig` ile bakılan adres
verilmelidir:

```bash
IP=10.0.0.12 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
```

Tek başına geliştirme yaparken (dil modeli makinesine erişim yokken) koordinatör
`yok` ile başlatılabilmektedir; o durumda ANSWER dışındaki bütün komutlar
çalışmaktadır:

```bash
bash scripts/kume-makinesi.sh koordinator yok
```

## 8. gRPC kodunun yeniden üretilmesi

`proto/kume.proto` değiştirilirse `kumepb/` yeniden üretilmelidir. `protoc`,
`protoc-gen-go` ve `protoc-gen-go-grpc` kurulu bir ortamda:

```bash
protoc --go_out=. --go_opt=module=vektordeposu --go-grpc_out=. --go-grpc_opt=module=vektordeposu proto/kume.proto
```

Değişikliğin gerekçesi README'nize yazılmalıdır.

## Üye 2 — Vektör araması ve T5

Test verisini yeni bir klasöre üretmek için:

```sh
go run ./cmd/arama-verisi -n 1000000 -klasor arama-verisi-1m
```

macOS üzerinde Apple M2 ve 8 GB RAM ile 1.000.000 kayıtlık
`vektor.dat` dosyasını `mmap` ile eşledik. Tek Go sürecinde ilk
taramayı ısınma için kullandık ve sonraki üç taramada en iyi 10 sonucu
hesaplama süresini ölçtük. Süreye skor hesaplama ve sonuç sıralaması
dahil edildi.

| Ölçüm | Tekrar 1 | Tekrar 2 | Tekrar 3 | Ortalama |
| --- | ---: | ---: | ---: | ---: |
| Doğrudan vektör taraması ve sıralama | 6,123 sn | 4,564 sn | 3,142 sn | 4,610 sn |
| Sınırlı sonuç listesi ve paralel tarama | 0,140 sn | 0,120 sn | 0,119 sn | 0,126 sn |

İyileştirilmiş sürüm en fazla dört goroutine ile ayrı dosya aralıklarını
tarar. Her goroutine yalnızca kendi en iyi 10 sonucunu tutar. Son aşamada
bu listeler birleştirilir. İlk tarama 2,503 saniye sürdü ve ısınma olarak
ortalamaya dahil edilmedi.

### T5 — Tek düğümde uçtan uca ASK 10

`40e5779` sürümünden alınan geçici kopyada Apple M2 ve 8 GB RAM ile
macOS üzerinde, `GOMAXPROCS=4` ayarıyla ölçüldü. Tek disk düğümü
`arama-verisi` ile üretilen 1.000.000 kaydı açılışta yükledi.
Koordinatör `KOPYA=1`, `YERLESIM=basit` ve `sahte-embedder` ile
çalıştırıldı. TCP istemcisinin `ASK 10 arama deneme kaydi` komutunu
göndermesinden onuncu sonuç satırını okumasına kadar geçen süre ölçüldü.

| Isınma | 1. tekrar | 2. tekrar | 3. tekrar | Sıcak ortalama |
| ---: | ---: | ---: | ---: | ---: |
| 2,086 sn | 0,145 sn | 0,142 sn | 0,164 sn | 0,150 sn |

Tüm sorgular `RESULTS 10 1/1` döndürdü. Üç sıcak tekrar da 2 saniyenin
altında kaldı. Geçici ölçüm kopyasında önceden üretilen kayıtların
ID'leri basit koordinatörün bellek kataloğuna eklendi ve macOS
derlemesi için Linux'a özgü `Pdeathsig` ayarı çıkarıldı. Linux üzerinde kalıcı katalogla yapılan sonraki T5 ölçümü yukarıdadır.


### mmap eşlemesi ve eşzamanlı erişim

`Ara`, `vektor.dat` dosyasının güncel boyutunu okuyup dosyayı sorgu
boyunca salt okunur olarak eşler. Dosya boşsa sonuç listesi boştur.
Her kayıt 1544 bayttır. Dosya boyutu bu değerin katı değilse arama
hata döndürür.

Arama, dosya boyutunu okumadan önce ortak okuma kilidini alır. Kilidi
vektör taraması, seçilen kayıtların metinlerini okuma ve `munmap`
tamamlanana kadar tutar. `Kaydet` aynı kilidin yazma modunu kullandığı
için bu süre boyunca bekler. Yeni kayıt başarıyla yazıldıktan sonra
bir sonraki arama dosyanın büyümüş boyutunu yeniden okuyup eşler. Böylece
eşleme her sorguda dosyanın güncel boyutuna göre kurulur.

### M1 — Dosyayı okuyarak ve mmap ile arama

Ölçüm Apple M2, 8 GB RAM ve Apple SSD AP0512Z üzerinde macOS 26.2'de
doğrudan çalıştırıldı. Her yöntem için bir ısınma çalıştırması ve üç
ölçüm yapıldı. İki yöntem de aynı 1.000.000 vektörü ve aynı en iyi 10
sonuç algoritmasını kullandı. Süreye dosyayı okuma veya eşleme, tarama
ve sıralama dahildir. Sayfa hataları süreç için `getrusage` farkıyla
ölçüldü.

```sh
M1_VEKTOR="$PWD/arama-verisi-1m/vektor.dat" GOMAXPROCS=4 go test ./dugum -run '^TestM1$' -count=1 -v
```

| Yöntem | 1. tekrar | 2. tekrar | 3. tekrar | Ortalama | Minor ort. | Major ort. |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| mmap | 186,768 ms | 167,061 ms | 172,341 ms | 175,390 ms | 94.104,0 | 142,7 |
| read | 698,615 ms | 730,593 ms | 932,482 ms | 787,230 ms | 58.814,3 | 0,0 |

Bu ölçümde mmap yaklaşık 4,5 kat daha hızlıydı. `read` tüm dosyayı
ayrı bir kullanıcı alanı tamponuna kopyalarken mmap taramayı dosya
eşlemesi üzerinden yapıyor. mmap denemelerindeki major hatalar
428, 0 ve 0 olarak ölçüldü. İlk ölçümde önbellek tamamen sıcak
kalmamıştı. Ayrı bir soğuk önbellek deneyi yapılmadı.

## Üye 3 — Shard koordinasyonu (`ShardYerlesim`)

Kod: `koordinator/shard.go`, `koordinator/yerlesim.go`, testler `koordinator/*_test.go`.
`kume.conf` içinde `YERLESIM=shard` ile çalışmaktadır.

### Shard haritası

- Shard sayısı **sabit 60**'tır: `shard = id % 60`. Düğüm sayısı değişse de bir id hep aynı
  shard'da kalır.
- Her shard `R` farklı düğümdedir. R = 2 iken tabloda 60 × 2 = **120 kopya** vardır. 120; 2, 3, 4,
  5, 6, 8 ve 10 düğüme tam bölündüğü için bu düğüm sayılarında her düğüme eşit sayıda kopya düşer.
- **Yeni düğüm katılınca** yalnızca tablo değişir. Yeni düğüm, payına düşen sayıya
  (`120 / düğüm sayısı`) ulaşana kadar her seferinde en yüklü düğümden bir shard devralır.
  5 düğümlü kümeye 6. düğüm katılınca 120 kopyanın yalnızca 20'si yer değiştirir (her eski
  düğümden 4).
- **Tablo ile katalog ayrıdır.** Tablo "yeni kayıt nereye yazılsın?" sorusunu, katalog ise
  "bu kayıt nerede?" sorusunu cevaplar. Katalog her id için kaydın gerçekten yazıldığı düğümleri
  sakladığı için tablo değişince eski kayıtları taşımak gerekmez.
- Harita ayrıca diske yazılmaz. Koordinatör üye listesini `uyeler.txt` dosyasından yükler; harita
  bu listedeki düğümler sırayla eklenerek yeniden kurulur.

Neden shard sayısı düğüm sayısına eşit değil? `id % 5` kullanılsaydı 6. düğüm katılınca ya hiç
kayıt almazdı ya da kural `id % 6` olur ve id 12 shard 2'den shard 0'a geçerdi: kayıt düğüm 3 ve
4'teyken düğüm 1 ve 2'de aranırdı.

### ADD, GET, ASK

- **ADD:** Aynı id için eşzamanlı iki ADD'den yalnızca biri geçer: katalog kontrolü ve "eklenmekte"
  işareti aynı kilit altındadır. Haritadaki `R` canlı düğüme `Kaydet` **paralel** gönderilir
  (3 sn). Başarısız olanın yerine sıradaki canlı düğüm denenir; yedekler her shard'da farklı
  düğümden başlar, böylece ölen düğümün yükü tek bir düğüme binmez. `R` onay gelmeden kataloğa
  yazılmaz ve `OK` denmez.
- **GET:** Katalogdaki kopyalar sırayla denenir, önce canlılar (her biri 1 sn). İlk cevapta durulur.
- **ASK:** Bütün canlı düğümlere **aynı anda** sorulur (2 sn). Aynı id bir kez sayılır, katalogda
  olmayanlar atılır, en iyi `k` sonuç döndürülür. Donan bir düğüm ASK'ı 2 saniyeden fazla
  bekletmez.

### Test sonuçları

Ortam: Windows 11, WSL2 ve Docker Desktop; 5 düğüm, `R=2`, `sahte-embedder`, `DEPO=disk`.

**T1:** 10.000 ADD'nin hepsi `OK`. Ölçüt: ortalama `10.000 × 2 / 5 = 4000`, her düğüm
`3200` ile `4800` arasında olmalıdır.

| Düğüm | 1 | 2 | 3 | 4 | 5 |
|---|---|---|---|---|---|
| Kayıt | 3989 | 3989 | 4008 | 4007 | 4007 |
| Ortalamadan sapma | %−0,3 | %−0,3 | %+0,2 | %+0,2 | %+0,2 |

**T2:** Düğüm 3 `kill -9` ile öldürüldükten sonra 10.000 GET'in hepsi aynı metni döndürdü,
20 ASK'ın sonuçları öncekiyle aynıydı (`RESULTS 10 4/5`).

**T3:** 6000 ADD gönderilirken düğüm 2 `kill -9` ile öldürüldü ve 4 sn sonra yeniden başlatıldı.
6000 ADD'nin hepsi `OK` aldı (yedek düğümler kullanıldı); `OK` almış 6000 id'nin hepsi GET ile
okundu.

### Bilinen eksikler

- Üye 3’ün ilk sürümündeki geçici katalog, Üye 4 tarafından kalıcı katalogla değiştirildi. T4 sonucu yukarıdadır.
- `R` kopya toplanamayan bir ADD'de yazılmış kopyalar düğümde kalır. Katalogda olmadıkları için
  hiçbir cevapta görünmezler. Ama aynı id sonra farklı bir metinle eklenirse o düğüm eski metni
  korur (düğümler idempotenttir).

### M4 (bonus) — Düğüm sayısına göre `ASK 10` süresi

Ortam: Windows 11, WSL2 ve Docker Desktop; Intel i7-13650HX (20 iş parçacığı), WSL'e ayrılan
bellek 7,6 GB. Bütün düğümler aynı bilgisayarda, ayrı konteynerlerde çalıştı. `DEPO=disk`,
`YERLESIM=shard`, `sahte-embedder`. Her düğümde eşit kayıt olsun diye `KOPYA=1` kullanıldı ve
düğüm başına 5000 kayıt yüklendi (N düğümde 5000 × N kayıt).

```bash
docker compose exec koordinator yuk ekle -n $((5000*N)) -es 4 -ilk 1
docker compose exec koordinator yuk sor -n 20 -k 10              # ısınma
docker compose exec koordinator yuk sor -n 100 -k 10 -es 1       # 3 kez
```

| Düğüm | Toplam kayıt | 1. tekrar | 2. tekrar | 3. tekrar | Ortalama |
|---|---:|---:|---:|---:|---:|
| 1 | 5.000 | 4,78 ms | 4,72 ms | 4,83 ms | **4,78 ms** |
| 3 | 15.000 | 3,99 ms | 3,66 ms | 3,54 ms | **3,73 ms** |
| 5 | 25.000 | 6,15 ms | 6,44 ms | 6,08 ms | **6,22 ms** |

Her tekrar 100 ASK'ın ortalamasıdır; bütün sorgularda bütün düğümler cevap verdi (`1/1`, `3/3`,
`5/5`).

**Yorum.** Scatter-gather'da her düğüm yalnızca kendi kayıtlarını, diğerleriyle aynı anda tarar.
Düğüm başına kayıt sayısı sabit kaldığı için süre düğüm sayısından bağımsız olmalıdır. Sorgular
sırayla gönderilseydi süre düğüm sayısıyla doğru orantılı artardı (5 düğümde ~5 kat). Ölçümde
toplam veri 5 katına çıktığı hâlde süre yalnızca ~1,3 katına çıktı; beklenti karşılandı.

Küçük farkların nedenleri:

- 5000 kaydı taramak çok kısa sürmektedir; sürenin çoğu sabit işlerden gelmektedir (sorunun
  embedder'da vektöre çevrilmesi, gRPC çağrısı, sonuçların birleştirilmesi). Bu yüzden 1 ve 3
  düğüm arasındaki fark ölçüm gürültüsü düzeyindedir.
- Koordinatör **en yavaş** düğümün cevabını beklemektedir. Düğüm sayısı arttıkça birinin gecikme
  ihtimali artar; 5 düğümdeki ~1,4 ms'lik artış bundandır. Birleştirilecek sonuç sayısı da
  (5 × 10) artmaktadır.
- Bütün düğümler aynı bilgisayarın işlemcisini ve diskini paylaştığı için gerçek çok makineli
  kümede paralellik daha iyi olacaktır.

### Ölçüm sırasında görülen: yük altında ADD hataları

Tek düğümlü disk deposu saniyede ~39 ADD yazabilmektedir; her kayıtta iki `fsync` yapılmakta ve bu
sırada düğümün kilidi tutulmaktadır. 1500 ADD ile ölçülen gecikme:

| Eşzamanlı bağlantı | Hız | Ortalama gecikme | p99 |
|---|---:|---:|---:|
| 1 | 39,0 ADD/sn | 26 ms | 80 ms |
| 4 | 39,0 ADD/sn | 102 ms | 231 ms |
| 16 | 31,0 ADD/sn | 514 ms | 2700 ms |

Bağlantı sayısı artınca hız artmamakta, istekler düğümde sıraya girmektedir. Daha uzun bir yükte
(16 bağlantı, 20.000 ADD) bekleme 3 saniyelik `Kaydet` süresini aştı ve ADD'lerin bir kısmı
`ERROR YETERSIZ_KOPYA` aldı. Bu, ödevin istediği davranıştır: `OK` almayan kayıt katalogda yoktur
ve hiçbir cevapta görünmez. Grup commit (bonus) birden fazla kaydı tek `fsync` ile yazarak bu
darboğazı azaltabilir.
