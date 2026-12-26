# Üye 4 · Laboratuvar ve birleşim notları

## Ön kontrol

- T6, en az dört fiziksel makinede T1 ve T2'nin tekrarıdır. Tek bilgisayarda dört konteyner bu şartı karşılamaz. Laboratuvar tarihi ayrıca duyurulur.
- Aynı Git sürümünü, mümkünse aynı Linux Docker imajını kullanın. Her bilgisayarda `git rev-parse --short HEAD`, `docker version` ve `docker compose version` çıktılarını kaydedin.
- Örnek IP'leri kendi yerel IPv4 adreslerinizle değiştirin. Windows'ta PowerShell içindeki `ipconfig` ile Wi-Fi/Ethernet adresini bulun. Docker veya WSL'nin iç IP'sini ilan etmeyin. Aynı yerel ağda olun. Yalnız laboratuvar ağından gereken makine ve portlara erişime izin verin.
- Her terminalde depo köküne girin. `export COMPOSE_PROJECT_NAME=labprova01` komutunu her yeni terminalde tekrarlayın. Her yeni tam denemeye farklı ad verin. Aynı denemedeki yeniden başlatmalarda adı değiştirmeyin. Diğer kümeler aynı portları veya düğüm adlarını kullanmamalı.
- `.env` içinde `DEPO=disk` ve `EMBEDDER=sahte-embedder`, `kume.conf` içinde `KOPYA=2` ve `YERLESIM=shard` olmalı. Her laboratuvar düğümü ayrı terminalde çalışır. `docker compose up` ile otomatik beş ek düğüm başlatmayın.

## Dört makineyle örnek

| Makine | Örnek IP | Görev | Dış portlar |
|---|---|---|---|
| A | 10.0.0.7 | Dil modeli ve 1 düğüm | 8081, 7101 |
| B | 10.0.0.5 | Koordinatör, istemci, 1 düğüm | 7000, 7001, 7101 |
| C | 10.0.0.12 | 1 düğüm | 7101 |
| D | 10.0.0.14 | 2 düğüm | 7101, 7102 |

A makinesinde de bir düğüm çalıştırmak dört fiziksel makinenin veri saklamaya katılmasını sağlar. Dil modeli en fazla belleği olan makinede çalışır. ASK ve ADD sahte embedder kullanır. Ayrı dil modeli yalnız ANSWER için gereklidir.

**1. A makinesinde** model sunucusunu başlatın. Bellek en az 8 GB ise önerilen seçenek `orta`. Gerçek model indirmesini laboratuvardan önce tamamlayın.

```bash
bash scripts/dil-modeli.sh orta
bash scripts/dil-modeli.sh dene
```

**2. B makinesinde** koordinatörü başlatın. İlk terminali log takibi için açık tutun.

```bash
IP=10.0.0.5 bash scripts/kume-makinesi.sh koordinator 10.0.0.7
```

**3. Düğümleri başlatın.** Her satırı belirtilen makinede ayrı terminale yazın. `COMPOSE_PROJECT_NAME` değerini aynı tutun.

```bash
# A
IP=10.0.0.7 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
# B
IP=10.0.0.5 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
# C
IP=10.0.0.12 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
# D, birinci terminal
IP=10.0.0.14 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
# D, ikinci terminal
IP=10.0.0.14 bash scripts/kume-makinesi.sh dugum 10.0.0.5 2
```

**4. B makinesinde** üçüncü terminalde üyeliği doğrulayın. Beş CANLI satırı ve TOPLAM 0 görülmeli. Sonrasında `once` deneyi 10.000 kaydı yazar, gerçek dağılımı sınar ve 20 ASK sonucunu saklar. Yazılacak adresi kontrol edin.

```bash
docker compose exec -T koordinator bash /kod/scripts/sor.sh STATS
KIP=docker bash scripts/t6.sh once 10.0.0.5:7000 prova01
```

**5. D makinesinde** yalnızca hedef test düğümünü kapatın. Örnek adres 10.0.0.14 ve sıra 2 için ad `dugum-142` olur. `docker ps` çıktısından gerçek adı teyit edin. Ekipteki başka hizmetlere sinyal göndermeyin.

```bash
docker ps --format '{{.Names}}'
docker kill -s KILL dugum-142
```

**6. B makinesinde**, düğüm hâlâ kapalıyken aynı deneme adını kullanın. Komut 4 CANLI olmasını bekler, 10.000 metni karşılaştırır ve 20 sorgunun sıralı sonuçlarını inceler. Yeniden başlatmayı bu adımın sonrasına bırakın.

```bash
KIP=docker bash scripts/t6.sh sonra 10.0.0.5:7000 prova01
```

**7. D makinesinde** `--rm` ile açıldığı için aynı ikinci düğüm komutunu yeniden çalıştırın. B'de STATS ile aynı kimliğin geri geldiğini gösterin. Test sonrasında düğümleri kendi terminallerinde Ctrl+C ile, B'deki koordinatörü aynı proje adı altında `docker compose stop koordinator` ile durdurabilirsiniz. A makinesinde `bash scripts/dil-modeli.sh durdur` kullanılır. Veriyi koruyun.

