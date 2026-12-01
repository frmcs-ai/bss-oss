# obs-ai image. Zero external deps — build context is the mmt-studio-bss-oss
# repo root:
#
#   cd mmt-studio-bss-oss
#   docker build -f impl/oss/obs-ai/Dockerfile \
#     -t ghcr.io/makemytechnology/obs-ai:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY impl/oss/obs-ai/ impl/oss/obs-ai/
WORKDIR /work/impl/oss/obs-ai
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/obs-ai ./cmd/obs-ai

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/obs-ai /obs-ai
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/obs-ai"]
