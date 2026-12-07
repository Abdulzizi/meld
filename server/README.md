# Meld server stack

Everything Meld talks to runs on one machine inside your own tailnet. No public
ports, no domains, no paid services. This directory holds the compose stack
(Tuwunel homeserver + Caddy reverse proxy), the configuration templates, and the
guide below.

Meld is a personal, single-user messenger. Treat this stack the same way: one
human, one set of accounts. Do not open it to other people and do not turn on
federation.

## What runs

| Service | Image | Role |
| --- | --- | --- |
| `tuwunel` | `ghcr.io/matrix-construct/tuwunel:v2.1.0` | Matrix homeserver. Listens on 6167 inside the compose network only. |
| `caddy` | `caddy:2.11.9` | Reverse proxy on `127.0.0.1:8080`, forwarding `/_matrix/*`, `/_tuwunel/*` and `/.well-known/matrix/*` to Tuwunel. |

`tailscale serve` terminates TLS in front of Caddy, so nothing is published on a
non-loopback interface. Federation is off, so no `/.well-known/matrix/server` is
needed and no one outside the tailnet can reach the homeserver.

## Prerequisites

- Docker (or OrbStack / Docker Desktop) running locally.
- Tailscale installed, logged in, and **HTTPS certificates enabled** for your
  tailnet in the Tailscale admin console (DNS page). Without this, `tailscale
  serve` cannot issue a certificate and clients will fail TLS validation.

## 1. Configure

```sh
cd server
cp .env.example .env
```

Fill in the three values:

**`SERVER_NAME`** is the Matrix server name. It is stored in every user ID and
room ID (`@you:server_name`) and **cannot be changed after the first boot** — a
different value means a brand new, empty server. Pick a stable name that does
not depend on the machine's hostname, so you can move the stack to another
machine later without breaking every account:

```text
meld.<your-tailnet-name>.ts.net
```

Federation is disabled, so this name never has to resolve in public DNS. It is
just an identifier.

**`PUBLIC_URL`** is the address clients actually connect to: the machine's real
MagicDNS name plus the HTTPS port you will expose with `tailscale serve`.

```sh
tailscale status --json | grep -m1 DNSName
```

Take that hostname (strip the trailing dot) and write:

```text
https://<machine>.<your-tailnet>.ts.net:8443
```

This is not the same value as `SERVER_NAME`, and that is fine. `PUBLIC_URL` is
what Tuwunel advertises through `/.well-known/matrix/client`.

**`REGISTRATION_TOKEN`** gates account creation. Generate one:

```sh
openssl rand -hex 32
```

Paste the output. Keep the `.env` file private; it is gitignored.

## 2. Start the stack

```sh
docker compose up -d
```

The first boot initializes the RocksDB database and can take a minute or two.
Watch it come up:

```sh
docker compose ps
docker compose logs -f tuwunel
```

Wait until `tuwunel` reports `healthy`. The image ships its own healthcheck
(`tuwunel --health-check`); Caddy will not start before that passes.

`tuwunel` is deliberately given a 30 minute stop grace period. Database
migrations and compaction must never be killed with SIGKILL. Never use
`docker compose down -t 0`, `docker kill`, or a forced restart.

## 3. Expose it over HTTPS on the tailnet

```sh
tailscale serve --bg --https=8443 http://127.0.0.1:8080
```

`--https=8443` is used instead of 443 so Meld never collides with another
`tailscale serve` configuration on the same machine (heading to a photo app,
a dashboard, and so on). Any free HTTPS port works; if you change it, change
`PUBLIC_URL` to match.

Check the chain end to end:

```sh
curl -s https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/versions
curl -s https://<machine>.<your-tailnet>.ts.net:8443/_tuwunel/server_version
curl -s https://<machine>.<your-tailnet>.ts.net:8443/.well-known/matrix/client
```

All three should return JSON. If the first one works, serve, TLS, Caddy and
Tuwunel are all wired correctly.

## 4. Create your account

Registration is enabled but requires the token from `.env`. Matrix user
registration is a two step flow: the first request returns `401` with the
supported flows and a `session` id, then you repeat the request with an `auth`
object proving you own the token.

Step one:

```sh
curl -s -X POST "https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/v3/register" \
  -H 'Content-Type: application/json' \
  -d '{"username":"you","password":"<a-long-password>"}'
```

The response contains `flows` with `m.login.registration_token` and a `session`
value. Step two repeats the request with `auth`:

```sh
curl -s -X POST "https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/v3/register" \
  -H 'Content-Type: application/json' \
  -d '{"username":"you","password":"<a-long-password>","auth":{"type":"m.login.registration_token","token":"<REGISTRATION_TOKEN>","session":"<session-from-step-one>"}}'
```

Success returns a `user_id` and an `access_token`. The **first** user to register
is automatically made a server admin.

Generate a strong password rather than inventing one, and store it in
`server/.env` as `MELD_ADMIN_PASSWORD` so you have it when you need to log in
again:

```sh
openssl rand -base64 18
```

Then confirm login works:

```sh
curl -s -X POST "https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/v3/login" \
  -H 'Content-Type: application/json' \
  -d '{"type":"m.login.password","identifier":{"type":"m.id.user","user":"you"},"password":"<password>"}'
```

If you ever need to create further users, that is the same two step flow with
the same token; keep registration disabled in spirit by simply not sharing the
token.

## 5. Log in with Element X

Install Element X (iOS or Android/desktop clients work too) and sign in with a
password, not SSO:

- Homeserver: `https://<machine>.<your-tailnet>.ts.net:8443`
- Username: `you` (the localpart you registered)
- Password: the value in `MELD_ADMIN_PASSWORD` in `server/.env`

The phone must be on the same tailnet (Tailscale app logged into the same
account). Element X uses Matrix's native sliding sync (MSC4186) which Tuwunel
serves directly; no proxy or websocket tuning is needed.

## Optional: TOML configuration

Environment variables are the supported default path and everything in
`docker-compose.yml` uses them. `tuwunel/tuwunel.toml.example` is a reference
showing the equivalent canonical TOML form, for advanced tuning (presence,
sync timeouts, request size limits) beyond what the env vars cover.

To use it, copy it to a gitignored path such as `server/data/tuwunel.toml`, edit,
mount it into the container, and point Tuwunel at it:

```yaml
    environment:
      TUWUNEL_CONFIG: /etc/tuwunel/tuwunel.toml
    volumes:
      - ./data/tuwunel.toml:/etc/tuwunel/tuwunel.toml:ro
```

Do not set both the env var and the TOML key for the same setting, and do not
set both spellings of one key (for example `TUWUNEL_SERVER_NAME` and
`TUWUNEL_GLOBAL__SERVER_NAME`).

## Data, backups and upgrades

- All state (database, media, future bridge sessions) lives in
  `server/data/`, which is gitignored. Back it up by stopping the stack cleanly
  with `docker compose stop` and copying the directory.
- To upgrade Tuwunel, bump the pinned tag, then `docker compose pull` and
  `docker compose up -d`. Give the container its full grace period; a killed
  migration can cost you the database.
- Changing `SERVER_NAME` after the first boot does not migrate anything. It
  starts a new empty server.

## A note on account bans

Bridging personal messenger accounts into Matrix is against some providers'
terms of service. Account restrictions are possible. The root `README.md`
covers the risk and the intended personal-use scope; read it before pointing
this stack at an account you cannot afford to lose.
