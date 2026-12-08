# muninn-measure

The add-on to [muninn-web](../muninn-web/README.md) that measures modsets on your own server: drop a server's
`config.json` on Muninn's page, enter the password, and the page shows the progress with the time left and then the
result. It runs `muninn initcost -alone -limits -skip-known` (each mod with what it needs, against the game without
mods; mods the community data already holds are skipped), the same measurement the community data takes.

It only runs next to muninn-web: muninn-web forwards `/measure/` to it, so the page talks to its own address only
and muninn-measure needs no port of its own.

```sh
cd docker/muninn-measure
echo 'MUNINN_MEASURE_TOKEN=<a long password>' > .env
docker compose up -d
```

## Settings

muninn-measure:

| Variable | Default | |
|---|---|---|
| `MUNINN_MEASURE_TOKEN` | (required) | the password for starting and cancelling, at least 12 characters |
| `MUNINN_MEASURE_DATA` | `/data` | the volume: the dedicated server, the downloaded mods, each measurement, the newest result |
| `MUNINN_MEASURE_UPDATE` | | `0`: do not update the server with steamcmd before a measurement (a server mounted at `/data/server`) |
| `MUNINN_MEASURE_ADDR` | `:8080` | |

muninn-web: `MUNINN_MEASURE=http://muninn-measure:8080` connects the add-on; without it the page shows
"Measure on this server" greyed out.

## What to know

- **Cost.** A measurement starts the dedicated server once per mod, plus the probes of the script limits: about a
  minute per mod, more for heavy ones. The first one downloads the server (about 4 GB) and the mods. Run it outside
  play time when it shares a machine with the live server; `cpus` and `mem_limit` in `compose.yml` limit it. The
  test starts use UDP port 2301 inside the container, nothing is published.
- **The password** is sent with each start, as `Authorization: Bearer`. Behind plain HTTP anyone on the way can read
  it: put muninn-web behind HTTPS (see its README) when the page is reachable from the internet. Wrong passwords
  wait a second each.
- **The result** stays on your server (`/data/last/initcost.json`, each measurement in `/data/runs/`). The page
  offers it as a download and a filled-in issue for the [community data](https://github.com/ravens-arma/ravens-data):
  submitting goes through your own browser and GitHub account, only there; the container holds no GitHub token.
- **One at a time.** A second start while one runs is refused.

## Keeping it fenced in

muninn-measure downloads and compiles untrusted Workshop mod code. The images already run with a read-only root
filesystem, every Linux capability dropped, no new privileges, and limits on processes and memory (`compose.yml`),
and the token is never put in the environment the mod code's process inherits. Two things are left to you:

- **Egress.** The container needs the internet for steamcmd and the mods, but nothing on your own network. On a
  machine that also runs the game server or other services, block its way into your LAN. With the `measure` network
  from `compose.yml` (its subnet shown by `docker network inspect <project>_measure`), for example:

  ```sh
  # the measure network's subnet, e.g. 172.20.0.0/16
  NET=$(docker network inspect <project>_measure -f '{{(index .IPAM.Config 0).Subnet}}')
  # drop everything into private ranges ...
  iptables -I DOCKER-USER -s "$NET" -d 10.0.0.0/8     -j DROP
  iptables -I DOCKER-USER -s "$NET" -d 172.16.0.0/12  -j DROP
  iptables -I DOCKER-USER -s "$NET" -d 192.168.0.0/16 -j DROP
  # ... but its own network (Docker's networks are in 172.16.0.0/12: without this line muninn-web no longer reaches
  # muninn-measure); -I puts it first
  iptables -I DOCKER-USER -s "$NET" -d "$NET" -j RETURN
  ```

  The rules are lost at a reboot: put them where your system keeps its firewall (iptables-persistent, a systemd
  unit). The internet stays reachable for steamcmd and the Workshop.

- **Reach.** Give muninn-measure no published port (the `compose.yml` does not): the page reaches it only through
  muninn-web. Keep the token long and secret; put muninn-web behind HTTPS when the page faces the internet.

## Checking the image

```sh
gh attestation verify oci://ghcr.io/ravens-arma/muninn-measure:latest --repo ravens-arma/ravens
```
