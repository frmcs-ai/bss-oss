# mda-adapter image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/mda-adapter/Dockerfile \
#     -t ghcr.io/makemytechnology/mda-adapter:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/mda-adapter/ impl/oss/mda-adapter/
WORKDIR /work/impl/oss/mda-adapter
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/mda-adapter ./cmd/mda-adapter

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mda-adapter /mda-adapter
USER 65532:65532
ENTRYPOINT ["/mda-adapter"]
CMD ["--config", "/etc/mda-adapter/config.yaml"]
