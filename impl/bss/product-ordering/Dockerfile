# product-ordering image. The module depends only on impl/common, so the build
# context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/bss/product-ordering/Dockerfile \
#     -t ghcr.io/makemytechnology/product-ordering:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/bss/product-ordering/ impl/bss/product-ordering/
WORKDIR /work/impl/bss/product-ordering
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/product-ordering ./cmd/product-ordering

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/product-ordering /product-ordering
USER 65532:65532
ENTRYPOINT ["/product-ordering"]
CMD ["--config", "/etc/product-ordering/config.yaml"]
