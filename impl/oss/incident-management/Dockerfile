# incident-management image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/incident-management/Dockerfile \
#     -t ghcr.io/makemytechnology/incident-management:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/incident-management/ impl/oss/incident-management/
WORKDIR /work/impl/oss/incident-management
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/incident-management ./cmd/incident-management

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/incident-management /incident-management
USER 65532:65532
ENTRYPOINT ["/incident-management"]
CMD ["--config", "/etc/incident-management/config.yaml"]
