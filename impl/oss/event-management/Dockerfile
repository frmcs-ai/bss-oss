# event-management image. The module depends only on impl/common, so
# the build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/event-management/Dockerfile \
#     -t ghcr.io/makemytechnology/event-management:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/event-management/ impl/oss/event-management/
WORKDIR /work/impl/oss/event-management
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/event-management ./cmd/event-management

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/event-management /event-management
USER 65532:65532
ENTRYPOINT ["/event-management"]
CMD ["--config", "/etc/event-management/config.yaml"]
