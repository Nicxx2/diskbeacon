FROM --platform=$BUILDPLATFORM golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 AS build
WORKDIR /src
COPY go.mod go.sum ./
# Optional for builders behind a trusted TLS proxy. Never install this
# build-only bundle in the builder or the final image.
RUN --mount=type=secret,id=ca \
    if [ -f /run/secrets/ca ]; then export SSL_CERT_FILE=/run/secrets/ca; fi && \
    go mod download && go mod verify
# .dockerignore allowlists the source, Go metadata and attribution only.
COPY . ./
ARG TARGETARCH
# Seed a fresh named volume with an owner-only state directory. Existing
# bind mounts keep their own owner and mode.
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/diskbeacon ./cmd/diskbeacon && \
    mkdir -m 0755 /out/volume /out/pairing && mkdir -m 0700 /out/volume/state /out/pairing/private && \
    touch /out/volume/state/.keep /out/pairing/private/.keep

FROM scratch
LABEL org.opencontainers.image.licenses="Apache-2.0"
ENV DISKBEACON_CONTAINER=1
COPY --from=build --chown=65532:65532 /out/volume/ /data/
COPY --from=build --chown=65532:65532 /out/pairing/ /pairing/
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/diskbeacon /diskbeacon
COPY --chmod=0444 THIRD_PARTY_NOTICES.txt /THIRD_PARTY_NOTICES.txt
COPY --chmod=0444 LICENSE /LICENSE
USER 65532:65532
EXPOSE 8787
HEALTHCHECK --interval=30s --timeout=4s --retries=3 CMD ["/diskbeacon","-health"]
ENTRYPOINT ["/diskbeacon"]
CMD ["-config","/config.json","-listen","0.0.0.0:8787","-data","/data"]
