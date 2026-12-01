# nwdaf-client image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/nwdaf-client/Dockerfile \
#     -t ghcr.io/makemytechnology/nwdaf-client:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/nwdaf-client/ impl/oss/nwdaf-client/
WORKDIR /work/impl/oss/nwdaf-client
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/nwdaf-client ./cmd/nwdaf-client

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/nwdaf-client /nwdaf-client
USER 65532:65532
ENTRYPOINT ["/nwdaf-client"]
CMD ["--config", "/etc/nwdaf-client/config.yaml"]
