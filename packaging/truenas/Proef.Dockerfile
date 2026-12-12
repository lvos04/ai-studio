# Alleen de eenmalige, door LDS samengestelde controle. Geen hostdaemon of socket.
FROM docker.io/library/busybox:1.37.0@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
ARG REVISION
LABEL org.opencontainers.image.title="LDS Forgejo-proefworker" \
      org.opencontainers.image.revision="$REVISION"
COPY --chmod=0555 lds-proefworker /lds-proefworker
COPY --chmod=0555 forgejo-runner /usr/local/bin/forgejo-runner
ENV HOME=/werk TMPDIR=/werk GOMAXPROCS=1 LDS_ISOLATED_CI=1
USER 16323:16323
ENTRYPOINT ["/lds-proefworker"]
