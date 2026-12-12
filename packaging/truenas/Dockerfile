# Alleen de beheerlaag. De worker heeft een afzonderlijk uitvoerprofiel.
FROM docker.io/library/postgres:18.7-trixie@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328
ARG REVISION
LABEL org.opencontainers.image.title="Leon Development Studio" \
      org.opencontainers.image.version="0.1.0" \
      org.opencontainers.image.revision=$REVISION \
      org.opencontainers.image.description="Experimentele beheerlaag, geen uitvoerder"
RUN set -eux; apt-get update; \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends git ca-certificates curl tini; \
    rm -rf /var/lib/apt/lists/*; \
    groupadd --gid 16321 studio; useradd --uid 16321 --gid 16321 --no-create-home --home-dir /data/studio --shell /usr/sbin/nologin studio; \
    groupadd --gid 16322 smid; useradd --uid 16322 --gid 16322 --no-create-home --home-dir /data/smid --shell /usr/sbin/nologin smid
COPY --chmod=0755 lds-studio lds-kluis forgejo /usr/local/bin/
COPY --chmod=0755 starten.sh controle.sh /usr/local/lib/lds/
ENV LDS_DATA=/data/studio LDS_LISTEN=:8443 GOMAXPROCS=2
EXPOSE 8443
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=8s --start-period=75s --retries=3 CMD ["/usr/local/lib/lds/controle.sh"]
ENTRYPOINT ["/usr/bin/tini","--","/usr/local/lib/lds/starten.sh"]
CMD []
