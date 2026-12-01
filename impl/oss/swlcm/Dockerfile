# swlcm (Software Lifecycle Management) image. Zero external deps — build
# context is the mmt-studio-bss-oss repo root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/swlcm/Dockerfile \
#     -t ghcr.io/makemytechnology/swlcm:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/oss/swlcm/ impl/oss/swlcm/
WORKDIR /work/impl/oss/swlcm
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/swlcm ./cmd/swlcm

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/swlcm /swlcm
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/swlcm"]
