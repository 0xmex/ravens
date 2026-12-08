# muninn-web: the Muninn web page and a copy of the community data, served by muninn-web-server.
# Build from the repository root after tools/build-web.sh (the release workflow does both), so the image carries
# exactly the page and muninn.wasm of the release:
#   tools/build-web.sh && docker build -f docker/muninn-web/Dockerfile -t muninn-web .
# Settings (environment): see docker/muninn-web/README.md.

# Base images are pinned by digest; Dependabot proposes new digests; once they build, ci.yml merges them and images.yml rebuilds the released image.
FROM --platform=$BUILDPLATFORM golang:1.27-trixie@sha256:ca6998586c00a2d9337f4ba25f3548ca39a5973b3f15e3d8353ed46fbb330fa2 AS build
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /src/muninn
COPY muninn/ ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" \
      -o /out/muninn-web-server ./cmd/muninn-web-server \
 && mkdir -p /out/data

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/muninn-web-server /muninn-web-server
COPY --from=build --chown=65532:65532 /out/data /var/lib/muninn-web
COPY dist/site /srv/site
USER 65532:65532
VOLUME /var/lib/muninn-web
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/muninn-web-server", "healthcheck"]
ENTRYPOINT ["/muninn-web-server"]
