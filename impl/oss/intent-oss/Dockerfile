# intent-oss image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/intent-oss/Dockerfile \
#     -t ghcr.io/makemytechnology/intent-oss:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/intent-oss/ impl/oss/intent-oss/
WORKDIR /work/impl/oss/intent-oss
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/intent-oss ./cmd/intent-oss

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/intent-oss /intent-oss
USER 65532:65532
ENTRYPOINT ["/intent-oss"]
CMD ["--config", "/etc/intent/config.yaml"]
