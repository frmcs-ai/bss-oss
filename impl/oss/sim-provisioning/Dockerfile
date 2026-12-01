# sim-provisioning image. Zero external deps — build context is this
# service's own directory:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/sim-provisioning/Dockerfile \
#     -t ghcr.io/makemytechnology/sim-provisioning:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/oss/sim-provisioning/ impl/oss/sim-provisioning/
WORKDIR /work/impl/oss/sim-provisioning
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/sim-provisioning ./cmd/sim-provisioning

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/sim-provisioning /sim-provisioning
USER 65532:65532
ENTRYPOINT ["/sim-provisioning"]
