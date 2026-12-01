# mns-northbound image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/mns-northbound/Dockerfile \
#     -t ghcr.io/makemytechnology/mns-northbound:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/mns-northbound/ impl/oss/mns-northbound/
WORKDIR /work/impl/oss/mns-northbound
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/mns-northbound ./cmd/mns-northbound

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mns-northbound /mns-northbound
USER 65532:65532
ENTRYPOINT ["/mns-northbound"]
CMD ["--config", "/etc/mns/config.yaml"]
