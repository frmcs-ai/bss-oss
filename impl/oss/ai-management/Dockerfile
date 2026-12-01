# ai-management image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/ai-management/Dockerfile \
#     -t ghcr.io/makemytechnology/ai-management:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/ai-management/ impl/oss/ai-management/
WORKDIR /work/impl/oss/ai-management
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/ai-management ./cmd/ai-management

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ai-management /ai-management
USER 65532:65532
ENTRYPOINT ["/ai-management"]
CMD ["--config", "/etc/ai-management/config.yaml"]
