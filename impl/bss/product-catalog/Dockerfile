# product-catalog image. The module depends only on impl/common, so the build
# context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/bss/product-catalog/Dockerfile \
#     -t ghcr.io/makemytechnology/product-catalog:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/bss/product-catalog/ impl/bss/product-catalog/
WORKDIR /work/impl/bss/product-catalog
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/product-catalog ./cmd/product-catalog

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/product-catalog /product-catalog
USER 65532:65532
ENTRYPOINT ["/product-catalog"]
CMD ["--config", "/etc/product-catalog/config.yaml"]
