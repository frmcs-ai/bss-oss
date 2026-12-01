# records image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/bss/records/Dockerfile \
#     -t ghcr.io/makemytechnology/records:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/bss/records/ impl/bss/records/
WORKDIR /work/impl/bss/records
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/records ./cmd/records

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/records /records
USER 65532:65532
ENTRYPOINT ["/records"]
CMD ["--config", "/etc/records/config.yaml"]
