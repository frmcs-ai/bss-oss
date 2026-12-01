# provisioning-gateway image.
#
# The module consumes codecs from the 5G core studio via a local
# replace, so the build context must be the PARENT directory holding
# both repos side by side:
#
#   cd ~/work
#   docker build -f mmt-studio-bss-oss/impl/oss/provisioning-gateway/Dockerfile \
#     -t ghcr.io/makemytechnology/provisioning-gateway:dev .
FROM golang:1.25 AS build
WORKDIR /work
COPY mmt-studio-5g6g-ha/ mmt-studio-5g6g-ha/
# go.mod: replace impl/common => ../../common — the module depends on the
# shared common package, so it must be in the context (other service
# Dockerfiles copy it too).
COPY mmt-studio-bss-oss/impl/common/ mmt-studio-bss-oss/impl/common/
COPY mmt-studio-bss-oss/impl/oss/provisioning-gateway/ mmt-studio-bss-oss/impl/oss/provisioning-gateway/
WORKDIR /work/mmt-studio-bss-oss/impl/oss/provisioning-gateway
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o /out/provisioning-gateway ./cmd/provisioning-gateway

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/provisioning-gateway /provisioning-gateway
USER 65532:65532
ENTRYPOINT ["/provisioning-gateway"]
CMD ["--config", "/etc/pgw/config.yaml"]
