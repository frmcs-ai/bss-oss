# camara-gateway image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/bss/camara-gateway/Dockerfile \
#     -t ghcr.io/makemytechnology/camara-gateway:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/bss/camara-gateway/ impl/bss/camara-gateway/
WORKDIR /work/impl/bss/camara-gateway
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/camara-gateway ./cmd/camara-gateway

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/camara-gateway /camara-gateway
USER 65532:65532
ENTRYPOINT ["/camara-gateway"]
CMD ["--config", "/etc/camara-gateway/config.yaml"]
