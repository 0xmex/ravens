# muninn-web

Muninn's web page and a copy of the community data on your own server, in one small image
(`ghcr.io/ravens-arma/muninn-web`, about 14 MB, no shell, runs as an unprivileged user). The page is the same as
https://ravens-arma.github.io/ravens/ of the same Muninn release: the image is built and signed by the release
workflow from the same files. Logs are analysed in the browser, exactly as on GitHub; nothing is uploaded to the
container either.

```sh
docker compose -f compose.yml up -d     # then open http://<server>:8080/
```

## What it serves

| Path | What |
|---|---|
| `/` | the Muninn page |
| `/ravens-data/` | the copy of the community data, laid out like https://ravens-arma.github.io/ravens-data/ (table page, `data/index.json`, `data/mods/…`) plus `state.json` |
| `/muninn-web.json` | where the page finds its data, with commit, date and source of the copy |
| `/healthz` | `ok` while the server runs (the image's health check calls `/muninn-web-server healthcheck`) |

## The community data

[ravens-arma/ravens-data](https://github.com/ravens-arma/ravens-data) on GitHub is the single source of truth. The
container fetches it at start and then every 6 hours after the last successful fetch; a failed fetch is retried
every 30 minutes. It asks GitHub for the newest commit and downloads only the files that changed, each checked
against the hash GitHub lists for it. The copy is kept in the volume: if GitHub cannot be reached at start, the last
copy is served.

Every instance is a mirror for others: `RAVENS_DATA_SOURCE` names another instance's `/ravens-data/`. It is used
**only when GitHub cannot be reached**, and only when its copy is newer than the own one. Such a copy is marked as
not verified: the page shows a yellow note with its source and date, and the next fetch from GitHub replaces it.
The page also warns when the copy was not fetched for more than 7 days. Measurements are always submitted to
ravens-data on GitHub, never to an instance.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `MUNINN_WEB_ADDR` | `:8080` | address and port to listen on |
| `RAVENS_DATA_INTERVAL` | `6h` | time between fetches after a successful one (at least `1m`) |
| `RAVENS_DATA_RETRY` | `30m` | time before the next try after a failed one |
| `RAVENS_DATA_SOURCE` | none | another instance's `/ravens-data/`, used only when GitHub cannot be reached |
| `MUNINN_WEB_TLS_CERT`, `MUNINN_WEB_TLS_KEY` | none | certificate and key (PEM) for HTTPS; reloaded when the files change |
| `MUNINN_WEB_DATA` | `/var/lib/muninn-web` | folder of the copy (the volume) |

## Behind a reverse proxy

Nothing to set: the page uses relative paths only, so it also works under a sub-path such as
`https://example.org/muninn/`. Forward the path with its trailing slash, for example with nginx:

```nginx
location /muninn/ { proxy_pass http://127.0.0.1:8080/; }
```

## HTTPS

Either let a reverse proxy do it (Caddy, Traefik, nginx with certbot), or give the container a certificate:

```yaml
    environment:
      MUNINN_WEB_TLS_CERT: /certs/fullchain.pem
      MUNINN_WEB_TLS_KEY: /certs/privkey.pem
    volumes:
      - /etc/letsencrypt/live/muninn.example.org:/certs:ro
```

A renewed certificate is picked up within a minute, without a restart. With Let's Encrypt the files under `live/`
are links into `archive/`: mount `/etc/letsencrypt` as a whole and point the variables at
`/etc/letsencrypt/live/<name>/…` if the links do not resolve.

Let's Encrypt with no extra setup: put Caddy in front, which gets and renews the certificate by itself.

```yaml
services:
  muninn-web:
    image: ghcr.io/ravens-arma/muninn-web:latest
    restart: unless-stopped
    volumes:
      - muninn-web-data:/var/lib/muninn-web
  caddy:
    image: caddy:2
    restart: unless-stopped
    ports: ["80:80", "443:443"]
    command: caddy reverse-proxy --from muninn.example.org --to muninn-web:8080
    volumes:
      - caddy-data:/data
volumes:
  muninn-web-data:
  caddy-data:
```

The name (`muninn.example.org`) must point to the server, and ports 80 and 443 must be reachable from the internet.

## Check the image

The release workflow signs the image like every release file:

```sh
gh attestation verify oci://ghcr.io/ravens-arma/muninn-web:<version> --repo ravens-arma/ravens
```

## Build it yourself

From the repository root: `tools/build-web.sh && docker build -f docker/muninn-web/Dockerfile -t muninn-web .`
