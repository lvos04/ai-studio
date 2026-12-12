FROM scratch
ARG REVISION
LABEL org.opencontainers.image.title="Leon Development Studio Worker" \
      org.opencontainers.image.revision=$REVISION
COPY --chmod=0555 lds-worker /lds-worker
USER 16323:16323
ENTRYPOINT ["/lds-worker"]
