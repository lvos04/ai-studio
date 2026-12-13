# Beheerlaag op Alpine. Eén afgeschermde bouw van PostgreSQL.
# De tijdelijke ondertekeningssleutel blijft in het geheugen van de bouwstap.
FROM docker.io/library/alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc AS databank
RUN apk add --no-cache gcc musl-dev linux-headers make pkgconf bison flex perl bzip2 openssl-dev lz4-dev zstd-dev zlib-dev tzdata openssl coreutils
COPY postgresql-18.7.tar.bz2 /bouw/
WORKDIR /bouw
RUN --network=none set -eux; \
    echo '441dfae4280cae3e0425e5f876f80559fb0731c140f1aae22b3e5a54d0411bfd  postgresql-18.7.tar.bz2' | sha256sum --strict -c -; \
    tar -xf postgresql-18.7.tar.bz2; cd postgresql-18.7; \
    ./configure --prefix=/usr/lib/postgresql/18 --without-icu --without-readline \
      --with-ssl=openssl --with-lz4 --with-zstd --with-system-tzdata=/usr/share/zoneinfo; \
    nice -n 10 make -s -j2; make -s DESTDIR=/pakket install-strip; \
    for onderdeel in pg_trgm unaccent pgcrypto; do \
      nice -n 10 make -s -j2 -C "contrib/$onderdeel"; make -s -C "contrib/$onderdeel" DESTDIR=/pakket install; \
    done; \
    install -D -m 0644 COPYRIGHT /pakket/usr/share/doc/lds-postgresql-18/copyright; \
    mkdir -p /bouw/vertrouwd
RUN --mount=type=tmpfs,target=/sleutel --network=none set -eu; \
    openssl genrsa -out /sleutel/lds.rsa 2048; \
    openssl rsa -in /sleutel/lds.rsa -pubout -out /bouw/vertrouwd/lds.rsa.pub; \
    apk mkpkg --sign-key /sleutel/lds.rsa --files /pakket --info name:lds-postgresql-18 --info version:18.7-r1 \
      --info arch:x86_64 --info license:PostgreSQL --info description:'Database voor de lokale proef' --output /bouw/database.apk; \
    apk --keys-dir /bouw/vertrouwd verify /bouw/database.apk

FROM docker.io/library/alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc AS beheer
ARG REVISION
LABEL org.opencontainers.image.title="Leon Development Studio" \
      org.opencontainers.image.version="0.1.0" \
      org.opencontainers.image.revision=$REVISION \
      org.opencontainers.image.description="Experimentele beheerlaag, geen uitvoerder"
RUN apk upgrade --no-cache && apk add --no-cache git bash curl ca-certificates setpriv tini coreutils libssl3 libcrypto3 lz4-libs zstd-libs zlib tzdata
RUN --network=none --mount=type=bind,from=databank,source=/bouw,target=/bouw \
    set -eux; apk --no-network --repositories-file /dev/null --keys-dir /bouw/vertrouwd add /bouw/database.apk; \
    apk info -e lds-postgresql-18; which setpriv; which tini; \
    grep -Fx 'ping:x:999:' /etc/group; \
    bestanden="$(find /usr /bin /sbin -group ping -print)"; test -z "$bestanden"; \
    delgroup ping; addgroup -S -g 16324 ping; \
    addgroup -S -g 999 postgres; adduser -S -D -H -u 999 -G postgres -h /data/db -s /sbin/nologin postgres; \
    addgroup -S -g 568 apps; adduser -S -D -H -u 568 -G apps -h /appdata/lds/studio -s /sbin/nologin apps; \
    install -d -m 0700 -o apps -g apps /appdata; \
    addgroup -S -g 16321 studio; adduser -S -D -H -u 16321 -G studio -h /data/studio -s /sbin/nologin studio; \
    addgroup -S -g 16322 smid; adduser -S -D -H -u 16322 -G smid -h /data/smid -s /sbin/nologin smid; \
    install -d -m 0750 -o postgres -g postgres /var/run/postgresql; \
    setpriv --reuid=studio --regid=studio --clear-groups -- id -u; \
    /usr/lib/postgresql/18/bin/postgres --version | grep -Fx 'postgres (PostgreSQL) 18.7'; \
    ! command -v gosu; test ! -e /usr/lib/libxml2.so.2; test ! -e /usr/lib/libxml2.so.16; \
    test -x /bin/setpriv; test -x /sbin/tini
ENV PATH="/usr/local/bin:/usr/lib/postgresql/18/bin:/usr/sbin:/usr/bin:/sbin:/bin" PGHOST=/var/run/postgresql
COPY --chmod=0755 lds-studio lds-kluis forgejo /usr/local/bin/
COPY --chmod=0644 icon.svg /usr/share/ai-studio/icon.svg
LABEL nl.peil.icon="/usr/share/ai-studio/icon.svg"
COPY --chmod=0755 beperk.sh starten.sh controle.sh /usr/local/lib/lds/
ENV LDS_DATA=/data/studio LDS_LISTEN=:8443 GOMAXPROCS=2
EXPOSE 8443
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=8s --start-period=75s --retries=3 CMD ["/usr/local/lib/lds/controle.sh"]
ENTRYPOINT ["/usr/local/lib/lds/beperk.sh"]
CMD []

# Het standaarddoel voor nieuwe installaties. Het oude /data-profiel wordt
# door het oorspronkelijke bouwcommando expliciet als doel gekozen.
FROM beheer AS wizard
ENV LDS_DATA=/appdata/lds/studio
USER 568:568
