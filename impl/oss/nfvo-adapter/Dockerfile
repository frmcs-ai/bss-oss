# nfvo-adapter image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/nfvo-adapter/Dockerfile \
#     -t ghcr.io/makemytechnology/nfvo-adapter:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/nfvo-adapter/ impl/oss/nfvo-adapter/
WORKDIR /work/impl/oss/nfvo-adapter
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/nfvo-adapter ./cmd/nfvo-adapter

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/nfvo-adapter /nfvo-adapter
USER 65532:65532
ENTRYPOINT ["/nfvo-adapter"]
CMD ["--config", "/etc/nfvo/config.yaml"]
