# charging-mediation image. The module depends only on impl/common, so the
# build context is this repo's root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/bss/charging-mediation/Dockerfile \
#     -t ghcr.io/makemytechnology/charging-mediation:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/common/ impl/common/
COPY impl/bss/charging-mediation/ impl/bss/charging-mediation/
WORKDIR /work/impl/bss/charging-mediation
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/charging-mediation ./cmd/charging-mediation

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/charging-mediation /charging-mediation
USER 65532:65532
ENTRYPOINT ["/charging-mediation"]
CMD ["--config", "/etc/charging-mediation/config.yaml"]
