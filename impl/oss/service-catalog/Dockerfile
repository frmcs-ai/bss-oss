# service-catalog image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/service-catalog/Dockerfile \
#     -t ghcr.io/makemytechnology/service-catalog:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/service-catalog/ impl/oss/service-catalog/
WORKDIR /work/impl/oss/service-catalog
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/service-catalog ./cmd/service-catalog

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/service-catalog /service-catalog
USER 65532:65532
ENTRYPOINT ["/service-catalog"]
CMD ["--config", "/etc/service-catalog/config.yaml"]
