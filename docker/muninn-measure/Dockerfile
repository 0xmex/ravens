# muninn-measure: the add-on to muninn-web that measures modsets on your own server (muninn initcost -alone -limits).
# The image holds Muninn, muninn-measure-server and steamcmd; the Arma Reforger dedicated server and the mods are
# downloaded at run time into the volume (Bohemia's server is not ours to pass on). linux/amd64 only, as the server.
# Build from the repository root:
#   docker build -f docker/muninn-measure/Dockerfile -t muninn-measure .
# Setup with muninn-web: docker/muninn-measure/README.md.
#
# Debian, not Alpine: the dedicated server and steamcmd are glibc programs (steamcmd a 32-bit one), musl cannot
# run them. Base images are pinned by digest; Dependabot proposes new digests, ci.yml merges them once they build,
# and images.yml rebuilds the released image on them, and whenever Debian has updates for a package in it (the
# apt-get upgrade below takes them) or a scan finds a fixable vulnerability.

FROM --platform=$BUILDPLATFORM golang:1.27-trixie@sha256:ca6998586c00a2d9337f4ba25f3548ca39a5973b3f15e3d8353ed46fbb330fa2 AS build
WORKDIR /src/muninn
COPY muninn/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/muninn ./cmd/muninn \
 && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/muninn-measure-server ./cmd/muninn-measure-server

# steamcmd's installer, checked against its hash: curl stays in this stage, not in the image. When Valve publishes a
# new installer the build fails here; check the new file and update the hash.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS steamcmd
ARG STEAMCMD_URL=https://media.steampowered.com/client/installer/steamcmd_linux.tar.gz
ARG STEAMCMD_SHA256=cebf0046bfd08cf45da6bc094ae47aa39ebf4155e5ede41373b579b8f1071e7c
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
 && curl -fsSL -o /tmp/steamcmd.tar.gz "$STEAMCMD_URL" \
 && echo "$STEAMCMD_SHA256  /tmp/steamcmd.tar.gz" | sha256sum --check --strict \
 && mkdir -p /opt/steamcmd \
 && tar -xzf /tmp/steamcmd.tar.gz -C /opt/steamcmd --no-same-owner

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
# lib32gcc-s1: steamcmd is a 32-bit program; the server itself needs only glibc and libstdc++ (in the base image)
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends ca-certificates lib32gcc-s1 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --uid 1000 --no-create-home --home-dir /data/home --shell /usr/sbin/nologin steam \
 && mkdir -p /data \
 && chown steam:steam /data
# owned by root and read-only for steam: the server copies it into the volume, where steamcmd updates itself
COPY --from=steamcmd /opt/steamcmd /opt/steamcmd
COPY --from=build /out/muninn /out/muninn-measure-server /usr/local/bin/
USER steam
ENV MUNINN_MEASURE_DATA=/data HOME=/data/home
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["muninn-measure-server", "healthcheck"]
ENTRYPOINT ["muninn-measure-server"]