**8. Kanıt.** B'deki `sonuclar/lab-prova01/` dizinini, makine/IP dağılımını, commit kimliğini, tarih ve STATS çıktısını saklayın. Bilgisayarlar üzerinde gerçekten uygulanmadan T6'ya geçti yazmayın. T6 scripti fiziksel makine sayısını ölçmez.

## Asya ile ortak çalışma

Asya’nın 190bb56 sürümündeki 60 shard ve paralel yazma mantığı kullanılıyor. Üye 4, kalıcı katalog ile açılışta üyelerden haritayı yeniden kurma işlemini bağladı. Eski deneme yamasını tekrar uygulamayın. Düğüm ve koordinatörü birlikte derleyin. Deneyler için yeni dizin kullanın.

### Savunmada kodu izleme

1. Aynı id iki defa gelirse ne olur? `koordinator/yerlesim.go` içindeki `ayir` katalog kontrolünü ve işlemdeki id'yi işaretlemeyi aynı kilit altında yapar. İkinci istek VAR alır. Ağ çağrıları bu kilidin dışında yapılır. Hata olsa bile `defer y.birak(id)` çalışır.
2. Hangi düğümler kaydedilir? Asya'nın `Ekle` işlevi başarıyla cevap veren farklı düğümleri toplar. `koordinator/katalog.go` bu listeyi ve `shardBul(id)` sonucunu 56 baytlık kayda çevirir. Örneğin 42 ve 102 aynı shard'a düşer. Yedekleme nedeniyle konumları farklı olabilir.
3. OK hangi noktada güvenlidir? Düğümler kendi verilerini diske yazıp onayladıktan sonra koordinatör katalog kaydını yazar ve `Sync` çağırır. Başarıdan sonra id görünür. Koordinatör bu noktada ölürse istemci yanıt alamamış olsa bile kayıt kurtarılabilir.
4. Kapanma anında yarım yazı nasıl anlaşılır? `yukle` dosyanın en sonundaki eksik kaydı keser. Boyu tam ama CRC'si bozuk bir kayıt varsa açılış hata verir. Üyeler `uyeler.txt` üzerinden tekrar yüklenir. `TestKatalogAsyaYenidenAcilis` haritanın ve gerçek kopyaların aynı kaldığını kontrol eder.
5. Neden T2 ve T4 ayrı? T2 düğümü durdurur ve kopyalardan okuma ile ASK sırasını sınar. T4 koordinatörü durdurur ve katalog kurtarmasını, yinelenen ADD ile yeni ADD işlemlerini sınar.
6. M3'te neden 2.000 fsync görülür? İzleme yalnız düğüm sürecindedir. Her Kaydet için bir metin ve bir vektör eşitlemesi vardır. 1.000 × 2 = 2.000. Koordinatörün katalog eşitlemesi ayrı süreçtedir.

### Docker ile birleşik sürümü doğrulama

Ubuntu terminalinde bu sürümün kök klasörüne girin. Testler zaman damgalı ayrı dizinler oluşturur.

```bash
KIP=docker bash scripts/cokme-testi.sh
KIP=docker bash scripts/cokme-testi.sh Ek T5
KIP=docker bash scripts/m3.sh
```

İlk komutta T1 dağılım satırını ve T2, T3, T4, Yuk sonuçlarını denetleyin. M3 için Sure ve M3 sonuçlarını birlikte saklayın. Ölçüm koşuları sırasında başka test çalıştırmayın. Yeni sonuçları eski ölçümlerle karıştırmayın.

## GitHub Projects için önerilen kartlar

| Kart | Sorumlu | Kabul kanıtı |
|---|---|---|
| B2 · Katalog ve eşzamanlı ADD | Üye 4 | Yarış denetimi, tek OK, CRC ve eksik kuyruk testi |
| B1/B3 · Yerleşim ve sorgu birleşimi | Üye 3 ve Üye 4 | Gerçek kopya listesi, T1 ve T2 |
| C · Düğüm çökmesi | Üye 4 ve Üye 1 | T2/T3 raporu, OK listesi ve GET karşılaştırması |
| B2 · Koordinatör çökmesi | Üye 4 | T4, yük altında SIGKILL ve yeni ADD |
| A4 · M3 sayımı | Üye 4 | Üç ham strace özeti, ortalama, donanım ve yorum |
| C · T6 | Dört üye | Fiziksel kurulum ve canlı gösterim |
| D · Rapor ve inceleme | Dört üye | Gerçek adlar, PR incelemesi, GitHub Projects uyumu |

Kartlar bu dosyada öneri olarak yer alır. Gerçek Projects panosunda oluşturun ve durumları yapılan işe göre güncelleyin. Şablon depoya PR açmayın. Son etiketi grup sorumlusu ortak fork'un main dalında oluşturur.
