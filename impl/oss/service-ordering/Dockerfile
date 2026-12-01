# service-ordering image. The module depends only on impl/common, so
# the build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/service-ordering/Dockerfile \
#     -t ghcr.io/makemytechnology/service-ordering:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/service-ordering/ impl/oss/service-ordering/
WORKDIR /work/impl/oss/service-ordering
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/service-ordering ./cmd/service-ordering

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/service-ordering /service-ordering
USER 65532:65532
ENTRYPOINT ["/service-ordering"]
CMD ["--config", "/etc/service-ordering/config.yaml"]
