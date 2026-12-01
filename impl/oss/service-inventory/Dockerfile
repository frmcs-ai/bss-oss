# service-inventory image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/service-inventory/Dockerfile \
#     -t ghcr.io/makemytechnology/service-inventory:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/service-inventory/ impl/oss/service-inventory/
WORKDIR /work/impl/oss/service-inventory
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/service-inventory ./cmd/service-inventory

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/service-inventory /service-inventory
USER 65532:65532
ENTRYPOINT ["/service-inventory"]
CMD ["--config", "/etc/service-inventory/config.yaml"]
