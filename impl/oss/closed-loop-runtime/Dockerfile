# closed-loop-runtime image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/closed-loop-runtime/Dockerfile \
#     -t ghcr.io/makemytechnology/closed-loop-runtime:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/oss/closed-loop-runtime/ impl/oss/closed-loop-runtime/
WORKDIR /work/impl/oss/closed-loop-runtime
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/closed-loop-runtime ./cmd/closed-loop-runtime

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/closed-loop-runtime /closed-loop-runtime
USER 65532:65532
ENTRYPOINT ["/closed-loop-runtime"]
CMD ["--config", "/etc/closed-loop-runtime/config.yaml"]
