# Dağıtık Vektör Deposu — Şablon

Sistem Programlama 2026–2027 dönem ödevinin şablon reposudur. Ödevin bütün
ayrıntıları (mimari, görevler, testler, puanlama, takvim) ödev metninde
anlatılmaktadır. Bu dosyada yalnızca şablonun nasıl çalıştırıldığı yer almaktadır.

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
derlemesi için Linux'a özgü `Pdeathsig` ayarı çıkarıldı. Teslim
yapılandırmasındaki Linux ve kalıcı katalog ile T5 doğrulaması bekliyor.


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

- Katalog şimdilik bellektedir (`BellekKatalog`); kalıcı `katalog.log` ve koordinatör kurtarması
  Üye 4 tarafından eklenecektir. O zamana kadar T4 geçmez.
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
