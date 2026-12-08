# Security

## Reporting a vulnerability

Please report security problems privately: **Security → Report a vulnerability** on
https://github.com/ravens-arma/ravens/security (GitHub's private vulnerability reporting). Do not open a public issue
for them. We aim to answer within a week; a fix comes in a release with a note in both changelogs, and with your
name if you want.

## Supported versions

Only the newest release of each part: Muninn (`muninn-v…`, the program, the page and the images) and Huginn
(`huginn-v…`, the Workshop mod).

## What runs where, and what it can reach

| Part | Runs | Trust |
| --- | --- | --- |
| **Huginn** | inside the Arma Reforger server, as a mod | only observes: writes log lines, reads its own `huginn.json`, no files besides it, no connections of its own (clients send it numbers over the game's own replication (frame times, ping); ; the server checks their ranges and rate before it logs them) |
| **Muninn page** | in your browser | your logs are read in the browser and never sent anywhere; the page loads only its own files (content security policy) |
| **muninn** (program) | on your computer | reads logs and mod folders you give it; `initcost` starts the dedicated server with the mods you name |
| **muninn-web** (image) | on your server, may face the internet | serves the page and a copy of the community data; the copy comes from GitHub, checked against GitHub's hashes |
| **muninn-measure** (image) | on your server, behind muninn-web only | downloads the dedicated server and Workshop mods and starts the server with them: **it runs code nobody has reviewed** |

The images are built and signed on GitHub (`gh attestation verify`, see the READMEs in `docker/`), with an SBOM.

## Staying current

- **Daily check** (`.github/workflows/images.yml`): the published images are rebuilt from the newest release when
  Debian has an update for a package in muninn-measure, or when Trivy finds a vulnerability with a fix (HIGH or
  CRITICAL) in either image. `:<version>` and `:latest` move to the new build; `:<version>-<date>` keeps each one.
- **Base images** are pinned by digest. Dependabot proposes new digests daily; once both images build and start,
  the change is merged and the images are rebuilt at once. A new Go or Debian *version* stays a pull request to
  review, and so do updates of the GitHub Actions, which are pinned by commit.
- **Go**: everything is built with the newest Go release. govulncheck runs on every change and daily on the newest
  release; a finding in Muninn's own code opens an issue, as its fix needs a release.

## How the containers are fenced in

- **muninn-web** answers with a content security policy (own scripts and the WebAssembly build only, no inline code,
  no framing), HSTS over HTTPS, and timeouts and size limits on requests. It serves only the data files (JSON) from a
  copy of the community data, and a copy from another instance (used only when GitHub is down) is shown as not
  verified, holds nothing but those files and is bounded in size. Its `/measure/` path forwards only muninn-measure's
  four endpoints and turns their answers into sandboxed JSON, so even a compromised muninn-measure cannot put a page
  or a script on the page's origin.
- **muninn-measure** wants a password (at least 16 characters) on every endpoint; a wrong one waits a second, one at
  a time. The password is never in the environment of the processes that load the mods. Measurements run one at a
  time; old ones are pruned.
- Both run (`compose.yml`) with a read-only root filesystem, every Linux capability dropped, `no-new-privileges`,
  as a user without rights, and with limits on processes and memory. muninn-measure has no port of its own.

## What is left to you

- **Egress of muninn-measure.** It needs the internet for steamcmd and the mods, but nothing on your own network.
  Block its way into private address ranges: `docker/muninn-measure/README.md` has the firewall rules.
- **HTTPS** when the page faces the internet: the measuring password travels with each request.
- **Updates.** Pull new images and keep the host's kernel and container runtime current: a container is only as
  strong as both.

The one risk the design cannot take away: muninn-measure starts the game server with mods nobody has reviewed. The
game's scripts run in its own sandbox; below it are the container's limits above. A way out would need a hole in the
kernel or the container runtime.

## Checked

9 December 2026, both containers attacked with the source at hand, as an outsider and as a malicious mod inside the
measuring container: path traversal on every path and through the proxy, request smuggling, header injection, paths
and methods the proxy should not pass, access without and with wrong passwords, password guessing speed, a fork bomb,
writes to the image, capabilities, the network reach of the measuring container. **One finding**, fixed before any
release: the measuring password was in the environment the mod code inherits (`/proc/self/environ`). The rest held.
The network reach is documented above (egress).
