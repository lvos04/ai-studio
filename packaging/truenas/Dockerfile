# Alleen de beheerlaag. De worker heeft een afzonderlijk uitvoerprofiel.
# Beide fasen gebruiken dezelfde vastgelegde Debian-basis. De server gebruikt
# C/UTF-8 en een lokale socket. Ongebruikte XML-, JIT- en LDAP-ondersteuning
# en het bouwgereedschap horen niet in het uiteindelijke image.
FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS databank
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc libc6-dev make pkg-config bison flex perl bzip2 zlib1g-dev libssl-dev liblz4-dev libzstd-dev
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
    mkdir /pakket/DEBIAN; \
    printf '%s\n' 'Package: lds-postgresql-18' 'Source: postgresql-18' 'Version: 18.7-1' \
        'Architecture: amd64' 'Maintainer: LDS Ontwikkeling <ontwikkeling@lds.invalid>' \
        'Description: PostgreSQL voor uitsluitend het lokale Studio-lab' \
        'Depends: libc6, libssl3t64, liblz4-1, libzstd1, zlib1g, tzdata' > /pakket/DEBIAN/control; \
    dpkg-deb --threads-max=1 -Zgzip -z2 --build /pakket /bouw/database.deb

FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
ARG REVISION
LABEL org.opencontainers.image.title="Leon Development Studio" \
      org.opencontainers.image.version="0.1.0" \
      org.opencontainers.image.revision=$REVISION \
      org.opencontainers.image.description="Experimentele beheerlaag, geen uitvoerder"
RUN --mount=type=bind,from=databank,source=/bouw/database.deb,target=/bouw/database.deb \
    set -eux; export DEBIAN_FRONTEND=noninteractive; apt-get update; \
    apt-get upgrade -y --no-install-recommends; \
    apt-get install -y --no-install-recommends git ca-certificates curl tini util-linux passwd /bouw/database.deb; \
    rm -rf /var/lib/apt/lists/*; \
    groupadd --gid 999 postgres; useradd --uid 999 --gid 999 --no-create-home --home-dir /data/db --shell /usr/sbin/nologin postgres; \
    groupadd --gid 16321 studio; useradd --uid 16321 --gid 16321 --no-create-home --home-dir /data/studio --shell /usr/sbin/nologin studio; \
    groupadd --gid 16322 smid; useradd --uid 16322 --gid 16322 --no-create-home --home-dir /data/smid --shell /usr/sbin/nologin smid; \
    install -d -m 0750 -o postgres -g postgres /var/run/postgresql; \
    /usr/lib/postgresql/18/bin/postgres --version | grep -Fx 'postgres (PostgreSQL) 18.7'; \
    ! command -v gosu; test ! -e /usr/lib/x86_64-linux-gnu/libxml2.so.2
ENV PATH="/usr/local/bin:/usr/lib/postgresql/18/bin:/usr/sbin:/usr/bin:/sbin:/bin" PGHOST=/var/run/postgresql
COPY --chmod=0755 lds-studio lds-kluis forgejo /usr/local/bin/
COPY --chmod=0755 beperk.sh starten.sh controle.sh /usr/local/lib/lds/
ENV LDS_DATA=/data/studio LDS_LISTEN=:8443 GOMAXPROCS=2
EXPOSE 8443
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=8s --start-period=75s --retries=3 CMD ["/usr/local/lib/lds/controle.sh"]
ENTRYPOINT ["/usr/local/lib/lds/beperk.sh"]
CMD []
