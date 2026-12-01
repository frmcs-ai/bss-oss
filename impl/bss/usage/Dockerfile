# usage image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/bss/usage/Dockerfile \
#     -t ghcr.io/makemytechnology/usage:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/bss/usage/ impl/bss/usage/
WORKDIR /work/impl/bss/usage
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/usage ./cmd/usage

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/usage /usage
USER 65532:65532
ENTRYPOINT ["/usage"]
CMD ["--config", "/etc/usage/config.yaml"]
