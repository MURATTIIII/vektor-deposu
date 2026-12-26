# syntax=docker/dockerfile:1
#
# Kümenin imajları. docker-compose.yml bu dosyayı kullanmaktadır; elle derlemek
# gerekmemektedir. Üç aşama vardır:
#
#   derle        Go programları derlenmektedir (bütün cmd/ klasörü)
#   dugum        Depolama düğümü: temel imaj (Go, strace) + programlar
#   koordinator  Koordinatör: model imajı (embedding modeli) + programlar
#
# Temel imajlar go-baslangic reposunda tanımlıdır.

FROM ghcr.io/omu-ceng-research/sysprog-go:latest AS derle
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/tmp/go-cache \
    go build -buildvcs=false -o /out/ ./cmd/...

FROM ghcr.io/omu-ceng-research/sysprog-go:latest AS dugum
COPY --from=derle /out/ /usr/local/bin/
WORKDIR /veri
ENTRYPOINT []
CMD ["dugum"]

# Geçici Linux test kümesi. Üretim imajlarına test ikilisi eklenmez.
FROM derle AS sinama
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/tmp/go-cache \
    go test -tags sinama -buildvcs=false -c -o /out/sinama ./sinama
ENTRYPOINT []

# Embedder koordinatörün çocuk process'i olduğu ve pipe konteyner sınırını
# geçemediği için gerçek model koordinatörle aynı imajda olmalıdır.
FROM ghcr.io/omu-ceng-research/sysprog-go:model AS koordinator
COPY --from=derle /out/ /usr/local/bin/
WORKDIR /kod
ENTRYPOINT []
CMD ["koordinator", "-conf", "/kod/kume.conf"]
